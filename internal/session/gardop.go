package session

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/tnc"
)

// ManagedARDOP starts a local gardop process for an ARDOP session.
type ManagedARDOP struct {
	Enabled   bool
	Path      string
	Addr      string
	Call      string
	Grid      string
	Audio     string
	RXDevice  string
	TXDevice  string
	Rig       string
	RigAddr   string
	TXDelayMs int
	OnLog     func(string)

	mu   sync.Mutex
	proc *tnc.Process
}

// Start launches gardop when managed mode is enabled.
func (m *ManagedARDOP) Start(ctx context.Context) error {
	if m == nil || !m.Enabled {
		return nil
	}
	addr := strings.TrimSpace(m.Addr)
	if addr == "" {
		addr = DefaultARDOPAddr
	}
	addr = normalizeARDOPAddr(addr)
	port, err := tnc.PortFromAddr(addr, 8515)
	if err != nil {
		return err
	}
	path := strings.TrimSpace(m.Path)
	if path == "" {
		path = tnc.DefaultGardopPath
	}
	grid := strings.ToUpper(strings.TrimSpace(m.Grid))
	if grid == "" {
		grid = "AA00"
	}
	cfg := tnc.GardopConfig{
		Path:      path,
		Port:      port,
		Call:      m.Call,
		Grid:      grid,
		RXDevice:  m.RXDevice,
		TXDevice:  m.TXDevice,
		Audio:     m.Audio,
		Rig:       m.Rig,
		RigAddr:   m.RigAddr,
		TXDelayMs: m.TXDelayMs,
	}
	if m.OnLog != nil {
		m.OnLog(fmt.Sprintf("Starting managed gardop %s", path))
	}
	proc, err := tnc.Start(ctx, tnc.Spec{
		Name:      "gardop",
		Path:      path,
		Args:      tnc.GardopArgs(cfg),
		ReadyAddr: tnc.LoopbackReadyAddr(addr, port),
		OnLog:     m.OnLog,
	})
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.proc = proc
	m.mu.Unlock()
	return nil
}

// Stop shuts down a managed gardop process.
func (m *ManagedARDOP) Stop() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	proc := m.proc
	m.proc = nil
	m.mu.Unlock()
	if proc != nil {
		return proc.Stop()
	}
	return nil
}

// ManagedARDOPFromConfig builds a managed gardop launcher from settings.
func ManagedARDOPFromConfig(cfg config.Config, onLog func(string)) *ManagedARDOP {
	cfg = cfg.Normalize()
	return &ManagedARDOP{
		Enabled:   cfg.ManagedGardop(),
		Path:      cfg.GardopPath,
		Addr:      cfg.ARDOPAddress,
		Call:      cfg.Callsign,
		Grid:      cfg.GridSquare,
		Audio:     cfg.GardopAudio,
		RXDevice:  cfg.GardopRXDevice,
		TXDevice:  cfg.GardopTXDevice,
		Rig:       cfg.GardopRig,
		RigAddr:   cfg.GardopRigAddr,
		TXDelayMs: cfg.GardopTXDelayMs,
		OnLog:     onLog,
	}
}
