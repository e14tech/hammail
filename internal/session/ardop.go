package session

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"

	"github.com/la5nta/wl2k-go/transport"
	"github.com/la5nta/wl2k-go/transport/ardop"

	"github.com/e14tech/hammail/internal/rig"
)

const (
	DefaultARDOPAddr      = "127.0.0.1:8515"
	DefaultARDOPBandwidth = "2000MAX"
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
	OnLog      func(string)

	mu  sync.Mutex
	tnc *ardop.TNC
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

	if err := configureTNC(tnc, d.Bandwidth, d.CWID); err != nil {
		_ = tnc.Close()
		return nil, err
	}
	if d.PTTViaRig && d.Rig != nil {
		tnc.SetPTT(pttAdapter{ctx: ctx, rig: d.Rig})
		d.logf("PTT via rig control enabled")
	}

	d.mu.Lock()
	d.tnc = tnc
	d.mu.Unlock()

	stop := watchARDOPCancel(ctx, tnc)
	defer stop()

	bw, err := parseBandwidth(d.Bandwidth)
	if err != nil {
		_ = tnc.Close()
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		_ = tnc.Close()
		return nil, err
	}

	d.logf("Calling %s on ARDOP", target)
	conn, err := dialARDOP(ctx, tnc, target, bw)
	if err != nil {
		_ = tnc.Close()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return &ardopConn{Conn: conn, dialer: d, tnc: tnc}, nil
}

// Close releases a TNC left open after a failed or finished session.
func (d *ARDOPDialer) Close() error {
	d.mu.Lock()
	tnc := d.tnc
	d.tnc = nil
	d.mu.Unlock()
	if tnc != nil {
		return tnc.Close()
	}
	return nil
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

func dialARDOP(ctx context.Context, tnc *ardop.TNC, target string, bw ardop.Bandwidth) (net.Conn, error) {
	if bw.IsZero() {
		return tnc.Dial(target)
	}
	type result struct {
		conn net.Conn
		err  error
	}
	done := make(chan result, 1)
	go func() {
		conn, err := tnc.DialBandwidth(target, bw, ardop.DefaultConnectRequests)
		done <- result{conn, err}
	}()
	select {
	case res := <-done:
		return res.conn, res.err
	case <-ctx.Done():
		// Closing the TNC unblocks DialBandwidth. wl2k-go's TNC state field is
		// not synchronized, so Abort/Close during an in-flight ARQCALL can race
		// inside the library; closing the TCP sockets is the least invasive stop.
		_ = tnc.Close()
		res := <-done
		if res.conn != nil {
			_ = res.conn.Close()
		}
		return nil, ctx.Err()
	}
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
	tnc    *ardop.TNC
	once   sync.Once
}

func (c *ardopConn) Close() error {
	var err error
	c.once.Do(func() {
		if c.Conn != nil {
			err = c.Conn.Close()
		}
		if c.tnc != nil {
			if cerr := c.tnc.Close(); err == nil {
				err = cerr
			}
		}
		if c.dialer != nil {
			c.dialer.mu.Lock()
			if c.dialer.tnc == c.tnc {
				c.dialer.tnc = nil
			}
			c.dialer.mu.Unlock()
			if c.dialer.PTTViaRig && c.dialer.Rig != nil {
				_ = c.dialer.Rig.SetPTT(context.Background(), false)
			}
		}
	})
	return err
}

type pttAdapter struct {
	ctx context.Context
	rig rig.Controller
}

func (p pttAdapter) SetPTT(on bool) error {
	ctx := p.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return p.rig.SetPTT(ctx, on)
}

func watchARDOPCancel(ctx context.Context, tnc *ardop.TNC) func() {
	done := make(chan struct{})
	var once sync.Once
	go func() {
		select {
		case <-ctx.Done():
			_ = tnc.Abort()
		case <-done:
		}
	}()
	return func() {
		once.Do(func() { close(done) })
	}
}

var _ transport.PTTController = pttAdapter{}
var _ Dialer = (*ARDOPDialer)(nil)
