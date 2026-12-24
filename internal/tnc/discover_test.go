package tnc

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDiscoverGardopPrefersCompanionThenPATH(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hammail")
	if err := os.WriteFile(exe, []byte("hammail"), 0o755); err != nil {
		t.Fatal(err)
	}
	companion := filepath.Join(dir, GardopBinaryName())
	if err := os.WriteFile(companion, []byte("gardop"), 0o755); err != nil {
		t.Fatal(err)
	}

	got, err := DiscoverGardop("gardop", exe)
	if err != nil {
		t.Fatalf("DiscoverGardop: %v", err)
	}
	if got != companion {
		t.Fatalf("companion path = %q, want %q", got, companion)
	}

	override := filepath.Join(dir, "custom-gardop")
	if err := os.WriteFile(override, []byte("custom"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err = DiscoverGardop(override, exe)
	if err != nil {
		t.Fatalf("override: %v", err)
	}
	if got != override {
		t.Fatalf("override path = %q, want %q", got, override)
	}
}

func TestDiscoverGardopFallsBackToPATH(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hammail")
	if err := os.WriteFile(exe, []byte("hammail"), 0o755); err != nil {
		t.Fatal(err)
	}

	pathDir := t.TempDir()
	name := "gardop"
	if runtime.GOOS == "windows" {
		name = "gardop.exe"
	}
	onPath := filepath.Join(pathDir, name)
	if err := os.WriteFile(onPath, []byte("gardop"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", pathDir)

	got, err := DiscoverGardop("", exe)
	if err != nil {
		t.Fatalf("DiscoverGardop PATH: %v", err)
	}
	if got != onPath {
		t.Fatalf("PATH path = %q, want %q", got, onPath)
	}
}

func TestDiscoverGardopFallsBackWhenSavedPathMissing(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hammail")
	if err := os.WriteFile(exe, []byte("hammail"), 0o755); err != nil {
		t.Fatal(err)
	}
	companion := filepath.Join(dir, GardopBinaryName())
	if err := os.WriteFile(companion, []byte("gardop"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, missing, err := DiscoverGardopPath(filepath.Join(dir, "missing-gardop"), exe)
	if err != nil {
		t.Fatalf("DiscoverGardopPath: %v", err)
	}
	if missing == "" || got != companion {
		t.Fatalf("fallback = %q missing = %q, want companion %q", got, missing, companion)
	}
}

func TestCompanionPathMissing(t *testing.T) {
	if got := CompanionPath(filepath.Join(t.TempDir(), "hammail"), GardopBinaryName()); got != "" {
		t.Fatalf("missing companion = %q", got)
	}
}

func TestDiscoverIonLinkPrefersCompanionThenPATH(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hammail")
	if err := os.WriteFile(exe, []byte("hammail"), 0o755); err != nil {
		t.Fatal(err)
	}
	companion := filepath.Join(dir, IonLinkBinaryName())
	if err := os.WriteFile(companion, []byte("ionlink"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := DiscoverIonLink("ionlink", exe)
	if err != nil {
		t.Fatalf("DiscoverIonLink: %v", err)
	}
	if got != companion {
		t.Fatalf("companion path = %q, want %q", got, companion)
	}

	missing := t.TempDir()
	missingExe := filepath.Join(missing, "hammail")
	if err := os.WriteFile(missingExe, []byte("hammail"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", missing)
	if _, err := DiscoverIonLink("", missingExe); err == nil || !strings.Contains(err.Error(), "ionlink") {
		t.Fatalf("missing ionlink error = %v", err)
	}
}

func TestSupportsFlagFromHelp(t *testing.T) {
	resetFlagCache()
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-gardop")
	script := "#!/bin/sh\necho 'Usage: gardop --status-json --status-addr addr'\n"
	if runtime.GOOS == "windows" {
		t.Skip("shell helper is Unix-specific")
	}
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if !SupportsFlag(bin, "--status-json") {
		t.Fatal("expected --status-json support")
	}
	if SupportsFlag(bin, "--no-such-flag") {
		t.Fatal("did not expect unknown flag")
	}

	old := filepath.Join(dir, "old-gardop")
	if err := os.WriteFile(old, []byte("#!/bin/sh\necho 'Usage: gardop --port 8515'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if SupportsFlag(old, "status-json") {
		t.Fatal("older gardop should not advertise --status-json")
	}
}
