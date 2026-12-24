// Package session runs Winlink B2F exchanges over a pluggable transport.
package session

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"

	"github.com/la5nta/wl2k-go/fbb"
	"github.com/la5nta/wl2k-go/transport/telnet"

	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/version"
)

const appName = "hammail"

// Kind classifies a session status event.
type Kind string

const (
	KindConnecting  Kind = "connecting"
	KindHandshaking Kind = "handshaking"
	KindSending     Kind = "sending"
	KindReceiving   Kind = "receiving"
	KindCompleted   Kind = "completed"
	KindError       Kind = "error"
	KindAborted     Kind = "aborted"
	KindLog         Kind = "log"
	KindTelemetry   Kind = "telemetry"
)

// Event is a structured status or log update from a session.
type Event struct {
	Kind             Kind
	Message          string
	MID              string
	Subject          string
	BytesTransferred int
	BytesTotal       int
	Done             bool
	Telemetry        string
}

// DialRequest is the transport-independent dial target.
type DialRequest struct {
	Address    string
	MyCall     string
	TargetCall string
}

// Dialer opens a connection that can carry a B2F exchange.
// Radio transports such as ARDOP use the same Run path as Telnet CMS.
type Dialer interface {
	Dial(ctx context.Context, req DialRequest) (net.Conn, error)
}

// Options configures a single CMS or peer exchange.
type Options struct {
	Callsign   string
	Password   string
	GridSquare string
	Mailbox    fbb.MBoxHandler
	Dialer     Dialer
	Address    string
	TargetCall string
	OnEvent    func(Event)
}

// Run dials the remote, performs a B2F exchange, and reports progress.
// The exchange sends queued Outbox messages and stores inbound mail via Mailbox.
func Run(ctx context.Context, opt Options) (fbb.TrafficStats, error) {
	opt = opt.normalized()
	if err := opt.validate(); err != nil {
		opt.emit(Event{Kind: KindError, Message: err.Error()})
		return fbb.TrafficStats{}, err
	}

	opt.emit(Event{Kind: KindConnecting, Message: fmt.Sprintf("Connecting to %s", opt.Address)})

	conn, err := opt.Dialer.Dial(ctx, DialRequest{
		Address:    opt.Address,
		MyCall:     opt.Callsign,
		TargetCall: opt.TargetCall,
	})
	if err != nil {
		if ctx.Err() != nil {
			opt.emit(Event{Kind: KindAborted, Message: "Connection aborted"})
			return fbb.TrafficStats{}, ctx.Err()
		}
		opt.emit(Event{Kind: KindError, Message: err.Error()})
		return fbb.TrafficStats{}, err
	}

	opt.emit(Event{Kind: KindHandshaking, Message: "Connected, starting B2F handshake"})

	sess := fbb.NewSession(opt.Callsign, opt.TargetCall, opt.GridSquare, opt.Mailbox)
	// HamMail always dials the CMS or RMS, so this station is the B2F slave.
	// The answering side is master and sends the SID first. A calling station
	// must reply with its own SID and, when challenged, the ;PR: secure login.
	sess.IsMaster(false)
	sess.SetUserAgent(fbb.UserAgent{Name: appName, Version: version.String()})
	sess.SetSecureLoginHandleFunc(func(addr fbb.Address) (string, error) {
		if opt.Password == "" {
			return "", fmt.Errorf("secure login password is empty")
		}
		return opt.Password, nil
	})
	sess.SetStatusUpdater(statusBridge{opt: opt})
	sess.SetLogger(log.New(eventWriter{opt: opt}, "", 0))

	stop := watchCancel(ctx, conn)
	defer stop()

	stats, err := sess.Exchange(conn)
	if err != nil {
		if ctx.Err() != nil {
			opt.emit(Event{Kind: KindAborted, Message: "Session aborted"})
			return stats, ctx.Err()
		}
		opt.emit(Event{Kind: KindError, Message: err.Error()})
		return stats, err
	}

	opt.emit(Event{
		Kind:    KindCompleted,
		Message: fmt.Sprintf("Exchange complete: sent %d, received %d", len(stats.Sent), len(stats.Received)),
		Done:    true,
	})
	return stats, nil
}

func (opt Options) normalized() Options {
	opt.Callsign = strings.ToUpper(strings.TrimSpace(opt.Callsign))
	opt.GridSquare = strings.ToUpper(strings.TrimSpace(opt.GridSquare))
	opt.TargetCall = strings.ToUpper(strings.TrimSpace(opt.TargetCall))
	if opt.TargetCall == "" {
		opt.TargetCall = telnet.CMSTargetCall
	}
	if opt.Address == "" {
		opt.Address = config.DefaultCMSAddress
	}
	if opt.Dialer == nil {
		opt.Dialer = TelnetDialer{}
	}
	return opt
}

func (opt Options) validate() error {
	if opt.Callsign == "" {
		return errors.New("callsign is required")
	}
	if opt.Mailbox == nil {
		return errors.New("mailbox is required")
	}
	return nil
}

func (opt Options) emit(ev Event) {
	if opt.OnEvent != nil {
		opt.OnEvent(ev)
	}
}

func watchCancel(ctx context.Context, conn net.Conn) func() {
	done := make(chan struct{})
	var once sync.Once
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	return func() {
		once.Do(func() { close(done) })
	}
}

type statusBridge struct {
	opt Options
}

func (s statusBridge) UpdateStatus(st fbb.Status) {
	switch {
	case st.Sending != nil:
		s.opt.emit(Event{
			Kind:             KindSending,
			Message:          progressMessage("Sending", st),
			MID:              st.Sending.MID(),
			Subject:          st.Sending.Title(),
			BytesTransferred: st.BytesTransferred,
			BytesTotal:       st.BytesTotal,
			Done:             st.Done,
		})
	case st.Receiving != nil:
		s.opt.emit(Event{
			Kind:             KindReceiving,
			Message:          progressMessage("Receiving", st),
			MID:              st.Receiving.MID(),
			Subject:          st.Receiving.Title(),
			BytesTransferred: st.BytesTransferred,
			BytesTotal:       st.BytesTotal,
			Done:             st.Done,
		})
	}
}

func progressMessage(verb string, st fbb.Status) string {
	title := ""
	if st.Sending != nil {
		title = st.Sending.Title()
	} else if st.Receiving != nil {
		title = st.Receiving.Title()
	}
	if st.BytesTotal > 0 {
		pct := float64(st.BytesTransferred) / float64(st.BytesTotal) * 100
		return fmt.Sprintf("%s %s (%.0f%%)", verb, title, pct)
	}
	return fmt.Sprintf("%s %s", verb, title)
}

type eventWriter struct {
	opt Options
}

func (w eventWriter) Write(p []byte) (int, error) {
	msg := strings.TrimSpace(string(p))
	if msg != "" {
		w.opt.emit(Event{Kind: KindLog, Message: msg})
	}
	return len(p), nil
}
