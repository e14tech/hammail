// Package version reports the HamMail application version.
package version

import (
	"runtime/debug"
	"strings"
)

// Default is the fallback version for local builds from a checkout.
const Default = "0.5.2"

// buildVersion is overridden at link time:
//
//	go build -ldflags "-X github.com/e14tech/hammail/internal/version.buildVersion=0.5.2"
var buildVersion string

// readBuildInfo is replaced in tests.
var readBuildInfo = debug.ReadBuildInfo

// String returns the application version without a leading "v".
//
// Resolution order:
//  1. -ldflags "-X github.com/e14tech/hammail/internal/version.buildVersion=..."
//  2. runtime/debug.ReadBuildInfo Main.Version when it is a real module version
//  3. Default
func String() string {
	return resolve(buildVersion, mainVersion())
}

// UserAgent returns a hammail/<version> token for HTTP and protocol identification.
func UserAgent() string {
	return "hammail/" + String()
}

func mainVersion() string {
	info, ok := readBuildInfo()
	if !ok || info == nil {
		return ""
	}
	return info.Main.Version
}

func resolve(ldflags, moduleVersion string) string {
	if v := normalize(ldflags); v != "" {
		return v
	}
	if v := moduleRelease(moduleVersion); v != "" {
		return v
	}
	return Default
}

func moduleRelease(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || v == "(devel)" {
		return ""
	}
	return normalize(v)
}

// normalize strips surrounding space and any leading "v" so callers can format
// "v"+String() without producing "vv0.5.2".
func normalize(v string) string {
	v = strings.TrimSpace(v)
	trimmed := strings.TrimLeft(v, "vV")
	if trimmed != v && trimmed != "" && trimmed[0] >= '0' && trimmed[0] <= '9' {
		return trimmed
	}
	return v
}
