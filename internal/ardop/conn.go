// Copyright 2015 Martin Hebnes Pedersen (LA5NTA). All rights reserved.
// Use of this source code is governed by the MIT-license that can be
// found in the LICENSE file.

package ardop

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"time"
)

type tncConn struct {
	dataLock sync.Mutex
	ctrlOut  chan<- string
	dataOut  chan<- []byte
	dataIn   <-chan []byte
	eofChan  chan struct{}
	closed   <-chan struct{}
	ctrlIn   *broadcaster
	isTCP    bool
	onClose  []func() error

	remoteAddr Addr
	localAddr  Addr

	// The flushLock is used to keep track of the "out queued" buffer.
	//
	// It is locked on write, and Flush() will block until it's unlocked.
	// It is the control loop's responsibility to unlock this lock when buffer reached zero.
	flushLock lock

	mu       sync.Mutex
	buffer   int
	nWritten int
}

// TODO: implement
func (conn *tncConn) SetDeadline(t time.Time) error      { return nil }
func (conn *tncConn) SetReadDeadline(t time.Time) error  { return nil }
func (conn *tncConn) SetWriteDeadline(t time.Time) error { return nil }

func (conn *tncConn) RemoteAddr() net.Addr { return conn.remoteAddr }
func (conn *tncConn) LocalAddr() net.Addr  { return conn.localAddr }

func (conn *tncConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}

	var data []byte
	var ok bool
	// eof() closes dataIn and eofChan together, and closed can race those
	// closes. A closed dataIn already returns EOF after queued frames are
	// drained, so Read must not treat eofChan or closed as the end while
	// frames are still waiting.
	select {
	case data, ok = <-conn.dataIn:
	case <-conn.closed:
		select {
		case data, ok = <-conn.dataIn:
		default:
			return 0, ErrTNCClosed
		}
	}
	if !ok {
		return 0, io.EOF
	}

	if len(data) > len(p) {
		panic("too large") // TODO: Handle
	}

	for i, b := range data {
		p[i] = b
	}

	return len(data), nil
}

func (conn *tncConn) Write(p []byte) (int, error) {
	conn.dataLock.Lock()
	defer conn.dataLock.Unlock()

	// TODO: Consider implementing chunking
	if len(p) > 65535 { // uint16 (length bytes) max
		p = p[:65535]
	}

	var buf bytes.Buffer

	//"D:" + 2 byte count big endian + binary data + 2 byte CRC

	// D:
	if !conn.isTCP {
		fmt.Fprint(&buf, "D:")
	}

	// 2 byte length
	binary.Write(&buf, binary.BigEndian, uint16(len(p)))

	// Binary data
	n, _ := buf.Write(p)

	// 2 byte CRC
	if !conn.isTCP {
		sum := crc16Sum(buf.Bytes()[2:]) // [2:], don't include D: in CRC sum.
		binary.Write(&buf, binary.BigEndian, sum)
	}

	r := conn.ctrlIn.Listen()
	defer r.Close()

L:
	for i := 0; ; i++ {
		if i == 3 {
			return 0, fmt.Errorf("CRC failure")
		}

		if err := sendDataFrame(conn.dataOut, buf.Bytes(), conn.closed); err != nil {
			return 0, err
		}
		conn.mu.Lock()
		conn.nWritten += n
		conn.mu.Unlock()
		for {
			select {
			case msg, ok := <-r.Msgs():
				if !ok {
					return 0, ErrTNCClosed
				}
				if msg.cmd == cmdBuffer {
					conn.flushLock.Lock()
					break L // Wait until we get a buffer update before returning
				} else if msg.cmd == cmdCRCFault {
					if debugEnabled() {
						log.Printf("conn.Write: Got CRCFault. Retry %d", i)
					}
					continue L
				}
			case <-conn.eofChan:
				return n, io.EOF
			case <-conn.closed:
				return 0, ErrTNCClosed
			}
		}
	}

	return n, nil
}

func (conn *tncConn) Flush() error {
	select {
	case <-conn.flushLock.WaitChan():
		return nil
	case <-conn.eofChan:
		return io.EOF
	case <-conn.closed:
		conn.flushLock.Unlock()
		return ErrTNCClosed
	}
}

func (conn *tncConn) signalClosed() { close(conn.eofChan) }

const flushAndCloseTimeout = 30 * time.Second // TODO: Remove when time is right (see Close).

// Close closes the current connection.
//
// Will abort ("dirty disconnect") after 30 seconds if normal "disconnect" have not succeeded yet.
func (conn *tncConn) Close() error {
	if conn == nil {
		return nil
	}

	defer func() {
		for _, fn := range conn.onClose {
			err := fn()
			if err != nil && debugEnabled() {
				log.Printf("onClose func failed: %v", err)
			}
		}
	}()

	// Flush: (THIS WILL PROBABLY BE REMOVED WHEN ARDOP MATURES)
	// We have to flush, because ardop will disconnect without waiting for the last
	// data in buffer to be sent.
	//
	// We also need to timeout the flush, because ardop does not seem to switch from IRS to ISS
	// if we only write one simple line (*** error line). (autobreak).

	// if tnc.state == IRS {
	//   tnc.Break() // Break not implemented by ARDOP_Win yet.
	// }
	select {
	case <-conn.flushLock.WaitChan():
	case <-conn.closed:
		conn.flushLock.Unlock()
		return ErrTNCClosed
	case <-time.After(flushAndCloseTimeout):
	}

	r := conn.ctrlIn.Listen()
	defer r.Close()

	if err := sendCtrlFrame(conn.ctrlOut, string(cmdDisconnect), conn.closed); err != nil {
		return err
	}
	timeout := time.After(flushAndCloseTimeout)
	for {
		select {
		case msg, ok := <-r.Msgs(): // Wait for TNC to disconnect
			if !ok {
				return errors.New("TNC hung up while waiting for requested disconnect")
			}

			if msg.cmd == cmdDisconnected || (msg.cmd == cmdNewState && msg.State() == Disconnected) {
				// The control loop have already closed the data connection
				return nil
			}
		case <-conn.closed:
			return ErrTNCClosed
		case <-timeout:
			_ = sendCtrlFrame(conn.ctrlOut, string(cmdAbort), conn.closed)
			return ErrDisconnectTimeout
		}
	}
}

// TxBufferLen returns the number of bytes in the out buffer queue.
func (conn *tncConn) TxBufferLen() int {
	conn.mu.Lock()
	defer conn.mu.Unlock()

	return conn.buffer
}

func sendCtrlFrame(ch chan<- string, s string, closed <-chan struct{}) (err error) {
	if ch == nil {
		return ErrTNCClosed
	}
	defer func() {
		if recover() != nil {
			err = ErrTNCClosed
		}
	}()
	select {
	case ch <- s:
		return nil
	case <-closed:
		return ErrTNCClosed
	}
}

func sendDataFrame(ch chan<- []byte, p []byte, closed <-chan struct{}) (err error) {
	if ch == nil {
		return ErrTNCClosed
	}
	defer func() {
		if recover() != nil {
			err = ErrTNCClosed
		}
	}()
	select {
	case ch <- p:
		return nil
	case <-closed:
		return ErrTNCClosed
	}
}

func (conn *tncConn) updateBuffer(b int) {
	if conn == nil {
		return
	}

	conn.mu.Lock()
	defer conn.mu.Unlock()
	conn.buffer = b

	if b == 0 {
		conn.flushLock.Unlock()
	}
}
