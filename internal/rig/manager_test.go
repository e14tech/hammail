package rig

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestManagedProcessLifecycle(t *testing.T) {
	t.Setenv("HAMMAIL_RIGCTLD_HELPER", "1")
	lnPort := freeTCPPort(t)

	mgr := &Manager{}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cfg := ManagedConfig{
		Path:      os.Args[0],
		Model:     1,
		PTTMethod: "cat",
		Port:      lnPort,
	}
	if err := mgr.Apply(ctx, cfg); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !mgr.Running() {
		t.Fatal("expected manager running")
	}
	if mgr.Address() != cfg.ListenAddr() {
		t.Fatalf("address = %q", mgr.Address())
	}

	probeCtx, probeCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer probeCancel()
	result, err := ProbeRigctld(probeCtx, mgr.Address())
	if err != nil {
		_ = mgr.Stop()
		t.Fatalf("ProbeRigctld: %v", err)
	}
	if result.FrequencyHz != 14074000 || result.Mode != "USB" {
		_ = mgr.Stop()
		t.Fatalf("probe = %+v", result)
	}

	if err := mgr.Apply(ctx, cfg); err != nil {
		_ = mgr.Stop()
		t.Fatalf("Apply same config: %v", err)
	}

	next := cfg
	next.Port = freeTCPPort(t)
	if err := mgr.Apply(ctx, next); err != nil {
		_ = mgr.Stop()
		t.Fatalf("Apply restart: %v", err)
	}
	if mgr.Address() != next.ListenAddr() {
		_ = mgr.Stop()
		t.Fatalf("restarted address = %q", mgr.Address())
	}

	if err := mgr.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if mgr.Running() {
		t.Fatal("expected manager stopped")
	}
}

func TestManagedProcessMissingBinary(t *testing.T) {
	mgr := &Manager{}
	err := mgr.Apply(context.Background(), ManagedConfig{
		Path:  "hammail-missing-rigctld-binary",
		Model: 1,
		Port:  freeTCPPort(t),
	})
	if err == nil || !strings.Contains(err.Error(), "rigctld was not found") {
		t.Fatalf("err = %v", err)
	}
}

func TestLookPathFallbackDirs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fallback bin dirs are Unix install locations")
	}

	name := "hammail-lookpath-fallback-rigctld"
	dir := t.TempDir()
	prev := fallbackBinDirs
	fallbackBinDirs = []string{dir}
	t.Cleanup(func() { fallbackBinDirs = prev })
	t.Setenv("PATH", t.TempDir())

	if _, err := LookPath(name); err == nil {
		t.Fatal("expected missing binary to fail before a fallback file exists")
	}

	candidate := filepath.Join(dir, name)
	if err := os.WriteFile(candidate, []byte("not executable"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LookPath(name); err == nil {
		t.Fatal("expected a non-executable fallback file to be ignored")
	}

	if err := os.Chmod(candidate, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := LookPath(name)
	if err != nil {
		t.Fatalf("LookPath fallback: %v", err)
	}
	if got != candidate {
		t.Fatalf("LookPath = %q, want %q", got, candidate)
	}

	if _, err := LookPath(filepath.Join("missing", name)); err == nil {
		t.Fatal("a path with a separator should not search fallback dirs")
	}
}

func TestManagedProcessEarlyExit(t *testing.T) {
	t.Setenv("HAMMAIL_RIGCTLD_HELPER", "1")
	mgr := &Manager{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := mgr.Apply(ctx, ManagedConfig{
		Path:      os.Args[0],
		Model:     1,
		Port:      freeTCPPort(t),
		ExtraArgs: "--fail-early",
	})
	if err == nil {
		_ = mgr.Stop()
		t.Fatal("expected early exit error")
	}
	if !strings.Contains(err.Error(), "exited before listening") && !strings.Contains(err.Error(), "no such serial port") {
		t.Fatalf("err = %v", err)
	}
}

func TestApplyRestartsExitedRigctld(t *testing.T) {
	t.Setenv("HAMMAIL_RIGCTLD_HELPER", "1")
	mgr := &Manager{}
	t.Cleanup(func() { _ = mgr.Stop() })
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cfg := ManagedConfig{Path: os.Args[0], Model: 1, PTTMethod: "cat", Port: freeTCPPort(t)}
	if err := mgr.Apply(ctx, cfg); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	mgr.mu.Lock()
	proc := mgr.proc
	mgr.mu.Unlock()
	if proc == nil {
		t.Fatal("expected rigctld process")
	}
	_ = proc.Kill()
	if !proc.WaitExit(2 * time.Second) {
		t.Fatal("rigctld did not exit")
	}
	if mgr.Running() || mgr.Address() != "" {
		t.Fatal("exited rigctld must not look running")
	}
	if err := mgr.Apply(ctx, cfg); err != nil {
		t.Fatalf("Apply after exit: %v", err)
	}
	if !mgr.Running() {
		t.Fatal("Apply should restart an exited rigctld")
	}
}

func TestManagedProcessRequiresModel(t *testing.T) {
	mgr := &Manager{}
	if err := mgr.Apply(context.Background(), ManagedConfig{Path: os.Args[0]}); err == nil {
		t.Fatal("expected model error")
	}
}

func TestManagedDummyRigctldIfInstalled(t *testing.T) {
	if _, err := LookPath("rigctld"); err != nil {
		t.Skip("rigctld is not installed")
	}
	mgr := &Manager{}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cfg := ManagedConfig{
		Path:      "rigctld",
		Model:     1,
		PTTMethod: "cat",
		Port:      freeTCPPort(t),
	}
	if err := mgr.Apply(ctx, cfg); err != nil {
		t.Fatalf("Apply dummy rigctld: %v", err)
	}
	defer mgr.Stop()

	result, err := ProbeRigctld(ctx, mgr.Address())
	if err != nil {
		t.Fatalf("ProbeRigctld: %v", err)
	}
	if result.FrequencyHz <= 0 || result.Mode == "" {
		t.Fatalf("probe = %+v", result)
	}
}

func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}
