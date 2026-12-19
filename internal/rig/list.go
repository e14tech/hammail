package rig

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const listTimeout = 8 * time.Second

// Model is one radio backend from `rigctld --list`.
type Model struct {
	ID           int
	Manufacturer string
	Name         string
	Version      string
	Status       string
	Macro        string
}

// Label is the Settings display string for a model.
func (m Model) Label() string {
	mfg := strings.TrimSpace(m.Manufacturer)
	name := strings.TrimSpace(m.Name)
	switch {
	case mfg != "" && name != "":
		return fmt.Sprintf("%d  %s %s", m.ID, mfg, name)
	case name != "":
		return fmt.Sprintf("%d  %s", m.ID, name)
	default:
		return strconv.Itoa(m.ID)
	}
}

// ParseRigctldList parses `rigctld --list` / `rigctl -l` output.
// Manufacturer and model names may contain spaces, so columns are taken from
// the header when present.
func ParseRigctldList(output string) []Model {
	lines := strings.Split(output, "\n")
	cols := listColumns{}
	var models []Model
	for _, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if isListHeader(line) {
			cols = parseListHeader(line)
			continue
		}
		model, ok := parseListRow(line, cols)
		if !ok {
			continue
		}
		models = append(models, model)
	}
	return models
}

// FilterModels returns models whose ID, manufacturer, name, or macro contain query.
func FilterModels(models []Model, query string) []Model {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		out := make([]Model, len(models))
		copy(out, models)
		return out
	}
	tokens := strings.Fields(query)
	var out []Model
	for _, m := range models {
		hay := strings.ToLower(strings.Join([]string{
			strconv.Itoa(m.ID),
			m.Manufacturer,
			m.Name,
			m.Macro,
			m.Label(),
		}, " "))
		matched := true
		for _, token := range tokens {
			if !strings.Contains(hay, token) {
				matched = false
				break
			}
		}
		if matched {
			out = append(out, m)
		}
	}
	return out
}

// ListModels runs `rigctld --list` and parses the supported radios.
func ListModels(ctx context.Context, binary string) ([]Model, error) {
	path, err := LookPath(binary)
	if err != nil {
		return nil, missingRigctldError(binary, err)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, listTimeout)
		defer cancel()
	}

	out, err := runRigctldList(ctx, path, "--list")
	if err != nil {
		out, err = runRigctldList(ctx, path, "-l")
		if err != nil {
			return nil, err
		}
	}
	models := ParseRigctldList(out)
	if len(models) == 0 {
		return nil, fmt.Errorf("rigctld --list returned no radio models")
	}
	return models, nil
}

func runRigctldList(ctx context.Context, path, flag string) (string, error) {
	cmd := exec.CommandContext(ctx, path, flag)
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if ee, ok := err.(*exec.ExitError); ok {
			stderr := strings.TrimSpace(string(ee.Stderr))
			if stderr != "" {
				msg = stderr
			}
		}
		if msg != "" {
			return "", fmt.Errorf("rigctld %s: %w (%s)", flag, err, msg)
		}
		return "", fmt.Errorf("rigctld %s: %w", flag, err)
	}
	return string(out), nil
}

type listColumns struct {
	mfg     int
	model   int
	version int
	status  int
	macro   int
	ok      bool
}

func isListHeader(line string) bool {
	lower := strings.ToLower(line)
	return strings.Contains(lower, "mfg") && strings.Contains(lower, "model") && strings.Contains(line, "Rig")
}

func parseListHeader(line string) listColumns {
	return listColumns{
		mfg:     indexFold(line, "Mfg"),
		model:   indexFold(line, "Model"),
		version: indexFold(line, "Version"),
		status:  indexFold(line, "Status"),
		macro:   indexFold(line, "Macro"),
		ok:      true,
	}
}

func parseListRow(line string, cols listColumns) (Model, bool) {
	trim := strings.TrimSpace(line)
	if trim == "" || !unicode.IsDigit(rune(trim[0])) {
		return Model{}, false
	}
	idField := strings.Fields(trim)[0]
	id, err := strconv.Atoi(idField)
	if err != nil || id <= 0 {
		return Model{}, false
	}

	if cols.ok && cols.mfg >= 0 && cols.model > cols.mfg {
		model := Model{
			ID:           id,
			Manufacturer: sliceCol(line, cols.mfg, cols.model),
			Name:         sliceCol(line, cols.model, cols.version),
			Version:      sliceCol(line, cols.version, cols.status),
			Status:       sliceCol(line, cols.status, cols.macro),
			Macro:        sliceCol(line, cols.macro, -1),
		}
		if model.Name != "" && (model.Version == "" || looksLikeVersion(model.Version) || cols.version < 0) {
			return model, true
		}
	}

	fields := strings.Fields(trim)
	if len(fields) < 3 {
		return Model{ID: id, Name: strings.Join(fields[1:], " ")}, true
	}
	model := Model{ID: id}
	rest := fields[1:]
	if n := len(rest); n >= 1 && strings.HasPrefix(rest[n-1], "RIG_MODEL_") {
		model.Macro = rest[n-1]
		rest = rest[:n-1]
	}
	if n := len(rest); n >= 1 && isListStatus(rest[n-1]) {
		model.Status = rest[n-1]
		rest = rest[:n-1]
	}
	if n := len(rest); n >= 1 && looksLikeVersion(rest[n-1]) {
		model.Version = rest[n-1]
		rest = rest[:n-1]
	}
	if len(rest) == 0 {
		return model, true
	}
	model.Manufacturer = rest[0]
	if len(rest) > 1 {
		model.Name = strings.Join(rest[1:], " ")
	}
	return model, true
}

func sliceCol(line string, start, end int) string {
	if start < 0 {
		return ""
	}
	if start > len(line) {
		return ""
	}
	if end < 0 || end > len(line) {
		return strings.TrimSpace(line[start:])
	}
	if end < start {
		return strings.TrimSpace(line[start:])
	}
	return strings.TrimSpace(line[start:end])
}

func indexFold(s, substr string) int {
	return strings.Index(strings.ToLower(s), strings.ToLower(substr))
}

func isListStatus(s string) bool {
	switch strings.ToLower(s) {
	case "stable", "beta", "alpha", "untested", "experimental", "bug":
		return true
	default:
		return false
	}
}

func looksLikeVersion(s string) bool {
	if s == "" {
		return false
	}
	dot := false
	for _, r := range s {
		if r == '.' {
			dot = true
			continue
		}
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return dot
}
