package rig

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/e14tech/hammail/internal/tnc"
)

// Manager supervises a local Hamlib rigctld process.
type Manager struct {
	OnLog func(string)

	mu      sync.Mutex
	proc    *tnc.Process
	cfg     ManagedConfig
	active  bool
	startID uint64
	halted  bool
}

// Apply starts or restarts managed rigctld for cfg. A matching running
// process is left in place.
func (m *Manager) Apply(ctx context.Context, cfg ManagedConfig) error {
	if m == nil {
		return fmt.Errorf("rig manager is nil")
	}
	cfg = cfg.normalized()
	if cfg.Model <= 0 {
		return fmt.Errorf("managed Hamlib requires a rig model ID")
	}

	m.mu.Lock()
	same := m.active && m.proc != nil && !m.proc.Exited() && managedConfigEqual(m.cfg, cfg)
	m.mu.Unlock()
	if same {
		return nil
	}

	if err := m.Stop(); err != nil {
		return err
	}

	path, err := LookPath(cfg.Path)
	if err != nil {
		return missingRigctldError(cfg.Path, err)
	}
	args := RigctldArgs(cfg)
	ready := cfg.ListenAddr()
	m.logf("Starting managed rigctld %s %s", path, strings.Join(args, " "))
	m.mu.Lock()
	m.startID++
	id := m.startID
	m.halted = false
	m.mu.Unlock()
	proc, err := tnc.Start(ctx, tnc.Spec{
		Name:      "rigctld",
		Path:      path,
		Args:      args,
		ReadyAddr: ready,
		OnLog:     m.OnLog,
		OnStarted: func(proc *tnc.Process) {
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.startID != id {
				return
			}
			m.proc = proc
			m.cfg = cfg
			m.active = true
		},
	})
	if err != nil {
		m.clearProcIfExited()
		return err
	}

	m.mu.Lock()
	halted := m.halted || m.startID != id
	m.mu.Unlock()
	if halted {
		_ = proc.Stop()
		m.clearProcIfExited()
		return fmt.Errorf("rigctld start was stopped")
	}
	m.mu.Lock()
	if m.halted || m.startID != id {
		m.mu.Unlock()
		_ = proc.Stop()
		m.clearProcIfExited()
		return fmt.Errorf("rigctld start was stopped")
	}
	m.proc = proc
	m.cfg = cfg
	m.active = true
	m.mu.Unlock()
	m.logf("Managed rigctld is listening on %s", ready)
	return nil
}

func (m *Manager) clearProcIfExited() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc != nil && m.proc.Exited() {
		m.proc = nil
		m.active = false
		m.cfg = ManagedConfig{}
	}
}

// Stop shuts down a managed rigctld process.
func (m *Manager) Stop() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	m.halted = true
	proc := m.proc
	m.mu.Unlock()
	var err error
	if proc != nil {
		err = proc.Stop()
	}
	m.mu.Lock()
	if m.proc == proc && (err == nil || proc == nil || proc.Exited()) {
		m.proc = nil
		m.active = false
		m.cfg = ManagedConfig{}
	}
	m.mu.Unlock()
	return err
}

// Running reports whether a managed rigctld process is active.
func (m *Manager) Running() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active && m.proc != nil && !m.proc.Exited()
}

// Address returns the loopback address of the managed daemon, if running.
func (m *Manager) Address() string {
	if m == nil {
		return ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.active || m.proc == nil || m.proc.Exited() {
		return ""
	}
	return m.cfg.ListenAddr()
}

// fallbackBinDirs are common Unix install locations that GUI launches on
// macOS and FreeBSD often omit from PATH.
var fallbackBinDirs = []string{
	"/opt/homebrew/bin",
	"/usr/local/bin",
	"/opt/local/bin",
	"/usr/bin",
}

// LookPath reports whether the named rigctld binary can be resolved.
func LookPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		path = DefaultRigctldPath
	}
	if strings.Contains(path, string(os.PathSeparator)) {
		if _, err := os.Stat(path); err != nil {
			return "", err
		}
		return path, nil
	}
	found, err := exec.LookPath(path)
	if err == nil {
		return found, nil
	}
	if resolved, ok := lookFallback(path); ok {
		return resolved, nil
	}
	return "", err
}

func lookFallback(name string) (string, bool) {
	for _, dir := range fallbackBinDirs {
		candidate := filepath.Join(dir, name)
		if isExecutableFile(candidate) {
			return candidate, true
		}
	}
	return "", false
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}

func missingRigctldError(path string, err error) error {
	path = strings.TrimSpace(path)
	if path == "" {
		path = DefaultRigctldPath
	}
	return fmt.Errorf("rigctld was not found (%s). Install Hamlib and ensure rigctld is on PATH, or set the binary path in Settings: %w", path, err)
}

func managedConfigEqual(a, b ManagedConfig) bool {
	a = a.normalized()
	b = b.normalized()
	return a.Path == b.Path &&
		a.Model == b.Model &&
		a.Device == b.Device &&
		serialBaud(a.Baud) == serialBaud(b.Baud) &&
		a.PTTMethod == b.PTTMethod &&
		a.PTTPort == b.PTTPort &&
		a.Port == b.Port &&
		a.ExtraArgs == b.ExtraArgs
}

func (m *Manager) logf(format string, args ...any) {
	if m == nil || m.OnLog == nil {
		return
	}
	m.OnLog(fmt.Sprintf(format, args...))
}
