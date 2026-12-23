package session

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/e14tech/hammail/internal/rig"
)

const (
	pttKeyTimeout     = 2 * time.Second
	pttUnkeyTimeout   = 700 * time.Millisecond
	pttCloseWait      = 2 * time.Second
	pttFinalTries     = 3
	pttFinalBudget    = 3 * time.Second
	stuckTransmitWarn = "The radio may still be transmitting."
)

// pttGate serializes HamMail rig keying. After close starts, key-ups are
// refused and unkeys still run. A key-up that finishes after close is
// followed by an unkey.
type pttGate struct {
	rig     rig.Controller
	session context.Context
	logf    func(string)

	mu       sync.Mutex
	closing  bool
	inFlight int
	closed   chan struct{}
}

// NewFinalUnkeyGate builds a gate used only for the teardown unkey.
func NewFinalUnkeyGate(controller rig.Controller, logf func(string)) *pttGate {
	return newPTTGate(context.Background(), controller, logf)
}

func newPTTGate(session context.Context, controller rig.Controller, logf func(string)) *pttGate {
	if session == nil {
		session = context.Background()
	}
	return &pttGate{
		rig:     controller,
		session: session,
		logf:    logf,
		closed:  make(chan struct{}),
	}
}

func (g *pttGate) SetPTT(on bool) error {
	if g == nil || g.rig == nil {
		return nil
	}
	g.mu.Lock()
	if on && g.closing {
		g.mu.Unlock()
		return nil
	}
	g.inFlight++
	g.mu.Unlock()

	err := g.apply(on)

	g.mu.Lock()
	g.inFlight--
	closing := g.closing
	if g.inFlight == 0 && closing {
		select {
		case <-g.closed:
		default:
			close(g.closed)
		}
	}
	g.mu.Unlock()

	if on && closing {
		_ = g.unkeyOnce(pttUnkeyTimeout)
	}
	return err
}

func (g *pttGate) apply(on bool) error {
	var (
		ctx    context.Context
		cancel context.CancelFunc
	)
	if on {
		ctx, cancel = context.WithTimeout(g.session, pttKeyTimeout)
	} else {
		ctx, cancel = context.WithTimeout(context.Background(), pttUnkeyTimeout)
	}
	defer cancel()
	err := g.rig.SetPTT(ctx, on)
	if err != nil {
		g.log("Rig PTT %s failed: %v", pttWord(on), err)
	}
	return err
}

func (g *pttGate) BeginClose() {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.closing = true
	idle := g.inFlight == 0
	g.mu.Unlock()
	if idle {
		select {
		case <-g.closed:
		default:
			close(g.closed)
		}
	}
}

// FinalUnkey drops PTT after the modem has stopped. It uses a fresh context
// and up to three short tries inside one overall time bound.
func (g *pttGate) FinalUnkey() error {
	if g == nil || g.rig == nil {
		return nil
	}
	g.BeginClose()
	select {
	case <-g.closed:
	case <-time.After(pttCloseWait):
		g.log("Timed out waiting for an in-flight PTT change before the final unkey")
	}
	deadline := time.Now().Add(pttFinalBudget)
	var err error
	for try := 1; try <= pttFinalTries; try++ {
		remain := time.Until(deadline)
		if remain <= 0 {
			break
		}
		timeout := pttUnkeyTimeout
		if remain < timeout {
			timeout = remain
		}
		err = g.unkeyOnce(timeout)
		if err == nil {
			return nil
		}
		if try < pttFinalTries {
			g.log("Final unkey try %d failed, retrying", try)
		}
	}
	if err == nil {
		err = fmt.Errorf("final unkey timed out")
	}
	g.log("Final unkey failed; the radio may still be transmitting: %v", err)
	return err
}

// UnkeyOff drops PTT without ever keying up. Used when a launched gardop
// reports FAULT audio transmit after a key-up that may have reached the radio.
func (g *pttGate) UnkeyOff() error {
	if g == nil || g.rig == nil {
		return nil
	}
	return g.unkeyOnce(pttUnkeyTimeout)
}

func (g *pttGate) unkeyOnce(timeout time.Duration) error {
	if timeout <= 0 {
		timeout = pttUnkeyTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	err := g.rig.SetPTT(ctx, false)
	if err != nil {
		g.log("Rig unkey failed: %v", err)
	}
	return err
}

func (g *pttGate) log(format string, args ...any) {
	if g != nil && g.logf != nil {
		g.logf(fmt.Sprintf(format, args...))
	}
}

// StuckTransmitWarning is the session-log and UI text after a failed final unkey.
func StuckTransmitWarning() string {
	return stuckTransmitWarn
}

func pttWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
