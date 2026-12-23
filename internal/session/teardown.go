package session

import "github.com/e14tech/hammail/internal/rig"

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
// still unkeys here.
func FinishARDOPSession(need bool, dialer *ARDOPDialer, managed *ManagedARDOP) error {
	launched := managed != nil && managed.Launched()
	_ = StopARDOPModem(dialer, managed)
	if !need || dialer == nil {
		return nil
	}
	if managed != nil && launched && !managed.ProcessGone() {
		_ = managed.KillProcess()
		_ = managed.Stop()
	}
	return dialer.FinalUnkey()
}

// FinishIonLinkSession stops IonLink, then unkeys when this session launched it with rig keying.
func FinishIonLinkSession(need bool, dialer *IonLinkDialer, controller rig.Controller, logf func(string)) error {
	if dialer != nil {
		_ = dialer.Close()
		if dialer.Started() && !dialer.ProcessGone() {
			_ = dialer.KillProcess()
			_ = dialer.Close()
		}
	}
	if !need || controller == nil {
		return nil
	}
	return NewFinalUnkeyGate(controller, logf).FinalUnkey()
}
