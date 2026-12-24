package session

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/tnc"
)

func TestUnconfirmedGardopExitStillUnkeysAndWarns(t *testing.T) {
	managed, dialer, rig := startHookedGardop(t)
	cfg := config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}
	plan := PlanRadioKeying(cfg, config.TransportARDOP, true, false)
	need := NeedFinalUnkey(cfg, config.TransportARDOP, managed.Launched(), plan)
	err := FinishARDOPSession(need, dialer, managed)
	if !errors.Is(err, ErrExitUnconfirmed) {
		t.Fatalf("finish error = %v", err)
	}
	if managed.ProcessGone() {
		t.Fatal("unconfirmed gardop exit must keep ProcessGone false")
	}
	if hookKills == 0 {
		t.Fatal("expected the extra kill")
	}
	if rig.keyed || rig.offCalls == 0 {
		t.Fatal("final unkey must still be sent")
	}
}

func TestUnconfirmedIonLinkExitStillUnkeysAndWarns(t *testing.T) {
	dialer, rig := startHookedIonLink(t)
	cfg := config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}
	plan := PlanRadioKeying(cfg, config.TransportIonLink, true, false)
	need := NeedFinalUnkey(cfg, config.TransportIonLink, dialer.Started(), plan)
	err := FinishIonLinkSession(need, dialer, rig, nil)
	if !errors.Is(err, ErrExitUnconfirmed) {
		t.Fatalf("finish error = %v", err)
	}
	if dialer.ProcessGone() {
		t.Fatal("unconfirmed ionlink exit must keep ProcessGone false")
	}
	if hookKills == 0 {
		t.Fatal("expected the extra kill")
	}
	if rig.keyed || rig.offCalls == 0 {
		t.Fatal("final unkey must still be sent")
	}
}

func TestFailedReadyWaitKeepsUnconfirmedProcess(t *testing.T) {
	addr := freeModemAddr(t)
	helper := writeSilentHelper(t)
	t.Setenv("HAMMAIL_TEST_PORT", portOf(addr))
	installUnconfirmedHooks()
	managed := &ManagedARDOP{Enabled: true, Managed: true, Path: helper, Addr: addr, Call: "N0CALL"}
	t.Cleanup(func() {
		clearProcessHooks()
		_ = managed.KillProcess()
		_ = managed.Stop()
	})
	err := managed.Start(context.Background())
	if err == nil || !tnc.ProcessWasStarted(err) {
		t.Fatalf("start error = %v", err)
	}
	if managed.ProcessGone() || !managed.Launched() {
		t.Fatal("failed ready wait with unconfirmed stop must keep the process")
	}
}

func TestCloseDuringLaunchFindsProcess(t *testing.T) {
	addr := freeModemAddr(t)
	helper := writeSilentHelper(t)
	managed := &ManagedARDOP{Enabled: true, Managed: true, Path: helper, Addr: addr, Call: "N0CALL"}
	t.Cleanup(func() {
		_ = managed.KillProcess()
		_ = managed.Stop()
	})
	done := make(chan error, 1)
	go func() { done <- managed.Start(context.Background()) }()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && managed.ProcessGone() {
		time.Sleep(20 * time.Millisecond)
	}
	if managed.ProcessGone() {
		t.Fatal("app close during launch should find the process")
	}
	_ = managed.Stop()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("start stopped during launch must not report success")
		}
	case <-time.After(8 * time.Second):
		t.Fatal("start did not return after stop")
	}
}

func TestCloseFlagsResetAndLateNotes(t *testing.T) {
	var flags CloseFlags
	first := flags.Begin()
	flags.NoteUnkey(first)
	flags.NoteExit(first)
	if !flags.Warn() {
		t.Fatal("expected warning flags")
	}
	second := flags.Begin()
	if flags.Warn() {
		t.Fatal("new session should clear flags once the old process is gone")
	}
	flags.NoteUnkey(first)
	flags.NoteExit(first)
	if flags.Warn() {
		t.Fatal("late cleanup from the old session must not set new flags")
	}
	flags.NoteExit(second)
	kept := flags.BeginKeepExit()
	if !flags.Warn() {
		t.Fatal("live leftover process must keep the exit warning")
	}
	flags.NoteUnkey(kept)
	if !flags.Warn() {
		t.Fatal("current session note should stick")
	}
}

var hookKills int

func installUnconfirmedHooks() {
	hookKills = 0
	tnc.SetProcessHooksForTest(
		func(*tnc.Process) error { return errors.New("gardop exit was not confirmed") },
		func(*tnc.Process) error { hookKills++; return nil },
		func(*tnc.Process) bool { return false },
	)
}

func clearProcessHooks() {
	tnc.SetProcessHooksForTest(nil, nil, nil)
}

func startHookedGardop(t *testing.T) (*ManagedARDOP, *ARDOPDialer, *scriptRig) {
	t.Helper()
	addr := freeModemAddr(t)
	helper := writeModemHelper(t)
	t.Setenv("HAMMAIL_TEST_PORT", portOf(addr))
	managed := &ManagedARDOP{Enabled: true, Managed: true, Path: helper, Addr: addr, Call: "N0CALL"}
	t.Cleanup(func() {
		clearProcessHooks()
		_ = managed.KillProcess()
		_ = managed.Stop()
	})
	if err := managed.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	rig := &scriptRig{}
	_ = rig.SetPTT(context.Background(), true)
	installUnconfirmedHooks()
	return managed, &ARDOPDialer{Rig: rig}, rig
}

func startHookedIonLink(t *testing.T) (*IonLinkDialer, *scriptRig) {
	t.Helper()
	addr := freeModemAddr(t)
	helper := writeModemHelper(t)
	t.Setenv("HAMMAIL_TEST_PORT", portOf(addr))
	dialer := &IonLinkDialer{Addr: addr, MyCall: "N0CALL", Managed: true, BinaryPath: helper}
	t.Cleanup(func() {
		clearProcessHooks()
		_ = dialer.KillProcess()
		_ = dialer.Close()
	})
	if err := dialer.startManaged(context.Background(), addr, "N0CALL"); err != nil {
		t.Fatal(err)
	}
	rig := &scriptRig{}
	_ = rig.SetPTT(context.Background(), true)
	installUnconfirmedHooks()
	return dialer, rig
}

func TestStopBeforeGardopOnStartedKeepsProcess(t *testing.T) {
	addr := freeModemAddr(t)
	helper := writeModemHelper(t)
	t.Setenv("HAMMAIL_TEST_PORT", portOf(addr))
	managed := &ManagedARDOP{Enabled: true, Managed: true, Path: helper, Addr: addr, Call: "N0CALL"}
	t.Cleanup(func() {
		beforeGardopOnStarted = nil
		clearProcessHooks()
		_ = managed.KillProcess()
		_ = managed.Stop()
	})
	installUnconfirmedHooks()
	beforeGardopOnStarted = func() { _ = managed.Stop() }
	if err := managed.Start(context.Background()); err == nil {
		t.Fatal("start stopped before OnStarted must not report success")
	}
	if !managed.Launched() || managed.ProcessGone() {
		t.Fatal("process stopped before OnStarted must stay launched and not gone")
	}
	rig := &scriptRig{}
	_ = rig.SetPTT(context.Background(), true)
	dialer := &ARDOPDialer{Rig: rig}
	cfg := config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}
	plan := PlanRadioKeying(cfg, config.TransportARDOP, managed.Launched(), false)
	need := NeedFinalUnkey(cfg, config.TransportARDOP, managed.Launched(), plan)
	if !need {
		t.Fatal("final unkey should still be required")
	}
	_ = FinishARDOPSession(need, dialer, managed)
	if rig.keyed || rig.offCalls == 0 {
		t.Fatal("final unkey must be sent")
	}
}

func TestStopBeforeIonLinkOnStartedKeepsProcess(t *testing.T) {
	addr := freeModemAddr(t)
	helper := writeModemHelper(t)
	t.Setenv("HAMMAIL_TEST_PORT", portOf(addr))
	dialer := &IonLinkDialer{Addr: addr, MyCall: "N0CALL", Managed: true, BinaryPath: helper}
	t.Cleanup(func() {
		beforeIonLinkOnStarted = nil
		clearProcessHooks()
		_ = dialer.KillProcess()
		_ = dialer.Close()
	})
	installUnconfirmedHooks()
	beforeIonLinkOnStarted = func() { _ = dialer.Close() }
	if err := dialer.startManaged(context.Background(), addr, "N0CALL"); err == nil {
		t.Fatal("start stopped before OnStarted must not report success")
	}
	if !dialer.Started() || dialer.ProcessGone() {
		t.Fatal("process stopped before OnStarted must stay started and not gone")
	}
	rig := &scriptRig{}
	_ = rig.SetPTT(context.Background(), true)
	cfg := config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}
	plan := PlanRadioKeying(cfg, config.TransportIonLink, dialer.Started(), false)
	need := NeedFinalUnkey(cfg, config.TransportIonLink, dialer.Started(), plan)
	if !need {
		t.Fatal("final unkey should still be required")
	}
	_ = FinishIonLinkSession(need, dialer, rig, nil)
	if rig.keyed || rig.offCalls == 0 {
		t.Fatal("final unkey must be sent")
	}
}

func TestConfirmedExitDoesNotReportUnconfirmed(t *testing.T) {
	addr := freeModemAddr(t)
	helper := writeModemHelper(t)
	t.Setenv("HAMMAIL_TEST_PORT", portOf(addr))
	managed := &ManagedARDOP{Enabled: true, Managed: true, Path: helper, Addr: addr, Call: "N0CALL"}
	t.Cleanup(func() {
		_ = managed.KillProcess()
		_ = managed.Stop()
	})
	if err := managed.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	rig := &scriptRig{}
	dialer := &ARDOPDialer{Rig: rig}
	cfg := config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}
	plan := PlanRadioKeying(cfg, config.TransportARDOP, true, false)
	need := NeedFinalUnkey(cfg, config.TransportARDOP, managed.Launched(), plan)
	_, exitErr := FinishARDOPSessionParts(need, dialer, managed)
	if exitErr != nil {
		t.Fatalf("confirmed exit reported %v", exitErr)
	}
}

func writeSilentHelper(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := dir + "/silent-modem"
	script := "#!/bin/sh\ncase \"$1\" in -h|--help|-help|--list-audio) exit 0 ;; esac\ntrap 'exit 0' TERM\nwhile true; do sleep 0.1; done\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
