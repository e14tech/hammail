// Package ionlink implements a pure-Go client for the IonLink TCP TNC
// host protocol (command port 8300, data port 8301).
package ionlink

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultAddr      = "127.0.0.1:8300"
	DefaultCmdPort   = 8300
	DefaultDataPort  = 8301
	DefaultBandwidth = 2300

	defaultDialTimeout    = 5 * time.Second
	defaultCommandTimeout = 5 * time.Second
	defaultConnectTimeout = 60 * time.Second
)

var (
	ErrClosed       = errors.New("ionlink: connection closed")
	ErrTimeout      = errors.New("ionlink: timeout")
	ErrDisconnected = errors.New("ionlink: disconnected")
	ErrNotConnected = errors.New("ionlink: not connected")
)

// Telemetry is one asynchronous status update from the TNC.
type Telemetry struct {
	Line         string
	Connected    bool
	Peer         string
	Disconnected bool
	PTT          bool
	HasPTT       bool
	Busy         bool
	HasBusy      bool
	Buffer       int
	HasBuffer    bool
	SNR          float64
	HasSNR       bool
	Gear         string
	HasGear      bool
	Unknown      bool
}

// Options configures a TNC client.
type Options struct {
	Addr           string
	DialTimeout    time.Duration
	CommandTimeout time.Duration
	ConnectTimeout time.Duration
	OnTelemetry    func(Telemetry)
	OnLog          func(string)
}

// Client talks to an IonLink TNC over the command and data TCP ports.
type Client struct {
	opts Options

	cmd  net.Conn
	data net.Conn

	mu      sync.Mutex
	writeMu sync.Mutex
	closed  bool
	pending chan cmdResult

	connectMu sync.Mutex
	waiting   bool
	gotPeer   string
	gotDisc   bool
	connectCh chan connectResult

	telem Telemetry

	readerDone chan struct{}
}

type cmdResult struct {
	line string
	err  error
}

type connectResult struct {
	peer string
	err  error
}

// Dial opens the command port and starts the status reader.
func Dial(ctx context.Context, opt Options) (*Client, error) {
	opt = opt.normalized()
	d := net.Dialer{Timeout: opt.DialTimeout}
	cmd, err := d.DialContext(ctx, "tcp", opt.Addr)
	if err != nil {
		return nil, fmt.Errorf("ionlink command port %s: %w", opt.Addr, err)
	}
	c := &Client{
		opts:       opt,
		cmd:        cmd,
		connectCh:  make(chan connectResult, 1),
		readerDone: make(chan struct{}),
	}
	go c.readLoop()
	return c, nil
}

func (o Options) normalized() Options {
	o.Addr = NormalizeAddr(o.Addr)
	if o.DialTimeout <= 0 {
		o.DialTimeout = defaultDialTimeout
	}
	if o.CommandTimeout <= 0 {
		o.CommandTimeout = defaultCommandTimeout
	}
	if o.ConnectTimeout <= 0 {
		o.ConnectTimeout = defaultConnectTimeout
	}
	return o
}

// NormalizeAddr fills the default IonLink command address and port.
func NormalizeAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return DefaultAddr
	}
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return net.JoinHostPort(addr, strconv.Itoa(DefaultCmdPort))
	}
	return addr
}

// DataAddr returns the data-port address for a command-port address.
func DataAddr(cmdAddr string) string {
	cmdAddr = NormalizeAddr(cmdAddr)
	host, port, err := net.SplitHostPort(cmdAddr)
	if err != nil {
		return ""
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return ""
	}
	return net.JoinHostPort(host, strconv.Itoa(n+1))
}

// Version queries VERSION and returns the reported version string.
func (c *Client) Version(ctx context.Context) (string, error) {
	line, err := c.command(ctx, "VERSION")
	if err != nil {
		return "", err
	}
	fields := strings.Fields(line)
	if len(fields) < 2 || !strings.EqualFold(fields[0], "VERSION") {
		return "", fmt.Errorf("ionlink VERSION: unexpected reply %q", line)
	}
	return fields[1], nil
}

// MyCall sets the station callsign.
func (c *Client) MyCall(ctx context.Context, call string) error {
	call = strings.ToUpper(strings.TrimSpace(call))
	if call == "" {
		return fmt.Errorf("ionlink MYCALL: callsign is required")
	}
	return c.commandOK(ctx, "MYCALL "+call)
}

// Bandwidth selects 500 Hz or 2300 Hz.
func (c *Client) Bandwidth(ctx context.Context, hz int) error {
	switch hz {
	case 500:
		return c.commandOK(ctx, "BW500")
	case 2300, 0:
		return c.commandOK(ctx, "BW2300")
	default:
		return fmt.Errorf("ionlink bandwidth %d: want 500 or 2300", hz)
	}
}

// Listen enables or disables inbound CONNECT acceptance.
func (c *Client) Listen(ctx context.Context, on bool) error {
	if on {
		return c.commandOK(ctx, "LISTEN ON")
	}
	return c.commandOK(ctx, "LISTEN OFF")
}

// Connect starts an ARQ session from src to dst and waits for CONNECTED.
func (c *Client) Connect(ctx context.Context, src, dst string) error {
	src = strings.ToUpper(strings.TrimSpace(src))
	dst = strings.ToUpper(strings.TrimSpace(dst))
	if src == "" || dst == "" {
		return fmt.Errorf("ionlink CONNECT: source and destination callsigns are required")
	}

	c.connectMu.Lock()
	c.waiting = true
	c.gotPeer = ""
	c.gotDisc = false
	c.connectMu.Unlock()

	if err := c.commandOK(ctx, "CONNECT "+src+" "+dst); err != nil {
		c.connectMu.Lock()
		c.waiting = false
		c.connectMu.Unlock()
		return err
	}

	timeout := c.opts.ConnectTimeout
	if deadline, ok := ctx.Deadline(); ok {
		if remain := time.Until(deadline); remain < timeout {
			timeout = remain
		}
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	c.connectMu.Lock()
	if c.gotPeer != "" {
		peer := c.gotPeer
		c.waiting = false
		c.connectMu.Unlock()
		c.logf("Connected to %s", peer)
		return nil
	}
	if c.gotDisc {
		c.waiting = false
		c.connectMu.Unlock()
		return ErrDisconnected
	}
	c.connectMu.Unlock()

	select {
	case res := <-c.connectCh:
		c.connectMu.Lock()
		c.waiting = false
		c.connectMu.Unlock()
		if res.err != nil {
			return res.err
		}
		c.logf("Connected to %s", res.peer)
		return nil
	case <-ctx.Done():
		c.connectMu.Lock()
		c.waiting = false
		c.connectMu.Unlock()
		_ = c.Abort(context.Background())
		return ctx.Err()
	case <-timer.C:
		c.connectMu.Lock()
		c.waiting = false
		c.connectMu.Unlock()
		_ = c.Abort(context.Background())
		return fmt.Errorf("%w waiting for CONNECTED", ErrTimeout)
	case <-c.readerDone:
		return ErrClosed
	}
}

// Disconnect requests an orderly session teardown.
func (c *Client) Disconnect(ctx context.Context) error {
	return c.commandOK(ctx, "DISCONNECT")
}

// Abort drops the session immediately.
func (c *Client) Abort(ctx context.Context) error {
	return c.commandOK(ctx, "ABORT")
}

// Ping sends a PING control frame.
func (c *Client) Ping(ctx context.Context) error {
	return c.commandOK(ctx, "PING")
}

// OpenData connects the data port used for payload bytes.
func (c *Client) OpenData(ctx context.Context) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrClosed
	}
	if c.data != nil {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	addr := DataAddr(c.opts.Addr)
	d := net.Dialer{Timeout: c.opts.DialTimeout}
	data, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("ionlink data port %s: %w", addr, err)
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		_ = data.Close()
		return ErrClosed
	}
	c.data = data
	c.mu.Unlock()
	return nil
}

// Telemetry returns the latest parsed status snapshot.
func (c *Client) Telemetry() Telemetry {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.telem
}

// Close disconnects the session and closes both TCP ports.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	cmd := c.cmd
	data := c.data
	pending := c.pending
	c.pending = nil
	c.mu.Unlock()

	if pending != nil {
		select {
		case pending <- cmdResult{err: ErrClosed}:
		default:
		}
	}
	c.notifyConnect(connectResult{err: ErrClosed})

	var err error
	if data != nil {
		err = ignoreClosed(data.Close())
	}
	if cmd != nil {
		if cerr := ignoreClosed(cmd.Close()); err == nil {
			err = cerr
		}
	}
	return err
}

func ignoreClosed(err error) error {
	if err == nil || errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func (c *Client) commandOK(ctx context.Context, line string) error {
	resp, err := c.command(ctx, line)
	if err != nil {
		return err
	}
	if resp != "OK" {
		return fmt.Errorf("ionlink %s: unexpected reply %q", line, resp)
	}
	return nil
}

func (c *Client) command(ctx context.Context, line string) (string, error) {
	c.mu.Lock()
	if c.closed || c.cmd == nil {
		c.mu.Unlock()
		return "", ErrClosed
	}
	if c.pending != nil {
		c.mu.Unlock()
		return "", fmt.Errorf("ionlink: command already in flight")
	}
	ch := make(chan cmdResult, 1)
	c.pending = ch
	cmd := c.cmd
	timeout := c.opts.CommandTimeout
	c.mu.Unlock()

	c.writeMu.Lock()
	_, err := io.WriteString(cmd, line+"\r")
	c.writeMu.Unlock()
	if err != nil {
		c.clearPending(ch)
		return "", fmt.Errorf("ionlink write %s: %w", line, err)
	}

	if deadline, ok := ctx.Deadline(); ok {
		if remain := time.Until(deadline); remain > 0 && remain < timeout {
			timeout = remain
		}
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case res := <-ch:
		c.clearPending(ch)
		if res.err != nil {
			return "", res.err
		}
		if strings.HasPrefix(res.line, "ERR ") {
			return "", fmt.Errorf("ionlink %s: %s", line, res.line)
		}
		return res.line, nil
	case <-ctx.Done():
		c.clearPending(ch)
		return "", ctx.Err()
	case <-timer.C:
		c.clearPending(ch)
		return "", fmt.Errorf("%w waiting for reply to %s", ErrTimeout, line)
	case <-c.readerDone:
		c.clearPending(ch)
		return "", ErrClosed
	}
}

func (c *Client) clearPending(ch chan cmdResult) {
	c.mu.Lock()
	if c.pending == ch {
		c.pending = nil
	}
	c.mu.Unlock()
}

func (c *Client) readLoop() {
	defer close(c.readerDone)
	rd := bufio.NewReader(c.cmd)
	for {
		line, err := readLine(rd)
		if err != nil {
			c.failPending(err)
			c.notifyConnect(connectResult{err: ErrClosed})
			return
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		c.handleLine(line)
	}
}

func (c *Client) handleLine(line string) {
	upper := strings.ToUpper(line)
	switch {
	case upper == "OK" || strings.HasPrefix(upper, "VERSION ") || strings.HasPrefix(upper, "ERR "):
		c.deliverReply(line)
	default:
		tel := ParseTelemetry(line)
		c.mu.Lock()
		mergeTelemetry(&c.telem, tel)
		merged := c.telem
		cb := c.opts.OnTelemetry
		c.mu.Unlock()
		if cb != nil && !tel.Unknown {
			cb(merged)
		}
		if tel.Connected {
			c.noteConnected(tel.Peer)
		}
		if tel.Disconnected {
			c.noteDisconnected()
		}
		if tel.Unknown {
			c.logf("Ignoring TNC status: %s", line)
		}
	}
}

func (c *Client) deliverReply(line string) {
	c.mu.Lock()
	ch := c.pending
	c.mu.Unlock()
	if ch == nil {
		c.logf("Unexpected TNC reply: %s", line)
		return
	}
	select {
	case ch <- cmdResult{line: line}:
	default:
	}
}

func (c *Client) failPending(err error) {
	c.mu.Lock()
	ch := c.pending
	c.pending = nil
	c.mu.Unlock()
	if ch != nil {
		select {
		case ch <- cmdResult{err: err}:
		default:
		}
	}
}

func (c *Client) noteConnected(peer string) {
	c.connectMu.Lock()
	c.gotPeer = peer
	waiting := c.waiting
	c.connectMu.Unlock()
	if waiting {
		c.notifyConnect(connectResult{peer: peer})
	}
}

func (c *Client) noteDisconnected() {
	c.connectMu.Lock()
	c.gotDisc = true
	waiting := c.waiting
	c.connectMu.Unlock()
	if waiting {
		c.notifyConnect(connectResult{err: ErrDisconnected})
	}
	c.mu.Lock()
	data := c.data
	c.mu.Unlock()
	if data != nil {
		_ = data.Close()
	}
}

func (c *Client) notifyConnect(res connectResult) {
	select {
	case c.connectCh <- res:
	default:
	}
}

func (c *Client) logf(format string, args ...any) {
	if c.opts.OnLog != nil {
		c.opts.OnLog(fmt.Sprintf(format, args...))
	}
}

// ParseTelemetry classifies an asynchronous TNC status line.
// Unknown future telemetry is returned with Unknown set so callers can ignore it.
func ParseTelemetry(line string) Telemetry {
	line = strings.TrimSpace(line)
	tel := Telemetry{Line: line}
	fields := strings.Fields(line)
	if len(fields) == 0 {
		tel.Unknown = true
		return tel
	}
	switch strings.ToUpper(fields[0]) {
	case "CONNECTED":
		tel.Connected = true
		if len(fields) >= 2 {
			tel.Peer = strings.ToUpper(fields[1])
		}
	case "DISCONNECTED":
		tel.Disconnected = true
	case "PTT":
		if len(fields) >= 2 {
			tel.HasPTT = true
			tel.PTT = strings.EqualFold(fields[1], "ON")
		} else {
			tel.Unknown = true
		}
	case "BUSY":
		if len(fields) >= 2 {
			tel.HasBusy = true
			tel.Busy = strings.EqualFold(fields[1], "ON")
		} else {
			tel.Unknown = true
		}
	case "BUFFER":
		if len(fields) >= 2 {
			n, err := strconv.Atoi(fields[1])
			if err != nil {
				tel.Unknown = true
				return tel
			}
			tel.HasBuffer = true
			tel.Buffer = n
		} else {
			tel.Unknown = true
		}
	case "SNR":
		if len(fields) >= 2 {
			v, err := strconv.ParseFloat(fields[1], 64)
			if err != nil {
				tel.Unknown = true
				return tel
			}
			tel.HasSNR = true
			tel.SNR = v
		} else {
			tel.Unknown = true
		}
	case "GEAR":
		if len(fields) >= 2 {
			gear, ok := parseGear(fields[1])
			if !ok {
				tel.Unknown = true
				return tel
			}
			tel.HasGear = true
			tel.Gear = gear
		} else {
			tel.Unknown = true
		}
	default:
		tel.Unknown = true
	}
	return tel
}

func parseGear(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if strings.EqualFold(raw, "L") {
		return "L", true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return "", false
	}
	return strconv.Itoa(n), true
}

func mergeTelemetry(dst *Telemetry, src Telemetry) {
	if src.Unknown {
		return
	}
	dst.Line = src.Line
	if src.Connected {
		dst.Connected = true
		dst.Disconnected = false
		dst.Peer = src.Peer
	}
	if src.Disconnected {
		dst.Connected = false
		dst.Disconnected = true
		dst.Peer = ""
		dst.HasPTT = false
		dst.PTT = false
		dst.HasBusy = false
		dst.Busy = false
		dst.HasBuffer = false
		dst.Buffer = 0
		dst.HasSNR = false
		dst.SNR = 0
		dst.HasGear = false
		dst.Gear = ""
	}
	if src.HasPTT {
		dst.HasPTT = true
		dst.PTT = src.PTT
	}
	if src.HasBusy {
		dst.HasBusy = true
		dst.Busy = src.Busy
	}
	if src.HasBuffer {
		dst.HasBuffer = true
		dst.Buffer = src.Buffer
	}
	if src.HasSNR {
		dst.HasSNR = true
		dst.SNR = src.SNR
	}
	if src.HasGear {
		dst.HasGear = true
		dst.Gear = src.Gear
	}
}

func readLine(rd *bufio.Reader) (string, error) {
	var b strings.Builder
	for {
		c, err := rd.ReadByte()
		if err != nil {
			if b.Len() > 0 && (errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)) {
				return b.String(), nil
			}
			return "", err
		}
		if c == '\n' {
			return b.String(), nil
		}
		if c == '\r' {
			// Do not block waiting for a following LF. IonLink TNCs commonly
			// terminate replies with CR only, and a blocking peek deadlocks
			// the command handshake.
			if rd.Buffered() > 0 {
				next, err := rd.ReadByte()
				if err == nil && next != '\n' {
					_ = rd.UnreadByte()
				}
			}
			return b.String(), nil
		}
		b.WriteByte(c)
	}
}
