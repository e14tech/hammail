package tnc

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestGardopArgsMatchCLI(t *testing.T) {
	args := GardopArgs(GardopConfig{
		Port:      8515,
		Call:      "n0call",
		Grid:      "em12ab",
		RXDevice:  "USB",
		TXDevice:  "USB",
		Audio:     "malgo",
		Rig:       "xmlrpc",
		RigAddr:   "127.0.0.1:12345",
		TXDelayMs: 150,
	})
	got := strings.Join(args, " ")
	want := "--port 8515 --call N0CALL --grid EM12AB --audio malgo --rig xmlrpc --tx-delay-ms 150 --rx-device USB --tx-device USB --rig-addr 127.0.0.1:12345"
	if got != want {
		t.Fatalf("GardopArgs =\n%s\nwant\n%s", got, want)
	}
}

func TestGardopArgsDefaults(t *testing.T) {
	args := GardopArgs(GardopConfig{Call: "W1AW"})
	got := strings.Join(args, " ")
	if !strings.Contains(got, "--port 8515") || !strings.Contains(got, "--audio auto") ||
		!strings.Contains(got, "--rig none") || !strings.Contains(got, "--tx-delay-ms 100") {
		t.Fatalf("default GardopArgs = %s", got)
	}
	if strings.Contains(got, "--rx-device") || strings.Contains(got, "--rig-addr") {
		t.Fatalf("empty optional flags should be omitted: %s", got)
	}
	if strings.Contains(got, "--status-json") || strings.Contains(got, "--status-addr") {
		t.Fatalf("status flags should be omitted unless requested: %s", got)
	}
}

func TestGardopArgsStatusFlags(t *testing.T) {
	args := GardopArgs(GardopConfig{
		Call:       "W1AW",
		StatusJSON: true,
		StatusAddr: "127.0.0.1:8517",
	})
	got := strings.Join(args, " ")
	if !strings.Contains(got, "--status-json") || !strings.Contains(got, "--status-addr 127.0.0.1:8517") {
		t.Fatalf("status GardopArgs = %s", got)
	}
	args = GardopArgs(GardopConfig{Call: "W1AW", StatusJSON: true, FFTHz: 12})
	got = strings.Join(args, " ")
	if !strings.Contains(got, "--fft-hz 12") {
		t.Fatalf("fft GardopArgs = %s", got)
	}
}

func TestGardopArgsFromMigratedConfigUsesRigNone(t *testing.T) {
	args := GardopArgs(GardopConfig{
		Call:      "N0CALL",
		Grid:      "EM12",
		Rig:       "none",
		TXDelayMs: 100,
	})
	got := strings.Join(args, " ")
	if !strings.Contains(got, "--rig none") || strings.Contains(got, "--rig-addr") {
		t.Fatalf("migrated GardopArgs = %s", got)
	}
}

func TestIonLinkArgsOpenLiveAudioWithoutExtraFlag(t *testing.T) {
	args := IonLinkArgs(IonLinkConfig{Call: "N0CALL", InDev: "USB", OutDev: "USB"})
	got := strings.Join(args, " ")
	if strings.Contains(got, "--audio") {
		t.Fatalf("ionlink launch should use default live audio, got %s", got)
	}
	if !strings.Contains(got, "--in-dev USB") || !strings.Contains(got, "--out-dev USB") {
		t.Fatalf("ionlink audio args = %s", got)
	}
}

func TestIonLinkArgs(t *testing.T) {
	args := IonLinkArgs(IonLinkConfig{
		Port:      8300,
		Call:      "ke0cph",
		Bandwidth: 500,
		Flags:     "--sim-extra 1",
	})
	got := strings.Join(args, " ")
	want := "--port 8300 --call KE0CPH --bw 500 --sim-extra 1"
	if got != want {
		t.Fatalf("IonLinkArgs = %q, want %q", got, want)
	}
}

func TestIonLinkArgsAudioDevices(t *testing.T) {
	args := IonLinkArgs(IonLinkConfig{
		Port:      8300,
		Call:      "n0call",
		Bandwidth: 2300,
		InDev:     "USB Audio Codec",
		OutDev:    "USB Audio Codec",
	})
	got := strings.Join(args, " ")
	want := "--port 8300 --call N0CALL --bw 2300 --in-dev USB Audio Codec --out-dev USB Audio Codec"
	if got != want {
		t.Fatalf("IonLinkArgs audio = %q, want %q", got, want)
	}

	args = IonLinkArgs(IonLinkConfig{
		Call:   "n0call",
		InDev:  "USB Audio Codec",
		OutDev: "USB Audio Codec",
		Flags:  "--in-dev custom-in --out-dev custom-out",
	})
	got = strings.Join(args, " ")
	if strings.Count(got, "--in-dev") != 1 || !strings.Contains(got, "--in-dev custom-in") {
		t.Fatalf("extra flags should win for --in-dev: %s", got)
	}
}

func TestPortFromAddrAndReadyAddr(t *testing.T) {
	port, err := PortFromAddr("127.0.0.1:8515", 1)
	if err != nil || port != 8515 {
		t.Fatalf("PortFromAddr = %d, %v", port, err)
	}
	port, err = PortFromAddr("", 8300)
	if err != nil || port != 8300 {
		t.Fatalf("empty PortFromAddr = %d, %v", port, err)
	}
	if got := LoopbackReadyAddr("0.0.0.0:8300", 1); got != "127.0.0.1:8300" {
		t.Fatalf("LoopbackReadyAddr = %q", got)
	}
}

func TestManagedProcessLifecycle(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	var logs []string
	var logMu sync.Mutex
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	proc, err := Start(ctx, Spec{
		Name:      "helper-tnc",
		Path:      os.Args[0],
		Args:      []string{"-test.run=TestHelperTNCProcess", "--", addr},
		ReadyAddr: addr,
		OnLog: func(msg string) {
			logMu.Lock()
			logs = append(logs, msg)
			logMu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("Start: %v logs=%v", err, logs)
	}

	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		_ = proc.Stop()
		t.Fatalf("helper not listening: %v", err)
	}
	conn.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if containsLine(proc.Stderr(), "helper-tnc ready") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !containsLine(proc.Stderr(), "helper-tnc ready") {
		_ = proc.Stop()
		t.Fatalf("stderr = %v, want helper-tnc ready", proc.Stderr())
	}

	if err := proc.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if _, err := net.DialTimeout("tcp", addr, 200*time.Millisecond); err == nil {
		t.Fatal("helper still listening after Stop")
	}
}

func TestManagedProcessReadyTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := Start(ctx, Spec{
		Name:         "sleeper",
		Path:         os.Args[0],
		Args:         []string{"-test.run=TestHelperSleepProcess"},
		ReadyAddr:    "127.0.0.1:1",
		ReadyTimeout: 250 * time.Millisecond,
	})
	if err == nil || !strings.Contains(err.Error(), "did not listen") {
		t.Fatalf("err = %v, want ready timeout", err)
	}
}

func TestHelperTNCProcess(t *testing.T) {
	if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "--" {
		return
	}
	addr := os.Args[len(os.Args)-1]
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "listen: %v\n", err)
		os.Exit(2)
	}
	fmt.Fprintln(os.Stderr, "helper-tnc ready")
	fmt.Fprintln(os.Stdout, `{"type":"status","state":"DISC","ptt":false,"busy":false,"mycall":"N0CALL","remote":"","mode":"","snr_db":0,"quality":0,"rx_level":0,"tx_bps":0,"rx_bps":0,"ts":1}`)
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		conn.Close()
	}
}

func TestManagedProcessStdoutLines(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	got := make(chan string, 4)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	proc, err := Start(ctx, Spec{
		Name:      "helper-tnc",
		Path:      os.Args[0],
		Args:      []string{"-test.run=TestHelperTNCProcess", "--", addr},
		ReadyAddr: addr,
		OnStdoutLine: func(line string) {
			got <- line
		},
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer proc.Stop()

	select {
	case line := <-got:
		if !strings.Contains(line, `"type":"status"`) {
			t.Fatalf("stdout line = %q", line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("did not receive stdout telemetry line")
	}
}

func TestHelperSleepProcess(t *testing.T) {
	if !hasTestRun("TestHelperSleepProcess") {
		return
	}
	time.Sleep(5 * time.Second)
}

func hasTestRun(name string) bool {
	for _, arg := range os.Args {
		if arg == "-test.run="+name {
			return true
		}
	}
	return false
}

func containsLine(lines []string, want string) bool {
	for _, line := range lines {
		if strings.Contains(line, want) {
			return true
		}
	}
	return false
}
