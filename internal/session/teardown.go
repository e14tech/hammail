package session

import (
	"errors"
	"fmt"

	"github.com/e14tech/hammail/internal/rig"
)

// ErrExitUnconfirmed means the modem process exit could not be confirmed.
var ErrExitUnconfirmed = errors.New("modem exit was not confirmed")

// StopARDOPModem closes the TNC and stops a launched gardop. It does not unkey.
func StopARDOPModem(dialer *ARDOPDialer, managed *ManagedARDOP) error {
	if dialer != nil {
		dialer.BeginClose()
		_ = dialer.Close()
	}
	if managed != nil {
		return managed.Stop()
	}
	return nil
}

// FinishARDOPSession stops the modem, then unkeys when rig PTT was in use.
// Launched stays true after Stop, so a close that already stopped the modem
// still unkeys here. An unconfirmed exit is reported after the unkey.
func FinishARDOPSession(need bool, dialer *ARDOPDialer, managed *ManagedARDOP) error {
	unkeyErr, exitErr := FinishARDOPSessionParts(need, dialer, managed)
	return errors.Join(unkeyErr, exitErr)
}

// FinishARDOPSessionParts returns the unkey error and the exit error separately.
func FinishARDOPSessionParts(need bool, dialer *ARDOPDialer, managed *ManagedARDOP) (error, error) {
	launched := managed != nil && managed.Launched()
	stopErr := StopARDOPModem(dialer, managed)
	exitErr := confirmGardopExit(managed, launched, stopErr)
	var unkeyErr error
	if need && dialer != nil {
		unkeyErr = dialer.FinalUnkey()
	}
	return unkeyErr, exitErr
}

func confirmGardopExit(managed *ManagedARDOP, launched bool, stopErr error) error {
	if managed == nil || !launched {
		return nil
	}
	if stopErr == nil && managed.ProcessGone() {
		return nil
	}
	_ = managed.KillProcess()
	stopErr = managed.Stop()
	if stopErr == nil && managed.ProcessGone() {
		return nil
	}
	if stopErr != nil {
		return fmt.Errorf("%w: %v", ErrExitUnconfirmed, stopErr)
	}
	return ErrExitUnconfirmed
}

// FinishIonLinkSession stops IonLink, then unkeys when this session launched it with rig keying.
func FinishIonLinkSession(need bool, dialer *IonLinkDialer, controller rig.Controller, logf func(string)) error {
	unkeyErr, exitErr := FinishIonLinkSessionParts(need, dialer, controller, logf)
	return errors.Join(unkeyErr, exitErr)
}

// FinishIonLinkSessionParts returns the unkey error and the exit error separately.
func FinishIonLinkSessionParts(need bool, dialer *IonLinkDialer, controller rig.Controller, logf func(string)) (error, error) {
	var stopErr error
	if dialer != nil {
		stopErr = dialer.Close()
	}
	exitErr := confirmIonLinkExit(dialer, stopErr)
	var unkeyErr error
	if need && controller != nil {
		unkeyErr = NewFinalUnkeyGate(controller, logf).FinalUnkey()
	}
	return unkeyErr, exitErr
}

func confirmIonLinkExit(dialer *IonLinkDialer, stopErr error) error {
	if dialer == nil || !dialer.Started() {
		return nil
	}
	if stopErr == nil && dialer.ProcessGone() {
		return nil
	}
	_ = dialer.KillProcess()
	stopErr = dialer.Close()
	if stopErr == nil && dialer.ProcessGone() {
		return nil
	}
	if stopErr != nil {
		return fmt.Errorf("%w: %v", ErrExitUnconfirmed, stopErr)
	}
	return ErrExitUnconfirmed
}
