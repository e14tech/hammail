package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if runtime.GOOS == "windows" {
		t.Setenv("AppData", dir)
	}
	t.Setenv("HOME", dir)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Callsign != "" || cfg.Password != "" {
		t.Fatalf("expected empty credentials, got %+v", cfg)
	}
	wantMbox := filepath.Join(dir, "hammail", "mailbox")
	if runtime.GOOS != "windows" && cfg.MailboxDir != wantMbox {
		if cfg.MailboxDir == "" {
			t.Fatal("expected default mailbox dir")
		}
	}
	if cfg.ARDOPAddress != DefaultARDOPAddress {
		t.Errorf("ARDOPAddress = %q, want %q", cfg.ARDOPAddress, DefaultARDOPAddress)
	}
	if cfg.ARDOPBandwidth != DefaultARDOPBandwidth {
		t.Errorf("ARDOPBandwidth = %q, want %q", cfg.ARDOPBandwidth, DefaultARDOPBandwidth)
	}
	if cfg.RigMode != RigModeNone {
		t.Errorf("RigMode = %q, want %q", cfg.RigMode, RigModeNone)
	}
	if cfg.RigctldPath != DefaultRigctldPath {
		t.Errorf("RigctldPath = %q, want %q", cfg.RigctldPath, DefaultRigctldPath)
	}
	if cfg.RigctldPort != DefaultRigctldPort {
		t.Errorf("RigctldPort = %d, want %d", cfg.RigctldPort, DefaultRigctldPort)
	}
	if cfg.PropEngine != PropEngineBuiltin {
		t.Errorf("PropEngine = %q, want %q", cfg.PropEngine, PropEngineBuiltin)
	}
	if !cfg.ManagedGardop() {
		t.Error("expected managed gardop for ARDOP")
	}
	if cfg.IonLinkAddress != DefaultIonLinkAddress {
		t.Errorf("IonLinkAddress = %q, want %q", cfg.IonLinkAddress, DefaultIonLinkAddress)
	}
	if cfg.IonLinkBandwidth != DefaultIonLinkBandwidth {
		t.Errorf("IonLinkBandwidth = %q, want %q", cfg.IonLinkBandwidth, DefaultIonLinkBandwidth)
	}
	if cfg.GardopPath != DefaultGardopPath {
		t.Errorf("GardopPath = %q, want %q", cfg.GardopPath, DefaultGardopPath)
	}
	if !cfg.IonLinkManaged {
		t.Error("new configs should auto-launch ionlink")
	}
	if got := cfg.CMSAddress(); got != DefaultCMSAddress {
		t.Errorf("CMSAddress = %q, want %q", got, DefaultCMSAddress)
	}
}

func TestSaveLoadRoundTripAndPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hammail", "config.json")

	in := Config{
		Callsign:         " n0call ",
		Password:         " secret ",
		GridSquare:       " em12ab ",
		MailboxDir:       filepath.Join(dir, "mbox"),
		TelnetAddress:    " cms.example:8772 ",
		ARDOPAddress:     " 127.0.0.1:8515 ",
		ARDOPBandwidth:   "500max",
		ARDOPCWID:        true,
		GardopPath:       " /usr/local/bin/gardop ",
		GardopAudio:      "NOSOUND",
		GardopRXDevice:   " USB ",
		GardopTXDevice:   " USB ",
		GardopRig:        "flrig",
		GardopRigAddr:    " 127.0.0.1:12345 ",
		GardopTXDelayMs:  150,
		GardopStatusAddr: " 127.0.0.1:8517 ",
		IonLinkAddress:   " 127.0.0.1:8300 ",
		IonLinkBandwidth: "500",
		IonLinkManaged:   true,
		IonLinkPath:      " /usr/local/bin/ionlink ",
		IonLinkFlags:     " --verbose ",
		RigMode:          "flrig",
		RigAddress:       " http://127.0.0.1:12345 ",
		RigPTT:           true,
		PropEngine:       "voacap",
	}
	if err := in.SaveTo(path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("config perm = %o, want 0600", perm)
	}

	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if got.Callsign != "N0CALL" {
		t.Errorf("Callsign = %q, want N0CALL", got.Callsign)
	}
	if got.Password != "secret" {
		t.Errorf("Password = %q, want secret", got.Password)
	}
	if got.GridSquare != "EM12AB" {
		t.Errorf("GridSquare = %q, want EM12AB", got.GridSquare)
	}
	if got.MailboxDir != filepath.Join(dir, "mbox") {
		t.Errorf("MailboxDir = %q", got.MailboxDir)
	}
	if got.TelnetAddress != "cms.example:8772" {
		t.Errorf("TelnetAddress = %q", got.TelnetAddress)
	}
	if got.ARDOPBandwidth != "500MAX" {
		t.Errorf("ARDOPBandwidth = %q", got.ARDOPBandwidth)
	}
	if !got.ARDOPCWID {
		t.Error("expected ARDOP CW ID enabled")
	}
	if got.RigMode != RigModeXMLRPC {
		t.Errorf("RigMode = %q, want xmlrpc (flrig alias)", got.RigMode)
	}
	if got.RigAddress != "http://127.0.0.1:12345" {
		t.Errorf("RigAddress = %q", got.RigAddress)
	}
	if !got.RigPTT {
		t.Error("expected rig PTT enabled")
	}
	if got.PropEngine != PropEngineVOACAP {
		t.Errorf("PropEngine = %q, want %q", got.PropEngine, PropEngineVOACAP)
	}
	if got.GardopPath != "/usr/local/bin/gardop" {
		t.Errorf("GardopPath = %q", got.GardopPath)
	}
	if got.GardopAudio != "nosound" {
		t.Errorf("GardopAudio = %q", got.GardopAudio)
	}
	if got.GardopRXDevice != "USB" || got.GardopTXDevice != "USB" {
		t.Errorf("gardop devices = %q %q", got.GardopRXDevice, got.GardopTXDevice)
	}
	if got.GardopRig != DefaultGardopRig || got.GardopRigAddr != "" {
		t.Errorf("migrated gardop rig = %q %q, want none", got.GardopRig, got.GardopRigAddr)
	}
	if got.GardopTXDelayMs != 150 {
		t.Errorf("GardopTXDelayMs = %d", got.GardopTXDelayMs)
	}
	if got.GardopStatusAddr != "127.0.0.1:8517" {
		t.Errorf("GardopStatusAddr = %q", got.GardopStatusAddr)
	}
	if got.IonLinkAddress != "127.0.0.1:8300" {
		t.Errorf("IonLinkAddress = %q", got.IonLinkAddress)
	}
	if got.IonLinkBandwidth != "500" || got.IonLinkBandwidthHz() != 500 {
		t.Errorf("IonLinkBandwidth = %q", got.IonLinkBandwidth)
	}
	if got.IonLinkManaged {
		t.Error("ionlink_managed should not be written back")
	}
	if got.IonLinkPath != "/usr/local/bin/ionlink" {
		t.Errorf("IonLinkPath = %q", got.IonLinkPath)
	}
	if got.IonLinkFlags != "--verbose" {
		t.Errorf("IonLinkFlags = %q", got.IonLinkFlags)
	}
}

func TestAudioDeviceConfigRoundTripAndLegacyValues(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	named := Config{
		Callsign:       "N0CALL",
		Password:       "pw",
		GardopRXDevice: " USB Audio Codec ",
		GardopTXDevice: " USB Audio Codec ",
		IonLinkInDev:   " USB Audio Codec ",
		IonLinkOutDev:  " USB Audio Codec ",
	}
	if err := named.SaveTo(path); err != nil {
		t.Fatalf("SaveTo named: %v", err)
	}
	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom named: %v", err)
	}
	if got.GardopRXDevice != "USB Audio Codec" || got.GardopTXDevice != "USB Audio Codec" {
		t.Fatalf("named gardop devices = %q %q", got.GardopRXDevice, got.GardopTXDevice)
	}
	if got.IonLinkInDev != "USB Audio Codec" || got.IonLinkOutDev != "USB Audio Codec" {
		t.Fatalf("named ionlink devices = %q %q", got.IonLinkInDev, got.IonLinkOutDev)
	}

	legacy := []byte(`{
  "callsign": "W1AW",
  "password": "pw",
  "gardop_rx_device": "1",
  "gardop_tx_device": "0",
  "ionlink_in_dev": "default",
  "ionlink_out_dev": "Default"
}
`)
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom legacy: %v", err)
	}
	if got.GardopRXDevice != "1" || got.GardopTXDevice != "0" {
		t.Fatalf("legacy integer devices = %q %q", got.GardopRXDevice, got.GardopTXDevice)
	}
	if got.IonLinkInDev != "" || got.IonLinkOutDev != "" {
		t.Fatalf("default ionlink devices = %q %q", got.IonLinkInDev, got.IonLinkOutDev)
	}
	if !got.RadioAudioSplit() {
		t.Fatal("a bare gardop index must stay visible as a split until the user picks a device")
	}
	shared := got.SetSharedRadioAudio("USB Audio Codec", "USB Audio Codec")
	if shared.RadioAudioSplit() {
		t.Fatal("picking one device should resolve the split")
	}
}

func TestMigrateV01ConfigPreservesTelnetAndFillsDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	legacy := []byte(`{
  "callsign": "W1AW",
  "password": "pw",
  "grid_square": "FN31",
  "mailbox_dir": "/tmp/mbox",
  "telnet_address": "server.winlink.org:8772"
}
`)
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if got.TelnetAddress != "server.winlink.org:8772" {
		t.Fatalf("preserved TelnetAddress = %q", got.TelnetAddress)
	}
	if got.CMSAddress() != "server.winlink.org:8772" {
		t.Fatalf("CMSAddress = %q, want saved production address", got.CMSAddress())
	}
	if got.ARDOPAddress != DefaultARDOPAddress {
		t.Errorf("ARDOPAddress = %q", got.ARDOPAddress)
	}
	if got.ARDOPBandwidth != DefaultARDOPBandwidth {
		t.Errorf("ARDOPBandwidth = %q", got.ARDOPBandwidth)
	}
	if got.RigMode != RigModeNone {
		t.Errorf("RigMode = %q", got.RigMode)
	}
	if got.PropEngine != PropEngineBuiltin {
		t.Errorf("PropEngine = %q, want builtin default", got.PropEngine)
	}
	if !got.ManagedGardop() {
		t.Error("expected managed gardop default")
	}
	if got.IonLinkAddress != DefaultIonLinkAddress {
		t.Errorf("IonLinkAddress = %q, want default", got.IonLinkAddress)
	}
	if got.GardopTXDelayMs != DefaultGardopTXDelayMs {
		t.Errorf("GardopTXDelayMs = %d, want default", got.GardopTXDelayMs)
	}
}

func TestMigrateV03ConfigFillsIonLinkAndGardopDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	legacy := []byte(`{
  "callsign": "W1AW",
  "password": "pw",
  "grid_square": "FN31",
  "mailbox_dir": "/tmp/mbox",
  "ardop_address": "127.0.0.1:8515",
  "ardop_bandwidth": "2000MAX",
  "rig_mode": "none",
  "prop_engine": "builtin"
}
`)
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if got.ARDOPAddress != "127.0.0.1:8515" {
		t.Fatalf("preserved ARDOPAddress = %q", got.ARDOPAddress)
	}
	if got.IonLinkAddress != DefaultIonLinkAddress {
		t.Errorf("IonLinkAddress = %q", got.IonLinkAddress)
	}
	if got.IonLinkPath != DefaultIonLinkPath {
		t.Errorf("IonLinkPath = %q", got.IonLinkPath)
	}
	if got.GardopAudio != DefaultGardopAudio {
		t.Errorf("GardopAudio = %q", got.GardopAudio)
	}
	if !got.ManagedGardop() {
		t.Error("v0.3 config should use managed gardop")
	}
	if got.IonLinkManaged {
		t.Error("existing configs without ionlink_managed should keep auto-launch off")
	}
}

func TestLegacyExternalARDOPModeIsIgnored(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	legacy := []byte(`{
  "callsign": "W1AW",
  "ardop_mode": "external"
}
`)
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if !got.ManagedGardop() {
		t.Fatal("legacy external ARDOP mode should still launch companion gardop")
	}
}

func TestValidateForConnect(t *testing.T) {
	cfg := Config{}
	if err := cfg.ValidateForConnect(); err == nil {
		t.Fatal("expected error for empty config")
	}
	missing := cfg.MissingConnectFields()
	if len(missing) != 2 {
		t.Fatalf("missing = %v, want callsign and password", missing)
	}

	cfg.Callsign = "n0call"
	if err := cfg.ValidateForConnect(); err == nil {
		t.Fatal("expected error for missing password")
	}

	cfg.Password = "pw"
	if err := cfg.ValidateForConnect(); err != nil {
		t.Fatalf("ValidateForConnect: %v", err)
	}
}

func TestCMSAddressDefault(t *testing.T) {
	cfg := Config{}
	if got := cfg.CMSAddress(); got != DefaultCMSAddress {
		t.Fatalf("CMSAddress = %q, want %q", got, DefaultCMSAddress)
	}
	cfg.TelnetAddress = "127.0.0.1:8772"
	if got := cfg.CMSAddress(); got != "127.0.0.1:8772" {
		t.Fatalf("CMSAddress override = %q", got)
	}
}

func TestValidGridSquare(t *testing.T) {
	ok := []string{"EM12", "em12ab", "FN31PR", "JO65GX12"}
	for _, s := range ok {
		if !ValidGridSquare(s) {
			t.Errorf("ValidGridSquare(%q) = false", s)
		}
	}
	bad := []string{"", "EM1", "ZZ99", "EM12A", "EM12ABC"}
	for _, s := range bad {
		if ValidGridSquare(s) {
			t.Errorf("ValidGridSquare(%q) = true", s)
		}
	}
}

func TestValidateRejectsBadGrid(t *testing.T) {
	cfg := Config{Callsign: "N0CALL", Password: "pw", GridSquare: "ZZ99"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid grid square error")
	}
}

func TestValidateRejectsBadBandwidthAndRigMode(t *testing.T) {
	cfg := Config{Callsign: "N0CALL", ARDOPBandwidth: "123MAX"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid bandwidth error")
	}
	cfg = Config{Callsign: "N0CALL", RigMode: "serial"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid rig mode error")
	}
	cfg = Config{Callsign: "N0CALL", PropEngine: "magic"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid propagation engine error")
	}
	cfg = Config{Callsign: "N0CALL", IonLinkBandwidth: "1200"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid IonLink bandwidth error")
	}
	cfg = Config{Callsign: "N0CALL", GardopAudio: "pulse"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid gardop audio error")
	}
}

func TestRigAddressDefaults(t *testing.T) {
	cfg := Config{RigMode: "rigctld"}.Normalize()
	if cfg.RigAddress != DefaultRigctldAddress {
		t.Fatalf("rigctld address = %q", cfg.RigAddress)
	}
	cfg = Config{RigMode: "xmlrpc"}.Normalize()
	if cfg.RigAddress != DefaultXMLRPCAddress {
		t.Fatalf("xmlrpc address = %q", cfg.RigAddress)
	}
	cfg = Config{RigMode: "hamlib-managed", RigctldPort: 4533}.Normalize()
	if cfg.RigAddress != "127.0.0.1:4533" {
		t.Fatalf("managed address = %q", cfg.RigAddress)
	}
}

func TestMigrateLegacyRigctldAndXMLRPCStayExternal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	legacy := []byte(`{
  "callsign": "W1AW",
  "password": "pw",
  "rig_mode": "rigctld",
  "rig_address": "192.168.1.20:4532",
  "rig_ptt": true
}
`)
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if got.RigMode != RigModeRigctld {
		t.Fatalf("RigMode = %q, want external rigctld", got.RigMode)
	}
	if got.RigAddress != "192.168.1.20:4532" {
		t.Fatalf("RigAddress = %q", got.RigAddress)
	}
	if !got.RigPTT {
		t.Fatal("expected rig PTT preserved")
	}
	if got.ManagedHamlib() {
		t.Fatal("legacy rigctld config should stay external")
	}
	if got.RigctldPath != DefaultRigctldPath || got.RigctldPort != DefaultRigctldPort {
		t.Fatalf("managed defaults = %q %d", got.RigctldPath, got.RigctldPort)
	}

	xmlrpc := []byte(`{
  "callsign": "W1AW",
  "rig_mode": "xmlrpc",
  "rig_address": "http://radio.local:12345"
}
`)
	if err := os.WriteFile(path, xmlrpc, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom xmlrpc: %v", err)
	}
	if got.RigMode != RigModeXMLRPC || got.RigAddress != "http://radio.local:12345" {
		t.Fatalf("xmlrpc config = %+v", got)
	}
}

func TestManagedHamlibRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	in := Config{
		Callsign:     "N0CALL",
		Password:     "pw",
		RigMode:      "hamlib-managed",
		RigPTT:       true,
		RigctldPath:  " /usr/bin/rigctld ",
		RigModel:     3073,
		RigDevice:    " /dev/ttyUSB0 ",
		RigBaud:      "115200",
		RigPTTMethod: "RTS",
		RigPTTPort:   " /dev/ttyUSB1 ",
		RigctldPort:  4533,
		RigctldArgs:  " -vvvv ",
	}
	if err := in.SaveTo(path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}
	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if got.RigMode != RigModeHamlibManaged {
		t.Fatalf("RigMode = %q", got.RigMode)
	}
	if !got.ManagedHamlib() || !got.RigEnabled() {
		t.Fatal("expected managed Hamlib enabled")
	}
	if got.RigAddress != "127.0.0.1:4533" {
		t.Fatalf("RigAddress = %q", got.RigAddress)
	}
	if got.RigctldPath != "/usr/bin/rigctld" || got.RigModel != 3073 {
		t.Fatalf("managed path/model = %q %d", got.RigctldPath, got.RigModel)
	}
	if got.RigDevice != "/dev/ttyUSB0" || got.RigBaud != "115200" {
		t.Fatalf("device/baud = %q %q", got.RigDevice, got.RigBaud)
	}
	if got.RigPTTMethod != RigPTTMethodRTS || got.RigPTTPort != "/dev/ttyUSB1" {
		t.Fatalf("ptt = %q %q", got.RigPTTMethod, got.RigPTTPort)
	}
	if got.RigctldArgs != "-vvvv" {
		t.Fatalf("RigctldArgs = %q", got.RigctldArgs)
	}
}

func TestValidateManagedHamlibRequiresModel(t *testing.T) {
	cfg := Config{Callsign: "N0CALL", RigMode: RigModeHamlibManaged}
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected managed Hamlib model error")
	}
	cfg.RigModel = 3073
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

func TestMigrateGardopRigIntoRigControl(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	blankRigctld := []byte(`{
  "callsign": "N0CALL",
  "gardop_rig": "rigctld",
  "rig_mode": "hamlib-managed",
  "rig_model": 3073,
  "rigctld_port": 4532
}
`)
	if err := os.WriteFile(path, blankRigctld, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom managed: %v", err)
	}
	if got.RigMode != RigModeHamlibManaged || !got.RigPTT {
		t.Fatalf("managed migration = mode %q ptt %v", got.RigMode, got.RigPTT)
	}
	if got.GardopRig != DefaultGardopRig {
		t.Fatalf("gardop_rig = %q, want none after migration", got.GardopRig)
	}

	legacyFlrig := []byte(`{
  "callsign": "N0CALL",
  "gardop_rig": "flrig",
  "gardop_rig_addr": "127.0.0.1:12345"
}
`)
	if err := os.WriteFile(path, legacyFlrig, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom flrig: %v", err)
	}
	if got.RigMode != RigModeXMLRPC || got.RigAddress != "http://127.0.0.1:12345" || !got.RigPTT {
		t.Fatalf("flrig migration = %+v", got)
	}

	legacyXMLRPC := []byte(`{
  "callsign": "N0CALL",
  "gardop_rig": "xmlrpc"
}
`)
	if err := os.WriteFile(path, legacyXMLRPC, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom xmlrpc: %v", err)
	}
	if got.RigMode != RigModeXMLRPC || got.RigAddress != DefaultXMLRPCAddress || !got.RigPTT {
		t.Fatalf("xmlrpc migration = %+v", got)
	}
}

func TestMigrateRadioAudioSharesLoneDeviceAndKeepsSplit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	lone := []byte(`{
  "callsign": "N0CALL",
  "gardop_rx_device": "USB Audio Codec",
  "gardop_tx_device": "USB Audio Codec"
}
`)
	if err := os.WriteFile(path, lone, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom lone: %v", err)
	}
	if got.IonLinkInDev != "USB Audio Codec" || got.IonLinkOutDev != "USB Audio Codec" {
		t.Fatalf("shared audio = %q %q", got.IonLinkInDev, got.IonLinkOutDev)
	}

	split := []byte(`{
  "callsign": "N0CALL",
  "gardop_rx_device": "SignaLink USB",
  "gardop_tx_device": "SignaLink USB",
  "ionlink_in_dev": "Built-in Microphone",
  "ionlink_out_dev": "Built-in Speakers"
}
`)
	if err := os.WriteFile(path, split, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom split: %v", err)
	}
	if got.GardopRXDevice != "SignaLink USB" || got.IonLinkInDev != "Built-in Microphone" {
		t.Fatalf("split capture = %q %q", got.GardopRXDevice, got.IonLinkInDev)
	}
	if !got.RadioAudioSplit() {
		t.Fatal("expected split radio audio to stay visible")
	}
}

func TestApplySettingsWindowPreservesHiddenKeys(t *testing.T) {
	saved := Config{
		Callsign:         "N0CALL",
		Password:         "pw",
		GardopPath:       "/opt/gardop",
		GardopAudio:      "nosound",
		GardopTXDelayMs:  175,
		GardopStatusAddr: "127.0.0.1:8517",
		ARDOPAddress:     "127.0.0.1:8515",
		ARDOPBandwidth:   "500MAX",
		ARDOPCWID:        true,
		IonLinkPath:      "/opt/ionlink",
		IonLinkAddress:   "127.0.0.1:8300",
		IonLinkBandwidth: "500",
		IonLinkManaged:   false,
		IonLinkFlags:     "--sim",
		GardopRXDevice:   "USB",
		IonLinkInDev:     "USB",
	}.Normalize()
	window := Config{
		Callsign:       "N0CALL",
		Password:       "pw",
		GardopRXDevice: "USB",
		GardopTXDevice: "USB",
		IonLinkInDev:   "USB",
		IonLinkOutDev:  "USB",
		RigMode:        RigModeNone,
		PropEngine:     PropEngineBuiltin,
	}
	got := ApplySettingsWindow(saved, window)
	if got.GardopPath != "/opt/gardop" || got.GardopAudio != "nosound" || got.GardopTXDelayMs != 175 {
		t.Fatalf("hidden gardop keys = %+v", got)
	}
	if got.GardopStatusAddr != "127.0.0.1:8517" || got.ARDOPCWID != true || got.ARDOPBandwidth != "500MAX" {
		t.Fatalf("hidden ARDOP keys = %+v", got)
	}
	if got.IonLinkPath != "/opt/ionlink" || got.IonLinkManaged || got.IonLinkFlags != "--sim" || got.IonLinkBandwidth != "500" {
		t.Fatalf("hidden ionlink keys = %+v", got)
	}
}

func TestConfigUpgradeUnknownGardopRigAndDefaultAudio(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	unknown := []byte(`{
  "callsign": "N0CALL",
  "gardop_rig": "mystery",
  "rig_mode": "none",
  "ionlink_managed": false,
  "gardop_rx_device": "USB Audio Codec",
  "ionlink_in_dev": "Built-in Microphone"
}
`)
	if err := os.WriteFile(path, unknown, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if got.RigPTT {
		t.Fatal("unknown gardop_rig must not turn PTT via rig on")
	}
	if got.RigMode != RigModeNone {
		t.Fatalf("RigMode = %q", got.RigMode)
	}
	if !got.RadioAudioSplit() {
		t.Fatal("split audio should stay split on load")
	}

	got.GardopRXDevice = ""
	got.GardopTXDevice = ""
	got.IonLinkInDev = ""
	got.IonLinkOutDev = ""
	if err := got.SaveTo(path); err != nil {
		t.Fatalf("SaveTo: %v", err)
	}
	reloaded, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.GardopRXDevice != "" || reloaded.IonLinkInDev != "" {
		t.Fatalf("Default did not survive save and reload: %q %q", reloaded.GardopRXDevice, reloaded.IonLinkInDev)
	}
}

func TestLoadExistingIonLinkManagedTrue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"callsign":"N0CALL","ionlink_managed":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LoadFrom(path)
	if err != nil {
		t.Fatalf("LoadFrom: %v", err)
	}
	if !got.IonLinkManaged {
		t.Fatal("saved ionlink_managed true should stay on")
	}
	if err := got.SaveTo(path); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "ionlink_managed") {
		t.Fatalf("ionlink_managed should not be written: %s", raw)
	}
}
