// Copyright 2015 Martin Hebnes Pedersen (LA5NTA). All rights reserved.
// Use of this source code is governed by the MIT-license that can be
// found in the LICENSE file.

package ardop

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/la5nta/wl2k-go/transport"
)

type TNC struct {
	ctrl     io.ReadWriteCloser
	dataConn *net.TCPConn

	data *tncConn

	in      *broadcaster
	out     chan<- string
	dataOut chan<- []byte
	dataIn  chan []byte

	busy bool

	state State
	heard map[string]time.Time

	selfClose bool

	ptt      transport.PTTController
	faultFn  func(string)
	busyFunc BusyFunc

	// CRC checksum of frames and frame type prefixes is not used over TCPIP
	isTCP bool

	connected      bool
	listenerActive bool
	closed         bool
	closeOnce      sync.Once
	closedCh       chan struct{}
	mu             sync.Mutex

	beacon *beacon
}

// OpenTCP opens and initializes an ardop TNC over TCP.
func OpenTCP(addr string, mycall, gridSquare string) (*TNC, error) {
	ctrlConn, err := net.Dial(`tcp`, addr)
	if err != nil {
		return nil, err
	}

	dataAddr := string(append([]byte(addr[:len(addr)-1]), addr[len(addr)-1]+1)) // Oh no he didn't!
	raddr, _ := net.ResolveTCPAddr("tcp", dataAddr)
	dataConn, err := net.DialTCP(`tcp`, nil, raddr)
	if err != nil {
		return nil, err
	}

	tnc := newTNC(ctrlConn, dataConn)
	tnc.isTCP = true

	return tnc, open(tnc, mycall, gridSquare)
}

func newTNC(ctrl io.ReadWriteCloser, dataConn *net.TCPConn) *TNC {
	return &TNC{
		in:       newBroadcaster(),
		dataIn:   make(chan []byte, 4096),
		ctrl:     ctrl,
		dataConn: dataConn,
		heard:    make(map[string]time.Time),
		closedCh: make(chan struct{}),
	}
}

// Open opens and initializes an ardop TNC.
func Open(ctrl io.ReadWriteCloser, mycall, gridSquare string) (*TNC, error) {
	tnc := newTNC(ctrl, nil)
	return tnc, open(tnc, mycall, gridSquare)
}

func open(tnc *TNC, mycall, gridSquare string) error {
	if err := tnc.runControlLoop(); err == io.EOF {
		return ErrBusy
	} else if err != nil {
		return err
	}

	runtime.SetFinalizer(tnc, (*TNC).Close)

	if err := tnc.init(); err == io.EOF {
		return ErrBusy
	} else if err != nil {
		return fmt.Errorf("Failed to initialize TNC: %s", err)
	}

	if err := tnc.SetMycall(mycall); err != nil {
		return fmt.Errorf("Set my call failed: %s", err)
	}

	if err := tnc.SetGridSquare(gridSquare); err != nil {
		return fmt.Errorf("Set grid square failed: %s", err)
	}

	tnc.beacon = initBeacon(tnc)

	return nil
}

// Set the PTT that should be controlled by the TNC.
//
// If nil, the PTT request from the TNC is ignored.
func (tnc *TNC) SetPTT(ptt transport.PTTController) {
	tnc.mu.Lock()
	tnc.ptt = ptt
	tnc.mu.Unlock()
}

func (tnc *TNC) pttController() transport.PTTController {
	tnc.mu.Lock()
	defer tnc.mu.Unlock()
	return tnc.ptt
}

// SetFaultHandler receives asynchronous FAULT lines from the TNC.
func (tnc *TNC) SetFaultHandler(fn func(string)) {
	tnc.mu.Lock()
	tnc.faultFn = fn
	tnc.mu.Unlock()
}

func (tnc *TNC) faultHandler() func(string) {
	tnc.mu.Lock()
	defer tnc.mu.Unlock()
	return tnc.faultFn
}

func (tnc *TNC) init() (err error) {
	if err = tnc.set(cmdInitialize, nil); err != nil {
		return err
	}

	state, err := tnc.getState()
	if err != nil {
		return err
	}
	tnc.setState(state)
	if state == Offline {
		if err = tnc.SetCodec(true); err != nil {
			return fmt.Errorf("Enable codec failed: %s", err)
		}
	}

	if err = tnc.set(cmdProtocolMode, ModeARQ); err != nil {
		return fmt.Errorf("Set protocol mode ARQ failed: %s", err)
	}

	if err = tnc.SetARQTimeout(DefaultARQTimeout); err != nil {
		return fmt.Errorf("Set ARQ timeout failed: %s", err)
	}

	// Not yet implemented by TNC
	/*if err = tnc.SetAutoBreak(true); err != nil {
		return fmt.Errorf("Enable autobreak failed: %s", err)
	}*/

	// The TNC should only answer inbound ARQ connect requests when
	// requested by the user.
	if err = tnc.SetListenEnabled(false); err != nil {
		return fmt.Errorf("Disable listen failed: %s", err)
	}

	// FSKONLY experiment
	if t, _ := strconv.ParseBool(os.Getenv("ARDOP_FSKONLY_EXPERIMENT")); t {
		if err = tnc.setFSKOnly(true); err != nil {
			return fmt.Errorf("Set FSK only failed: %s", err)
		}
		log.Println("Experimental FSKONLY mode enabled")
	}
	return nil
}

func decodeTNCStream(fType byte, rd *bufio.Reader, isTCP bool, frames chan<- frame, errors chan<- error, closed <-chan struct{}) {
	for {
		frame, err := readFrameOfType(fType, rd, isTCP)
		if err != nil {
			select {
			case errors <- err:
			case <-closed:
				return
			}
		} else {
			select {
			case frames <- frame:
			case <-closed:
				return
			}
		}

		if err != nil && !recoverableFrameError(err) {
			return
		}
	}
}

func recoverableFrameError(err error) bool {
	return errors.Is(err, ErrChecksumMismatch)
}

func (tnc *TNC) runControlLoop() error {
	rd := bufio.NewReader(tnc.ctrl)

	// Multiplex the possible TNC->HOST streams (TCP needs two streams) into a single channel of frames
	frames := make(chan frame)
	errors := make(chan error)

	if tnc.isTCP {
		go decodeTNCStream('c', rd, tnc.isTCP, frames, errors, tnc.closedCh)
		go decodeTNCStream('d', bufio.NewReader(tnc.dataConn), tnc.isTCP, frames, errors, tnc.closedCh)
	} else {
		go decodeTNCStream('*', rd, false, frames, errors, tnc.closedCh)
	}

	go func() {
		for { // Handle incoming TNC data
			var frame frame
			var err error
			select {
			case frame = <-frames:
			case err = <-errors:
			}

			if err != nil && !recoverableFrameError(err) {
				break
			} else if err != nil {
				if debugEnabled() {
					log.Printf("Error reading frame: %s", err)
				}
				continue
			}

			if debugEnabled() {
				log.Println("frame", frame)
			}

			if d, ok := frame.(dFrame); ok {
				switch {
				case d.ARQFrame():
					if !tnc.isConnected() {
						// ARDOPc is sending non-ARQ data as ARQ frames when not connected
						continue
					}
					if err := tnc.sendDataIn(d.data); err != nil {
						continue
					}
				case d.IDFrame():
					call, _, err := parseIDFrame(d)
					if err == nil {
						tnc.heard[call] = time.Now()
					} else if debugEnabled() {
						log.Println(err)
					}
				}
			}

			line, ok := frame.(cmdFrame)
			if !ok {
				continue
			}

			msg := line.Parsed()
			switch msg.cmd {
			case cmdPTT:
				if ptt := tnc.pttController(); ptt != nil {
					if err := ptt.SetPTT(msg.Bool()); err != nil {
						log.Printf("PTT %v failed: %v", msg.Bool(), err)
					}
				}
			case cmdDisconnected:
				tnc.setState(Disconnected)
				tnc.eof()
			case cmdBuffer:
				tnc.updateConnBuffer(msg.value.(int))
			case cmdNewState:
				tnc.setState(msg.State())

				// Close ongoing connections if the new state is Disconnected
				if msg.State() == Disconnected {
					tnc.eof()
				}
			case cmdBusy:
				tnc.setBusy(msg.value.(bool))
			case cmdFault:
				if fn := tnc.faultHandler(); fn != nil {
					fn(msg.String())
				}
			}

			if debugEnabled() {
				log.Printf("<-- %s\t[%#v]", line, msg)
			}
			tnc.in.Send(msg)
		}

		tnc.close()
	}()

	out := make(chan string)
	dataOut := make(chan []byte)

	tnc.out = out
	tnc.dataOut = dataOut

	go func() {
		for {
			select {
			case <-tnc.closedCh:
				return
			case str, ok := <-out:
				if !ok {
					return
				}

				if debugEnabled() {
					log.Println("-->", str)
				}

				if err := writeCtrlFrame(tnc.isTCP, tnc.ctrl, str); err != nil {
					if debugEnabled() {
						log.Println(err)
					}
					return // The TNC connection was closed (most likely).
				}
			case data, ok := <-dataOut:
				if !ok {
					return
				}

				var err error
				if tnc.dataConn != nil {
					_, err = tnc.dataConn.Write(data)
				} else {
					_, err = tnc.ctrl.Write(data)
				}

				if err != nil {
					if debugEnabled() {
						log.Println(err)
					}
					return
				}
			}
		}
	}()
	return nil
}

func (tnc *TNC) eof() {
	tnc.mu.Lock()
	defer tnc.mu.Unlock()
	if tnc.data != nil {
		close(tnc.dataIn)       // Signals EOF to pending reads
		tnc.data.signalClosed() // Signals EOF to pending writes
		tnc.connected = false   // connect() is responsible for setting it to true
		tnc.dataIn = make(chan []byte, 4096)
		tnc.data = nil
	}
}

// Ping checks the TNC connection for errors
func (tnc *TNC) Ping() error {
	if tnc.isClosed() {
		return ErrTNCClosed
	}

	_, err := tnc.getString(cmdVersion)
	return err
}

// Closes the connection to the TNC (and any on-going connections).
//
// It is safe to call Close multiple times.
func (tnc *TNC) Close() error {
	if tnc.isClosed() {
		return nil
	}

	listenErr := tnc.SetListenEnabled(false)
	discErr := tnc.Disconnect() // Noop if idle
	tnc.close()
	if listenErr != nil {
		return listenErr
	}
	return discErr
}

// Interrupt closes the host sockets so blocked commands and dials return.
// Close should still be called afterwards to finish tearing down the TNC.
func (tnc *TNC) Interrupt() {
	if tnc == nil {
		return
	}
	tnc.closeSockets()
}

func (tnc *TNC) close() {
	tnc.closeOnce.Do(func() {
		tnc.mu.Lock()
		tnc.closed = true
		tnc.mu.Unlock()
		if tnc.closedCh != nil {
			close(tnc.closedCh)
		}

		if tnc.beacon != nil {
			tnc.beacon.Close()
		}
		tnc.eof()
		tnc.closeSockets()

		if tnc.in != nil {
			tnc.in.Close()
		}

		// no need for a finalizer anymore
		runtime.SetFinalizer(tnc, nil)
	})
}

func (tnc *TNC) closeSockets() {
	if tnc.ctrl != nil {
		_ = tnc.ctrl.Close()
	}
	if tnc.dataConn != nil {
		_ = tnc.dataConn.Close()
	}
}

// BusyFunc is a function that is called when the dialed channel is busy.
//
// If the channel is busy, the dialer blocks on this function call until it returns.
// The provided context is cancelled if/when the channel clears.
// The return value determines if the dialer should abort or continue dialing.
type BusyFunc func(context.Context) (abort bool)

// SetBusyFunc sets the function that will be called if the channel is busy when dialing.
func (tnc *TNC) SetBusyFunc(fn BusyFunc) { tnc.busyFunc = fn }

// Returns true if channel is not clear
func (tnc *TNC) Busy() bool {
	tnc.mu.Lock()
	defer tnc.mu.Unlock()
	return tnc.busy
}

// Version returns the software version of the TNC
func (tnc *TNC) Version() (string, error) {
	return tnc.getString(cmdVersion)
}

// Returns the current state of the TNC
func (tnc *TNC) State() State {
	return tnc.currentState()
}

// Returns the grid square as reported by the TNC
func (tnc *TNC) GridSquare() (string, error) {
	return tnc.getString(cmdGridSquare)
}

// Returns mycall as reported by the TNC
func (tnc *TNC) MyCall() (string, error) {
	return tnc.getString(cmdMyCall)
}

// Autobreak returns wether or not automatic link turnover is enabled.
func (tnc *TNC) AutoBreak() (bool, error) {
	return tnc.getBool(cmdAutoBreak)
}

// SetAutoBreak Disables/enables automatic link turnover.
func (tnc *TNC) SetAutoBreak(on bool) error {
	return tnc.set(cmdAutoBreak, on)
}

// Sets the ARQ bandwidth
func (tnc *TNC) SetARQBandwidth(bw Bandwidth) error {
	return tnc.set(cmdARQBW, bw)
}

func (tnc *TNC) ARQBandwidth() (Bandwidth, error) {
	str, err := tnc.getString(cmdARQBW)
	if err != nil {
		return Bandwidth{}, err
	}
	bw, err := BandwidthFromString(str)
	if err != nil {
		return Bandwidth{}, fmt.Errorf("invalid ARQBW response: %w", err)
	}
	return bw, nil
}

// Sets the ARQ timeout
func (tnc *TNC) SetARQTimeout(d time.Duration) error {
	return tnc.set(cmdARQTimeout, int(d/time.Second))
}

// Gets the ARQ timeout
func (tnc *TNC) ARQTimeout() (time.Duration, error) {
	seconds, err := tnc.getInt(cmdARQTimeout)
	return time.Duration(seconds) * time.Second, err
}

// Sets the grid square
func (tnc *TNC) SetGridSquare(gs string) error {
	return tnc.set(cmdGridSquare, gs)
}

// SetMycall sets the provided callsign as the main callsign for the TNC
func (tnc *TNC) SetMycall(mycall string) error {
	return tnc.set(cmdMyCall, mycall)
}

// SetCWID sets wether or not to send FSK CW ID after an ID frame.
func (tnc *TNC) SetCWID(enabled bool) error {
	return tnc.set(cmdCWID, enabled)
}

// CWID reports wether or not the TNC will send FSK CW ID after an ID frame.
func (tnc *TNC) CWID() (bool, error) {
	return tnc.getBool(cmdCWID)
}

// SendID will send an ID frame
//
// If CWID is enabled the ID frame will be followed by a FSK CW ID.
func (tnc *TNC) SendID() error {
	return tnc.set(cmdSendID, nil)
}

type beacon struct {
	reset chan time.Duration
	close chan struct{}
}

func (b *beacon) Reset(d time.Duration) { b.reset <- d }

func (b *beacon) Close() {
	if b == nil {
		return
	}
	select {
	case b.close <- struct{}{}:
	default:
	}
}

func initBeacon(tnc *TNC) *beacon {
	b := &beacon{reset: make(chan time.Duration, 1), close: make(chan struct{}, 1)}
	go func() {
		t := time.NewTimer(10)
		t.Stop()
		var d time.Duration
		for {
			select {
			case <-b.close:
				t.Stop()
				return
			case d = <-b.reset:
				t.Stop()
			case <-t.C:
				if tnc.Idle() {
					tnc.SendID()
				}
			}
			if d > 0 {
				t.Reset(d)
			}
		}
	}()
	return b
}

// BeaconEvery starts a goroutine that sends an ID frame (SendID) at the regular interval d
//
// The gorutine will be closed on Close() or if d equals 0.
func (tnc *TNC) BeaconEvery(d time.Duration) error { tnc.beacon.Reset(d); return nil }

// Sets the auxiliary call signs that the TNC should answer to on incoming connections.
func (tnc *TNC) SetAuxiliaryCalls(calls []string) (err error) {
	return tnc.set(cmdMyAux, strings.Join(calls, ", "))
}

// Enable/disable sound card and other resources
//
// This is done automatically on Open(), users should
// normally don't do this.
func (tnc *TNC) SetCodec(state bool) error {
	return tnc.set(cmdCodec, fmt.Sprintf("%t", state))
}

// ListenState() returns a StateReceiver which can be used to get notification when the TNC state changes.
func (tnc *TNC) ListenEnabled() StateReceiver {
	return tnc.in.ListenState()
}

// Heard returns all stations heard by the TNC since it was opened.
//
// The returned map is a map from callsign to last time the station was heard.
func (tnc *TNC) Heard() map[string]time.Time { return tnc.heard }

// Enable/disable TNC response to an ARQ connect request.
//
// This is disabled automatically on Open(), and enabled
// when needed. Users should normally don't do this.
func (tnc *TNC) SetListenEnabled(listen bool) error {
	return tnc.set(cmdListen, fmt.Sprintf("%t", listen))
}

// Enable/disable the FSKONLY mode.
//
// When enabled, the TNC will only use FSK modulation for ARQ connections.
func (tnc *TNC) setFSKOnly(t bool) error {
	return tnc.set(cmdFSKOnly, fmt.Sprintf("%t", t))
}

// Disconnect gracefully disconnects the active connection or cancels an ongoing connect.
//
// The method will block until the TNC is disconnected.
//
// If the TNC is not connecting/connected, Disconnect is
// a noop.
func (tnc *TNC) Disconnect() error {
	if tnc.Idle() {
		return nil
	}

	tnc.eof()

	r := tnc.in.Listen()
	defer r.Close()

	if err := tnc.sendCtrl(fmt.Sprintf("%s", cmdDisconnect)); err != nil {
		return err
	}
	for msg := range r.Msgs() {
		if msg.cmd == cmdDisconnected {
			return nil
		}
		if tnc.Idle() {
			return nil
		}
	}
	return ErrTNCClosed
}

// Idle returns true if the TNC is not in a connecting or connected state.
func (tnc *TNC) Idle() bool {
	state := tnc.currentState()
	return state == Disconnected || state == Offline
}

// Abort immediately aborts an ARQ Connection or a FEC Send session.
func (tnc *TNC) Abort() error {
	return tnc.set(cmdAbort, nil)
}

func (tnc *TNC) getState() (State, error) {
	v, err := tnc.get(cmdState)
	if err != nil {
		return Offline, nil
	}
	return v.(State), nil
}

// Sends a connect command to the TNC. Users should call Dial().
func (tnc *TNC) arqCall(targetcall string, repeat int) error {
	if !tnc.Idle() {
		return ErrConnectInProgress
	}

	r := tnc.in.Listen()
	defer r.Close()

	if err := tnc.sendCtrl(fmt.Sprintf("%s %s %d", cmdARQCall, targetcall, repeat)); err != nil {
		return err
	}
	for msg := range r.Msgs() {
		switch msg.cmd {
		case cmdFault:
			return errors.New(msg.String())
		case cmdNewState:
			if tnc.currentState() == Disconnected {
				return ErrConnectTimeout
			}
		case cmdConnected: // TODO: Probably not what we should look for
			tnc.setConnected(true)
			return nil
		}
	}
	return ErrTNCClosed
}

func (tnc *TNC) set(cmd command, param interface{}) (err error) {
	if tnc.isClosed() {
		return ErrTNCClosed
	}

	r := tnc.in.Listen()
	defer r.Close()

	if param != nil {
		if err := tnc.sendCtrl(fmt.Sprintf("%s %v", cmd, param)); err != nil {
			return err
		}
	} else {
		if err := tnc.sendCtrl(string(cmd)); err != nil {
			return err
		}
	}

	for msg := range r.Msgs() {
		if msg.cmd == cmd {
			return
		} else if msg.cmd == cmdFault {
			return errors.New(msg.String())
		}
	}
	return ErrTNCClosed
}

func (tnc *TNC) getString(cmd command) (string, error) {
	v, err := tnc.get(cmd)
	if err != nil {
		return "", nil
	}
	return v.(string), nil
}

func (tnc *TNC) getBool(cmd command) (bool, error) {
	v, err := tnc.get(cmd)
	if err != nil {
		return false, nil
	}
	return v.(bool), nil
}

func (tnc *TNC) getInt(cmd command) (int, error) {
	v, err := tnc.get(cmd)
	if err != nil {
		return 0, err
	}
	return v.(int), nil
}

func (tnc *TNC) get(cmd command) (interface{}, error) {
	if tnc.isClosed() {
		return nil, ErrTNCClosed
	}

	r := tnc.in.Listen()
	defer r.Close()

	if err := tnc.sendCtrl(string(cmd)); err != nil {
		return nil, err
	}
	for msg := range r.Msgs() {
		switch msg.cmd {
		case cmd:
			return msg.value, nil
		case cmdFault:
			return nil, errors.New(msg.String())
		}
	}
	return nil, ErrTNCClosed
}

func (tnc *TNC) isClosed() bool {
	tnc.mu.Lock()
	defer tnc.mu.Unlock()
	return tnc.closed
}

func (tnc *TNC) currentState() State {
	tnc.mu.Lock()
	defer tnc.mu.Unlock()
	return tnc.state
}

func (tnc *TNC) setState(state State) {
	tnc.mu.Lock()
	tnc.state = state
	tnc.mu.Unlock()
}

func (tnc *TNC) isConnected() bool {
	tnc.mu.Lock()
	defer tnc.mu.Unlock()
	return tnc.connected
}

func (tnc *TNC) setConnected(connected bool) {
	tnc.mu.Lock()
	tnc.connected = connected
	tnc.mu.Unlock()
}

func (tnc *TNC) setBusy(busy bool) {
	tnc.mu.Lock()
	tnc.busy = busy
	tnc.mu.Unlock()
}

func (tnc *TNC) updateConnBuffer(n int) {
	tnc.mu.Lock()
	conn := tnc.data
	tnc.mu.Unlock()
	conn.updateBuffer(n)
}

func (tnc *TNC) sendCtrl(s string) (err error) {
	if tnc.isClosed() {
		return ErrTNCClosed
	}
	out := tnc.out
	if out == nil {
		return ErrTNCClosed
	}
	defer func() {
		if recover() != nil {
			err = ErrTNCClosed
		}
	}()
	select {
	case out <- s:
		return nil
	case <-tnc.closedCh:
		return ErrTNCClosed
	}
}

func (tnc *TNC) setDataConn(conn *tncConn) {
	tnc.mu.Lock()
	tnc.data = conn
	tnc.mu.Unlock()
}

func (tnc *TNC) sendDataIn(data []byte) (err error) {
	tnc.mu.Lock()
	dataIn := tnc.dataIn
	closed := tnc.closed
	tnc.mu.Unlock()
	if closed || dataIn == nil {
		return ErrTNCClosed
	}
	defer func() {
		if recover() != nil {
			err = ErrTNCClosed
		}
	}()
	select {
	case dataIn <- data:
		return nil
	case <-time.After(time.Minute):
		go tnc.Disconnect() // Buffer full and timeout
		return nil
	case <-tnc.closedCh:
		return ErrTNCClosed
	}
}
