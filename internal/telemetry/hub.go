package telemetry

import "sync"

const maxFrameLog = 400

// Snapshot is the latest monitor state for UI rendering.
type Snapshot struct {
	Status    Status
	HasStatus bool
	Frames    []Frame
	FFT       FFT
	HasFFT    bool
}

// Hub stores the latest telemetry and fans events out to listeners.
type Hub struct {
	mu        sync.Mutex
	status    Status
	hasStatus bool
	frames    []Frame
	fft       FFT
	hasFFT    bool
	listeners []func(Event)
}

// Subscribe registers a listener. The returned function removes it.
func (h *Hub) Subscribe(fn func(Event)) func() {
	if h == nil || fn == nil {
		return func() {}
	}
	h.mu.Lock()
	h.listeners = append(h.listeners, fn)
	idx := len(h.listeners) - 1
	h.mu.Unlock()
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if idx >= 0 && idx < len(h.listeners) {
			h.listeners[idx] = nil
		}
	}
}

// Handle records an event and notifies listeners.
func (h *Hub) Handle(ev Event) {
	if h == nil {
		return
	}
	h.mu.Lock()
	switch ev.Type {
	case TypeStatus:
		if ev.Status != nil {
			h.status = *ev.Status
			h.hasStatus = true
		}
	case TypeFrame:
		if ev.Frame != nil {
			h.frames = append(h.frames, *ev.Frame)
			if len(h.frames) > maxFrameLog {
				h.frames = h.frames[len(h.frames)-maxFrameLog:]
			}
		}
	case TypeFFT:
		if ev.FFT != nil {
			h.fft = *ev.FFT
			h.hasFFT = true
		}
	}
	listeners := append([]func(Event){}, h.listeners...)
	h.mu.Unlock()
	for _, fn := range listeners {
		if fn != nil {
			fn(ev)
		}
	}
}

// Snapshot returns a copy of the current monitor state.
func (h *Hub) Snapshot() Snapshot {
	if h == nil {
		return Snapshot{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	frames := make([]Frame, len(h.frames))
	copy(frames, h.frames)
	return Snapshot{
		Status:    h.status,
		HasStatus: h.hasStatus,
		Frames:    frames,
		FFT:       h.fft,
		HasFFT:    h.hasFFT,
	}
}

// Reset clears stored telemetry.
func (h *Hub) Reset() {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.status = Status{}
	h.hasStatus = false
	h.frames = nil
	h.fft = FFT{}
	h.hasFFT = false
}
