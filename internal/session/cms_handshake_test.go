package session

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/la5nta/wl2k-go/transport/telnet"

	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/mailstore"
)

func TestConnectOptionsAreCallingStation(t *testing.T) {
	cfg := config.Config{
		Callsign:       "n0call",
		Password:       "pw",
		GridSquare:     "em12",
		TelnetAddress:  "127.0.0.1:8772",
		ARDOPAddress:   "127.0.0.1:8515",
		IonLinkAddress: "127.0.0.1:8300",
	}
	store := openMailbox(t)

	telnetOpt := TelnetConnectOptions(cfg, store, nil)
	if telnetOpt.Address != "127.0.0.1:8772" {
		t.Fatalf("telnet address = %q", telnetOpt.Address)
	}
	if _, ok := telnetOpt.Dialer.(TelnetDialer); !ok {
		t.Fatalf("telnet dialer = %T", telnetOpt.Dialer)
	}

	ardopOpt := ARDOPConnectOptions(cfg, store, TelnetDialer{}, "K4HVF", nil)
	if ardopOpt.Address != "127.0.0.1:8515" || ardopOpt.TargetCall != "K4HVF" {
		t.Fatalf("ardop options = %+v", ardopOpt)
	}
	ionOpt := IonLinkConnectOptions(cfg, store, TelnetDialer{}, "K4HVF", nil)
	if ionOpt.Address != "127.0.0.1:8300" || ionOpt.TargetCall != "K4HVF" {
		t.Fatalf("ionlink options = %+v", ionOpt)
	}
	for _, opt := range []Options{telnetOpt, ardopOpt, ionOpt} {
		if opt.Callsign != "N0CALL" || opt.Password != "pw" || opt.GridSquare != "EM12" {
			t.Fatalf("calling station identity = %+v", opt)
		}
	}
}

func TestTelnetConnectOptionsCompletesCMSHandshakeAndSendsOutbox(t *testing.T) {
	store := openMailbox(t)
	mid, err := store.Post(mailstore.Compose{
		From:    "N0CALL",
		To:      "TEST",
		Subject: "Outbox ping",
		Body:    "queued before connect\n",
	})
	if err != nil {
		t.Fatalf("Post: %v", err)
	}

	cms := startFakeCMS(t)
	defer cms.Close()

	cfg := config.Config{
		Callsign:      "N0CALL",
		Password:      "pw",
		GridSquare:    "EM12",
		TelnetAddress: cms.Addr(),
		MailboxDir:    store.Path(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var events []Event
	stats, err := Run(ctx, TelnetConnectOptions(cfg, store, collect(&events)))
	if err != nil {
		t.Fatalf("Run: %v\nCMS lines: %q\nevents: %+v", err, cms.Lines(), events)
	}
	if len(stats.Sent) != 1 || stats.Sent[0] != mid {
		t.Fatalf("sent = %v, want [%s]", stats.Sent, mid)
	}

	lines := cms.Lines()
	if !containsPrefix(lines, ";PR:") {
		t.Fatalf("client did not send ;PR: secure login reply; lines = %q", lines)
	}
	if !containsPrefix(lines, "FC ") && !containsPrefix(lines, "FB ") && !containsPrefix(lines, "FA ") {
		t.Fatalf("client did not propose the Outbox message; lines = %q", lines)
	}
	if !hasKind(events, KindCompleted) {
		t.Fatalf("events = %+v, want completed", events)
	}

	sent, err := store.List(mailstore.Sent)
	if err != nil {
		t.Fatalf("List sent: %v", err)
	}
	if len(sent) != 1 || sent[0].MID != mid {
		t.Fatalf("sent folder = %+v, want %s", sent, mid)
	}
}

type fakeCMS struct {
	ln    net.Listener
	mu    sync.Mutex
	lines []string
}

func startFakeCMS(t *testing.T) *fakeCMS {
	t.Helper()
	ln, err := telnet.Listen("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	cms := &fakeCMS{ln: ln}
	go cms.serve()
	return cms
}

func (c *fakeCMS) Addr() string { return c.ln.Addr().String() }

func (c *fakeCMS) Close() { _ = c.ln.Close() }

func (c *fakeCMS) Lines() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.lines))
	copy(out, c.lines)
	return out
}

func (c *fakeCMS) add(line string) {
	c.mu.Lock()
	c.lines = append(c.lines, line)
	c.mu.Unlock()
}

func (c *fakeCMS) serve() {
	conn, err := c.ln.Accept()
	if err != nil {
		return
	}
	defer conn.Close()

	fmt.Fprint(conn, "[WL2K-5.0-B2FWIHJM$]\r;PQ: 34263080\rCMS>\r")
	stopComments := make(chan struct{})
	defer close(stopComments)
	go func() {
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopComments:
				return
			case <-ticker.C:
				if _, err := fmt.Fprint(conn, ";;;;;;\r"); err != nil {
					return
				}
			}
		}
	}()

	rd := bufio.NewReader(conn)
	sawLogin := false
	for {
		line, err := readCMSLine(rd)
		if err != nil {
			return
		}
		c.add(line)
		switch {
		case strings.HasPrefix(line, ";PR:"):
			sawLogin = true
		case strings.HasPrefix(line, "F") && len(line) >= 2 && line[1] != '>' && line[1] != 'S' && line[1] != 'F' && line[1] != 'Q':
			// Proposal block. Keep reading until F>.
		case strings.HasPrefix(line, "F>"):
			fmt.Fprint(conn, "FS +\r")
			if err := discardCompressed(rd); err != nil {
				return
			}
			fmt.Fprint(conn, "FF\r")
		case line == "FF":
			fmt.Fprint(conn, "FQ\r")
			return
		case line == "FQ":
			return
		case !sawLogin && (strings.HasPrefix(line, "[") || strings.HasPrefix(line, ";")):
			// Handshake lines before the secure-login reply.
		}
	}
}

func readCMSLine(rd *bufio.Reader) (string, error) {
	for {
		line, err := rd.ReadString('\r')
		if err != nil {
			return "", err
		}
		line = strings.TrimSpace(line)
		if line != "" {
			return line, nil
		}
	}
}

func discardCompressed(rd *bufio.Reader) error {
	b, err := rd.ReadByte()
	if err != nil {
		return err
	}
	if b != 1 { // SOH
		return fmt.Errorf("compressed message starts with %d, want SOH", b)
	}
	n, err := rd.ReadByte()
	if err != nil {
		return err
	}
	if _, err := io.CopyN(io.Discard, rd, int64(n)); err != nil {
		return err
	}
	for {
		c, err := rd.ReadByte()
		if err != nil {
			return err
		}
		switch c {
		case 2: // STX
			sz, err := rd.ReadByte()
			if err != nil {
				return err
			}
			if _, err := io.CopyN(io.Discard, rd, int64(sz)); err != nil {
				return err
			}
		case 4: // EOT
			_, err := rd.ReadByte()
			return err
		}
	}
}

func containsPrefix(lines []string, prefix string) bool {
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}
