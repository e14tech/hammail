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
	pttUnkeyTimeout   = 2 * time.Second
	pttCloseWait      = 2 * time.Second
	pttFinalTries     = 3
	pttFinalTry       = 1500 * time.Millisecond
	pttFinalBudget    = 4500 * time.Millisecond
	stuckTransmitWarn = "The radio may still be transmitting. Check the radio and turn it off if needed."
)

// pttGate serializes HamMail rig keying. After close starts, key-ups are
// refused and unkeys still run. A key-up that finishes after close is
// followed by an unkey.
type pttGate struct {
	rig     rig.Controller
	session context.Context
	logf    func(string)

	mu        sync.Mutex
	closing   bool
	inFlight  int
	closed    chan struct{}
	closeOnce sync.Once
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
		g.signalClosedLocked()
	}
	g.mu.Unlock()

	if on && closing {
		_ = g.unkeyWithRetry()
	}
	return err
}

func (g *pttGate) signalClosedLocked() {
	g.closeOnce.Do(func() { close(g.closed) })
}

func (g *pttGate) apply(on bool) error {
	if !on {
		return g.unkeyWithRetry()
	}
	ctx, cancel := context.WithTimeout(g.session, pttKeyTimeout)
	defer cancel()
	err := g.rig.SetPTT(ctx, true)
	if err != nil {
		g.log("Rig PTT on failed: %v", err)
	}
	return err
}

func (g *pttGate) BeginClose() {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.closing = true
	if g.inFlight == 0 {
		g.signalClosedLocked()
	}
	g.mu.Unlock()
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
		timeout := pttFinalTry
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
	return g.unkeyWithRetry()
}

func (g *pttGate) unkeyWithRetry() error {
	err := g.unkeyOnce(pttUnkeyTimeout)
	if err == nil {
		return nil
	}
	g.log("Unkey failed, retrying once")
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
