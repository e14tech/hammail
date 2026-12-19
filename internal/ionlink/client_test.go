package ionlink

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

func TestHandshakeConnectAndDataStream(t *testing.T) {
	tnc := startMockIonLink(t)
	defer tnc.Close()

	var telem []Telemetry
	var mu sync.Mutex
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, err := DialSession(ctx, DialOptions{
		Options: Options{
			Addr: tnc.Addr(),
			OnTelemetry: func(tel Telemetry) {
				mu.Lock()
				telem = append(telem, tel)
				mu.Unlock()
			},
		},
		MyCall:     "N0CALL",
		TargetCall: "K4HVF",
		Bandwidth:  500,
	})
	if err != nil {
		t.Fatalf("DialSession: %v", err)
	}
	defer conn.Close()

	if !tnc.saw("VERSION") {
		t.Fatalf("commands = %v, want VERSION", tnc.commands())
	}
	if !tnc.saw("MYCALL N0CALL") {
		t.Fatalf("commands = %v, want MYCALL N0CALL", tnc.commands())
	}
	if !tnc.saw("BW500") {
		t.Fatalf("commands = %v, want BW500", tnc.commands())
	}
	if !tnc.saw("LISTEN OFF") {
		t.Fatalf("commands = %v, want LISTEN OFF", tnc.commands())
	}
	if !tnc.saw("CONNECT N0CALL K4HVF") {
		t.Fatalf("commands = %v, want CONNECT N0CALL K4HVF", tnc.commands())
	}

	payload := []byte("B2F-HELLO-IONLINK")
	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(got) != string(payload) {
		t.Fatalf("echo = %q, want %q", got, payload)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		ok := hasTel(telem, func(t Telemetry) bool { return t.Connected && t.Peer == "K4HVF" }) &&
			hasTel(telem, func(t Telemetry) bool { return t.HasSNR }) &&
			hasTel(telem, func(t Telemetry) bool { return t.HasGear && t.Gear == 4 }) &&
			hasTel(telem, func(t Telemetry) bool { return t.HasPTT && t.PTT }) &&
			hasTel(telem, func(t Telemetry) bool { return t.HasBuffer })
		mu.Unlock()
		if ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if !hasTel(telem, func(t Telemetry) bool { return t.Connected && t.Peer == "K4HVF" }) {
		t.Fatalf("telemetry = %+v, want CONNECTED K4HVF", telem)
	}
	if !hasTel(telem, func(t Telemetry) bool { return t.HasSNR && t.SNR == 12.5 }) {
		t.Fatalf("telemetry = %+v, want SNR 12.5", telem)
	}
	if !hasTel(telem, func(t Telemetry) bool { return t.HasGear && t.Gear == 4 }) {
		t.Fatalf("telemetry = %+v, want GEAR 4", telem)
	}
	if !hasTel(telem, func(t Telemetry) bool { return t.HasPTT && t.PTT }) {
		t.Fatalf("telemetry = %+v, want PTT ON", telem)
	}
	if !hasTel(telem, func(t Telemetry) bool { return t.HasBuffer && t.Buffer == 17 }) {
		t.Fatalf("telemetry = %+v, want BUFFER 17", telem)
	}
}

func TestDisconnectAndAbort(t *testing.T) {
	tnc := startMockIonLink(t)
	defer tnc.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := DialSession(ctx, DialOptions{
		Options:    Options{Addr: tnc.Addr()},
		MyCall:     "N0CALL",
		TargetCall: "K4HVF",
		Bandwidth:  2300,
	})
	if err != nil {
		t.Fatalf("DialSession: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if !tnc.saw("DISCONNECT") {
		t.Fatalf("commands = %v, want DISCONNECT", tnc.commands())
	}

	tnc2 := startMockIonLink(t)
	defer tnc2.Close()
	conn, err = DialSession(ctx, DialOptions{
		Options:    Options{Addr: tnc2.Addr()},
		MyCall:     "N0CALL",
		TargetCall: "K4HVF",
	})
	if err != nil {
		t.Fatalf("DialSession abort path: %v", err)
	}
	conn.Abort()
	if err := conn.Close(); err != nil {
		t.Fatalf("Abort Close: %v", err)
	}
	if !tnc2.saw("ABORT") {
		t.Fatalf("commands = %v, want ABORT", tnc2.commands())
	}
}

func TestUnknownCommandAndTelemetry(t *testing.T) {
	tnc := startMockIonLink(t)
	defer tnc.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := Dial(ctx, Options{Addr: tnc.Addr()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	if _, err := client.command(ctx, "NOPE"); err == nil || !strings.Contains(err.Error(), "ERR UNKNOWN") {
		t.Fatalf("unknown command err = %v", err)
	}

	tnc.broadcast("FUTURE TELEMETRY 99")
	tnc.broadcast("GEAR 8")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tel := client.Telemetry()
		if tel.HasGear && tel.Gear == 8 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("telemetry = %+v, want GEAR 8 after unknown line", client.Telemetry())
}

func TestConnectTimeoutAndRefused(t *testing.T) {
	tnc := startMockIonLink(t)
	tnc.holdConnect = true
	defer tnc.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := DialSession(ctx, DialOptions{
		Options: Options{
			Addr:           tnc.Addr(),
			ConnectTimeout: 200 * time.Millisecond,
		},
		MyCall:     "N0CALL",
		TargetCall: "K4HVF",
	})
	if err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("err = %v, want connect timeout", err)
	}

	_, err = Dial(ctx, Options{Addr: "127.0.0.1:1", DialTimeout: 200 * time.Millisecond})
	if err == nil {
		t.Fatal("expected dial error for closed port")
	}
}

func TestCRLFAndLFCommandReplies(t *testing.T) {
	for _, ending := range []string{"\n", "\r\n"} {
		t.Run(fmt.Sprintf("ending_%q", ending), func(t *testing.T) {
			tnc := startMockIonLink(t)
			tnc.ending = ending
			defer tnc.Close()

			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			client, err := Dial(ctx, Options{Addr: tnc.Addr()})
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			ver, err := client.Version(ctx)
			if err != nil {
				t.Fatalf("Version: %v", err)
			}
			if ver != "0.1.0" {
				t.Fatalf("version = %q", ver)
			}
			if err := client.MyCall(ctx, "n0call"); err != nil {
				t.Fatalf("MyCall: %v", err)
			}
		})
	}
}

func TestParseTelemetry(t *testing.T) {
	tel := ParseTelemetry("CONNECTED k4hvf")
	if !tel.Connected || tel.Peer != "K4HVF" {
		t.Fatalf("CONNECTED = %+v", tel)
	}
	tel = ParseTelemetry("SNR -3.5")
	if !tel.HasSNR || tel.SNR != -3.5 {
		t.Fatalf("SNR = %+v", tel)
	}
	tel = ParseTelemetry("GEAR 8")
	if !tel.HasGear || tel.Gear != 8 {
		t.Fatalf("GEAR = %+v", tel)
	}
	tel = ParseTelemetry("NEWSTATE ISS")
	if !tel.Unknown {
		t.Fatalf("unknown telemetry = %+v", tel)
	}
}

func TestNormalizeAndDataAddr(t *testing.T) {
	if got := NormalizeAddr(""); got != DefaultAddr {
		t.Fatalf("empty addr = %q", got)
	}
	if got := NormalizeAddr("localhost"); got != "localhost:8300" {
		t.Fatalf("host-only = %q", got)
	}
	if got := DataAddr("127.0.0.1:8300"); got != "127.0.0.1:8301" {
		t.Fatalf("data addr = %q", got)
	}
}

func hasTel(list []Telemetry, pred func(Telemetry) bool) bool {
	for _, tel := range list {
		if pred(tel) {
			return true
		}
	}
	return false
}

type mockIonLink struct {
	cmdLn       net.Listener
	dataLn      net.Listener
	holdConnect bool
	ending      string

	mu      sync.Mutex
	cmds    []string
	cmdConn net.Conn
}

func startMockIonLink(t *testing.T) *mockIonLink {
	t.Helper()
	var cmdLn, dataLn net.Listener
	var err error
	for i := 0; i < 20; i++ {
		cmdLn, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		_, port, splitErr := net.SplitHostPort(cmdLn.Addr().String())
		if splitErr != nil {
			cmdLn.Close()
			t.Fatal(splitErr)
		}
		if strings.HasSuffix(port, "9") {
			cmdLn.Close()
			continue
		}
		var p int
		fmt.Sscanf(port, "%d", &p)
		dataLn, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p+1))
		if err != nil {
			cmdLn.Close()
			continue
		}
		m := &mockIonLink{cmdLn: cmdLn, dataLn: dataLn, ending: "\r"}
		go m.serveCmd()
		go m.serveData()
		return m
	}
	t.Fatal("could not bind mock IonLink command/data ports")
	return nil
}

func (m *mockIonLink) Addr() string { return m.cmdLn.Addr().String() }

func (m *mockIonLink) Close() {
	m.cmdLn.Close()
	m.dataLn.Close()
	m.mu.Lock()
	if m.cmdConn != nil {
		m.cmdConn.Close()
	}
	m.mu.Unlock()
}

func (m *mockIonLink) commands() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.cmds))
	copy(out, m.cmds)
	return out
}

func (m *mockIonLink) saw(cmd string) bool {
	for _, c := range m.commands() {
		if c == cmd {
			return true
		}
	}
	return false
}

func (m *mockIonLink) broadcast(line string) {
	m.mu.Lock()
	conn := m.cmdConn
	ending := m.ending
	m.mu.Unlock()
	if conn != nil {
		fmt.Fprint(conn, line+ending)
	}
}

func (m *mockIonLink) serveCmd() {
	for {
		conn, err := m.cmdLn.Accept()
		if err != nil {
			return
		}
		m.mu.Lock()
		m.cmdConn = conn
		m.mu.Unlock()
		go m.handleCmd(conn)
	}
}

func (m *mockIonLink) serveData() {
	for {
		conn, err := m.dataLn.Accept()
		if err != nil {
			return
		}
		go func(c net.Conn) {
			defer c.Close()
			_, _ = io.Copy(c, c)
		}(conn)
	}
}

func (m *mockIonLink) handleCmd(conn net.Conn) {
	defer conn.Close()
	rd := bufio.NewReader(conn)
	for {
		line, err := readLine(rd)
		if err != nil {
			return
		}
		cmd := strings.TrimSpace(line)
		if cmd == "" {
			continue
		}
		m.mu.Lock()
		m.cmds = append(m.cmds, cmd)
		ending := m.ending
		m.mu.Unlock()

		upper := strings.ToUpper(cmd)
		switch {
		case upper == "VERSION":
			fmt.Fprint(conn, "VERSION 0.1.0"+ending)
		case strings.HasPrefix(upper, "MYCALL "), upper == "BW500", upper == "BW2300",
			upper == "LISTEN ON", upper == "LISTEN OFF", upper == "PING":
			fmt.Fprint(conn, "OK"+ending)
		case strings.HasPrefix(upper, "CONNECT "):
			fmt.Fprint(conn, "OK"+ending)
			if m.holdConnect {
				continue
			}
			fields := strings.Fields(cmd)
			dst := "PEER"
			if len(fields) >= 3 {
				dst = strings.ToUpper(fields[2])
			}
			fmt.Fprint(conn, "PTT ON"+ending)
			fmt.Fprint(conn, "CONNECTED "+dst+ending)
			fmt.Fprint(conn, "SNR 12.5"+ending)
			fmt.Fprint(conn, "GEAR 4"+ending)
			fmt.Fprint(conn, "BUFFER 17"+ending)
			fmt.Fprint(conn, "PTT OFF"+ending)
		case upper == "DISCONNECT" || upper == "ABORT":
			fmt.Fprint(conn, "OK"+ending)
			fmt.Fprint(conn, "DISCONNECTED"+ending)
		default:
			fmt.Fprint(conn, "ERR UNKNOWN"+ending)
		}
	}
}
