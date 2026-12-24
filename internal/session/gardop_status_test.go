package session

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/e14tech/hammail/internal/telemetry"
)

func TestManagedGardopGoStyleHelpStartsTelemetry(t *testing.T) {
	addr := freeModemAddr(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "gardop")
	argsPath := filepath.Join(dir, "args.txt")
	script := `#!/usr/bin/env python3
import os, socket, sys, threading, time, signal
args = sys.argv[1:]
if args and args[0] in ("-h", "--help", "-help"):
    sys.stdout.write("""Usage of gardop:
  -fft-hz float
    	FFT reports per second
  -status-json
    	emit NDJSON status on stdout
  -status-addr string
    	optional TCP telemetry address
""")
    sys.exit(0)
if "--list-audio" in args:
    sys.exit(0)
open(os.environ["HAMMAIL_TEST_ARGS"], "w").write(" ".join(args))
port = int(os.environ["HAMMAIL_TEST_PORT"])
if "--status-json" in args and "--fft-hz" in args:
    print('{"type":"status","state":"DISC","ptt":false,"busy":false,"mycall":"N0CALL","remote":"","mode":"","snr_db":0,"quality":0,"rx_level":0,"tx_bps":0,"rx_bps":0,"ts":1}', flush=True)
    print('{"type":"fft","min_hz":300,"max_hz":2800,"bins":[0.1,0.2,0.3],"ts":2}', flush=True)
stop = threading.Event()
def serve():
    s = socket.socket()
    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(("127.0.0.1", port))
    s.listen(5)
    s.settimeout(0.2)
    while not stop.is_set():
        try:
            c, _ = s.accept()
            c.close()
        except socket.timeout:
            pass
    s.close()
threading.Thread(target=serve, daemon=True).start()
def halt(*_):
    stop.set()
    sys.exit(0)
signal.signal(signal.SIGTERM, halt)
while True:
    time.sleep(0.2)
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HAMMAIL_TEST_PORT", portOf(addr))
	t.Setenv("HAMMAIL_TEST_ARGS", argsPath)

	var mu sync.Mutex
	var events []telemetry.Event
	managed := &ManagedARDOP{
		Enabled: true,
		Managed: true,
		Path:    bin,
		Addr:    addr,
		Call:    "N0CALL",
		OnEvent: func(ev telemetry.Event) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := managed.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer managed.Stop()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		gotStatus, gotFFT := false, false
		for _, ev := range events {
			if ev.Type == telemetry.TypeStatus {
				gotStatus = true
			}
			if ev.Type == telemetry.TypeFFT {
				gotFFT = true
			}
		}
		mu.Unlock()
		if gotStatus && gotFFT {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	raw, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatalf("launch args: %v", err)
	}
	got := string(raw)
	if !strings.Contains(got, "--status-json") || !strings.Contains(got, "--fft-hz") {
		t.Fatalf("managed gardop args = %q, want --status-json and --fft-hz", got)
	}
	mu.Lock()
	defer mu.Unlock()
	gotStatus, gotFFT := false, false
	for _, ev := range events {
		if ev.Type == telemetry.TypeStatus && ev.Status != nil {
			gotStatus = true
		}
		if ev.Type == telemetry.TypeFFT && ev.FFT != nil {
			gotFFT = true
		}
	}
	if !gotStatus || !gotFFT {
		t.Fatalf("OnEvent status=%v fft=%v events=%+v", gotStatus, gotFFT, events)
	}
}
