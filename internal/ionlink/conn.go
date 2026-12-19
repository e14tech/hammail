package ionlink

import (
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

// DialOptions configures a B2F-ready IonLink connection.
type DialOptions struct {
	Options
	MyCall     string
	TargetCall string
	Bandwidth  int
	Listen     bool
}

// Conn is a net.Conn carrying payload bytes on the IonLink data port.
type Conn struct {
	client *Client
	data   net.Conn
	abort  bool
	once   sync.Once
	err    error
}

// DialSession opens the TNC, performs the host handshake, connects to the
// remote station, and returns a net.Conn for the Winlink B2F exchange.
func DialSession(ctx context.Context, opt DialOptions) (*Conn, error) {
	opt.MyCall = strings.ToUpper(strings.TrimSpace(opt.MyCall))
	opt.TargetCall = strings.ToUpper(strings.TrimSpace(opt.TargetCall))
	if opt.MyCall == "" {
		return nil, fmt.Errorf("ionlink: callsign is required")
	}
	if opt.TargetCall == "" {
		return nil, fmt.Errorf("ionlink: target callsign is required")
	}

	client, err := Dial(ctx, opt.Options)
	if err != nil {
		return nil, err
	}

	fail := func(err error) (*Conn, error) {
		_ = client.Close()
		return nil, err
	}

	ver, err := client.Version(ctx)
	if err != nil {
		return fail(err)
	}
	client.logf("IonLink TNC version %s", ver)

	if err := client.MyCall(ctx, opt.MyCall); err != nil {
		return fail(err)
	}
	if err := client.Bandwidth(ctx, opt.Bandwidth); err != nil {
		return fail(err)
	}
	if err := client.Listen(ctx, opt.Listen); err != nil {
		return fail(err)
	}
	if err := client.OpenData(ctx); err != nil {
		return fail(err)
	}
	if err := client.Connect(ctx, opt.MyCall, opt.TargetCall); err != nil {
		return fail(err)
	}

	client.mu.Lock()
	data := client.data
	client.mu.Unlock()
	if data == nil {
		return fail(ErrNotConnected)
	}
	return &Conn{client: client, data: data}, nil
}

// Client returns the underlying TNC client.
func (c *Conn) Client() *Client { return c.client }

// Abort marks the connection so Close sends ABORT instead of DISCONNECT.
func (c *Conn) Abort() { c.abort = true }

func (c *Conn) Read(p []byte) (int, error)  { return c.data.Read(p) }
func (c *Conn) Write(p []byte) (int, error) { return c.data.Write(p) }

func (c *Conn) Close() error {
	c.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if c.client != nil {
			if c.abort {
				_ = c.client.Abort(ctx)
			} else {
				_ = c.client.Disconnect(ctx)
			}
			c.err = c.client.Close()
			return
		}
		if c.data != nil {
			c.err = c.data.Close()
		}
	})
	return c.err
}

func (c *Conn) LocalAddr() net.Addr  { return c.data.LocalAddr() }
func (c *Conn) RemoteAddr() net.Addr { return c.data.RemoteAddr() }

func (c *Conn) SetDeadline(t time.Time) error      { return c.data.SetDeadline(t) }
func (c *Conn) SetReadDeadline(t time.Time) error  { return c.data.SetReadDeadline(t) }
func (c *Conn) SetWriteDeadline(t time.Time) error { return c.data.SetWriteDeadline(t) }

var _ net.Conn = (*Conn)(nil)
var _ io.ReadWriteCloser = (*Conn)(nil)
