package rig

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOpenModes(t *testing.T) {
	c, err := Open("none", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.(Noop); !ok {
		t.Fatalf("none: got %T", c)
	}

	c, err = Open("rigctld", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.(*Rigctld); !ok {
		t.Fatalf("rigctld: got %T", c)
	}

	c, err = Open("hamlib-managed", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.(*Rigctld); !ok {
		t.Fatalf("hamlib-managed: got %T", c)
	}

	c, err = Open("flrig", "http://radio.local:12345")
	if err != nil {
		t.Fatal(err)
	}
	x, ok := c.(*XMLRPC)
	if !ok {
		t.Fatalf("flrig alias: got %T", c)
	}
	if x.endpoint != "http://radio.local:12345/RPC2" {
		t.Fatalf("endpoint = %q", x.endpoint)
	}

	if _, err := Open("serial", ""); err == nil {
		t.Fatal("expected error for unknown mode")
	}
}

func TestNoop(t *testing.T) {
	var c Controller = Noop{}
	ctx := context.Background()
	if err := c.SetFrequencyHz(ctx, 7074000); err != nil {
		t.Fatal(err)
	}
	if hz, err := c.GetFrequencyHz(ctx); err != nil || hz != 0 {
		t.Fatalf("GetFrequencyHz = %d, %v", hz, err)
	}
	if err := c.SetPTT(ctx, true); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestRigctldAgainstMock(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	state := &mockRig{freq: 14074000}
	go serveRigctld(t, ln, state)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rig := OpenRigctld(ln.Addr().String())
	defer rig.Close()

	if err := rig.SetFrequencyHz(ctx, 7073500); err != nil {
		t.Fatalf("SetFrequencyHz: %v", err)
	}
	hz, err := rig.GetFrequencyHz(ctx)
	if err != nil {
		t.Fatalf("GetFrequencyHz: %v", err)
	}
	if hz != 7073500 {
		t.Fatalf("freq = %d, want 7073500", hz)
	}
	mode, passband, err := rig.GetMode(ctx)
	if err != nil {
		t.Fatalf("GetMode: %v", err)
	}
	if mode != "USB" || passband != 2400 {
		t.Fatalf("mode = %s %d, want USB 2400", mode, passband)
	}
	if err := rig.SetPTT(ctx, true); err != nil {
		t.Fatalf("SetPTT on: %v", err)
	}
	if !state.ptt() {
		t.Fatal("expected PTT on")
	}
	if err := rig.SetPTT(ctx, false); err != nil {
		t.Fatalf("SetPTT off: %v", err)
	}
	if state.ptt() {
		t.Fatal("expected PTT off")
	}
}

func TestXMLRPCAgainstMock(t *testing.T) {
	state := &mockRig{freq: 14074000}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		text := string(body)
		switch {
		case strings.Contains(text, "rig.set_vfo"):
			hz := extractXMLNumber(text)
			state.setFreq(int64(hz))
			fmt.Fprint(w, `<?xml version="1.0"?><methodResponse><params><param><value><double>`+fmt.Sprintf("%.0f", hz)+`</double></value></param></params></methodResponse>`)
		case strings.Contains(text, "rig.get_vfo"):
			fmt.Fprintf(w, `<?xml version="1.0"?><methodResponse><params><param><value><string>%.0f</string></value></param></params></methodResponse>`, float64(state.frequency()))
		case strings.Contains(text, "rig.set_ptt"):
			state.setPTT(strings.Contains(text, "<i4>1</i4>") || strings.Contains(text, "<int>1</int>"))
			fmt.Fprint(w, `<?xml version="1.0"?><methodResponse><params><param><value><i4>0</i4></value></param></params></methodResponse>`)
		default:
			http.Error(w, "unknown method", http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rig := OpenXMLRPC(srv.URL)
	if err := rig.SetFrequencyHz(ctx, 10142500); err != nil {
		t.Fatalf("SetFrequencyHz: %v", err)
	}
	hz, err := rig.GetFrequencyHz(ctx)
	if err != nil {
		t.Fatalf("GetFrequencyHz: %v", err)
	}
	if hz != 10142500 {
		t.Fatalf("freq = %d, want 10142500", hz)
	}
	if err := rig.SetPTT(ctx, true); err != nil {
		t.Fatalf("SetPTT: %v", err)
	}
	if !state.ptt() {
		t.Fatal("expected PTT on")
	}
}

func serveRigctld(t *testing.T, ln net.Listener, state *mockRig) {
	t.Helper()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func(conn net.Conn) {
			defer conn.Close()
			rd := bufio.NewReader(conn)
			for {
				line, err := rd.ReadString('\n')
				if err != nil {
					return
				}
				line = strings.TrimSpace(line)
				switch {
				case strings.HasPrefix(line, "F "):
					var hz float64
					fmt.Sscanf(line, "F %f", &hz)
					state.setFreq(int64(hz + 0.5))
					fmt.Fprint(conn, "RPRT 0\n")
				case line == "f":
					fmt.Fprintf(conn, "%d\n", state.frequency())
				case line == "m":
					fmt.Fprint(conn, "USB\n2400\n")
				case strings.HasPrefix(line, "T "):
					state.setPTT(strings.HasSuffix(line, "1"))
					fmt.Fprint(conn, "RPRT 0\n")
				default:
					fmt.Fprint(conn, "RPRT -1\n")
				}
			}
		}(conn)
	}
}

type mockRig struct {
	mu   sync.Mutex
	freq int64
	tx   bool
}

func (m *mockRig) setFreq(hz int64) {
	m.mu.Lock()
	m.freq = hz
	m.mu.Unlock()
}

func (m *mockRig) frequency() int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.freq
}

func (m *mockRig) setPTT(on bool) {
	m.mu.Lock()
	m.tx = on
	m.mu.Unlock()
}

func (m *mockRig) ptt() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tx
}

func extractXMLNumber(body string) float64 {
	for _, tag := range []string{"double", "i4", "int", "string"} {
		start := strings.Index(body, "<"+tag+">")
		end := strings.Index(body, "</"+tag+">")
		if start >= 0 && end > start {
			var v float64
			fmt.Sscanf(body[start+len(tag)+2:end], "%f", &v)
			return v
		}
	}
	return 0
}
