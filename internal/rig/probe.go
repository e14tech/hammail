package rig

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// ProbeResult is a live frequency/mode reading from rigctld.
type ProbeResult struct {
	FrequencyHz int64
	Mode        string
	PassbandHz  int
}

// Summary formats a short operator-facing probe result.
func (p ProbeResult) Summary() string {
	mhz := float64(p.FrequencyHz) / 1e6
	mode := strings.TrimSpace(p.Mode)
	if mode == "" {
		return fmt.Sprintf("%.6f MHz", mhz)
	}
	return fmt.Sprintf("%.6f MHz, %s", mhz, mode)
}

// ProbeRigctld connects to a rigctld listener and queries frequency and mode.
func ProbeRigctld(ctx context.Context, addr string) (ProbeResult, error) {
	if strings.TrimSpace(addr) == "" {
		addr = DefaultRigctldAddress
	}
	var last error
	for attempt := 0; attempt < 5; attempt++ {
		result, err := probeRigctldOnce(ctx, addr)
		if err == nil {
			return result, nil
		}
		last = err
		if ctx.Err() != nil {
			return ProbeResult{}, ctx.Err()
		}
		time.Sleep(50 * time.Millisecond)
	}
	return ProbeResult{}, last
}

func probeRigctldOnce(ctx context.Context, addr string) (ProbeResult, error) {
	client := OpenRigctld(addr)
	defer client.Close()

	hz, err := client.GetFrequencyHz(ctx)
	if err != nil {
		return ProbeResult{}, err
	}
	mode, passband, err := client.GetMode(ctx)
	if err != nil {
		return ProbeResult{FrequencyHz: hz}, err
	}
	return ProbeResult{FrequencyHz: hz, Mode: mode, PassbandHz: passband}, nil
}
