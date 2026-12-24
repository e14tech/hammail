package tnc

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// GardopBinaryName is the companion TNC executable shipped next to hammail.
func GardopBinaryName() string {
	if runtime.GOOS == "windows" {
		return "gardop.exe"
	}
	return "gardop"
}

// IonLinkBinaryName is the IonLink TNC executable looked up next to hammail.
func IonLinkBinaryName() string {
	if runtime.GOOS == "windows" {
		return "ionlink.exe"
	}
	return "ionlink"
}

// CompanionPath returns the gardop binary sitting next to exePath, if present.
func CompanionPath(exePath, name string) string {
	exePath = strings.TrimSpace(exePath)
	name = strings.TrimSpace(name)
	if exePath == "" || name == "" {
		return ""
	}
	candidate := filepath.Join(filepath.Dir(exePath), name)
	if isExecutableFile(candidate) {
		return candidate
	}
	return ""
}

// DiscoverGardop resolves the managed gardop binary.
//
// Order:
//  1. explicit user override (any path other than the bare default name)
//  2. companion binary next to the hammail executable
//  3. exec.LookPath("gardop")
func DiscoverGardop(configured, exePath string) (string, error) {
	path, _, err := DiscoverGardopPath(configured, exePath)
	return path, err
}

// DiscoverGardopPath resolves gardop and reports a saved path that was missing.
func DiscoverGardopPath(configured, exePath string) (string, string, error) {
	configured = strings.TrimSpace(configured)
	missing := ""
	if configured != "" && !isDefaultGardopName(configured) {
		if resolved, err := LookPath(configured); err == nil {
			return resolved, "", nil
		}
		missing = configured
	}

	if exePath == "" {
		if self, err := os.Executable(); err == nil {
			exePath = self
		}
	}
	if exePath != "" {
		if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
			exePath = resolved
		}
		if companion := CompanionPath(exePath, GardopBinaryName()); companion != "" {
			return companion, missing, nil
		}
		if runtime.GOOS == "windows" {
			if companion := CompanionPath(exePath, "gardop"); companion != "" {
				return companion, missing, nil
			}
		}
	}

	if found, err := exec.LookPath(DefaultGardopPath); err == nil {
		return found, missing, nil
	}
	if missing != "" {
		return "", missing, fmt.Errorf("gardop binary not found at %s, next to hammail, or on PATH", missing)
	}
	return "", "", fmt.Errorf("gardop binary not found next to hammail or on PATH")
}

func isDefaultGardopName(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return path == DefaultGardopPath || base == "gardop" || base == "gardop.exe"
}

// DiscoverIonLink resolves the managed ionlink binary.
//
// Order:
//  1. explicit user override (any path other than the bare default name)
//  2. companion binary next to the hammail executable
//  3. exec.LookPath("ionlink")
func DiscoverIonLink(configured, exePath string) (string, error) {
	path, _, err := DiscoverIonLinkPath(configured, exePath)
	return path, err
}

// DiscoverIonLinkPath resolves ionlink and reports a saved path that was missing.
func DiscoverIonLinkPath(configured, exePath string) (string, string, error) {
	configured = strings.TrimSpace(configured)
	missing := ""
	if configured != "" && !isDefaultIonLinkName(configured) {
		if resolved, err := LookPath(configured); err == nil {
			return resolved, "", nil
		}
		missing = configured
	}

	if exePath == "" {
		if self, err := os.Executable(); err == nil {
			exePath = self
		}
	}
	if exePath != "" {
		if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
			exePath = resolved
		}
		if companion := CompanionPath(exePath, IonLinkBinaryName()); companion != "" {
			return companion, missing, nil
		}
		if runtime.GOOS == "windows" {
			if companion := CompanionPath(exePath, "ionlink"); companion != "" {
				return companion, missing, nil
			}
		}
	}

	if found, err := exec.LookPath(DefaultIonLinkPath); err == nil {
		return found, missing, nil
	}
	if missing != "" {
		return "", missing, fmt.Errorf("ionlink binary not found at %s, next to hammail, or on PATH", missing)
	}
	return "", "", fmt.Errorf("ionlink binary not found next to hammail or on PATH")
}

func isDefaultIonLinkName(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return path == DefaultIonLinkPath || base == "ionlink" || base == "ionlink.exe"
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}
