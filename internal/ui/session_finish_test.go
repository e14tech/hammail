package ui

import (
	"context"
	"errors"
	"testing"
)

func TestFinishErrorText(t *testing.T) {
	early := errors.New("rigctld is not running")
	cases := []struct {
		name       string
		err        error
		errShown   bool
		stuckShown bool
		status     string
		logLine    string
	}{
		{"early error", early, false, false, early.Error(), early.Error()},
		{"early error with stuck warning", early, false, true, "", early.Error()},
		{"cancelled before any event", context.Canceled, false, false, "Session aborted", "Session aborted"},
		{"error already shown by an event", early, true, false, "", ""},
		{"nil error", nil, false, false, "", ""},
	}
	for _, tc := range cases {
		status, logLine := finishErrorText(tc.err, tc.errShown, tc.stuckShown)
		if status != tc.status || logLine != tc.logLine {
			t.Fatalf("%s: status %q log %q, want %q %q", tc.name, status, logLine, tc.status, tc.logLine)
		}
	}
}
