package session

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/e14tech/hammail/internal/config"
)

func writeModemHelper(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := dir + "/modem-helper"
	script := `#!/usr/bin/env python3
import os, socket, sys, threading, time, signal
if "--help" in sys.argv or "--list-audio" in sys.argv:
    sys.exit(0)
port = int(os.environ["HAMMAIL_TEST_PORT"])
stop = threading.Event()
def serve(p):
    s = socket.socket()
    s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    s.bind(("127.0.0.1", p))
    s.listen(5)
    s.settimeout(0.2)
    while not stop.is_set():
        try:
            c, _ = s.accept()
            c.close()
        except socket.timeout:
            pass
    s.close()
threading.Thread(target=serve, args=(port,), daemon=True).start()
threading.Thread(target=serve, args=(port+1,), daemon=True).start()
def halt(*_):
    time.sleep(0.3)
    stop.set()
    sys.exit(0)
signal.signal(signal.SIGTERM, halt)
while True:
    time.sleep(0.2)
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestConcurrentBeginCloseAndSetPTT(t *testing.T) {
	for i := 0; i < 50; i++ {
		rig := &scriptRig{delay: 5 * time.Millisecond}
		gate := newPTTGate(context.Background(), rig, nil)
		var wg sync.WaitGroup
		wg.Add(3)
		go func() {
			defer wg.Done()
			_ = gate.SetPTT(true)
		}()
		go func() {
			defer wg.Done()
			gate.BeginClose()
		}()
		go func() {
			defer wg.Done()
			gate.BeginClose()
		}()
		wg.Wait()
	}
}

func TestConcurrentManagedStopsWaitForExit(t *testing.T) {
	addr := freeModemAddr(t)
	helper := writeModemHelper(t)
	t.Setenv("HAMMAIL_TEST_PORT", portOf(addr))

	managed := &ManagedARDOP{Enabled: true, Managed: true, Path: helper, Addr: addr, Call: "N0CALL"}
	if err := managed.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	assertConcurrentStopWaits(t, managed.Stop, func() bool { return !managed.Launched() || managed.processGone() })

	ionAddr := freeModemAddr(t)
	t.Setenv("HAMMAIL_TEST_PORT", portOf(ionAddr))
	dialer := &IonLinkDialer{Addr: ionAddr, MyCall: "N0CALL", Managed: true, BinaryPath: helper}
	if err := dialer.startManaged(context.Background(), ionAddr, "N0CALL"); err != nil {
		t.Fatal(err)
	}
	assertConcurrentStopWaits(t, dialer.Close, func() bool { return !dialer.Launched() })
}

func (m *ManagedARDOP) processGone() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.proc == nil
}

func assertConcurrentStopWaits(t *testing.T, stop func() error, gone func() bool) {
	t.Helper()
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	start := time.Now()
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- stop()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if !gone() {
		t.Fatal("stop returned before the modem process exited")
	}
	if time.Since(start) > 8*time.Second {
		t.Fatal("concurrent stop exceeded the modem stop bound")
	}
}

func TestConcurrentARDOPShutdownWaiters(t *testing.T) {
	mock := startMockARDOP(t)
	defer mock.Close()
	dialer := &ARDOPDialer{Addr: mock.Addr(), MyCall: "N0CALL", GridSquare: "EM12", Bandwidth: "500MAX"}
	conn, err := dialer.Dial(context.Background(), DialRequest{TargetCall: "N0OTH", MyCall: "N0CALL"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	live := dialer.live
	var wg sync.WaitGroup
	wg.Add(2)
	done := make(chan struct{}, 2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			live.shutdown()
			done <- struct{}{}
		}()
	}
	wg.Wait()
	if len(done) != 2 {
		t.Fatal("both shutdown callers should return")
	}
}

func TestFinalUnkeyAfterModemExit(t *testing.T) {
	addr := freeModemAddr(t)
	helper := writeModemHelper(t)
	t.Setenv("HAMMAIL_TEST_PORT", portOf(addr))
	managed := &ManagedARDOP{Enabled: true, Managed: true, Path: helper, Addr: addr, Call: "N0CALL"}
	if err := managed.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	managed.mu.Lock()
	proc := managed.proc
	managed.mu.Unlock()
	if proc == nil {
		t.Fatal("expected a launched modem")
	}
	rig := &scriptRig{}
	_ = rig.SetPTT(context.Background(), true)
	if err := managed.Stop(); err != nil {
		t.Fatal(err)
	}
	if !managed.ProcessGone() {
		t.Fatal("modem process should be gone after Stop")
	}
	cfg := config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}
	plan := PlanRadioKeying(cfg, config.TransportARDOP, true, false)
	if !managed.Launched() || !NeedFinalUnkey(cfg, config.TransportARDOP, managed.Launched(), plan) {
		t.Fatal("Stop must leave Launched true so the final unkey still runs")
	}
	gate := newPTTGate(context.Background(), rig, nil)
	if err := gate.FinalUnkey(); err != nil {
		t.Fatal(err)
	}
	if rig.keyed {
		t.Fatal("radio stayed keyed after the modem exit")
	}
}

func TestStartRejectsBusyCommandAndDataPorts(t *testing.T) {
	for _, data := range []bool{false, true} {
		addr := freeModemAddr(t)
		busy := addr
		if data {
			busy = dataPortAddr(addr)
		}
		ln, err := net.Listen("tcp", busy)
		if err != nil {
			t.Fatal(err)
		}
		managed := &ManagedARDOP{Enabled: true, Managed: true, Path: "/no/such/gardop", Addr: addr, Call: "N0CALL"}
		err = managed.Start(context.Background())
		ln.Close()
		if err == nil || !containsPort(err.Error(), busy) {
			t.Fatalf("gardop start data=%v err=%v", data, err)
		}

		ln, err = net.Listen("tcp", busy)
		if err != nil {
			t.Fatal(err)
		}
		dialer := &IonLinkDialer{Addr: addr, MyCall: "N0CALL", Managed: true, BinaryPath: "/no/such/ionlink"}
		err = dialer.startManaged(context.Background(), addr, "N0CALL")
		ln.Close()
		if data {
			if err == nil || !containsPort(err.Error(), busy) {
				t.Fatalf("ionlink data port err=%v", err)
			}
		} else if err != nil || dialer.Started() {
			t.Fatalf("ionlink command port should reuse the listener: %v", err)
		}
	}
}

func TestFaultAudioTransmitThroughDialer(t *testing.T) {
	mock := startMockARDOP(t)
	mock.faultAfter = true
	defer mock.Close()
	rig := &scriptRig{}
	dialer := &ARDOPDialer{
		Addr:       mock.Addr(),
		MyCall:     "N0CALL",
		GridSquare: "EM12",
		Bandwidth:  "500MAX",
		Rig:        rig,
		FaultUnkey: true,
	}
	conn, err := dialer.Dial(context.Background(), DialRequest{TargetCall: "N0OTH", MyCall: "N0CALL"})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		rig.mu.Lock()
		calls := rig.offCalls
		keyed := rig.keyed
		rig.mu.Unlock()
		if calls > 0 && !keyed {
			if rig.onSeen() {
				t.Fatal("FAULT path keyed the radio")
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("expected exactly an unkey from FAULT audio transmit")
}

func (r *scriptRig) onSeen() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.keyed
}

func TestNeedFinalUnkeyTable(t *testing.T) {
	xml := config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}
	cases := []struct {
		name      string
		cfg       config.Config
		transport string
		launched  bool
		rigctld   bool
		want      bool
	}{
		{"reused ionlink", xml, config.TransportIonLink, false, false, false},
		{"ionlink vox", config.Config{RigMode: config.RigModeNone, RigPTT: true}, config.TransportIonLink, true, false, false},
		{"ptt method none", config.Config{RigMode: config.RigModeHamlibManaged, RigPTT: true, RigPTTMethod: config.RigPTTMethodNone, RigModel: 1}, config.TransportIonLink, true, true, false},
		{"ptt off", config.Config{RigMode: config.RigModeXMLRPC, RigPTT: false, RigAddress: "127.0.0.1:12345"}, config.TransportARDOP, true, false, false},
		{"saved ptt-mode", config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345", IonLinkFlags: "--ptt-mode xmlrpc"}, config.TransportIonLink, true, false, false},
		{"launched ionlink xmlrpc", xml, config.TransportIonLink, true, false, true},
		{"launched gardop", xml, config.TransportARDOP, true, false, true},
		{"hammail keys external ardop", xml, config.TransportARDOP, false, false, true},
	}
	for _, tc := range cases {
		plan := PlanRadioKeying(tc.cfg, tc.transport, tc.launched, tc.rigctld)
		if got := NeedFinalUnkey(tc.cfg, tc.transport, tc.launched, plan); got != tc.want {
			t.Fatalf("%s: NeedFinalUnkey=%v want %v plan=%+v", tc.name, got, tc.want, plan)
		}
	}
}

func TestUnkeyRetriesOnceThenSucceeds(t *testing.T) {
	rig := &scriptRig{offErrs: []error{errors.New("once")}}
	gate := newPTTGate(context.Background(), rig, nil)
	if err := gate.SetPTT(false); err != nil {
		t.Fatalf("unkey retry: %v", err)
	}
	if rig.offCalls != 2 {
		t.Fatalf("unkey calls = %d, want 2", rig.offCalls)
	}
}

func freeModemAddr(t *testing.T) string {
	t.Helper()
	for i := 0; i < 20; i++ {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := ln.Addr().String()
		ln.Close()
		_, port, err := net.SplitHostPort(addr)
		if err != nil || port[len(port)-1] == '9' {
			continue
		}
		data, err := net.Listen("tcp", dataPortAddr(addr))
		if err != nil {
			continue
		}
		data.Close()
		return addr
	}
	t.Fatal("no free command/data port pair")
	return ""
}

func portOf(addr string) string {
	_, port, _ := net.SplitHostPort(addr)
	return port
}

func TestCloseStopThenSessionCleanupStillUnkeys(t *testing.T) {
	addr := freeModemAddr(t)
	helper := writeModemHelper(t)
	t.Setenv("HAMMAIL_TEST_PORT", portOf(addr))
	managed := &ManagedARDOP{Enabled: true, Managed: true, Path: helper, Addr: addr, Call: "N0CALL"}
	t.Cleanup(func() {
		_ = managed.KillProcess()
		_ = managed.Stop()
	})
	if err := managed.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	rig := &scriptRig{}
	_ = rig.SetPTT(context.Background(), true)
	dialer := &ARDOPDialer{Rig: rig, OnLog: func(string) {}}
	cfg := config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}
	plan := PlanRadioKeying(cfg, config.TransportARDOP, true, false)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = StopARDOPModem(dialer, managed)
	}()
	go func() {
		defer wg.Done()
		need := NeedFinalUnkey(cfg, config.TransportARDOP, managed.Launched(), plan)
		_ = FinishARDOPSession(need, dialer, managed)
	}()
	wg.Wait()
	if !managed.ProcessGone() {
		t.Fatal("concurrent stops should wait until gardop has exited")
	}
	if !NeedFinalUnkey(cfg, config.TransportARDOP, managed.Launched(), plan) {
		t.Fatal("Stop must leave the final unkey required")
	}
	if rig.keyed || rig.offCalls == 0 {
		t.Fatal("session cleanup should unkey after the modem exit")
	}
}

func TestFinalUnkeyAfterGardopStartFailure(t *testing.T) {
	addr := freeModemAddr(t)
	dir := t.TempDir()
	helper := dir + "/exit-now"
	if err := os.WriteFile(helper, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	managed := &ManagedARDOP{Enabled: true, Managed: true, Path: helper, Addr: addr, Call: "N0CALL"}
	t.Cleanup(func() {
		_ = managed.KillProcess()
		_ = managed.Stop()
	})
	if err := managed.Start(context.Background()); err == nil {
		t.Fatal("expected gardop launch to fail its ready wait")
	}
	if !managed.Launched() {
		t.Fatal("a process that started and then failed ready should stay marked launched")
	}
	rig := &scriptRig{}
	_ = rig.SetPTT(context.Background(), true)
	dialer := &ARDOPDialer{Rig: rig}
	cfg := config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}
	plan := PlanRadioKeying(cfg, config.TransportARDOP, true, false)
	need := NeedFinalUnkey(cfg, config.TransportARDOP, managed.Launched(), plan)
	if err := FinishARDOPSession(need, dialer, managed); err != nil {
		t.Fatal(err)
	}
	if rig.keyed || rig.offCalls == 0 {
		t.Fatal("final unkey must be sent after a failed gardop launch")
	}
}

func TestFinalUnkeyAfterHardKill(t *testing.T) {
	addr := freeModemAddr(t)
	helper := writeModemHelper(t)
	t.Setenv("HAMMAIL_TEST_PORT", portOf(addr))
	managed := &ManagedARDOP{Enabled: true, Managed: true, Path: helper, Addr: addr, Call: "N0CALL"}
	t.Cleanup(func() {
		_ = managed.KillProcess()
		_ = managed.Stop()
	})
	if err := managed.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	rig := &scriptRig{}
	_ = rig.SetPTT(context.Background(), true)
	if err := managed.KillProcess(); err != nil {
		t.Fatal(err)
	}
	dialer := &ARDOPDialer{Rig: rig}
	cfg := config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}
	plan := PlanRadioKeying(cfg, config.TransportARDOP, true, false)
	need := NeedFinalUnkey(cfg, config.TransportARDOP, managed.Launched(), plan)
	if err := FinishARDOPSession(need, dialer, managed); err != nil {
		t.Fatal(err)
	}
	if !managed.ProcessGone() {
		t.Fatal("hard-killed modem should be gone before the final unkey returns")
	}
	if rig.keyed || rig.offCalls == 0 {
		t.Fatal("final unkey should follow a SIGKILL")
	}
}

func containsPort(msg, addr string) bool {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		port = addr
	}
	return strings.Contains(msg, port)
}
