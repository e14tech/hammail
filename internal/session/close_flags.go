package session

import "sync"

// CloseFlags records whether the current session failed to unkey or confirm exit.
// Notes from an older session generation are ignored.
type CloseFlags struct {
	mu    sync.Mutex
	gen   uint64
	unkey bool
	exit  bool
}

// Begin starts a new session and clears flags from the previous one.
func (f *CloseFlags) Begin() uint64 {
	return f.begin(true)
}

// BeginKeepExit starts a new session but keeps an unconfirmed-exit warning.
func (f *CloseFlags) BeginKeepExit() uint64 {
	return f.begin(false)
}

func (f *CloseFlags) begin(clearExit bool) uint64 {
	if f == nil {
		return 0
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gen++
	f.unkey = false
	if clearExit {
		f.exit = false
	}
	return f.gen
}

// NoteUnkey records a failed final unkey for gen.
func (f *CloseFlags) NoteUnkey(gen uint64) {
	f.note(gen, true, false)
}

// NoteExit records an unconfirmed modem exit for gen.
func (f *CloseFlags) NoteExit(gen uint64) {
	f.note(gen, false, true)
}

func (f *CloseFlags) note(gen uint64, unkey, exit bool) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if gen != f.gen {
		return
	}
	if unkey {
		f.unkey = true
	}
	if exit {
		f.exit = true
	}
}

// Warn reports whether the current session needs the stuck-transmit warning.
func (f *CloseFlags) Warn() bool {
	if f == nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.unkey || f.exit
}

// Generation returns the current session generation.
func (f *CloseFlags) Generation() uint64 {
	if f == nil {
		return 0
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.gen
}
