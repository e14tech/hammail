package telemetry

import "math"

// RGB is an 8-bit waterfall color.
type RGB struct {
	R, G, B uint8
}

// Packed returns a Qt-style 0xffRRGGBB pixel.
func (c RGB) Packed() uint32 {
	return 0xff000000 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

// Ramp maps a normalized 0..1 intensity onto the Winlink-style waterfall
// ramp: dark navy -> blue -> cyan -> yellow -> red.
func Ramp(t float64) RGB {
	t = clamp01(t)
	stops := []RGB{
		{R: 4, G: 8, B: 28},     // dark navy
		{R: 12, G: 48, B: 160},  // blue
		{R: 0, G: 196, B: 220},  // cyan
		{R: 240, G: 220, B: 32}, // yellow
		{R: 220, G: 24, B: 24},  // red
	}
	if t <= 0 {
		return stops[0]
	}
	if t >= 1 {
		return stops[len(stops)-1]
	}
	scaled := t * float64(len(stops)-1)
	i := int(math.Floor(scaled))
	if i >= len(stops)-1 {
		return stops[len(stops)-1]
	}
	frac := scaled - float64(i)
	return lerpRGB(stops[i], stops[i+1], frac)
}

// NormalizeBin maps a raw FFT bin onto 0..1. gardop v0.4 reports dBFS in
// [-100, 0]. Values in 0..1 are used as-is and 0..255 are treated as 8-bit
// magnitudes.
func NormalizeBin(v float64) float64 {
	switch {
	case math.IsNaN(v) || math.IsInf(v, 0):
		return 0
	case v < 0:
		return clamp01((v + 100) / 100)
	case v <= 1:
		return v
	case v <= 255:
		return v / 255
	default:
		return 1
	}
}

func lerpRGB(a, b RGB, t float64) RGB {
	t = clamp01(t)
	return RGB{
		R: uint8(math.Round(float64(a.R) + (float64(b.R)-float64(a.R))*t)),
		G: uint8(math.Round(float64(a.G) + (float64(b.G)-float64(a.G))*t)),
		B: uint8(math.Round(float64(a.B) + (float64(b.B)-float64(a.B))*t)),
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
