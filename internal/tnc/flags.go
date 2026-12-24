package tnc

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode"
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
// Go's flag package prints one dash; other programs print two. The name is matched
// as a whole word so "status" does not match "-status-json".
func SupportsFlag(path, flagName string) bool {
	return HelpHasFlag(BinaryHelp(path), flagName)
}

// HelpHasFlag reports whether help text advertises flagName with one or two
// leading dashes, or as a bare name. The match is a whole word.
func HelpHasFlag(help, flagName string) bool {
	name := strings.TrimSpace(flagName)
	name = strings.TrimLeft(name, "-")
	if name == "" {
		return false
	}
	for i := 0; i < len(help); {
		if !isFlagNameByte(help[i]) {
			i++
			continue
		}
		start := i
		for i < len(help) && isFlagNameByte(help[i]) {
			i++
		}
		token := help[start:i]
		token = strings.TrimLeft(token, "-")
		if token == name {
			return true
		}
	}
	return false
}

func isFlagNameByte(b byte) bool {
	return b == '-' || b == '_' || unicode.IsLetter(rune(b)) || unicode.IsDigit(rune(b))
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
