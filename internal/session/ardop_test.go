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
)

func TestNormalizeARDOPAddrAndDataPort(t *testing.T) {
	if got := normalizeARDOPAddr(""); got != DefaultARDOPAddr {
		t.Fatalf("empty addr = %q", got)
	}
	if got := normalizeARDOPAddr("localhost"); got != "localhost:8515" {
		t.Fatalf("host-only addr = %q", got)
	}
	if got := dataPortAddr("127.0.0.1:8515"); got != "127.0.0.1:8516" {
		t.Fatalf("data port = %q", got)
	}
	if got := dataPortAddr("127.0.0.1:9000"); got != "127.0.0.1:9001" {
		t.Fatalf("custom data port = %q", got)
	}
}

func TestParseBandwidth(t *testing.T) {
	bw, err := parseBandwidth("500MAX")
	if err != nil {
		t.Fatal(err)
	}
	if bw.String() != "500MAX" {
		t.Fatalf("bandwidth = %s", bw.String())
	}
	if _, err := parseBandwidth("123MAX"); err == nil {
		t.Fatal("expected unsupported bandwidth error")
	}
	bw, err = parseBandwidth("")
	if err != nil {
		t.Fatal(err)
	}
	if bw.String() != DefaultARDOPBandwidth {
		t.Fatalf("default bandwidth = %s", bw.String())
	}
}

func TestARDOPDialerRequiresTarget(t *testing.T) {
	d := &ARDOPDialer{MyCall: "N0CALL"}
	_, err := d.Dial(context.Background(), DialRequest{MyCall: "N0CALL"})
	if err == nil || !strings.Contains(err.Error(), "target") {
		t.Fatalf("err = %v, want target required", err)
	}
}

func TestARDOPDialerQSYThenConnect(t *testing.T) {
	tnc := startMockARDOP(t)
	defer tnc.Close()

	rig := &recordRig{}
	d := &ARDOPDialer{
		Addr:       tnc.Addr(),
		MyCall:     "N0CALL",
		GridSquare: "EM12",
		Bandwidth:  "500MAX",
		CWID:       true,
		Rig:        rig,
		DialHz:     7099900,
		PTTViaRig:  true,
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := d.Dial(ctx, DialRequest{MyCall: "N0CALL", TargetCall: "K4HVF"})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()

	if rig.freq != 7099900 {
		t.Fatalf("QSY freq = %d, want 7099900", rig.freq)
	}
	if !tnc.saw("ARQBW 500MAX") {
		t.Fatalf("TNC commands = %v, want ARQBW 500MAX", tnc.commands())
	}
	if !tnc.saw("CWID True") && !tnc.saw("CWID TRUE") && !tnc.saw("CWID true") {
		t.Fatalf("TNC commands = %v, want CWID enable", tnc.commands())
	}
	if !tnc.sawPrefix("ARQCALL K4HVF") {
		t.Fatalf("TNC commands = %v, want ARQCALL K4HVF", tnc.commands())
	}
}

func TestARDOPDialerCancel(t *testing.T) {
	testARDOPDialCancel(t, mockAbortRespond, true)
}

func TestARDOPDialerCancelDrop(t *testing.T) {
	testARDOPDialCancel(t, mockAbortDrop, true)
}

func TestARDOPDialerCancelSilent(t *testing.T) {
	testARDOPDialCancel(t, mockAbortSilent, true)
}

func TestARDOPDialerCancelTimeout(t *testing.T) {
	testARDOPDialCancel(t, mockAbortSilent, false)
}

func TestARDOPDialerCloseDuringDial(t *testing.T) {
	tnc := startMockARDOP(t)
	tnc.holdConnect = true
	defer tnc.Close()

	d := &ARDOPDialer{Addr: tnc.Addr(), MyCall: "N0CALL", GridSquare: "EM12", Bandwidth: "500MAX"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		_, err := d.Dial(ctx, DialRequest{MyCall: "N0CALL", TargetCall: "K4HVF"})
		errCh <- err
	}()
	waitForARQCALL(t, tnc)

	if err := d.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	cancel()

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected dial error after Close")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Dial did not return after Close")
	}
}

func testARDOPDialCancel(t *testing.T, mode mockAbortMode, cancelDial bool) {
	t.Helper()
	prevWait := ardopAbortWait
	ardopAbortWait = 300 * time.Millisecond
	defer func() { ardopAbortWait = prevWait }()

	tnc := startMockARDOP(t)
	tnc.holdConnect = true
	tnc.abortMode = mode
	defer tnc.Close()

	d := &ARDOPDialer{Addr: tnc.Addr(), MyCall: "N0CALL", GridSquare: "EM12", Bandwidth: "2000MAX"}
	defer d.Close()

	var ctx context.Context
	var cancel context.CancelFunc
	if cancelDial {
		ctx, cancel = context.WithCancel(context.Background())
	} else {
		ctx, cancel = context.WithTimeout(context.Background(), 200*time.Millisecond)
	}
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		_, err := d.Dial(ctx, DialRequest{MyCall: "N0CALL", TargetCall: "K4HVF"})
		errCh <- err
	}()
	waitForARQCALL(t, tnc)
	if cancelDial {
		cancel()
	}

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected cancel error")
		}
		if ctx.Err() == nil {
			t.Fatalf("ctx still active after Dial returned: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Dial did not return after cancel")
	}
}

func waitForARQCALL(t *testing.T, tnc *mockARDOP) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if tnc.sawPrefix("ARQCALL") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("TNC did not receive ARQCALL")
}

type recordRig struct {
	freq int64
	ptt  bool
}

func (r *recordRig) SetFrequencyHz(_ context.Context, hz int64) error {
	r.freq = hz
	return nil
}
func (r *recordRig) GetFrequencyHz(context.Context) (int64, error) { return r.freq, nil }
func (r *recordRig) SetPTT(_ context.Context, on bool) error {
	r.ptt = on
	return nil
}
func (r *recordRig) Close() error { return nil }

type mockAbortMode int

const (
	mockAbortRespond mockAbortMode = iota
	mockAbortDrop
	mockAbortSilent
)

type mockARDOP struct {
	ctrl        net.Listener
	data        net.Listener
	holdConnect bool
	abortMode   mockAbortMode
	faultAfter  bool

	mu   sync.Mutex
	cmds []string
}

func startMockARDOP(t *testing.T) *mockARDOP {
	t.Helper()
	var ctrl, data net.Listener
	var err error
	for i := 0; i < 20; i++ {
		ctrl, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		_, port, splitErr := net.SplitHostPort(ctrl.Addr().String())
		if splitErr != nil {
			ctrl.Close()
			t.Fatal(splitErr)
		}
		// wl2k-go OpenTCP derives the data port by incrementing the last
		// character of the control address, so avoid ports ending in 9.
		if strings.HasSuffix(port, "9") {
			ctrl.Close()
			continue
		}
		var p int
		fmt.Sscanf(port, "%d", &p)
		data, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p+1))
		if err != nil {
			ctrl.Close()
			continue
		}
		m := &mockARDOP{ctrl: ctrl, data: data}
		go m.serveCtrl()
		go m.serveData()
		return m
	}
	t.Fatal("could not bind mock ARDOP control/data ports")
	return nil
}

func (m *mockARDOP) Addr() string { return m.ctrl.Addr().String() }

func (m *mockARDOP) Close() {
	m.ctrl.Close()
	m.data.Close()
}

func (m *mockARDOP) commands() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.cmds))
	copy(out, m.cmds)
	return out
}

func (m *mockARDOP) saw(cmd string) bool {
	for _, c := range m.commands() {
		if c == cmd {
			return true
		}
	}
	return false
}

func (m *mockARDOP) sawPrefix(prefix string) bool {
	for _, c := range m.commands() {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func (m *mockARDOP) serveData() {
	for {
		conn, err := m.data.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			io.Copy(io.Discard, c)
			c.Close()
		}(conn)
	}
}

func (m *mockARDOP) serveCtrl() {
	for {
		conn, err := m.ctrl.Accept()
		if err != nil {
			return
		}
		go m.handleCtrl(conn)
	}
}

func (m *mockARDOP) handleCtrl(conn net.Conn) {
	defer conn.Close()
	rd := bufio.NewReader(conn)
	for {
		line, err := rd.ReadString('\r')
		if err != nil {
			return
		}
		cmd := strings.TrimSpace(line)
		m.mu.Lock()
		m.cmds = append(m.cmds, cmd)
		m.mu.Unlock()

		switch {
		case cmd == "INITIALIZE":
			fmt.Fprint(conn, "INITIALIZE\r")
		case cmd == "STATE":
			fmt.Fprint(conn, "STATE DISC\r")
		case strings.HasPrefix(cmd, "PROTOCOLMODE"):
			fmt.Fprint(conn, "PROTOCOLMODE\r")
		case strings.HasPrefix(cmd, "ARQTIMEOUT"):
			fmt.Fprintf(conn, "%s\r", cmd)
		case strings.HasPrefix(cmd, "LISTEN"):
			fmt.Fprint(conn, "LISTEN False\r")
		case cmd == "MYCALL":
			fmt.Fprint(conn, "MYCALL N0CALL\r")
		case strings.HasPrefix(cmd, "MYCALL "):
			fmt.Fprintf(conn, "%s\r", cmd)
		case cmd == "GRIDSQUARE":
			fmt.Fprint(conn, "GRIDSQUARE EM12\r")
		case strings.HasPrefix(cmd, "GRIDSQUARE "):
			fmt.Fprintf(conn, "%s\r", cmd)
		case cmd == "ARQBW":
			fmt.Fprint(conn, "ARQBW 2000MAX\r")
		case strings.HasPrefix(cmd, "ARQBW "):
			fmt.Fprintf(conn, "%s\r", cmd)
		case cmd == "CWID":
			fmt.Fprint(conn, "CWID False\r")
		case strings.HasPrefix(cmd, "CWID "):
			fmt.Fprint(conn, "CWID True\r")
		case strings.HasPrefix(cmd, "ARQCALL"):
			fmt.Fprint(conn, "ARQCALL\r")
			if m.holdConnect {
				continue
			}
			fmt.Fprint(conn, "NEWSTATE ISS\r")
			fmt.Fprint(conn, "CONNECTED N0CALL 500\r")
			if m.faultAfter {
				fmt.Fprint(conn, "FAULT audio transmit: rig timeout\r")
			}
		case cmd == "ABORT" || cmd == "DISCONNECT":
			switch m.abortMode {
			case mockAbortSilent:
				continue
			case mockAbortDrop:
				return
			default:
				fmt.Fprintf(conn, "%s\r", cmd)
				fmt.Fprint(conn, "STATE DISC\r")
				fmt.Fprint(conn, "NEWSTATE DISC\r")
				fmt.Fprint(conn, "DISCONNECTED\r")
			}
		case cmd == "VERSION":
			fmt.Fprint(conn, "VERSION mock-ardop\r")
		default:
			fmt.Fprintf(conn, "%s\r", cmd)
		}
	}
}
