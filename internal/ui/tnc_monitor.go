package ui

import (
	"fmt"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"github.com/e14tech/hammail/internal/ionlink"
	"github.com/e14tech/hammail/internal/telemetry"
)

const (
	waterfallAxisHeight = 18
	ledOffStyle         = "background:#3a3a3a;border:1px solid #222;border-radius:7px;"
	ledPTTStyle         = "background:#e02020;border:1px solid #7a1010;border-radius:7px;"
	ledBusyStyle        = "background:#e0a020;border:1px solid #7a5810;border-radius:7px;"
)

// tncMonitorPanel is the Winlink-style TNC status, waterfall, and frame log.
type tncMonitorPanel struct {
	root       *qt.QWidget
	waterfall  *waterfallWidget
	pttLED     *qt.QLabel
	busyLED    *qt.QLabel
	state      *qt.QLabel
	remote     *qt.QLabel
	mode       *qt.QLabel
	snr        *qt.QLabel
	quality    *qt.QLabel
	rxLevel    *qt.QProgressBar
	rates      *qt.QLabel
	frames     *qt.QPlainTextEdit
	hint       *qt.QLabel
	levelLabel *qt.QLabel
	ionLink    bool
}

type waterfallWidget struct {
	widget *qt.QWidget
	image  *qt.QImage
	fall   *telemetry.Waterfall
}

type tncMonitorWindow struct {
	dialog *qt.QDialog
	panel  *tncMonitorPanel
}

func newTNCMonitorPanel(parent *qt.QWidget) *tncMonitorPanel {
	p := &tncMonitorPanel{
		root: qt.NewQWidget(parent),
	}
	layout := qt.NewQVBoxLayout(p.root)
	p.root.SetLayout(layout.QLayout)

	p.waterfall = newWaterfallWidget(p.root)
	layout.AddWidget(p.waterfall.widget)

	strip := qt.NewQHBoxLayout2()
	layout.AddLayout(strip.QLayout)
	p.pttLED = newLED(p.root, "PTT")
	p.busyLED = newLED(p.root, "BUSY")
	strip.AddWidget(p.pttLED.QWidget)
	strip.AddWidget(qt.NewQLabel5("PTT", p.root).QWidget)
	strip.AddWidget(p.busyLED.QWidget)
	strip.AddWidget(qt.NewQLabel5("BUSY", p.root).QWidget)

	p.state = qt.NewQLabel5("DISC", p.root)
	p.state.SetStyleSheet("font-weight:600;padding:1px 8px;border:1px solid #888;border-radius:3px;")
	p.remote = qt.NewQLabel5("—", p.root)
	p.mode = qt.NewQLabel5("—", p.root)
	p.snr = qt.NewQLabel5("SNR —", p.root)
	p.quality = qt.NewQLabel5("Q —", p.root)
	p.rates = qt.NewQLabel5("TX 0 / RX 0 bps", p.root)
	strip.AddWidget(p.state.QWidget)
	strip.AddWidget(p.remote.QWidget)
	strip.AddWidget(p.mode.QWidget)
	strip.AddWidget(p.snr.QWidget)
	strip.AddWidget(p.quality.QWidget)
	strip.AddStretch()
	strip.AddWidget(p.rates.QWidget)

	levelRow := qt.NewQHBoxLayout2()
	layout.AddLayout(levelRow.QLayout)
	p.levelLabel = qt.NewQLabel5("RX Level", p.root)
	levelRow.AddWidget(p.levelLabel.QWidget)
	p.rxLevel = qt.NewQProgressBar(p.root)
	p.rxLevel.SetRange(0, 100)
	p.rxLevel.SetValue(0)
	p.rxLevel.SetTextVisible(true)
	p.rxLevel.SetFormat("%v%")
	p.rxLevel.SetMaximumHeight(16)
	levelRow.AddWidget(p.rxLevel.QWidget)

	p.frames = qt.NewQPlainTextEdit(p.root)
	p.frames.SetReadOnly(true)
	p.frames.SetMaximumBlockCount(400)
	p.frames.SetMaximumHeight(110)
	layout.AddWidget(p.frames.QWidget)

	p.hint = qt.NewQLabel5("Waiting for TNC telemetry…", p.root)
	p.hint.SetWordWrap(true)
	layout.AddWidget(p.hint.QWidget)
	p.reset()
	return p
}

func newWaterfallWidget(parent *qt.QWidget) *waterfallWidget {
	w := &waterfallWidget{
		widget: qt.NewQWidget(parent),
		fall:   telemetry.NewWaterfall(telemetry.DefaultWaterfallWidth, telemetry.DefaultWaterfallHeight),
	}
	w.widget.SetMinimumHeight(telemetry.DefaultWaterfallHeight + waterfallAxisHeight + 4)
	w.rebuildImage()
	w.widget.OnPaintEvent(func(super func(event *qt.QPaintEvent), event *qt.QPaintEvent) {
		w.paint()
	})
	return w
}

func (w *waterfallWidget) rebuildImage() {
	w.image = qt.NewQImage3(w.fall.Width, w.fall.Height, qt.QImage__Format_RGB32)
	navy := telemetry.Ramp(0)
	w.image.Fill(uint(navy.Packed()))
}

func (w *waterfallWidget) push(fft telemetry.FFT) {
	w.fall.PushFFT(fft)
	if w.image == nil || w.image.Width() != w.fall.Width || w.image.Height() != w.fall.Height {
		w.rebuildImage()
	}
	for y := 0; y < w.fall.Height; y++ {
		for x := 0; x < w.fall.Width; x++ {
			w.image.SetPixel(x, y, uint(w.fall.Pixel(x, y).Packed()))
		}
	}
	w.widget.Update()
}

func (w *waterfallWidget) paint() {
	painter := qt.NewQPainter2(w.widget.QPaintDevice)
	width := w.widget.Width()
	height := w.widget.Height()
	plotH := height - waterfallAxisHeight
	if plotH < 8 {
		plotH = height
	}
	target := qt.NewQRect4(0, 0, width, plotH)
	source := qt.NewQRect4(0, 0, w.image.Width(), w.image.Height())
	painter.DrawImage2(target, w.image, source)
	painter.SetPen(qt.NewQColor3(220, 220, 220))
	for _, hz := range telemetry.AxisMarksHz {
		x := w.fall.XAtFreq(hz) * width / max(w.fall.Width, 1)
		painter.DrawLine2(x, plotH-4, x, plotH)
		label := fmt.Sprintf("%d", hz)
		painter.DrawText3(max(x-12, 0), height-4, label)
	}
	painter.End()
}

func newLED(parent *qt.QWidget, tip string) *qt.QLabel {
	led := qt.NewQLabel5("", parent)
	led.SetFixedSize2(14, 14)
	led.SetStyleSheet(ledOffStyle)
	led.SetToolTip(tip)
	return led
}

func (p *tncMonitorPanel) reset() {
	p.applyStatus(telemetry.Status{State: telemetry.StateDISC})
	p.frames.SetPlainText("")
	p.hint.SetText("Waiting for TNC telemetry…")
}

func (p *tncMonitorPanel) setIonLinkMode(on bool) {
	if p == nil {
		return
	}
	p.ionLink = on
	p.syncIonLinkChrome()
	if on {
		p.quality.SetText("Q —")
		p.rates.SetText("TX — / RX — bps")
		p.hint.SetText("")
	}
}

func (p *tncMonitorPanel) syncIonLinkChrome() {
	if p == nil {
		return
	}
	hideExtras := p.ionLink
	if p.waterfall != nil && p.waterfall.widget != nil {
		p.waterfall.widget.SetVisible(!hideExtras)
	}
	if p.levelLabel != nil {
		p.levelLabel.SetVisible(!hideExtras)
	}
	if p.rxLevel != nil {
		p.rxLevel.SetVisible(!hideExtras)
	}
	if p.frames != nil {
		p.frames.SetVisible(!hideExtras)
	}
	if hideExtras && p.hint != nil {
		p.hint.SetText("")
	}
}

func (p *tncMonitorPanel) applyIonLink(tel ionlink.Telemetry) {
	if p == nil {
		return
	}
	if tel.HasPTT && tel.PTT {
		p.pttLED.SetStyleSheet(ledPTTStyle)
	} else {
		p.pttLED.SetStyleSheet(ledOffStyle)
	}
	if tel.HasBusy && tel.Busy {
		p.busyLED.SetStyleSheet(ledBusyStyle)
	} else {
		p.busyLED.SetStyleSheet(ledOffStyle)
	}
	state := "—"
	if tel.Connected {
		state = "CONNECTED"
	} else if tel.Disconnected {
		state = telemetry.StateDISC
	}
	p.state.SetText(state)
	remote := "—"
	if tel.Connected && strings.TrimSpace(tel.Peer) != "" {
		remote = tel.Peer
	}
	p.remote.SetText(remote)
	mode := "—"
	if tel.HasGear && tel.Gear != "" {
		mode = tel.Gear
	}
	p.mode.SetText(mode)
	if tel.HasSNR {
		p.snr.SetText(fmt.Sprintf("SNR %.1f dB", tel.SNR))
	} else {
		p.snr.SetText("SNR —")
	}
	p.quality.SetText("Q —")
	p.rates.SetText("TX — / RX — bps")
	p.hint.SetText("")
}

func (p *tncMonitorPanel) applyEvent(ev telemetry.Event) {
	switch ev.Type {
	case telemetry.TypeStatus:
		if ev.Status != nil {
			p.applyStatus(*ev.Status)
			p.hint.SetText("")
		}
	case telemetry.TypeFrame:
		if ev.Frame != nil {
			p.frames.AppendPlainText(telemetry.FormatFrame(*ev.Frame))
			p.hint.SetText("")
		}
	case telemetry.TypeFFT:
		if ev.FFT != nil {
			if p.waterfall != nil && p.waterfall.widget != nil {
				p.waterfall.widget.SetVisible(true)
			}
			p.waterfall.push(*ev.FFT)
			p.hint.SetText("")
		}
	}
}

func (p *tncMonitorPanel) applyStatus(st telemetry.Status) {
	if st.PTT {
		p.pttLED.SetStyleSheet(ledPTTStyle)
	} else {
		p.pttLED.SetStyleSheet(ledOffStyle)
	}
	if st.Busy {
		p.busyLED.SetStyleSheet(ledBusyStyle)
	} else {
		p.busyLED.SetStyleSheet(ledOffStyle)
	}
	state := strings.TrimSpace(st.State)
	if state == "" {
		state = telemetry.StateDISC
	}
	p.state.SetText(state)
	remote := strings.TrimSpace(st.Remote)
	if remote == "" {
		remote = "—"
	}
	p.remote.SetText(remote)
	mode := strings.TrimSpace(st.Mode)
	if mode == "" {
		mode = "—"
	}
	p.mode.SetText(mode)
	p.snr.SetText(fmt.Sprintf("SNR %.1f dB", st.SNRdB))
	p.quality.SetText(fmt.Sprintf("Q %d%%", st.Quality))
	p.rates.SetText(fmt.Sprintf("TX %d / RX %d bps", st.TXBps, st.RXBps))
	p.rxLevel.SetValue(rxLevelPercent(st.RXLevel))
}

func rxLevelPercent(v float64) int {
	if v <= 1 {
		v *= 100
	}
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return int(v + 0.5)
}

func newTNCMonitorWindow(parent *qt.QWidget) *tncMonitorWindow {
	w := &tncMonitorWindow{
		dialog: qt.NewQDialog(parent),
	}
	w.dialog.SetWindowTitle("TNC Monitor")
	w.dialog.Resize(720, 420)
	w.dialog.SetModal(false)
	layout := qt.NewQVBoxLayout(w.dialog.QWidget)
	w.dialog.SetLayout(layout.QLayout)
	w.panel = newTNCMonitorPanel(w.dialog.QWidget)
	layout.AddWidget(w.panel.root)
	return w
}

func (w *tncMonitorWindow) show() {
	if w == nil || w.dialog == nil {
		return
	}
	w.dialog.Show()
	w.dialog.Raise()
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
