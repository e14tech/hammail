// Package audio enumerates capture and playback devices for HamMail Settings
// and resolves saved device selections to the values companion modems expect.
package audio

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	// DefaultLabel is the Settings dropdown entry for the system default device.
	DefaultLabel = "Default"
)

// Modem identifies the companion TNC whose device selector is being prepared.
type Modem int

const (
	// ModemGardop is the ARDOP companion. It accepts a device name substring or
	// a 0-based index within the capture or playback list.
	ModemGardop Modem = iota
	// ModemIonLink accepts a device name substring, malgo device ID, or "default".
	ModemIonLink
	// ModemIndexOnly is a companion that only accepts a live integer index.
	ModemIndexOnly
)

// Device is one live capture or playback endpoint.
type Device struct {
	Index     int // 0-based index in this capture or playback list
	ListIndex int // index printed by the companion --list-audio output
	Name      string
	ID        string
	Capture   bool
	Playback  bool
	IsDefault bool
}

// Catalog is the live capture and playback device lists.
type Catalog struct {
	Capture  []Device
	Playback []Device
	Source   string
}

// Choice is one Settings dropdown entry. Value is the stable config token.
type Choice struct {
	Label string
	Value string
}

// AcceptsName reports whether the modem can open a device by name or substring.
func AcceptsName(modem Modem) bool {
	return modem != ModemIndexOnly
}

// IsDefault reports whether sel means the system default device.
func IsDefault(sel string) bool {
	switch strings.ToLower(strings.TrimSpace(sel)) {
	case "", "default":
		return true
	default:
		return false
	}
}

// NormalizeSaved trims a saved device selector and maps Default to empty.
func NormalizeSaved(sel string) string {
	sel = strings.TrimSpace(sel)
	if IsDefault(sel) {
		return ""
	}
	return sel
}

// DevicesFor returns capture or playback endpoints from cat.
func (c Catalog) DevicesFor(capture bool) []Device {
	if capture {
		return c.Capture
	}
	return c.Playback
}

// StableName converts a saved selector into the stable device name that should
// be stored in config. Default stays empty. Legacy integer indexes are mapped
// to the current device name when that index still exists. Unmatched saved
// values are preserved so an unplugged radio is not wiped.
func StableName(saved string, devices []Device) string {
	saved = NormalizeSaved(saved)
	if saved == "" {
		return ""
	}
	if _, dev, err := ResolveLiveIndex(saved, devices); err == nil {
		if name := strings.TrimSpace(dev.Name); name != "" {
			return name
		}
	}
	return saved
}

// Choices builds human-readable dropdown entries. Default is first. A saved
// selector that is not currently present is appended so it stays visible.
func Choices(devices []Device, saved string) []Choice {
	out := []Choice{{Label: DefaultLabel, Value: ""}}
	seen := map[string]struct{}{}
	for _, dev := range devices {
		name := strings.TrimSpace(dev.Name)
		if name == "" || IsDefault(name) {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, Choice{Label: name, Value: name})
	}

	saved = strings.TrimSpace(saved)
	if saved == "" || IsDefault(saved) {
		return out
	}
	stable := StableName(saved, devices)
	if choiceContains(out, stable) || choiceContains(out, saved) {
		return out
	}
	out = append(out, Choice{Label: saved, Value: saved})
	return out
}

// SelectedChoice returns the dropdown value that should be shown for saved.
func SelectedChoice(devices []Device, saved string) string {
	if IsDefault(saved) {
		return ""
	}
	return StableName(saved, devices)
}

// ConfigValue converts Settings dropdown text into the stored config value.
// Default becomes empty. Known devices store the stable name, never a live
// integer index.
func ConfigValue(sel string, devices []Device) string {
	sel = strings.TrimSpace(sel)
	if IsDefault(sel) {
		return ""
	}
	return StableName(sel, devices)
}

// ResolveLiveIndex maps a saved selector onto the current live index of the
// matching device. Names are preferred. A legacy integer index is accepted
// when that index still exists in the current list.
func ResolveLiveIndex(saved string, devices []Device) (int, Device, error) {
	saved = strings.TrimSpace(saved)
	if IsDefault(saved) {
		return -1, Device{}, fmt.Errorf("audio: default device has no live index")
	}
	if len(devices) == 0 {
		return -1, Device{}, fmt.Errorf("audio: no devices available to match %q", saved)
	}

	if idx, err := strconv.Atoi(saved); err == nil {
		return matchInteger(saved, idx, devices)
	}

	want := strings.ToLower(saved)
	for i, dev := range devices {
		if strings.EqualFold(strings.TrimSpace(dev.ID), saved) {
			return liveIndex(i, dev), deviceAt(i, dev), nil
		}
	}
	for i, dev := range devices {
		if strings.EqualFold(strings.TrimSpace(dev.Name), saved) {
			return liveIndex(i, dev), deviceAt(i, dev), nil
		}
	}
	for i, dev := range devices {
		if strings.Contains(strings.ToLower(dev.Name), want) {
			return liveIndex(i, dev), deviceAt(i, dev), nil
		}
	}
	return -1, Device{}, fmt.Errorf("audio: no device matching %q", saved)
}

// LaunchArg converts a saved selector into the exact CLI value the modem
// expects. Name-capable modems receive the stable device name. Index-only
// modems receive the current live index of that named device. A missing
// device is never replaced with a different sound card.
func LaunchArg(saved string, devices []Device, modem Modem) (string, error) {
	saved = NormalizeSaved(saved)
	if saved == "" {
		return "", nil
	}

	idx, dev, err := ResolveLiveIndex(saved, devices)
	if err != nil {
		if AcceptsName(modem) {
			// Companion binaries can still match a typed name, and a missing
			// saved device should fail in the modem rather than silently
			// opening a different card.
			return saved, nil
		}
		return "", err
	}
	if AcceptsName(modem) {
		if name := strings.TrimSpace(dev.Name); name != "" {
			return name, nil
		}
		if id := strings.TrimSpace(dev.ID); id != "" {
			return id, nil
		}
		return saved, nil
	}
	return strconv.Itoa(idx), nil
}

func matchInteger(saved string, idx int, devices []Device) (int, Device, error) {
	for i, dev := range devices {
		if dev.Index == idx || dev.ListIndex == idx {
			return liveIndex(i, dev), deviceAt(i, dev), nil
		}
	}
	if idx >= 0 && idx < len(devices) {
		return liveIndex(idx, devices[idx]), deviceAt(idx, devices[idx]), nil
	}
	return -1, Device{}, fmt.Errorf("audio: no device index %s", saved)
}

func liveIndex(pos int, dev Device) int {
	if dev.Index >= 0 {
		return dev.Index
	}
	return pos
}

func deviceAt(pos int, dev Device) Device {
	if dev.Index < 0 {
		dev.Index = pos
	}
	return dev
}

func choiceContains(choices []Choice, value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	for _, choice := range choices {
		if strings.EqualFold(choice.Value, value) || strings.EqualFold(choice.Label, value) {
			return true
		}
	}
	return false
}
