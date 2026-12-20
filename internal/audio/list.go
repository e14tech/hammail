package audio

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/e14tech/hammail/internal/tnc"
)

const listTimeout = 4 * time.Second

// ListOptions selects how live audio devices are enumerated.
type ListOptions struct {
	Modem  Modem
	Binary string
}

// List enumerates live capture and playback devices. Companion modem
// `--list-audio` output is preferred so Settings matches the device names
// gardop or ionlink will open. If that binary is missing or fails, HamMail
// falls back to PulseAudio/PipeWire or ALSA names.
func List(opt ListOptions) Catalog {
	if cat, err := listCompanion(opt); err == nil && (len(cat.Capture) > 0 || len(cat.Playback) > 0) {
		return cat
	}
	return ListOS()
}

// ListOS enumerates devices from the host audio stack.
func ListOS() Catalog {
	switch runtime.GOOS {
	case "linux":
		if cat, ok := listPulse(); ok {
			return cat
		}
		return listALSA()
	default:
		return Catalog{Source: "os"}
	}
}

func listCompanion(opt ListOptions) (Catalog, error) {
	path := strings.TrimSpace(opt.Binary)
	if path == "" {
		return Catalog{}, errNoCompanion
	}
	resolved, err := tnc.LookPath(path)
	if err != nil {
		return Catalog{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, resolved, "--list-audio")
	out, err := cmd.CombinedOutput()
	text := string(out)
	if err != nil && strings.TrimSpace(text) == "" {
		return Catalog{}, err
	}
	switch opt.Modem {
	case ModemIonLink:
		cat := ParseIonLinkList(text)
		if len(cat.Capture) == 0 && len(cat.Playback) == 0 {
			if err != nil {
				return Catalog{}, err
			}
		}
		return cat, nil
	default:
		cat := ParseGardopList(text)
		if len(cat.Capture) == 0 && len(cat.Playback) == 0 {
			if err != nil {
				return Catalog{}, err
			}
		}
		return cat, nil
	}
}

func listPulse() (Catalog, bool) {
	if _, err := exec.LookPath("pactl"); err != nil {
		return Catalog{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
	defer cancel()
	sources, srcErr := exec.CommandContext(ctx, "pactl", "list", "short", "sources").CombinedOutput()
	sinks, sinkErr := exec.CommandContext(ctx, "pactl", "list", "short", "sinks").CombinedOutput()
	if srcErr != nil && sinkErr != nil {
		return Catalog{}, false
	}
	cat := Catalog{
		Capture:  ParsePactlShort(string(sources), true),
		Playback: ParsePactlShort(string(sinks), false),
		Source:   "pulse",
	}
	if len(cat.Capture) == 0 && len(cat.Playback) == 0 {
		return Catalog{}, false
	}
	return cat, true
}

func listALSA() Catalog {
	cat := Catalog{Source: "alsa"}
	if _, err := exec.LookPath("arecord"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
		out, err := exec.CommandContext(ctx, "arecord", "-l").CombinedOutput()
		cancel()
		if err == nil {
			cat.Capture = ParseALSAHardware(string(out), true)
		}
	}
	if _, err := exec.LookPath("aplay"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), listTimeout)
		out, err := exec.CommandContext(ctx, "aplay", "-l").CombinedOutput()
		cancel()
		if err == nil {
			cat.Playback = ParseALSAHardware(string(out), false)
		}
	}
	return cat
}

var errNoCompanion = errString("companion audio lister is not configured")

type errString string

func (e errString) Error() string { return string(e) }
