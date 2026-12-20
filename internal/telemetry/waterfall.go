package telemetry

const (
	DefaultWaterfallWidth  = 320
	DefaultWaterfallHeight = 120
)

// AxisMarksHz are the frequency labels drawn under the waterfall.
var AxisMarksHz = []int{500, 1000, 1500, 2000, 2500}

// Waterfall is a scrolling FFT image. Newest spectrum is row 0.
type Waterfall struct {
	Width  int
	Height int
	MinHz  int
	MaxHz  int
	pix    []RGB
}

// NewWaterfall allocates a navy-filled waterfall.
func NewWaterfall(width, height int) *Waterfall {
	if width <= 0 {
		width = DefaultWaterfallWidth
	}
	if height <= 0 {
		height = DefaultWaterfallHeight
	}
	w := &Waterfall{
		Width:  width,
		Height: height,
		MinHz:  DefaultMinHz,
		MaxHz:  DefaultMaxHz,
		pix:    make([]RGB, width*height),
	}
	navy := Ramp(0)
	for i := range w.pix {
		w.pix[i] = navy
	}
	return w
}

// Pixel returns the color at x,y. Out-of-range coordinates return navy.
func (w *Waterfall) Pixel(x, y int) RGB {
	if w == nil || x < 0 || y < 0 || x >= w.Width || y >= w.Height {
		return Ramp(0)
	}
	return w.pix[y*w.Width+x]
}

// PushFFT shifts the image down one pixel and paints the new spectrum on row 0.
func (w *Waterfall) PushFFT(fft FFT) {
	if w == nil {
		return
	}
	if fft.MinHz > 0 {
		w.MinHz = fft.MinHz
	}
	if fft.MaxHz > w.MinHz {
		w.MaxHz = fft.MaxHz
	}
	if w.Height > 1 {
		shifted := make([]RGB, w.Width*(w.Height-1))
		copy(shifted, w.pix[:w.Width*(w.Height-1)])
		copy(w.pix[w.Width:], shifted)
	}
	for x := 0; x < w.Width; x++ {
		w.pix[x] = Ramp(sampleBins(fft.Bins, x, w.Width))
	}
}

// FreqAtX maps a waterfall column onto Hz using the current span.
func (w *Waterfall) FreqAtX(x int) float64 {
	if w == nil || w.Width <= 1 {
		return float64(DefaultMinHz)
	}
	if x < 0 {
		x = 0
	}
	if x >= w.Width {
		x = w.Width - 1
	}
	span := float64(w.MaxHz - w.MinHz)
	return float64(w.MinHz) + span*float64(x)/float64(w.Width-1)
}

// XAtFreq maps Hz onto a waterfall column.
func (w *Waterfall) XAtFreq(hz int) int {
	if w == nil || w.Width <= 1 || w.MaxHz <= w.MinHz {
		return 0
	}
	if hz <= w.MinHz {
		return 0
	}
	if hz >= w.MaxHz {
		return w.Width - 1
	}
	frac := float64(hz-w.MinHz) / float64(w.MaxHz-w.MinHz)
	x := int(frac*float64(w.Width-1) + 0.5)
	if x < 0 {
		return 0
	}
	if x >= w.Width {
		return w.Width - 1
	}
	return x
}

func sampleBins(bins []float64, x, width int) float64 {
	if len(bins) == 0 || width <= 0 {
		return 0
	}
	if len(bins) == 1 || width == 1 {
		return NormalizeBin(bins[0])
	}
	pos := float64(x) * float64(len(bins)-1) / float64(width-1)
	i := int(pos)
	if i >= len(bins)-1 {
		return NormalizeBin(bins[len(bins)-1])
	}
	frac := pos - float64(i)
	v := bins[i]*(1-frac) + bins[i+1]*frac
	return NormalizeBin(v)
}
