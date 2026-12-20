package audio

import (
	"bufio"
	"strconv"
	"strings"
)

// ParseGardopList parses `gardop --list-audio` output.
//
//	capture:
//	  [0] USB Audio Codec
//	playback:
//	  [2] USB Audio Codec
func ParseGardopList(text string) Catalog {
	var cat Catalog
	cat.Source = "gardop"
	section := ""
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		switch {
		case strings.HasPrefix(lower, "capture"):
			section = "capture"
			continue
		case strings.HasPrefix(lower, "playback"):
			section = "playback"
			continue
		case strings.HasPrefix(lower, "no audio"):
			continue
		case strings.HasPrefix(lower, "live malgo"):
			continue
		}
		idx, name, ok := parseIndexedName(line)
		if !ok || name == "" {
			continue
		}
		dev := Device{ListIndex: idx, Name: name}
		switch section {
		case "playback":
			dev.Playback = true
			dev.Index = len(cat.Playback)
			cat.Playback = append(cat.Playback, dev)
		default:
			dev.Capture = true
			dev.Index = len(cat.Capture)
			cat.Capture = append(cat.Capture, dev)
		}
	}
	return cat
}

// ParseIonLinkList parses `ionlink --list-audio` output.
//
//	capture	<id>	<name>
//	playback	<id>	<name> default
func ParseIonLinkList(text string) Catalog {
	var cat Catalog
	cat.Source = "ionlink"
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		kind, id, name, isDefault, ok := parseIonLinkLine(line)
		if !ok || name == "" {
			continue
		}
		dev := Device{Name: name, ID: id, IsDefault: isDefault}
		switch kind {
		case "playback":
			dev.Playback = true
			dev.Index = len(cat.Playback)
			dev.ListIndex = dev.Index
			cat.Playback = append(cat.Playback, dev)
		default:
			dev.Capture = true
			dev.Index = len(cat.Capture)
			dev.ListIndex = dev.Index
			cat.Capture = append(cat.Capture, dev)
		}
	}
	return cat
}

// ParsePactlShort parses `pactl list short sources|sinks`.
func ParsePactlShort(text string, capture bool) []Device {
	var out []Device
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimSpace(fields[1])
		if name == "" {
			continue
		}
		if capture && strings.HasSuffix(strings.ToLower(name), ".monitor") {
			continue
		}
		idx, _ := strconv.Atoi(fields[0])
		dev := Device{
			Index:     len(out),
			ListIndex: idx,
			Name:      name,
			ID:        name,
			Capture:   capture,
			Playback:  !capture,
		}
		out = append(out, dev)
	}
	return out
}

// ParseALSAHardware parses `arecord -l` or `aplay -l`.
func ParseALSAHardware(text string, capture bool) []Device {
	var out []Device
	scanner := bufio.NewScanner(strings.NewReader(text))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(strings.ToLower(line), "card ") {
			continue
		}
		name := alsaCardName(line)
		if name == "" {
			continue
		}
		dev := Device{
			Index:     len(out),
			ListIndex: len(out),
			Name:      name,
			Capture:   capture,
			Playback:  !capture,
		}
		out = append(out, dev)
	}
	return out
}

func parseIndexedName(line string) (int, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return 0, "", false
	}
	if strings.HasPrefix(line, "[") {
		end := strings.Index(line, "]")
		if end <= 1 {
			return 0, "", false
		}
		idx, err := strconv.Atoi(strings.TrimSpace(line[1:end]))
		if err != nil {
			return 0, "", false
		}
		return idx, strings.TrimSpace(line[end+1:]), true
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0, "", false
	}
	idxText := strings.TrimSuffix(fields[0], ":")
	idx, err := strconv.Atoi(idxText)
	if err != nil {
		return 0, "", false
	}
	return idx, strings.TrimSpace(strings.TrimPrefix(line, fields[0])), true
}

func parseIonLinkLine(line string) (kind, id, name string, isDefault bool, ok bool) {
	parts := strings.Split(line, "\t")
	if len(parts) < 3 {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			return "", "", "", false, false
		}
		kind = strings.ToLower(fields[0])
		id = fields[1]
		name = strings.Join(fields[2:], " ")
	} else {
		kind = strings.ToLower(strings.TrimSpace(parts[0]))
		id = strings.TrimSpace(parts[1])
		name = strings.TrimSpace(strings.Join(parts[2:], "\t"))
	}
	if kind != "capture" && kind != "playback" {
		return "", "", "", false, false
	}
	if strings.HasSuffix(strings.ToLower(name), " default") {
		isDefault = true
		name = strings.TrimSpace(name[:len(name)-len(" default")])
	}
	return kind, id, name, isDefault, name != ""
}

func alsaCardName(line string) string {
	// card 1: Device [USB Audio CODEC], device 0: USB Audio [USB Audio]
	if i := strings.Index(line, "["); i >= 0 {
		if j := strings.Index(line[i:], "]"); j > 1 {
			return strings.TrimSpace(line[i+1 : i+j])
		}
	}
	return ""
}
