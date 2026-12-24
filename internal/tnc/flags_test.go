package tnc

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func goFlagHelp(t *testing.T) string {
	t.Helper()
	fs := flag.NewFlagSet("gardop", flag.ContinueOnError)
	fs.Bool("status-json", false, "emit NDJSON status on stdout")
	fs.Float64("fft-hz", 0, "FFT reports per second")
	fs.String("status-addr", "", "optional TCP telemetry address")
	fs.String("rigctld-addr", "", "Hamlib rigctld address")
	var buf bytes.Buffer
	fs.SetOutput(&buf)
	fs.PrintDefaults()
	return buf.String()
}

func TestHelpHasFlag(t *testing.T) {
	goHelp := goFlagHelp(t)
	if !bytes.Contains([]byte(goHelp), []byte("-status-json")) {
		t.Fatalf("Go flag help =\n%s\nwant a one-dash -status-json line", goHelp)
	}

	twoDash := "Usage: gardop --status-json --fft-hz hz --status-addr addr --rigctld-addr addr\n"
	older := "Usage: gardop --port 8515 --call MYCALL\n"
	whole := "  -status-json\n  -status-json-extra\n  -status\n"

	cases := []struct {
		name string
		help string
		flag string
		want bool
	}{
		{name: "go help status-json", help: goHelp, flag: "--status-json", want: true},
		{name: "go help fft-hz", help: goHelp, flag: "fft-hz", want: true},
		{name: "go help status-addr", help: goHelp, flag: "--status-addr", want: true},
		{name: "go help rigctld-addr", help: goHelp, flag: "--rigctld-addr", want: true},
		{name: "go help missing", help: goHelp, flag: "--no-such-flag", want: false},
		{name: "two dash status-json", help: twoDash, flag: "--status-json", want: true},
		{name: "two dash bare name", help: twoDash, flag: "status-json", want: true},
		{name: "status does not match status-json", help: goHelp, flag: "status", want: false},
		{name: "status-json does not match longer name", help: whole, flag: "--status-json", want: true},
		{name: "status-json-extra is its own flag", help: "  -status-json-extra\n", flag: "--status-json", want: false},
		{name: "older binary", help: older, flag: "--status-json", want: false},
		{name: "older binary fft", help: older, flag: "--fft-hz", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HelpHasFlag(tc.help, tc.flag); got != tc.want {
				t.Fatalf("HelpHasFlag(%q) = %v, want %v\nhelp:\n%s", tc.flag, got, tc.want, tc.help)
			}
		})
	}
}

func TestSupportsFlagGoStyleHelp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell helper is Unix-specific")
	}
	resetFlagCache()
	dir := t.TempDir()
	bin := filepath.Join(dir, "gardop-go-help")
	help := goFlagHelp(t)
	script := "#!/bin/sh\ncat <<'EOF'\n" + help + "EOF\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if !SupportsFlag(bin, "--status-json") {
		t.Fatal("expected Go-style -status-json to count as --status-json")
	}
	if !SupportsFlag(bin, "--fft-hz") {
		t.Fatal("expected Go-style -fft-hz")
	}
	if SupportsFlag(bin, "status") {
		t.Fatal("status must not match -status-json")
	}

	old := filepath.Join(dir, "old-gardop")
	if err := os.WriteFile(old, []byte("#!/bin/sh\necho 'Usage: gardop --port 8515'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if SupportsFlag(old, "--status-json") {
		t.Fatal("older gardop should not advertise --status-json")
	}
}

func TestIonLinkHelpHasRigctldAddrBothDashStyles(t *testing.T) {
	goHelp := goFlagHelp(t)
	if !HelpHasFlag(goHelp, "--rigctld-addr") {
		t.Fatal("Go-style help should advertise rigctld-addr")
	}
	if !HelpHasFlag("ionlink --rigctld-addr host:port\n", "rigctld-addr") {
		t.Fatal("two-dash help should advertise rigctld-addr")
	}
	if HelpHasFlag("ionlink --rigctld-addr-extra\n", "--rigctld-addr") {
		t.Fatal("rigctld-addr must not match a longer flag name")
	}
}
