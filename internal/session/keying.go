package session

import (
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/ionlink"
	"github.com/e14tech/hammail/internal/tnc"
)

// KeyingPlan says who keys the radio for one session and how.
type KeyingPlan struct {
	ModemKeys   bool
	HamMailKeys bool
	GardopRig   string
	GardopAddr  string
	IonPTTMode  string
	IonXMLRPC   string
	IonRigctld  string
	Summary     string
}

// PlanRadioKeying chooses exactly one keyer for a radio session.
func PlanRadioKeying(cfg config.Config, transport string, launched bool, ionlinkSupportsRigctld bool) KeyingPlan {
	cfg = cfg.Normalize()
	ptt := RigPTTActive(cfg)
	switch transport {
	case config.TransportIonLink:
		return planIonLinkKeying(cfg, launched, ionlinkSupportsRigctld, ptt)
	default:
		return planARDOPKeying(cfg, launched, ptt)
	}
}

func planARDOPKeying(cfg config.Config, launched, ptt bool) KeyingPlan {
	plan := KeyingPlan{GardopRig: tnc.GardopRigNone}
	if !ptt {
		plan.Summary = "Radio keying: VOX or the sound-card interface; PTT via rig is off"
		return plan
	}
	if launched {
		plan.ModemKeys = true
		plan.GardopRig, plan.GardopAddr = gardopRigFromControl(cfg)
		plan.Summary = "Radio keying: gardop keys through Rig Control (" + plan.GardopRig + " " + plan.GardopAddr + ")"
		return plan
	}
	plan.HamMailKeys = true
	plan.Summary = "Radio keying: HamMail keys from the ARDOP TNC PTT lines through Rig Control"
	return plan
}

func planIonLinkKeying(cfg config.Config, launched, supportsRigctld, ptt bool) KeyingPlan {
	plan := KeyingPlan{}
	if !launched {
		plan.Summary = "Radio keying: an IonLink listener was already present; its keying was set elsewhere"
		return plan
	}
	if saved := savedIonLinkPTTMode(cfg.IonLinkFlags); saved != "" {
		plan.ModemKeys = saved != "vox" && saved != "none"
		plan.Summary = "Radio keying: IonLink uses the saved --ptt-mode " + saved
		return plan
	}
	if !ptt {
		plan.Summary = "Radio keying: IonLink stays on VOX; PTT via rig is off"
		return plan
	}
	switch cfg.RigMode {
	case config.RigModeXMLRPC:
		plan.ModemKeys = true
		plan.IonPTTMode = "xmlrpc"
		plan.IonXMLRPC = xmlrpcURL(cfg.RigAddress)
		plan.Summary = "Radio keying: IonLink keys through XML-RPC " + plan.IonXMLRPC
	case config.RigModeRigctld, config.RigModeHamlibManaged:
		if supportsRigctld {
			plan.ModemKeys = true
			plan.IonPTTMode = "rigctld"
			plan.IonRigctld = cfg.RigAddress
			plan.Summary = "Radio keying: IonLink keys through rigctld " + plan.IonRigctld
			return plan
		}
		plan.Summary = "Radio keying: this IonLink build cannot key through Hamlib yet; the radio needs VOX"
	default:
		plan.Summary = "Radio keying: IonLink stays on VOX"
	}
	return plan
}

func gardopRigFromControl(cfg config.Config) (string, string) {
	switch cfg.RigMode {
	case config.RigModeXMLRPC:
		return tnc.GardopRigFlrig, gardopXMLRPCAddr(cfg.RigAddress)
	default:
		return tnc.GardopRigRigctld, cfg.RigAddress
	}
}

func gardopXMLRPCAddr(address string) string {
	address = strings.TrimSpace(address)
	if address == "" {
		return "127.0.0.1:12345"
	}
	if strings.Contains(address, "://") {
		if u, err := url.Parse(address); err == nil && u.Host != "" {
			return u.Host
		}
	}
	return address
}

func xmlrpcURL(address string) string {
	address = strings.TrimSpace(address)
	if address == "" {
		return config.DefaultXMLRPCAddress
	}
	if strings.Contains(address, "://") {
		return address
	}
	return "http://" + address
}

func savedIonLinkPTTMode(flags string) string {
	fields := strings.Fields(flags)
	for i, field := range fields {
		if field == "--ptt-mode" && i+1 < len(fields) {
			return strings.ToLower(fields[i+1])
		}
		if strings.HasPrefix(field, "--ptt-mode=") {
			return strings.ToLower(strings.TrimPrefix(field, "--ptt-mode="))
		}
	}
	return ""
}

// RigPTTActive reports whether Rig Control may key the radio.
func RigPTTActive(cfg config.Config) bool {
	cfg = cfg.Normalize()
	return cfg.RigPTT && cfg.RigEnabled() && !(cfg.ManagedHamlib() && cfg.RigPTTMethod == config.RigPTTMethodNone)
}

// LaunchDecision is the one port check used for the keying plan and launch.
type LaunchDecision struct {
	Launch  bool
	Reuse   bool
	Summary string
}

// DecideGardopLaunch checks the ARDOP command and data ports once.
func DecideGardopLaunch(cfg config.Config) (LaunchDecision, error) {
	cfg = cfg.Normalize()
	addr := cfg.ARDOPAddress
	if addr == "" {
		addr = DefaultARDOPAddr
	}
	addr = normalizeARDOPAddr(addr)
	if !LoopbackAddr(addr) {
		return LaunchDecision{Summary: "ARDOP address is not local; connecting only"}, nil
	}
	if port := listeningPort(addr); port != "" {
		if cfg.ManagedGardop() {
			return LaunchDecision{}, fmt.Errorf("another TNC, maybe a leftover gardop, is already using port %s", port)
		}
		return LaunchDecision{Reuse: true, Summary: "Using the ARDOP TNC already listening on port " + port}, nil
	}
	if port := listeningPort(dataPortAddr(addr)); port != "" {
		return LaunchDecision{}, fmt.Errorf("ARDOP data port %s is already in use", port)
	}
	return LaunchDecision{Launch: true}, nil
}

// DecideIonLinkLaunch checks the IonLink command and data ports once.
func DecideIonLinkLaunch(cfg config.Config) (LaunchDecision, error) {
	cfg = cfg.Normalize()
	addr := ionlink.NormalizeAddr(cfg.IonLinkAddress)
	if !LoopbackAddr(addr) {
		return LaunchDecision{Summary: "IonLink address is not local; connecting only"}, nil
	}
	if port := listeningPort(addr); port != "" {
		return LaunchDecision{Reuse: true, Summary: "Using the IonLink TNC already listening on port " + port + "; its keying was set elsewhere"}, nil
	}
	if port := listeningPort(dataPortAddr(addr)); port != "" {
		return LaunchDecision{}, fmt.Errorf("IonLink data port %s is already in use", port)
	}
	return LaunchDecision{Launch: true}, nil
}

// NeedFinalUnkey reports whether HamMail must drop PTT after the modem stops.
func NeedFinalUnkey(cfg config.Config, transport string, launched bool, plan KeyingPlan) bool {
	if !RigPTTActive(cfg) {
		return false
	}
	if transport == config.TransportIonLink {
		return launched && plan.ModemKeys && savedIonLinkPTTMode(cfg.IonLinkFlags) == ""
	}
	return plan.HamMailKeys || (launched && plan.ModemKeys)
}

func listeningPort(addr string) string {
	if addr == "" || !AddrListening(addr) {
		return ""
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return port
}

// CheckFlrigReachable stops a launch when the flrig address does not accept TCP.
func CheckFlrigReachable(address string) error {
	host := gardopXMLRPCAddr(address)
	if !AddrListening(host) {
		return fmt.Errorf("flrig is not accepting connections at %s", host)
	}
	return nil
}

// LoopbackAddr reports whether addr is a local TNC endpoint HamMail may launch.
func LoopbackAddr(addr string) bool {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return true
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.Trim(host, "[]")
	switch strings.ToLower(host) {
	case "", "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

// AddrListening reports whether something already accepts TCP on addr.
func AddrListening(addr string) bool {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return false
	}
	conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
