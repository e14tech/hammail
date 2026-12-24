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

	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/ionlink"
)

func TestIonLinkDialerRequiresTarget(t *testing.T) {
	d := &IonLinkDialer{MyCall: "N0CALL"}
	_, err := d.Dial(context.Background(), DialRequest{MyCall: "N0CALL"})
	if err == nil || !strings.Contains(err.Error(), "target") {
		t.Fatalf("err = %v, want target required", err)
	}
}

func TestIonLinkDialerConnectAndStream(t *testing.T) {
	tnc := startSessionMockIonLink(t)
	defer tnc.Close()

	var logs []string
	var mu sync.Mutex
	d := &IonLinkDialer{
		Addr:      tnc.Addr(),
		MyCall:    "N0CALL",
		Bandwidth: "500",
		OnLog: func(msg string) {
			mu.Lock()
			logs = append(logs, msg)
			mu.Unlock()
		},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := d.Dial(ctx, DialRequest{MyCall: "N0CALL", TargetCall: "K4HVF"})
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer conn.Close()
	defer d.Close()

	if !tnc.saw("CONNECT N0CALL K4HVF") {
		t.Fatalf("commands = %v, want CONNECT", tnc.commands())
	}
	if _, err := conn.Write([]byte("B2F")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got := make([]byte, 3)
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(got) != "B2F" {
		t.Fatalf("echo = %q", got)
	}
}

func TestFormatTelemetry(t *testing.T) {
	got := FormatTelemetry(ionlink.Telemetry{
		Connected: true,
		Peer:      "K4HVF",
		HasSNR:    true,
		SNR:       9.5,
		HasGear:   true,
		Gear:      "3",
		HasPTT:    true,
		PTT:       true,
		HasBuffer: true,
		Buffer:    4,
	})
	if !strings.Contains(got, "SNR 9.5 dB") || !strings.Contains(got, "Gear 3") || !strings.Contains(got, "PTT ON") || !strings.Contains(got, "Buffer 4") {
		t.Fatalf("FormatTelemetry = %q", got)
	}

	missing := FormatTelemetry(ionlink.Telemetry{})
	if strings.Contains(missing, "PTT off") || strings.Contains(missing, "idle") || strings.Contains(missing, "Gear 0") {
		t.Fatalf("unreported FormatTelemetry = %q, want dashes", missing)
	}
	if !strings.Contains(missing, "PTT —") || !strings.Contains(missing, "Busy —") {
		t.Fatalf("unreported FormatTelemetry = %q", missing)
	}

	busy := FormatTelemetry(ionlink.Telemetry{HasBusy: true, Busy: true, HasGear: true, Gear: "L"})
	if !strings.Contains(busy, "Busy ON") || !strings.Contains(busy, "Gear L") {
		t.Fatalf("busy/gear FormatTelemetry = %q", busy)
	}
}

func TestParseIonLinkBandwidth(t *testing.T) {
	if parseIonLinkBandwidth("500") != 500 {
		t.Fatal("500")
	}
	if parseIonLinkBandwidth("") != 2300 {
		t.Fatal("default")
	}
}

func TestManagedARDOPFromConfig(t *testing.T) {
	cfg := config.Config{
		Callsign:        "n0call",
		GridSquare:      "em12",
		ARDOPAddress:    "127.0.0.1:8515",
		GardopPath:      "/opt/gardop",
		GardopAudio:     "nosound",
		GardopRXDevice:  "USB",
		GardopTXDevice:  "USB",
		GardopRig:       "rigctld",
		GardopRigAddr:   "127.0.0.1:4532",
		GardopTXDelayMs: 120,
	}
	m := ManagedARDOPFromConfig(cfg, nil)
	if !m.Enabled {
		t.Fatal("expected managed gardop enabled")
	}
	if m.Path != "/opt/gardop" || m.Audio != "nosound" || m.TXDelayMs != 120 {
		t.Fatalf("managed config = %+v", m)
	}
	if m.Rig != "none" || m.RigAddr != "" {
		t.Fatalf("gardop launch rig = %q %q, want none so HamMail owns PTT", m.Rig, m.RigAddr)
	}
	args := strings.Join([]string{
		"--rig", m.Rig,
	}, " ")
	if !strings.Contains(args, "--rig none") {
		t.Fatalf("launch args = %s", args)
	}
}

type sessionMockIonLink struct {
	cmdLn  net.Listener
	dataLn net.Listener
	mu     sync.Mutex
	cmds   []string
}

func startSessionMockIonLink(t *testing.T) *sessionMockIonLink {
	t.Helper()
	for i := 0; i < 20; i++ {
		cmdLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		_, port, err := net.SplitHostPort(cmdLn.Addr().String())
		if err != nil {
			cmdLn.Close()
			t.Fatal(err)
		}
		if strings.HasSuffix(port, "9") {
			cmdLn.Close()
			continue
		}
		var p int
		fmt.Sscanf(port, "%d", &p)
		dataLn, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p+1))
		if err != nil {
			cmdLn.Close()
			continue
		}
		m := &sessionMockIonLink{cmdLn: cmdLn, dataLn: dataLn}
		go m.serveCmd()
		go m.serveData()
		return m
	}
	t.Fatal("could not bind mock IonLink ports")
	return nil
}

func (m *sessionMockIonLink) Addr() string { return m.cmdLn.Addr().String() }
func (m *sessionMockIonLink) Close() {
	m.cmdLn.Close()
	m.dataLn.Close()
}
func (m *sessionMockIonLink) commands() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.cmds))
	copy(out, m.cmds)
	return out
}
func (m *sessionMockIonLink) saw(cmd string) bool {
	for _, c := range m.commands() {
		if c == cmd {
			return true
		}
	}
	return false
}
func (m *sessionMockIonLink) serveData() {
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
func (m *sessionMockIonLink) serveCmd() {
	for {
		conn, err := m.cmdLn.Accept()
		if err != nil {
			return
		}
		go m.handleCmd(conn)
	}
}
func (m *sessionMockIonLink) handleCmd(conn net.Conn) {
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
		upper := strings.ToUpper(cmd)
		switch {
		case upper == "VERSION":
			fmt.Fprint(conn, "VERSION 0.1.0\r")
		case strings.HasPrefix(upper, "CONNECT "):
			fmt.Fprint(conn, "OK\r")
			fields := strings.Fields(cmd)
			dst := "PEER"
			if len(fields) >= 3 {
				dst = fields[2]
			}
			fmt.Fprintf(conn, "CONNECTED %s\r", dst)
		case upper == "DISCONNECT" || upper == "ABORT":
			fmt.Fprint(conn, "OK\r")
			fmt.Fprint(conn, "DISCONNECTED\r")
		default:
			fmt.Fprint(conn, "OK\r")
		}
	}
}
