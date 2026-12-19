package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/la5nta/wl2k-go/transport/telnet"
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
		// UserConfigDir may ignore XDG on some platforms; still require a mailbox path.
		if cfg.MailboxDir == "" {
			t.Fatal("expected default mailbox dir")
		}
	}
}

func TestSaveLoadRoundTripAndPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hammail", "config.json")

	in := Config{
		Callsign:      " n0call ",
		Password:      " secret ",
		GridSquare:    " em12ab ",
		MailboxDir:    filepath.Join(dir, "mbox"),
		TelnetAddress: " cms.example:8772 ",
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
	if got := cfg.CMSAddress(); got != telnet.CMSAddress {
		t.Fatalf("CMSAddress = %q, want %q", got, telnet.CMSAddress)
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
