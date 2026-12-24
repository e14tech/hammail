package session

import (
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/e14tech/hammail/internal/audio"
	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/ionlink"
	"github.com/e14tech/hammail/internal/rig"
	"github.com/e14tech/hammail/internal/tnc"
)

const (
	DefaultIonLinkAddr      = ionlink.DefaultAddr
	DefaultIonLinkBandwidth = "2300"
)

// IonLinkDialer connects to a remote station through an IonLink TCP TNC
// (command port 8300, data port 8301 by default).
type IonLinkDialer struct {
	Addr        string
	MyCall      string
	Bandwidth   string
	Managed     bool
	BinaryPath  string
	InDev       string
	OutDev      string
	Flags       string
	Rig         rig.Controller
	DialHz      int64
	PTTMode     string
	XMLRPCURL   string
	RigctldAddr string
	OnLog       func(string)
	OnTelemetry func(ionlink.Telemetry)
	Decision    LaunchDecision
	Decided     bool

	mu      sync.Mutex
	client  *ionlink.Client
	proc    *tnc.Process
	conn    *ionlink.Conn
	started bool
	startID uint64
	halted  bool
}

// beforeIonLinkOnStarted is a test seam between launch and process storage.
var beforeIonLinkOnStarted func()

// Dial implements Dialer.
func (d *IonLinkDialer) Dial(ctx context.Context, req DialRequest) (net.Conn, error) {
	target := strings.ToUpper(strings.TrimSpace(req.TargetCall))
	if target == "" {
		return nil, fmt.Errorf("IonLink target callsign is required")
	}
	mycall := strings.ToUpper(strings.TrimSpace(req.MyCall))
	if mycall == "" {
		mycall = strings.ToUpper(strings.TrimSpace(d.MyCall))
	}
	if mycall == "" {
		return nil, fmt.Errorf("callsign is required")
	}

	addr := strings.TrimSpace(d.Addr)
	if addr == "" {
		addr = strings.TrimSpace(req.Address)
	}
	addr = ionlink.NormalizeAddr(addr)

	if err := d.qsy(ctx); err != nil {
		return nil, err
	}
	if err := d.startManaged(ctx, addr, mycall); err != nil {
		return nil, err
	}

	bw := parseIonLinkBandwidth(d.Bandwidth)
	d.logf("Opening IonLink TNC at %s (data port %s)", addr, ionlink.DataAddr(addr))

	conn, err := ionlink.DialSession(ctx, ionlink.DialOptions{
		Options: ionlink.Options{
			Addr:        addr,
			OnLog:       d.OnLog,
			OnTelemetry: d.OnTelemetry,
		},
		MyCall:     mycall,
		TargetCall: target,
		Bandwidth:  bw,
	})
	if err != nil {
		_ = d.stopManaged()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if !d.Managed {
			return nil, fmt.Errorf("ionlink is not listening on %s: %w", addr, err)
		}
		return nil, err
	}

	d.mu.Lock()
	d.conn = conn
	d.client = conn.Client()
	d.mu.Unlock()
	return &ionlinkSessionConn{Conn: conn, dialer: d}, nil
}

// Close releases a TNC or managed process left after a session.
func (d *IonLinkDialer) Close() error {
	d.mu.Lock()
	conn := d.conn
	client := d.client
	d.conn = nil
	d.client = nil
	d.mu.Unlock()
	var err error
	if conn != nil {
		err = conn.Close()
	} else if client != nil {
		err = client.Close()
	}
	if stopErr := d.stopManaged(); err == nil {
		err = stopErr
	}
	return err
}

func (d *IonLinkDialer) startManaged(ctx context.Context, addr, mycall string) error {
	decision := d.Decision
	if !d.Decided {
		var err error
		decision, err = DecideIonLinkLaunch(config.Config{IonLinkAddress: addr})
		if err != nil {
			return err
		}
	} else {
		now, err := DecideIonLinkLaunch(config.Config{IonLinkAddress: addr})
		if err != nil {
			return err
		}
		if now.Launch != decision.Launch || now.Reuse != decision.Reuse {
			return fmt.Errorf("IonLink port state changed before ionlink could start")
		}
	}
	if !decision.Launch {
		if decision.Summary != "" {
			d.logf("%s", decision.Summary)
		}
		d.Managed = false
		return nil
	}
	if d.PTTMode == "xmlrpc" {
		if err := CheckFlrigReachable(d.XMLRPCURL); err != nil {
			return err
		}
	}
	ready := tnc.LoopbackReadyAddr(addr, ionlink.DefaultCmdPort)
	port, err := tnc.PortFromAddr(addr, ionlink.DefaultCmdPort)
	if err != nil {
		return err
	}
	path, err := resolveIonLinkPath(d.BinaryPath, d.OnLog)
	if err != nil {
		return err
	}
	inDev, outDev := resolveIonLinkAudio(path, d.InDev, d.OutDev)
	flags := d.Flags
	if savedIonLinkPTTMode(flags) == "" {
		if d.PTTMode != "" {
			flags = strings.TrimSpace(flags + " --ptt-mode " + d.PTTMode)
		}
		if d.XMLRPCURL != "" && !strings.Contains(flags, "--xmlrpc-url") {
			flags = strings.TrimSpace(flags + " --xmlrpc-url " + d.XMLRPCURL)
		}
		if d.RigctldAddr != "" && !strings.Contains(flags, "--rigctld-addr") {
			flags = strings.TrimSpace(flags + " --rigctld-addr " + d.RigctldAddr)
		}
	}
	d.logf("Starting managed IonLink TNC %s", path)
	d.mu.Lock()
	d.startID++
	id := d.startID
	d.halted = false
	d.mu.Unlock()
	proc, err := tnc.Start(ctx, tnc.Spec{
		Name: "ionlink",
		Path: path,
		Args: tnc.IonLinkArgs(tnc.IonLinkConfig{
			Path:      path,
			Port:      port,
			Call:      mycall,
			Bandwidth: parseIonLinkBandwidth(d.Bandwidth),
			InDev:     inDev,
			OutDev:    outDev,
			Flags:     flags,
		}),
		ReadyAddr: ready,
		OnLog:     d.OnLog,
		OnStarted: func(proc *tnc.Process) {
			if beforeIonLinkOnStarted != nil {
				beforeIonLinkOnStarted()
			}
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.startID != id {
				return
			}
			d.proc = proc
			d.started = true
		},
	})
	if err != nil {
		d.clearProcIfExited()
		return err
	}
	d.mu.Lock()
	halted := d.halted || d.startID != id
	d.mu.Unlock()
	if halted {
		_ = proc.Stop()
		d.clearProcIfExited()
		return fmt.Errorf("ionlink start was stopped")
	}
	d.mu.Lock()
	if d.halted || d.startID != id {
		d.mu.Unlock()
		_ = proc.Stop()
		d.clearProcIfExited()
		return fmt.Errorf("ionlink start was stopped")
	}
	d.proc = proc
	d.started = true
	d.mu.Unlock()
	return nil
}

func (d *IonLinkDialer) clearProcIfExited() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.proc != nil && d.proc.Exited() {
		d.proc = nil
	}
}

// ProcessGone reports whether the ionlink process has exited or was never started.
func (d *IonLinkDialer) ProcessGone() bool {
	if d == nil {
		return true
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.proc == nil || d.proc.Exited()
}

// WaitExit waits up to wait for the ionlink process to exit.
func (d *IonLinkDialer) WaitExit(wait time.Duration) bool {
	if d == nil {
		return true
	}
	d.mu.Lock()
	proc := d.proc
	d.mu.Unlock()
	if proc == nil {
		return true
	}
	return proc.WaitExit(wait)
}

// KillProcess sends SIGKILL to a launched ionlink.
func (d *IonLinkDialer) KillProcess() error {
	if d == nil {
		return nil
	}
	d.mu.Lock()
	proc := d.proc
	d.mu.Unlock()
	if proc == nil {
		return nil
	}
	return proc.Kill()
}

// Started reports whether this dialer started ionlink, even after it stopped.
func (d *IonLinkDialer) Started() bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.started
}

// ResolveIonLinkBinary finds the ionlink executable HamMail would launch.
func ResolveIonLinkBinary(configured string) (string, error) {
	return resolveIonLinkPath(configured, nil)
}

// IonLinkSupportsRigctld reports whether this ionlink advertises --rigctld-addr.
func IonLinkSupportsRigctld(path string) bool {
	return tnc.SupportsFlag(path, "--rigctld-addr")
}

func resolveIonLinkPath(configured string, onLog func(string)) (string, error) {
	exe, _ := os.Executable()
	path, missing, err := tnc.DiscoverIonLinkPath(configured, exe)
	if missing != "" && onLog != nil && path != "" {
		onLog("Saved ionlink path " + missing + " was missing; using " + path)
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

func resolveIonLinkAudio(path, inDev, outDev string) (string, string) {
	cat := audio.List(audio.ListOptions{Modem: audio.ModemIonLink, Binary: path})
	inArg, err := audio.LaunchArg(inDev, cat.Capture, audio.ModemIonLink)
	if err != nil {
		inArg = strings.TrimSpace(inDev)
	}
	outArg, err := audio.LaunchArg(outDev, cat.Playback, audio.ModemIonLink)
	if err != nil {
		outArg = strings.TrimSpace(outDev)
	}
	return inArg, outArg
}

// Launched reports whether this dialer started the ionlink process.
func (d *IonLinkDialer) Launched() bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.proc != nil
}

func (d *IonLinkDialer) stopManaged() error {
	d.mu.Lock()
	d.halted = true
	proc := d.proc
	d.mu.Unlock()
	var err error
	if proc != nil {
		err = proc.Stop()
	}
	d.mu.Lock()
	if d.proc == proc && (err == nil || proc == nil || proc.Exited()) {
		d.proc = nil
	}
	d.mu.Unlock()
	return err
}

func (d *IonLinkDialer) qsy(ctx context.Context) error {
	if d.Rig == nil || d.DialHz <= 0 {
		return nil
	}
	d.logf("Setting rig frequency to %d Hz", d.DialHz)
	if err := d.Rig.SetFrequencyHz(ctx, d.DialHz); err != nil {
		return fmt.Errorf("rig QSY: %w", err)
	}
	return nil
}

func (d *IonLinkDialer) logf(format string, args ...any) {
	if d.OnLog != nil {
		d.OnLog(fmt.Sprintf(format, args...))
	}
}

func parseIonLinkBandwidth(s string) int {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.TrimSuffix(s, "hz")
	s = strings.TrimSpace(s)
	if s == "500" {
		return 500
	}
	if n, err := strconv.Atoi(s); err == nil && n == 500 {
		return 500
	}
	return 2300
}

// FormatTelemetry renders live IonLink status for the Session dialog.
func FormatTelemetry(tel ionlink.Telemetry) string {
	snr := "—"
	if tel.HasSNR {
		snr = fmt.Sprintf("%.1f dB", tel.SNR)
	}
	gear := "—"
	if tel.HasGear && tel.Gear != "" {
		gear = tel.Gear
	}
	ptt := "—"
	if tel.HasPTT {
		if tel.PTT {
			ptt = "ON"
		} else {
			ptt = "off"
		}
	}
	busy := "—"
	if tel.HasBusy {
		if tel.Busy {
			busy = "ON"
		} else {
			busy = "off"
		}
	}
	buf := "—"
	if tel.HasBuffer {
		buf = strconv.Itoa(tel.Buffer)
	}
	state := "—"
	if tel.Connected {
		state = "connected"
		if tel.Peer != "" {
			state += " " + tel.Peer
		}
	} else if tel.Disconnected {
		state = "disconnected"
	}
	return fmt.Sprintf("IonLink %s  SNR %s  Gear %s  PTT %s  Busy %s  Buffer %s", state, snr, gear, ptt, busy, buf)
}

type ionlinkSessionConn struct {
	*ionlink.Conn
	dialer *IonLinkDialer
	once   sync.Once
}

func (c *ionlinkSessionConn) Close() error {
	var err error
	c.once.Do(func() {
		if c.Conn != nil {
			err = c.Conn.Close()
		}
		if c.dialer != nil {
			c.dialer.mu.Lock()
			if c.dialer.conn == c.Conn {
				c.dialer.conn = nil
				c.dialer.client = nil
			}
			c.dialer.mu.Unlock()
			if stopErr := c.dialer.stopManaged(); err == nil {
				err = stopErr
			}
		}
	})
	return err
}

var _ Dialer = (*IonLinkDialer)(nil)
