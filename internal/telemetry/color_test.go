package telemetry

import "testing"

func TestRampStops(t *testing.T) {
	navy := Ramp(0)
	if navy.R > 10 || navy.G > 16 || navy.B < 20 {
		t.Fatalf("Ramp(0) = %+v, want dark navy", navy)
	}
	blue := Ramp(0.25)
	if blue.B <= blue.R || blue.B <= blue.G {
		t.Fatalf("Ramp(0.25) = %+v, want blue-dominant", blue)
	}
	cyan := Ramp(0.50)
	if cyan.G < 150 || cyan.B < 150 || cyan.R > 40 {
		t.Fatalf("Ramp(0.50) = %+v, want cyan", cyan)
	}
	yellow := Ramp(0.75)
	if yellow.R < 180 || yellow.G < 180 || yellow.B > 80 {
		t.Fatalf("Ramp(0.75) = %+v, want yellow", yellow)
	}
	red := Ramp(1)
	if red.R < 180 || red.G > 60 || red.B > 60 {
		t.Fatalf("Ramp(1) = %+v, want red", red)
	}
}

func TestRampClampsAndPacks(t *testing.T) {
	if Ramp(-1) != Ramp(0) {
		t.Fatal("Ramp should clamp below 0")
	}
	if Ramp(2) != Ramp(1) {
		t.Fatal("Ramp should clamp above 1")
	}
	packed := Ramp(1).Packed()
	if packed&0xff000000 != 0xff000000 {
		t.Fatalf("packed alpha missing: %#x", packed)
	}
}

func TestNormalizeBin(t *testing.T) {
	if got := NormalizeBin(0.4); got != 0.4 {
		t.Fatalf("unit bin = %v", got)
	}
	if got := NormalizeBin(255); got != 1 {
		t.Fatalf("8-bit bin = %v", got)
	}
	if got := NormalizeBin(-100); got != 0 {
		t.Fatalf("floor dBFS = %v", got)
	}
	if got := NormalizeBin(-50); got < 0.49 || got > 0.51 {
		t.Fatalf("mid dBFS = %v", got)
	}
	if got := NormalizeBin(0); got != 0 {
		t.Fatalf("0 dBFS / unit zero = %v", got)
	}
}

func TestWaterfallShiftAndAxis(t *testing.T) {
	w := NewWaterfall(50, 3)
	bins := make([]float64, 50)
	bins[24] = 1
	w.PushFFT(FFT{MinHz: 300, MaxHz: 2800, Bins: bins})
	top := w.Pixel(24, 0)
	if top.R < 180 {
		t.Fatalf("hot bin color = %+v, want red-ish", top)
	}
	w.PushFFT(FFT{MinHz: 300, MaxHz: 2800, Bins: make([]float64, 50)})
	shifted := w.Pixel(24, 1)
	if shifted != top {
		t.Fatalf("shifted pixel = %+v, want %+v", shifted, top)
	}
	if w.XAtFreq(500) <= w.XAtFreq(300) {
		t.Fatal("500 Hz should sit to the right of 300 Hz")
	}
	if w.XAtFreq(2500) >= w.XAtFreq(2800) {
		t.Fatal("2500 Hz should sit left of 2800 Hz")
	}
	if AxisMarksHz[0] != 500 || AxisMarksHz[len(AxisMarksHz)-1] != 2500 {
		t.Fatalf("axis marks = %v", AxisMarksHz)
	}
}
