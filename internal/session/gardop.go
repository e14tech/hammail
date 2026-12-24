package session

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/e14tech/hammail/internal/audio"
	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/telemetry"
	"github.com/e14tech/hammail/internal/tnc"
)

// ManagedARDOP starts a local gardop process for an ARDOP session.
type ManagedARDOP struct {
	Enabled    bool
	Managed    bool
	Decision   LaunchDecision
	Decided    bool
	Path       string
	Addr       string
	Call       string
	Grid       string
	Audio      string
	RXDevice   string
	TXDevice   string
	Rig        string
	RigAddr    string
	TXDelayMs  int
	StatusAddr string
	OnLog      func(string)
	OnEvent    func(telemetry.Event)

	mu       sync.Mutex
	proc     *tnc.Process
	cancel   context.CancelFunc
	tcpSeen  bool
	launched bool
	startID  uint64
	halted   bool
}

// beforeGardopOnStarted is a test seam between launch and process storage.
var beforeGardopOnStarted func()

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
	decision := m.Decision
	if !m.Decided {
		var err error
		decision, err = DecideGardopLaunch(config.Config{ARDOPAddress: addr, GardopManaged: config.BoolPtr(m.Managed)})
		if err != nil {
			return err
		}
	} else {
		now, err := DecideGardopLaunch(config.Config{ARDOPAddress: addr, GardopManaged: config.BoolPtr(m.Managed)})
		if err != nil {
			return err
		}
		if now.Launch != decision.Launch || now.Reuse != decision.Reuse {
			return fmt.Errorf("ARDOP port state changed before gardop could start")
		}
	}
	if !decision.Launch {
		if m.OnLog != nil && decision.Summary != "" {
			m.OnLog(decision.Summary)
		}
		return nil
	}
	if m.Rig == tnc.GardopRigFlrig {
		if err := CheckFlrigReachable(m.RigAddr); err != nil {
			return err
		}
	}
	port, err := tnc.PortFromAddr(addr, 8515)
	if err != nil {
		return err
	}
	path, err := resolveGardopPath(m.Path, m.OnLog)
	if err != nil {
		return err
	}
	grid := strings.ToUpper(strings.TrimSpace(m.Grid))
	if grid == "" {
		grid = "AA00"
	}

	statusJSON := tnc.SupportsFlag(path, "--status-json")
	statusAddr := strings.TrimSpace(m.StatusAddr)
	passStatusAddr := statusAddr != "" && tnc.SupportsFlag(path, "--status-addr")
	fftHz := 0.0
	if (statusJSON || passStatusAddr) && tnc.SupportsFlag(path, "--fft-hz") {
		fftHz = tnc.DefaultGardopFFTHz
	}
	rxDevice, txDevice := resolveGardopAudio(path, m.RXDevice, m.TXDevice)
	cfg := tnc.GardopConfig{
		Path:       path,
		Port:       port,
		Call:       m.Call,
		Grid:       grid,
		RXDevice:   rxDevice,
		TXDevice:   txDevice,
		Audio:      m.Audio,
		Rig:        m.Rig,
		RigAddr:    m.RigAddr,
		TXDelayMs:  m.TXDelayMs,
		StatusJSON: statusJSON,
		StatusAddr: "",
		FFTHz:      fftHz,
	}
	if passStatusAddr {
		cfg.StatusAddr = statusAddr
	}
	if m.OnLog != nil {
		m.OnLog(fmt.Sprintf("Starting managed gardop %s", path))
		if !statusJSON {
			m.OnLog("gardop does not advertise --status-json; continuing without stdout telemetry")
		}
		if statusAddr != "" && !passStatusAddr {
			m.OnLog("gardop does not advertise --status-addr; HamMail will still try the configured telemetry endpoint")
		}
	}

	stdoutHandler := m.OnEvent
	useStdout := stdoutHandler != nil && statusAddr == ""
	m.mu.Lock()
	m.startID++
	id := m.startID
	m.halted = false
	m.mu.Unlock()
	spec := tnc.Spec{
		Name:      "gardop",
		Path:      path,
		Args:      tnc.GardopArgs(cfg),
		ReadyAddr: tnc.LoopbackReadyAddr(addr, port),
		OnLog:     m.OnLog,
		OnStarted: func(proc *tnc.Process) {
			if beforeGardopOnStarted != nil {
				beforeGardopOnStarted()
			}
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.startID != id {
				return
			}
			m.proc = proc
			m.launched = true
		},
	}
	if useStdout || stdoutHandler != nil {
		spec.OnStdoutLine = func(line string) {
			if stdoutHandler == nil {
				return
			}
			// Prefer the TCP NDJSON endpoint when configured, but still accept
			// stdout JSON if the TCP reader has not produced events yet.
			if statusAddr != "" && m.tcpLive() {
				return
			}
			ev, parseErr := telemetry.ParseLine(line)
			if parseErr != nil || ev == nil {
				return
			}
			stdoutHandler(*ev)
		}
	}
	proc, err := tnc.Start(ctx, spec)
	if err != nil {
		m.clearProcIfExited()
		if m.Rig != "" && m.Rig != tnc.GardopRigNone {
			return fmt.Errorf("gardop could not start or could not reach rig control at %s: %w", m.RigAddr, err)
		}
		return err
	}

	m.mu.Lock()
	halted := m.halted || m.startID != id
	m.mu.Unlock()
	if halted {
		_ = proc.Stop()
		m.clearProcIfExited()
		return fmt.Errorf("gardop start was stopped")
	}

	telCtx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	if m.halted || m.startID != id {
		m.mu.Unlock()
		cancel()
		_ = proc.Stop()
		m.clearProcIfExited()
		return fmt.Errorf("gardop start was stopped")
	}
	m.proc = proc
	m.cancel = cancel
	m.launched = true
	m.mu.Unlock()

	if statusAddr != "" && m.OnEvent != nil {
		go m.readStatusTCP(telCtx, statusAddr)
	}
	return nil
}

func (m *ManagedARDOP) readStatusTCP(ctx context.Context, addr string) {
	err := telemetry.DialTCP(ctx, addr, func(ev telemetry.Event) {
		m.mu.Lock()
		m.tcpSeen = true
		m.mu.Unlock()
		if m.OnEvent != nil {
			m.OnEvent(ev)
		}
	})
	if err != nil && ctx.Err() == nil && m.OnLog != nil {
		m.OnLog("TNC telemetry TCP: " + err.Error())
	}
}

// Stop shuts down a managed gardop process.
func (m *ManagedARDOP) Stop() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	m.halted = true
	proc := m.proc
	cancel := m.cancel
	m.cancel = nil
	m.tcpSeen = false
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	var err error
	if proc != nil {
		err = proc.Stop()
	}
	m.mu.Lock()
	if m.proc == proc && (err == nil || proc == nil || proc.Exited()) {
		m.proc = nil
	}
	m.mu.Unlock()
	return err
}

func (m *ManagedARDOP) clearProcIfExited() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.proc != nil && m.proc.Exited() {
		m.proc = nil
	}
}

// ManagedARDOPFromConfig builds a managed gardop launcher from settings.
func ManagedARDOPFromConfig(cfg config.Config, onLog func(string)) *ManagedARDOP {
	cfg = cfg.Normalize()
	return &ManagedARDOP{
		Enabled:    true,
		Managed:    cfg.ManagedGardop(),
		Path:       cfg.GardopPath,
		Addr:       cfg.ARDOPAddress,
		Call:       cfg.Callsign,
		Grid:       cfg.GridSquare,
		Audio:      cfg.GardopAudio,
		RXDevice:   cfg.GardopRXDevice,
		TXDevice:   cfg.GardopTXDevice,
		Rig:        tnc.GardopRigNone,
		RigAddr:    "",
		TXDelayMs:  cfg.GardopTXDelayMs,
		StatusAddr: cfg.GardopStatusAddr,
		OnLog:      onLog,
	}
}

// ProcessGone reports whether the gardop process has exited or was never started.
func (m *ManagedARDOP) ProcessGone() bool {
	if m == nil {
		return true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.proc == nil || m.proc.Exited()
}

// WaitExit waits up to d for the gardop process to exit.
func (m *ManagedARDOP) WaitExit(d time.Duration) bool {
	if m == nil {
		return true
	}
	m.mu.Lock()
	proc := m.proc
	m.mu.Unlock()
	if proc == nil {
		return true
	}
	return proc.WaitExit(d)
}

// KillProcess sends SIGKILL to a launched gardop.
func (m *ManagedARDOP) KillProcess() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	proc := m.proc
	m.mu.Unlock()
	if proc == nil {
		return nil
	}
	return proc.Kill()
}

// Launched reports whether this session started the gardop process.
func (m *ManagedARDOP) Launched() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.launched
}

func (m *ManagedARDOP) tcpLive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tcpSeen
}

func resolveGardopAudio(path, rx, tx string) (string, string) {
	cat := audio.List(audio.ListOptions{Modem: audio.ModemGardop, Binary: path})
	rxArg, err := audio.LaunchArg(rx, cat.Capture, audio.ModemGardop)
	if err != nil {
		rxArg = strings.TrimSpace(rx)
	}
	txArg, err := audio.LaunchArg(tx, cat.Playback, audio.ModemGardop)
	if err != nil {
		txArg = strings.TrimSpace(tx)
	}
	return rxArg, txArg
}

func resolveGardopPath(configured string, onLog func(string)) (string, error) {
	exe, _ := os.Executable()
	path, missing, err := tnc.DiscoverGardopPath(configured, exe)
	if missing != "" && onLog != nil && path != "" {
		onLog("Saved gardop path " + missing + " was missing; using " + path)
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

// StartStatusTCP reads NDJSON telemetry from a configured endpoint.
func StartStatusTCP(ctx context.Context, addr string, onEvent func(telemetry.Event), onLog func(string)) context.CancelFunc {
	addr = strings.TrimSpace(addr)
	if addr == "" || onEvent == nil {
		return func() {}
	}
	telCtx, cancel := context.WithCancel(ctx)
	go func() {
		err := telemetry.DialTCP(telCtx, addr, onEvent)
		if err != nil && telCtx.Err() == nil && onLog != nil {
			onLog("TNC telemetry TCP: " + err.Error())
		}
	}()
	return cancel
}
