package ui

import (
	"context"
	"errors"
	"testing"
)

func TestShouldReopenConnectPicker(t *testing.T) {
	fail := errors.New("connect timeout")
	cases := []struct {
		name         string
		radioSession bool
		err          error
		want         bool
	}{
		{name: "radio failure", radioSession: true, err: fail, want: true},
		{name: "radio abort", radioSession: true, err: context.Canceled, want: true},
		{name: "radio timeout", radioSession: true, err: context.DeadlineExceeded, want: true},
		{name: "radio success", radioSession: true, err: nil, want: false},
		{name: "telnet failure", radioSession: false, err: fail, want: false},
		{name: "telnet success", radioSession: false, err: nil, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldReopenConnectPicker(tc.radioSession, tc.err); got != tc.want {
				t.Fatalf("shouldReopenConnectPicker(%v, %v) = %v, want %v", tc.radioSession, tc.err, got, tc.want)
			}
		})
	}
}

func TestSessionDialogCloseReopensPickerAfterFailure(t *testing.T) {
	reopened := 0
	attach := func(dlg *sessionDialog) {
		dlg.onClosed = func() {
			if shouldReopenConnectPicker(true, pickerSessionErr(dlg.failed)) {
				reopened++
			}
		}
	}

	failedEarly := &sessionDialog{closed: true, finished: true, failed: true}
	attach(failedEarly)
	failedEarly.notifyClosed()
	if reopened != 1 {
		t.Fatalf("reopened = %d, want 1 after failed session closed early", reopened)
	}
	failedEarly.notifyClosed()
	if reopened != 1 {
		t.Fatalf("reopened = %d, want a single reopen", reopened)
	}

	success := &sessionDialog{finished: true, failed: false}
	attach(success)
	success.closed = true
	success.notifyClosed()
	if reopened != 1 {
		t.Fatalf("reopened = %d, want no reopen after successful session", reopened)
	}

	aborted := &sessionDialog{finished: true, failed: true}
	attach(aborted)
	aborted.closed = true
	aborted.notifyClosed()
	if reopened != 2 {
		t.Fatalf("reopened = %d, want reopen after aborted session close", reopened)
	}
}
