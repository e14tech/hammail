package rig

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// DiscoverSerialPorts returns likely CAT serial devices for the current OS.
func DiscoverSerialPorts() []string {
	return discoverSerialPorts(runtime.GOOS, filepath.Glob, os.Stat)
}

func discoverSerialPorts(goos string, glob func(string) ([]string, error), stat func(string) (os.FileInfo, error)) []string {
	var patterns []string
	switch goos {
	case "linux":
		patterns = []string{
			"/dev/serial/by-id/*",
			"/dev/ttyUSB*",
			"/dev/ttyACM*",
		}
	case "darwin":
		patterns = []string{"/dev/cu.*"}
	case "windows":
		return discoverWindowsCOMPorts(stat)
	default:
		patterns = []string{
			"/dev/ttyUSB*",
			"/dev/ttyACM*",
			"/dev/cuaU*",
			"/dev/cu*",
		}
	}

	seen := map[string]struct{}{}
	var ports []string
	for _, pattern := range patterns {
		matches, err := glob(pattern)
		if err != nil {
			continue
		}
		sort.Strings(matches)
		for _, match := range matches {
			match = strings.TrimSpace(match)
			if match == "" || skipSerialPort(goos, match) {
				continue
			}
			if _, err := stat(match); err != nil {
				continue
			}
			if _, ok := seen[match]; ok {
				continue
			}
			seen[match] = struct{}{}
			ports = append(ports, match)
		}
	}
	return ports
}

func skipSerialPort(goos, path string) bool {
	base := filepath.Base(path)
	switch goos {
	case "darwin":
		lower := strings.ToLower(base)
		if strings.Contains(lower, "bluetooth") || strings.Contains(lower, "debug-console") {
			return true
		}
	}
	return false
}

func discoverWindowsCOMPorts(stat func(string) (os.FileInfo, error)) []string {
	var ports []string
	for i := 1; i <= 32; i++ {
		name := "COM" + strconv.Itoa(i)
		if _, err := stat(`\\.\` + name); err == nil {
			ports = append(ports, name)
			continue
		}
		if _, err := stat(name); err == nil {
			ports = append(ports, name)
		}
	}
	return ports
}
