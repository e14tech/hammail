package session

import (
	"bufio"
	"context"
	"crypto/md5"
	"fmt"
	"io"
	"mime"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/la5nta/wl2k-go/fbb"
	"github.com/la5nta/wl2k-go/lzhuf"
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

func TestTelnetConnectOptionsEmptyOutboxAndInbound(t *testing.T) {
	// wl2k-go v1.0.2 fbb/b2f.go:600 reads a bytes.Buffer length while :637 writes it.
	if raceEnabled {
		t.Skip("wl2k-go v1.0.2 fbb/b2f.go:600 races with :637 during an inbound transfer")
	}
	store := openMailbox(t)
	cms := startFakeCMS(t)
	cms.inbound = true
	defer cms.Close()

	cfg := config.Config{
		Callsign:      "N0CALL",
		Password:      "test-secret",
		GridSquare:    "EM12",
		TelnetAddress: cms.Addr(),
		MailboxDir:    store.Path(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	stats, err := Run(ctx, TelnetConnectOptions(cfg, store, nil))
	if err != nil {
		t.Fatalf("Run: %v\nCMS lines: %q", err, cms.Lines())
	}
	if len(stats.Sent) != 0 {
		t.Fatalf("empty outbox sent = %v", stats.Sent)
	}
	if len(stats.Received) != 1 {
		t.Fatalf("received = %v, want one inbound message", stats.Received)
	}
	wantPR := ";PR: " + secureLoginResponseForTest("34263080", "test-secret")
	if !containsExact(cms.Lines(), wantPR) {
		t.Fatalf("secure login reply = %q, want %q", cms.Lines(), wantPR)
	}
	inbox, err := store.List(mailstore.Inbox)
	if err != nil {
		t.Fatalf("List inbox: %v", err)
	}
	if len(inbox) != 1 {
		t.Fatalf("inbox = %+v", inbox)
	}
}

func TestTelnetConnectOptionsHandshakeWithoutTransfer(t *testing.T) {
	store := openMailbox(t)
	cms := startFakeCMS(t)
	defer cms.Close()
	cfg := config.Config{
		Callsign:      "N0CALL",
		Password:      "test-secret",
		GridSquare:    "EM12",
		TelnetAddress: cms.Addr(),
		MailboxDir:    store.Path(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	stats, err := Run(ctx, TelnetConnectOptions(cfg, store, nil))
	if err != nil {
		t.Fatalf("Run: %v\nCMS lines: %q", err, cms.Lines())
	}
	if len(stats.Sent) != 0 || len(stats.Received) != 0 {
		t.Fatalf("stats = %+v", stats)
	}
	wantPR := ";PR: " + secureLoginResponseForTest("34263080", "test-secret")
	if !containsExact(cms.Lines(), wantPR) {
		t.Fatalf("secure login reply = %q, want %q", cms.Lines(), wantPR)
	}
}

func TestTelnetConnectOptionsCompletesCMSHandshakeAndSendsOutbox(t *testing.T) {
	// wl2k-go v1.0.2 fbb/b2f.go:600 reads a bytes.Buffer length while :637 writes it.
	if raceEnabled {
		t.Skip("wl2k-go v1.0.2 fbb/b2f.go:600 races with :637 during an outbox transfer")
	}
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
		Password:      "test-secret",
		GridSquare:    "EM12",
		TelnetAddress: cms.Addr(),
		MailboxDir:    store.Path(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var events eventLog
	stats, err := Run(ctx, TelnetConnectOptions(cfg, store, collect(&events)))
	if err != nil {
		t.Fatalf("Run: %v\nCMS lines: %q\nevents: %+v", err, cms.Lines(), events.snapshot())
	}
	if len(stats.Sent) != 1 || stats.Sent[0] != mid {
		t.Fatalf("sent = %v, want [%s]", stats.Sent, mid)
	}

	lines := cms.Lines()
	wantPR := ";PR: " + secureLoginResponseForTest("34263080", "test-secret")
	if !containsExact(lines, wantPR) {
		t.Fatalf("secure login reply = %q, want %q", lines, wantPR)
	}
	if !containsPrefix(lines, "FC ") && !containsPrefix(lines, "FB ") && !containsPrefix(lines, "FA ") {
		t.Fatalf("client did not propose the Outbox message; lines = %q", lines)
	}
	if !hasKind(events.snapshot(), KindCompleted) {
		t.Fatalf("events = %+v, want completed", events.snapshot())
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
	ln      net.Listener
	inbound bool
	mu      sync.Mutex
	lines   []string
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

	fmt.Fprint(conn, "[WL2K-5.0-B2FWIHJM$]\r;PQ: 34263080\rCMS>\r;;;;;;\r")
	stopComments := make(chan struct{})
	commentsDone := make(chan struct{})
	var stopOnce sync.Once
	stopCommentWriter := func() {
		stopOnce.Do(func() { close(stopComments) })
		<-commentsDone
	}
	defer stopCommentWriter()
	go func() {
		defer close(commentsDone)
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
			stopCommentWriter()
			fmt.Fprint(conn, "FS +\r")
			if err := discardCompressed(rd); err != nil {
				return
			}
			fmt.Fprint(conn, "FF\r")
		case line == "FF":
			if c.inbound {
				stopCommentWriter()
				raw, title, mid, size, compressed, err := inboundFixture()
				if err != nil {
					return
				}
				line := fmt.Sprintf("FC EM %s %d %d 0", mid, size, compressed)
				var checksum int64
				for _, ch := range line {
					checksum += int64(ch)
				}
				checksum = (-(checksum + int64('\r'))) & 0xff
				fmt.Fprintf(conn, "%s\rF> %02X\r", line, checksum)
				answer, err := readCMSLine(rd)
				if err != nil {
					return
				}
				c.add(answer)
				if err := writeCompressedFixture(conn, title, raw); err != nil {
					return
				}
				c.inbound = false
				continue
			}
			stopCommentWriter()
			fmt.Fprint(conn, "FQ\r")
			return
		case line == "FQ":
			stopCommentWriter()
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

func secureLoginResponseForTest(challenge, password string) string {
	salt := []byte{
		77, 197, 101, 206, 190, 249,
		93, 200, 51, 243, 93, 237,
		71, 94, 239, 138, 68, 108,
		70, 185, 225, 137, 217, 16,
		51, 122, 193, 48, 194, 195,
		198, 175, 172, 169, 70, 84,
		61, 62, 104, 186, 114, 52,
		61, 168, 66, 129, 192, 208,
		187, 249, 232, 193, 41, 113,
		41, 45, 240, 16, 29, 228,
		208, 228, 61, 20,
	}
	sum := md5.Sum([]byte(challenge + password + string(salt)))
	pr := int32(sum[3] & 0x3f)
	for i := 2; i >= 0; i-- {
		pr = (pr << 8) | int32(sum[i])
	}
	str := fmt.Sprintf("%08d", pr)
	return str[len(str)-8:]
}

func inboundFixture() (raw []byte, title, mid string, size, compressed int, err error) {
	msg := fbb.NewMessage(fbb.Private, "N0CALL")
	msg.SetFrom("TEST")
	msg.AddTo("N0CALL")
	msg.SetSubject("Inbound ping")
	if err = msg.SetBody("hello from the fake CMS\n"); err != nil {
		return
	}
	raw, err = msg.Bytes()
	if err != nil {
		return
	}
	prop := fbb.NewProposal(msg.MID(), msg.Subject(), fbb.Wl2kProposal, raw)
	return raw, prop.Title(), prop.MID(), prop.Size(), prop.CompressedSize(), nil
}

func writeCompressedFixture(conn io.Writer, title string, raw []byte) error {
	payload, err := lzhufB2(raw)
	if err != nil {
		return err
	}
	encoded := mime.QEncoding.Encode("utf-8", title)
	offset := "0"
	headerLen := len(encoded) + len(offset) + 2
	if _, err := conn.Write([]byte{1, byte(headerLen)}); err != nil {
		return err
	}
	if _, err := io.WriteString(conn, encoded); err != nil {
		return err
	}
	if _, err := conn.Write([]byte{0}); err != nil {
		return err
	}
	if _, err := io.WriteString(conn, offset); err != nil {
		return err
	}
	if _, err := conn.Write([]byte{0}); err != nil {
		return err
	}
	var checksum int64
	for len(payload) > 0 {
		n := len(payload)
		if n > 125 {
			n = 125
		}
		chunk := payload[:n]
		payload = payload[n:]
		if _, err := conn.Write([]byte{2, byte(n)}); err != nil {
			return err
		}
		if _, err := conn.Write(chunk); err != nil {
			return err
		}
		for _, c := range chunk {
			checksum += int64(c)
		}
	}
	_, err = conn.Write([]byte{4, byte((-checksum) & 0xff)})
	return err
}

func lzhufB2(raw []byte) ([]byte, error) {
	buf := &byteBuf{}
	w := lzhuf.NewB2Writer(buf)
	if _, err := w.Write(raw); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.b, nil
}

type byteBuf struct{ b []byte }

func (b *byteBuf) Write(p []byte) (int, error) {
	b.b = append(b.b, p...)
	return len(p), nil
}

func containsExact(lines []string, want string) bool {
	for _, line := range lines {
		if line == want {
			return true
		}
	}
	return false
}

func containsPrefix(lines []string, prefix string) bool {
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}
