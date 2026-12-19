package ui

import "errors"

var errSessionUnsuccessful = errors.New("session failed")

// shouldReopenConnectPicker reports whether closing a finished session dialog
// should return the operator to the radio Connect picker.
//
// Successful exchanges stay on the mailbox so new mail is visible. Failed,
// aborted, or cancelled radio sessions reopen the picker so the next gateway
// can be tried immediately.
func shouldReopenConnectPicker(radioSession bool, sessionErr error) bool {
	return radioSession && sessionErr != nil
}

func pickerSessionErr(failed bool) error {
	if failed {
		return errSessionUnsuccessful
	}
	return nil
}
