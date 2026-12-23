package tnc

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestStopWaitersReturnAfterExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper is Unix-specific")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-tnc")
	script := "#!/bin/sh\ntrap 'exit 0' TERM\nwhile true; do sleep 0.1; done\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()

	// The fake process does not listen; start a local listener so waitReady succeeds.
	ready, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer ready.Close()
	go func() {
		for {
			c, err := ready.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()

	proc, err := Start(context.Background(), Spec{Name: "fake", Path: bin, ReadyAddr: addr, ReadyTimeout: 2 * time.Second, StopTimeout: time.Second})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _ = proc.Stop() }()
	go func() { defer wg.Done(); _ = proc.Stop() }()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("Stop callers returned before the process exited or hung")
	}
	select {
	case <-proc.exited:
	default:
		t.Fatal("Stop returned before process exit")
	}
}

func TestWaitReadyFailsIfProcessExitsEvenWhenPortAnswers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper is Unix-specific")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	dir := t.TempDir()
	bin := filepath.Join(dir, "exit-now")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = Start(context.Background(), Spec{Name: "fake", Path: bin, ReadyAddr: ln.Addr().String(), ReadyTimeout: 2 * time.Second})
	if err == nil {
		t.Fatal("expected waitReady to fail after the launched process exited")
	}
}
