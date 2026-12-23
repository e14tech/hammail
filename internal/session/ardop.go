package session

import (
	"context"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/la5nta/wl2k-go/transport"

	"github.com/e14tech/hammail/internal/ardop"
	"github.com/e14tech/hammail/internal/rig"
)

const (
	DefaultARDOPAddr      = "127.0.0.1:8515"
	DefaultARDOPBandwidth = "2000MAX"
)

var (
	ardopAbortWait     = 2 * time.Second
	ardopDialSettle    = 250 * time.Millisecond
	ardopInterruptWait = 2 * time.Second
)

// ARDOPDialer connects to a remote station through an ARDOP TNC using the
// standard host TCP protocol (control port 8515, data port 8516 by default).
type ARDOPDialer struct {
	Addr       string
	MyCall     string
	GridSquare string
	Bandwidth  string
	CWID       bool
	Rig        rig.Controller
	DialHz     int64
	PTTViaRig  bool
	FaultUnkey bool
	OnLog      func(string)

	mu   sync.Mutex
	tnc  *ardop.TNC
	live *ardopSession
	gate *pttGate
}

type ardopSession struct {
	tnc       *ardop.TNC
	closeOnce sync.Once
	done      chan struct{}
}

func (s *ardopSession) shutdown() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		s.done = make(chan struct{})
		go func() {
			defer close(s.done)
			defer func() { recover() }()
			if s.tnc != nil {
				_ = s.tnc.Close()
			}
		}()
	})
	if s.done == nil {
		return
	}
	select {
	case <-s.done:
		return
	case <-time.After(ardopAbortWait):
	}
	if s.tnc != nil {
		s.tnc.Interrupt()
	}
	select {
	case <-s.done:
		return
	case <-time.After(ardopInterruptWait):
	}
	if s.tnc != nil {
		s.tnc.Interrupt()
	}
	select {
	case <-s.done:
	case <-time.After(500 * time.Millisecond):
		log.Printf("ARDOP TNC close did not finish after interrupt")
	}
}

// Dial implements Dialer.
func (d *ARDOPDialer) Dial(ctx context.Context, req DialRequest) (net.Conn, error) {
	target := strings.ToUpper(strings.TrimSpace(req.TargetCall))
	if target == "" {
		return nil, fmt.Errorf("ARDOP target callsign is required")
	}
	mycall := strings.ToUpper(strings.TrimSpace(req.MyCall))
	if mycall == "" {
		mycall = strings.ToUpper(strings.TrimSpace(d.MyCall))
	}
	if mycall == "" {
		return nil, fmt.Errorf("callsign is required")
	}

	addr := strings.TrimSpace(d.Addr)
	if addr == "" {
		addr = strings.TrimSpace(req.Address)
	}
	if addr == "" {
		addr = DefaultARDOPAddr
	}
	addr = normalizeARDOPAddr(addr)

	if err := d.qsy(ctx); err != nil {
		return nil, err
	}

	grid := strings.ToUpper(strings.TrimSpace(d.GridSquare))
	if grid == "" {
		grid = "AA00"
	}

	d.logf("Opening ARDOP TNC at %s (data port %s)", addr, dataPortAddr(addr))
	tnc, err := ardop.OpenTCP(addr, mycall, grid)
	if err != nil {
		return nil, fmt.Errorf("ARDOP TNC: %w", err)
	}
	live := &ardopSession{tnc: tnc}

	if err := configureTNC(tnc, d.Bandwidth, d.CWID); err != nil {
		live.shutdown()
		return nil, err
	}
	if d.Rig != nil && (d.PTTViaRig || d.FaultUnkey) {
		d.mu.Lock()
		d.gate = newPTTGate(ctx, d.Rig, d.OnLog)
		gate := d.gate
		d.mu.Unlock()
		if d.PTTViaRig {
			tnc.SetPTT(gate)
			d.logf("HamMail will key the radio from ARDOP PTT lines")
		}
		tnc.SetFaultHandler(func(msg string) {
			d.logf("ARDOP FAULT %s", msg)
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(msg)), "audio transmit") {
				d.logf("gardop reported FAULT audio transmit; sending unkey only")
				_ = gate.UnkeyOff()
			}
		})
	}

	d.mu.Lock()
	d.tnc = tnc
	d.live = live
	d.mu.Unlock()

	bw, err := parseBandwidth(d.Bandwidth)
	if err != nil {
		d.releaseTNC(live)
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		d.releaseTNC(live)
		return nil, err
	}

	d.logf("Calling %s on ARDOP", target)
	conn, err := dialARDOP(ctx, tnc, target, bw)
	if err != nil {
		d.releaseTNC(live)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return &ardopConn{Conn: conn, dialer: d, live: live}, nil
}

// BeginClose stops new key-ups. Unkeys still run.
func (d *ARDOPDialer) BeginClose() {
	if d == nil {
		return
	}
	d.mu.Lock()
	gate := d.gate
	d.mu.Unlock()
	if gate != nil {
		gate.BeginClose()
	}
}

// Close releases a TNC left open after a failed or finished session.
func (d *ARDOPDialer) Close() error {
	d.BeginClose()
	d.mu.Lock()
	live := d.live
	d.tnc = nil
	d.live = nil
	d.mu.Unlock()
	if live != nil {
		live.shutdown()
	}
	return nil
}

// FinalUnkey drops PTT after the modem process has stopped.
func (d *ARDOPDialer) FinalUnkey() error {
	if d == nil || d.Rig == nil {
		return nil
	}
	d.mu.Lock()
	gate := d.gate
	d.mu.Unlock()
	if gate == nil {
		gate = NewFinalUnkeyGate(d.Rig, d.OnLog)
	}
	return gate.FinalUnkey()
}

func (d *ARDOPDialer) releaseTNC(live *ardopSession) {
	d.BeginClose()
	d.mu.Lock()
	if d.live == live {
		d.tnc = nil
		d.live = nil
	}
	d.mu.Unlock()
	live.shutdown()
}

func (d *ARDOPDialer) qsy(ctx context.Context) error {
	if d.Rig == nil || d.DialHz <= 0 {
		return nil
	}
	d.logf("Setting rig frequency to %d Hz", d.DialHz)
	if err := d.Rig.SetFrequencyHz(ctx, d.DialHz); err != nil {
		return fmt.Errorf("rig QSY: %w", err)
	}
	return nil
}

func (d *ARDOPDialer) logf(format string, args ...any) {
	if d.OnLog != nil {
		d.OnLog(fmt.Sprintf(format, args...))
	}
}

func configureTNC(tnc *ardop.TNC, bandwidth string, cwid bool) error {
	bw, err := parseBandwidth(bandwidth)
	if err != nil {
		return err
	}
	if !bw.IsZero() {
		if err := tnc.SetARQBandwidth(bw); err != nil {
			return fmt.Errorf("set ARQ bandwidth: %w", err)
		}
	}
	if err := tnc.SetCWID(cwid); err != nil {
		return fmt.Errorf("set CW ID: %w", err)
	}
	return nil
}

func parseBandwidth(s string) (ardop.Bandwidth, error) {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		s = DefaultARDOPBandwidth
	}
	bw, err := ardop.BandwidthFromString(s)
	if err != nil {
		return ardop.Bandwidth{}, fmt.Errorf("ARDOP bandwidth %q: %w", s, err)
	}
	return bw, nil
}

type ardopDialResult struct {
	conn net.Conn
	err  error
}

func dialARDOP(ctx context.Context, tnc *ardop.TNC, target string, bw ardop.Bandwidth) (net.Conn, error) {
	done := make(chan ardopDialResult, 1)
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				done <- ardopDialResult{err: fmt.Errorf("ARDOP dial aborted")}
			}
		}()
		var conn net.Conn
		var err error
		if bw.IsZero() {
			conn, err = tnc.Dial(target)
		} else {
			conn, err = tnc.DialBandwidth(target, bw, ardop.DefaultConnectRequests)
		}
		done <- ardopDialResult{conn, err}
	}()
	select {
	case res := <-done:
		return res.conn, res.err
	case <-ctx.Done():
		res := abortARDOPDial(tnc, done)
		if res.conn != nil {
			_ = res.conn.Close()
		}
		return nil, ctx.Err()
	}
}

func abortARDOPDial(tnc *ardop.TNC, done <-chan ardopDialResult) ardopDialResult {
	abortDone := make(chan struct{})
	go func() {
		defer close(abortDone)
		defer func() { recover() }()
		_ = tnc.Abort()
	}()

	timer := time.NewTimer(ardopAbortWait)
	defer timer.Stop()

	var res ardopDialResult
	got := false
	select {
	case res = <-done:
		got = true
	case <-abortDone:
		select {
		case res = <-done:
			got = true
		case <-time.After(ardopDialSettle):
		case <-timer.C:
		}
	case <-timer.C:
	}
	if !got {
		tnc.Interrupt()
		select {
		case res = <-done:
			got = true
		case <-time.After(ardopInterruptWait):
			tnc.Interrupt()
			select {
			case res = <-done:
			case <-time.After(ardopInterruptWait):
			}
		}
	}
	select {
	case <-abortDone:
	case <-time.After(ardopInterruptWait):
		tnc.Interrupt()
		select {
		case <-abortDone:
		case <-time.After(ardopInterruptWait):
		}
	}
	return res
}

func normalizeARDOPAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return DefaultARDOPAddr
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return net.JoinHostPort(addr, "8515")
	}
	return addr
}

func dataPortAddr(ctrl string) string {
	host, port, err := net.SplitHostPort(ctrl)
	if err != nil {
		return ""
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return ""
	}
	return net.JoinHostPort(host, strconv.Itoa(n+1))
}

type ardopConn struct {
	net.Conn
	dialer *ARDOPDialer
	live   *ardopSession
	once   sync.Once
}

func (c *ardopConn) Close() error {
	var err error
	c.once.Do(func() {
		if c.Conn != nil {
			err = c.Conn.Close()
		}
		if c.live != nil {
			c.live.shutdown()
		}
		if c.dialer != nil {
			c.dialer.mu.Lock()
			if c.dialer.live == c.live {
				c.dialer.tnc = nil
				c.dialer.live = nil
			}
			c.dialer.mu.Unlock()
			c.dialer.BeginClose()
		}
	})
	return err
}

var _ transport.PTTController = (*pttGate)(nil)
var _ Dialer = (*ARDOPDialer)(nil)
