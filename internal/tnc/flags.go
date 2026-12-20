package tnc

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const flagProbeTimeout = 2 * time.Second

var (
	flagCacheMu sync.Mutex
	flagCache   = map[string]string{}
)

// BinaryHelp returns combined -h/--help output for a TNC binary.
func BinaryHelp(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	flagCacheMu.Lock()
	if cached, ok := flagCache[path]; ok {
		flagCacheMu.Unlock()
		return cached
	}
	flagCacheMu.Unlock()

	help := probeHelp(path)
	flagCacheMu.Lock()
	flagCache[path] = help
	flagCacheMu.Unlock()
	return help
}

// SupportsFlag reports whether help text advertises a long flag such as --status-json.
func SupportsFlag(path, flagName string) bool {
	flagName = strings.TrimSpace(flagName)
	if flagName == "" {
		return false
	}
	if !strings.HasPrefix(flagName, "-") {
		flagName = "--" + flagName
	}
	help := BinaryHelp(path)
	return strings.Contains(help, flagName)
}

func probeHelp(path string) string {
	for _, args := range [][]string{{"-h"}, {"--help"}, {"-help"}} {
		ctx, cancel := context.WithTimeout(context.Background(), flagProbeTimeout)
		cmd := exec.CommandContext(ctx, path, args...)
		out, _ := cmd.CombinedOutput()
		cancel()
		text := string(out)
		if strings.TrimSpace(text) != "" {
			return text
		}
	}
	return ""
}

func resetFlagCache() {
	flagCacheMu.Lock()
	flagCache = map[string]string{}
	flagCacheMu.Unlock()
}
