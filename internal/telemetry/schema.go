// Package telemetry parses the shared TNC NDJSON status stream used by
// gardop today and reusable for ionlink later.
package telemetry

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	TypeStatus = "status"
	TypeFrame  = "frame"
	TypeFFT    = "fft"

	StateDISC = "DISC"
	StateISS  = "ISS"
	StateIRS  = "IRS"
	StateFEC  = "FEC"
	StateBUSY = "BUSY"

	DirTX = "tx"
	DirRX = "rx"

	DefaultMinHz = 300
	DefaultMaxHz = 2800
)

// Event is one decoded NDJSON telemetry record.
type Event struct {
	Type   string  `json:"type"`
	TS     int64   `json:"ts,omitempty"`
	Status *Status `json:"-"`
	Frame  *Frame  `json:"-"`
	FFT    *FFT    `json:"-"`
}

// Status is a live TNC state snapshot.
type Status struct {
	Type    string  `json:"type"`
	State   string  `json:"state"`
	PTT     bool    `json:"ptt"`
	Busy    bool    `json:"busy"`
	MyCall  string  `json:"mycall"`
	Remote  string  `json:"remote"`
	Mode    string  `json:"mode"`
	SNRdB   float64 `json:"snr_db"`
	Quality int     `json:"quality"`
	RXLevel float64 `json:"rx_level"`
	TXBps   int     `json:"tx_bps"`
	RXBps   int     `json:"rx_bps"`
	TS      int64   `json:"ts"`
}

// Frame is one TX or RX control/data frame.
type Frame struct {
	Type   string `json:"type"`
	Dir    string `json:"dir"`
	Frame  string `json:"frame"`
	Detail string `json:"detail"`
	TS     int64  `json:"ts"`
}

// FFT is one spectrum snapshot for the waterfall.
type FFT struct {
	Type  string    `json:"type"`
	MinHz int       `json:"min_hz"`
	MaxHz int       `json:"max_hz"`
	Bins  []float64 `json:"bins"`
	TS    int64     `json:"ts"`
}

type envelope struct {
	Type string `json:"type"`
}

// ParseLine decodes one NDJSON telemetry line. Blank lines and unknown
// types are ignored with a nil event and nil error.
func ParseLine(line string) (*Event, error) {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil, nil
	}
	if line[0] != '{' {
		return nil, nil
	}
	var env envelope
	if err := json.Unmarshal([]byte(line), &env); err != nil {
		return nil, fmt.Errorf("telemetry json: %w", err)
	}
	switch strings.ToLower(strings.TrimSpace(env.Type)) {
	case TypeStatus:
		var st Status
		if err := json.Unmarshal([]byte(line), &st); err != nil {
			return nil, fmt.Errorf("telemetry status: %w", err)
		}
		st.Type = TypeStatus
		st.State = normalizeState(st.State)
		st.MyCall = strings.ToUpper(strings.TrimSpace(st.MyCall))
		st.Remote = strings.ToUpper(strings.TrimSpace(st.Remote))
		st.Mode = strings.TrimSpace(st.Mode)
		return &Event{Type: TypeStatus, TS: st.TS, Status: &st}, nil
	case TypeFrame:
		var fr Frame
		if err := json.Unmarshal([]byte(line), &fr); err != nil {
			return nil, fmt.Errorf("telemetry frame: %w", err)
		}
		fr.Type = TypeFrame
		fr.Dir = normalizeDir(fr.Dir)
		fr.Frame = strings.TrimSpace(fr.Frame)
		fr.Detail = strings.TrimSpace(fr.Detail)
		return &Event{Type: TypeFrame, TS: fr.TS, Frame: &fr}, nil
	case TypeFFT:
		var fft FFT
		if err := json.Unmarshal([]byte(line), &fft); err != nil {
			return nil, fmt.Errorf("telemetry fft: %w", err)
		}
		fft.Type = TypeFFT
		if fft.MinHz <= 0 {
			fft.MinHz = DefaultMinHz
		}
		if fft.MaxHz <= fft.MinHz {
			fft.MaxHz = DefaultMaxHz
		}
		return &Event{Type: TypeFFT, TS: fft.TS, FFT: &fft}, nil
	default:
		return nil, nil
	}
}

func normalizeState(state string) string {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case StateDISC, "DISCONNECT", "DISCONNECTED", "IDLE":
		return StateDISC
	case StateISS:
		return StateISS
	case StateIRS:
		return StateIRS
	case StateFEC:
		return StateFEC
	case StateBUSY:
		return StateBUSY
	default:
		return strings.ToUpper(strings.TrimSpace(state))
	}
}

func normalizeDir(dir string) string {
	switch strings.ToLower(strings.TrimSpace(dir)) {
	case DirTX, "transmit", "out":
		return DirTX
	case DirRX, "receive", "in":
		return DirRX
	default:
		return strings.ToLower(strings.TrimSpace(dir))
	}
}

// FormatFrame renders a compact log line for the TNC monitor.
func FormatFrame(fr Frame) string {
	dir := strings.ToUpper(fr.Dir)
	if dir == "" {
		dir = "?"
	}
	if fr.Detail == "" {
		return fmt.Sprintf("%s  %s", dir, fr.Frame)
	}
	return fmt.Sprintf("%s  %s  %s", dir, fr.Frame, fr.Detail)
}
