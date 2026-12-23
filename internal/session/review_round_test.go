package session

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/rig"
)

func TestPlanRadioKeyingNeverTwoKeyers(t *testing.T) {
	cases := []struct {
		name      string
		cfg       config.Config
		transport string
		launched  bool
		rigctld   bool
	}{
		{"gardop hamlib ptt", config.Config{RigMode: config.RigModeHamlibManaged, RigPTT: true, RigModel: 1, RigAddress: "127.0.0.1:4532"}, config.TransportARDOP, true, false},
		{"gardop xmlrpc ptt", config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "http://127.0.0.1:12345"}, config.TransportARDOP, true, false},
		{"gardop ptt off", config.Config{RigMode: config.RigModeXMLRPC, RigPTT: false, RigAddress: "http://127.0.0.1:12345"}, config.TransportARDOP, true, false},
		{"gardop ptt method none", config.Config{RigMode: config.RigModeHamlibManaged, RigPTT: true, RigPTTMethod: config.RigPTTMethodNone, RigModel: 1}, config.TransportARDOP, true, false},
		{"external ardop", config.Config{RigMode: config.RigModeRigctld, RigPTT: true, RigAddress: "127.0.0.1:4532"}, config.TransportARDOP, false, false},
		{"ionlink xmlrpc", config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}, config.TransportIonLink, true, false},
		{"ionlink hamlib no flag", config.Config{RigMode: config.RigModeRigctld, RigPTT: true, RigAddress: "127.0.0.1:4532"}, config.TransportIonLink, true, false},
		{"ionlink hamlib with flag", config.Config{RigMode: config.RigModeHamlibManaged, RigPTT: true, RigModel: 1, RigAddress: "127.0.0.1:4532"}, config.TransportIonLink, true, true},
		{"ionlink saved ptt-mode", config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, IonLinkFlags: "--ptt-mode serial"}, config.TransportIonLink, true, false},
		{"ionlink external", config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true}, config.TransportIonLink, false, false},
		{"ionlink ptt off", config.Config{RigMode: config.RigModeHamlibManaged, RigPTT: false, RigModel: 1}, config.TransportIonLink, true, true},
	}
	for _, tc := range cases {
		plan := PlanRadioKeying(tc.cfg, tc.transport, tc.launched, tc.rigctld)
		if plan.ModemKeys && plan.HamMailKeys {
			t.Fatalf("%s: two keyers: %+v", tc.name, plan)
		}
		if plan.Summary == "" {
			t.Fatalf("%s: missing keying summary", tc.name)
		}
	}

	off := PlanRadioKeying(config.Config{RigMode: config.RigModeXMLRPC, RigPTT: false, RigAddress: "http://127.0.0.1:12345"}, config.TransportARDOP, true, false)
	if off.GardopRig != "none" || off.ModemKeys || off.HamMailKeys {
		t.Fatalf("ptt off gardop plan = %+v", off)
	}
	ion := PlanRadioKeying(config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, RigAddress: "127.0.0.1:12345"}, config.TransportIonLink, true, false)
	if ion.IonPTTMode != "xmlrpc" || ion.IonXMLRPC != "http://127.0.0.1:12345" {
		t.Fatalf("ionlink xmlrpc plan = %+v", ion)
	}
	hamlib := PlanRadioKeying(config.Config{RigMode: config.RigModeRigctld, RigPTT: true, RigAddress: "127.0.0.1:4532"}, config.TransportIonLink, true, false)
	if hamlib.IonPTTMode != "" || !strings.Contains(hamlib.Summary, "VOX") {
		t.Fatalf("ionlink hamlib without flag = %+v", hamlib)
	}
	saved := PlanRadioKeying(config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true, IonLinkFlags: "--ptt-mode vox"}, config.TransportIonLink, true, true)
	if saved.IonPTTMode != "" {
		t.Fatalf("saved --ptt-mode should win: %+v", saved)
	}
}

type scriptRig struct {
	mu       sync.Mutex
	keyed    bool
	onErr    error
	offErrs  []error
	offCalls int
	delay    time.Duration
	order    *[]string
}

func (r *scriptRig) SetFrequencyHz(context.Context, int64) error { return nil }
func (r *scriptRig) GetFrequencyHz(context.Context) (int64, error) {
	return 0, nil
}
func (r *scriptRig) Close() error { return nil }
func (r *scriptRig) SetPTT(ctx context.Context, on bool) error {
	if r.delay > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(r.delay):
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.order != nil {
		if on {
			*r.order = append(*r.order, "key")
		} else {
			*r.order = append(*r.order, "unkey")
		}
	}
	if on {
		r.keyed = true
		return r.onErr
	}
	r.offCalls++
	if len(r.offErrs) > 0 {
		err := r.offErrs[0]
		r.offErrs = r.offErrs[1:]
		if err != nil {
			return err
		}
	}
	r.keyed = false
	return nil
}

func TestPTTGateCancelUnkeyUsesFreshContext(t *testing.T) {
	rig := &scriptRig{}
	ctx, cancel := context.WithCancel(context.Background())
	gate := newPTTGate(ctx, rig, nil)
	if err := gate.SetPTT(true); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := gate.SetPTT(false); err != nil {
		t.Fatalf("unkey after cancel: %v", err)
	}
	if rig.keyed {
		t.Fatal("radio stayed keyed after cancel")
	}
}

func TestPTTGateLateKeyUpAfterCloseUnkeys(t *testing.T) {
	rig := &scriptRig{delay: 40 * time.Millisecond}
	gate := newPTTGate(context.Background(), rig, nil)
	done := make(chan struct{})
	go func() {
		_ = gate.SetPTT(true)
		close(done)
	}()
	time.Sleep(10 * time.Millisecond)
	gate.BeginClose()
	<-done
	if err := gate.FinalUnkey(); err != nil {
		t.Fatal(err)
	}
	if rig.keyed {
		t.Fatal("late key-up was not followed by unkey")
	}
}

func TestPTTGateKeyUpRefusedAfterClose(t *testing.T) {
	rig := &scriptRig{}
	gate := newPTTGate(context.Background(), rig, nil)
	gate.BeginClose()
	if err := gate.SetPTT(true); err != nil {
		t.Fatal(err)
	}
	if rig.keyed {
		t.Fatal("key-up after close should be refused")
	}
}

func TestFinalUnkeyRetriesThenWarns(t *testing.T) {
	var logs []string
	rig := &scriptRig{offErrs: []error{errors.New("once")}}
	gate := newPTTGate(context.Background(), rig, func(msg string) { logs = append(logs, msg) })
	if err := gate.FinalUnkey(); err != nil {
		t.Fatalf("retry should succeed: %v", err)
	}

	fail := &scriptRig{offErrs: []error{errors.New("dead"), errors.New("dead"), errors.New("dead")}}
	gate = newPTTGate(context.Background(), fail, func(msg string) { logs = append(logs, msg) })
	start := time.Now()
	if err := gate.FinalUnkey(); err == nil {
		t.Fatal("expected final unkey failure")
	}
	if time.Since(start) > 4*time.Second {
		t.Fatalf("dead rig unkey took %s", time.Since(start))
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "may still be transmitting") {
		t.Fatalf("missing stuck transmitter warning: %q", logs)
	}
}

func TestFaultAudioTransmitUnkeysOnly(t *testing.T) {
	rig := &scriptRig{onErr: context.DeadlineExceeded}
	gate := newPTTGate(context.Background(), rig, nil)
	_ = gate.SetPTT(true) // reached the radio, then timed out
	if !rig.keyed {
		t.Fatal("expected radio keyed before fault")
	}
	if err := gate.UnkeyOff(); err != nil {
		t.Fatal(err)
	}
	if rig.keyed {
		t.Fatal("FAULT audio transmit should unkey")
	}
}

func TestIonLinkUsesExistingListener(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if !AddrListening(ln.Addr().String()) {
		t.Fatal("expected the IonLink port to look busy")
	}
	plan := PlanRadioKeying(config.Config{RigMode: config.RigModeXMLRPC, RigPTT: true}, config.TransportIonLink, false, false)
	if !strings.Contains(plan.Summary, "set elsewhere") {
		t.Fatalf("summary = %q", plan.Summary)
	}
}

func TestWillLaunchGardopPortRules(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	addr := ln.Addr().String()

	managed := config.Config{ARDOPAddress: addr}
	if _, err := DecideGardopLaunch(managed); err == nil {
		t.Fatal("managed gardop must not launch onto a busy port")
	}
	external := config.Config{ARDOPAddress: addr, GardopManaged: config.BoolPtr(false)}
	decision, err := DecideGardopLaunch(external)
	if err != nil || decision.Launch || !decision.Reuse {
		t.Fatalf("gardop_managed false should use the listening TNC: %+v %v", decision, err)
	}
}

var _ rig.Controller = (*scriptRig)(nil)
