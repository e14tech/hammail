package session

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/la5nta/wl2k-go/fbb"
	"github.com/la5nta/wl2k-go/transport/telnet"

	"github.com/e14tech/hammail/internal/mailstore"
)

func TestRunRequiresCallsign(t *testing.T) {
	store := openMailbox(t)
	_, err := Run(context.Background(), Options{Mailbox: store, Dialer: errorDialer{err: errors.New("unused")}})
	if err == nil || !strings.Contains(err.Error(), "callsign") {
		t.Fatalf("err = %v, want callsign required", err)
	}
}

func TestRunDialError(t *testing.T) {
	store := openMailbox(t)
	var events eventLog
	_, err := Run(context.Background(), Options{
		Callsign: "N0CALL",
		Password: "pw",
		Mailbox:  store,
		Dialer:   errorDialer{err: errors.New("connection refused")},
		OnEvent:  collect(&events),
	})
	if err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("err = %v", err)
	}
	got := events.snapshot()
	if !hasKind(got, KindConnecting) || !hasKind(got, KindError) {
		t.Fatalf("events = %+v", got)
	}
}

func TestRunCancelDuringDial(t *testing.T) {
	store := openMailbox(t)
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	dialer := hangDialer{started: started}

	errCh := make(chan error, 1)
	var events []Event
	var mu sync.Mutex
	go func() {
		_, err := Run(ctx, Options{
			Callsign: "N0CALL",
			Mailbox:  store,
			Dialer:   dialer,
			OnEvent: func(ev Event) {
				mu.Lock()
				events = append(events, ev)
				mu.Unlock()
			},
		})
		errCh <- err
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("dial did not start")
	}
	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after cancel")
	}

	mu.Lock()
	defer mu.Unlock()
	if !hasKind(events, KindAborted) {
		t.Fatalf("events = %+v, want aborted", events)
	}
}

func TestRunCancelDuringExchange(t *testing.T) {
	store := openMailbox(t)
	client, server := net.Pipe()
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, err := Run(ctx, Options{
			Callsign: "N0CALL",
			Password: "pw",
			Mailbox:  store,
			Dialer:   staticDialer{conn: client},
			Address:  "pipe",
		})
		errCh <- err
	}()

	// Let the client block in handshake, then abort.
	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return after abort")
	}
}

func TestRunEmptyCMSExchange(t *testing.T) {
	store := openMailbox(t)
	ln, err := telnet.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer ln.Close()

	go serveEmptyCMS(t, ln)

	var events eventLog
	stats, err := Run(context.Background(), Options{
		Callsign:   "N0CALL",
		Password:   "pw",
		GridSquare: "EM12",
		Mailbox:    store,
		Dialer:     TelnetDialer{},
		Address:    ln.Addr().String(),
		TargetCall: "WL2K",
		OnEvent:    collect(&events),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(stats.Sent) != 0 || len(stats.Received) != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	got := events.snapshot()
	for _, kind := range []Kind{KindConnecting, KindHandshaking, KindCompleted} {
		if !hasKind(got, kind) {
			t.Fatalf("missing %s in %+v", kind, got)
		}
	}
}

func TestTelnetDialerLocalLogin(t *testing.T) {
	ln, err := telnet.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer ln.Close()

	accepted := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			accepted <- ""
			return
		}
		defer conn.Close()
		if c, ok := conn.(*telnet.Conn); ok {
			accepted <- c.RemoteCall()
			return
		}
		accepted <- "ok"
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := TelnetDialer{}.Dial(ctx, DialRequest{Address: ln.Addr().String(), MyCall: "N0CALL"})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	conn.Close()

	select {
	case call := <-accepted:
		if call != "N0CALL" && call != "ok" {
			t.Fatalf("remote call = %q", call)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("accept timed out")
	}
}

func serveEmptyCMS(t *testing.T, ln net.Listener) {
	t.Helper()
	conn, err := ln.Accept()
	if err != nil {
		return
	}
	defer conn.Close()

	fmt.Fprint(conn, "[WL2K-5.0-B2FHM$]\r")
	fmt.Fprint(conn, "CMS>\r")

	rd := bufio.NewReader(conn)
	for {
		line, err := rd.ReadString('\r')
		if err != nil {
			return
		}
		switch strings.TrimSpace(line) {
		case "FF", "FQ":
			fmt.Fprint(conn, "FQ\r")
			return
		}
	}
}

func openMailbox(t *testing.T) *mailstore.Store {
	t.Helper()
	store, err := mailstore.Open(t.TempDir())
	if err != nil {
		t.Fatalf("mailstore.Open: %v", err)
	}
	return store
}

type eventLog struct {
	mu     sync.Mutex
	events []Event
}

func collect(dst *eventLog) func(Event) {
	return func(ev Event) {
		dst.mu.Lock()
		dst.events = append(dst.events, ev)
		dst.mu.Unlock()
	}
}

func (dst *eventLog) snapshot() []Event {
	dst.mu.Lock()
	defer dst.mu.Unlock()
	out := make([]Event, len(dst.events))
	copy(out, dst.events)
	return out
}

func hasKind(events []Event, kind Kind) bool {
	for _, ev := range events {
		if ev.Kind == kind {
			return true
		}
	}
	return false
}

type errorDialer struct{ err error }

func (d errorDialer) Dial(context.Context, DialRequest) (net.Conn, error) {
	return nil, d.err
}

type hangDialer struct{ started chan struct{} }

func (d hangDialer) Dial(ctx context.Context, _ DialRequest) (net.Conn, error) {
	close(d.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

type staticDialer struct{ conn net.Conn }

func (d staticDialer) Dial(context.Context, DialRequest) (net.Conn, error) {
	return d.conn, nil
}

var _ fbb.MBoxHandler = (*mailstore.Store)(nil)
