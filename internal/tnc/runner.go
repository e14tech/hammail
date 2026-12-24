package tnc

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

const stopConfirmWait = 2 * time.Second

// StartError reports a managed TNC start failure and whether the process ran.
type StartError struct {
	Started bool
	Err     error
}

func (e *StartError) Error() string {
	if e == nil || e.Err == nil {
		return "tnc start failed"
	}
	return e.Err.Error()
}

func (e *StartError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ProcessWasStarted reports whether Start launched the process before failing.
func ProcessWasStarted(err error) bool {
	var startErr *StartError
	return errors.As(err, &startErr) && startErr.Started
}

const (
	defaultReadyTimeout = 8 * time.Second
	defaultStopTimeout  = 5 * time.Second
)

// Spec describes a managed TNC process.
type Spec struct {
	Name         string
	Path         string
	Args         []string
	ReadyAddr    string
	ReadyTimeout time.Duration
	StopTimeout  time.Duration
	OnLog        func(string)
	OnStdoutLine func(string)
	OnStarted    func(*Process)
}

// Test hooks. Production leaves these nil.
var (
	stopHook   func(*Process) error
	killHook   func(*Process) error
	exitedHook func(*Process) bool
)

// SetProcessHooksForTest replaces stop, kill, and exit checks. Nil restores them.
func SetProcessHooksForTest(stop func(*Process) error, kill func(*Process) error, exited func(*Process) bool) {
	stopHook = stop
	killHook = kill
	exitedHook = exited
}

// Process is a running managed TNC.
type Process struct {
	spec Spec
	cmd  *exec.Cmd

	mu       sync.Mutex
	logMu    sync.Mutex
	stderr   []string
	exited   chan struct{}
	exitErr  error
	stopped  bool
	stopDone chan struct{}
	stopErr  error
}

// Start launches the TNC, captures stderr, and waits until ReadyAddr accepts TCP.
func Start(ctx context.Context, spec Spec) (*Process, error) {
	spec = spec.normalized()
	if spec.Path == "" {
		return nil, &StartError{Err: fmt.Errorf("%s binary path is empty", spec.Name)}
	}
	if spec.ReadyAddr == "" {
		return nil, &StartError{Err: fmt.Errorf("%s ready address is empty", spec.Name)}
	}

	cmd := exec.Command(spec.Path, spec.Args...)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, &StartError{Err: fmt.Errorf("start %s: %w", spec.Name, err)}
	}
	var stdout io.ReadCloser
	if spec.OnStdoutLine != nil {
		stdout, err = cmd.StdoutPipe()
		if err != nil {
			return nil, &StartError{Err: fmt.Errorf("start %s: %w", spec.Name, err)}
		}
	} else {
		cmd.Stdout = io.Discard
	}
	if err := cmd.Start(); err != nil {
		return nil, &StartError{Err: fmt.Errorf("start %s (%s): %w", spec.Name, spec.Path, err)}
	}

	p := &Process{
		spec:     spec,
		cmd:      cmd,
		exited:   make(chan struct{}),
		stopDone: make(chan struct{}),
	}
	go p.captureStderr(stderr)
	if stdout != nil {
		go p.captureStdout(stdout)
	}
	go p.wait()

	p.logf("Started %s pid %d: %s %s", spec.Name, cmd.Process.Pid, spec.Path, strings.Join(spec.Args, " "))
	if spec.OnStarted != nil {
		spec.OnStarted(p)
	}

	if err := p.waitReady(ctx); err != nil {
		stopErr := p.Stop()
		if stopErr != nil {
			err = errors.Join(err, stopErr)
		}
		return nil, &StartError{Started: true, Err: err}
	}
	p.logf("%s is listening on %s", spec.Name, spec.ReadyAddr)
	return p, nil
}

func (s Spec) normalized() Spec {
	s.Name = strings.TrimSpace(s.Name)
	if s.Name == "" {
		s.Name = "tnc"
	}
	s.Path = strings.TrimSpace(s.Path)
	s.ReadyAddr = strings.TrimSpace(s.ReadyAddr)
	if s.ReadyTimeout <= 0 {
		s.ReadyTimeout = defaultReadyTimeout
	}
	if s.StopTimeout <= 0 {
		s.StopTimeout = defaultStopTimeout
	}
	return s
}

func (p *Process) waitReady(ctx context.Context) error {
	deadline := time.Now().Add(p.spec.ReadyTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	var last error
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-p.exited:
			return fmt.Errorf("%s exited before listening on %s: %v%s", p.spec.Name, p.spec.ReadyAddr, p.exitErr, p.stderrSuffix())
		default:
		}
		conn, err := net.DialTimeout("tcp", p.spec.ReadyAddr, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			timer := time.NewTimer(150 * time.Millisecond)
			select {
			case <-p.exited:
				timer.Stop()
				return fmt.Errorf("%s exited before listening on %s: %v%s", p.spec.Name, p.spec.ReadyAddr, p.exitErr, p.stderrSuffix())
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
				return nil
			}
		}
		last = err
		time.Sleep(50 * time.Millisecond)
	}
	if last == nil {
		last = fmt.Errorf("timeout")
	}
	return fmt.Errorf("%s did not listen on %s: %v%s", p.spec.Name, p.spec.ReadyAddr, last, p.stderrSuffix())
}

func (p *Process) captureStderr(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		p.mu.Lock()
		p.stderr = append(p.stderr, line)
		if len(p.stderr) > 200 {
			p.stderr = p.stderr[len(p.stderr)-200:]
		}
		p.mu.Unlock()
		p.logf("%s: %s", p.spec.Name, line)
	}
}

func (p *Process) captureStdout(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		if p.spec.OnStdoutLine != nil {
			p.spec.OnStdoutLine(sc.Text())
		}
	}
}

func (p *Process) wait() {
	err := p.cmd.Wait()
	p.mu.Lock()
	p.exitErr = err
	p.mu.Unlock()
	close(p.exited)
}

// Stderr returns captured stderr lines.
func (p *Process) Stderr() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]string, len(p.stderr))
	copy(out, p.stderr)
	return out
}

// Stop sends SIGTERM, then SIGKILL if the process does not exit.
func (p *Process) Stop() error {
	if p != nil && p.Exited() {
		return nil
	}
	if stopHook != nil {
		return stopHook(p)
	}
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return nil
	}
	p.mu.Lock()
	first := !p.stopped
	p.stopped = true
	p.mu.Unlock()

	if first {
		err := p.stopOnce()
		p.mu.Lock()
		p.stopErr = err
		p.mu.Unlock()
		close(p.stopDone)
		return err
	}
	<-p.stopDone
	if p.Exited() {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stopErr
}

// WaitExit waits up to d for the process to exit.
func (p *Process) WaitExit(d time.Duration) bool {
	if p == nil || p.Exited() {
		return true
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-p.exited:
		return true
	case <-timer.C:
		return p.Exited()
	}
}

func (p *Process) stopOnce() error {
	select {
	case <-p.exited:
		return nil
	default:
	}

	p.logf("Stopping %s pid %d", p.spec.Name, p.cmd.Process.Pid)
	_ = p.cmd.Process.Signal(syscall.SIGTERM)

	timer := time.NewTimer(p.spec.StopTimeout)
	defer timer.Stop()
	select {
	case <-p.exited:
		return nil
	case <-timer.C:
		_ = p.cmd.Process.Kill()
	}
	select {
	case <-p.exited:
		return nil
	case <-time.After(stopConfirmWait):
		return fmt.Errorf("%s exit was not confirmed", p.spec.Name)
	}
}

// Kill sends SIGKILL. The caller still waits for a confirmed exit.
func (p *Process) Kill() error {
	if killHook != nil {
		return killHook(p)
	}
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return nil
	}
	return p.cmd.Process.Kill()
}

// Exited reports whether the process has been reaped.
func (p *Process) Exited() bool {
	if exitedHook != nil {
		return exitedHook(p)
	}
	if p == nil {
		return true
	}
	select {
	case <-p.exited:
		return true
	default:
		return false
	}
}

func (p *Process) stderrSuffix() string {
	lines := p.Stderr()
	if len(lines) == 0 {
		return ""
	}
	if len(lines) > 8 {
		lines = lines[len(lines)-8:]
	}
	return "; stderr: " + strings.Join(lines, " | ")
}

func (p *Process) logf(format string, args ...any) {
	if p.spec.OnLog == nil {
		return
	}
	p.logMu.Lock()
	defer p.logMu.Unlock()
	p.spec.OnLog(fmt.Sprintf(format, args...))
}

// LookPath reports whether the named binary can be resolved.
func LookPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("binary path is empty")
	}
	if strings.Contains(path, string(os.PathSeparator)) {
		if _, err := os.Stat(path); err != nil {
			return "", err
		}
		return path, nil
	}
	return exec.LookPath(path)
}
