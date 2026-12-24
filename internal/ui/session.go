package ui

import (
	"context"
	"errors"

	qt "github.com/mappu/miqt/qt6"

	"github.com/e14tech/hammail/internal/ionlink"
	"github.com/e14tech/hammail/internal/session"
	"github.com/e14tech/hammail/internal/telemetry"
)

type sessionDialog struct {
	dialog            *qt.QDialog
	status            *qt.QLabel
	telemetry         *qt.QLabel
	progress          *qt.QProgressBar
	log               *qt.QPlainTextEdit
	abort             *qt.QPushButton
	monitor           *tncMonitorPanel
	cancel            context.CancelFunc
	onClosed          func()
	finished          bool
	failed            bool
	closed            bool
	stuckShown        bool
	errShown          bool
	completed         bool
	lastIonLinkStatus string
}

func newSessionDialog(parent *qt.QWidget, cancel context.CancelFunc) *sessionDialog {
	d := &sessionDialog{
		dialog: qt.NewQDialog(parent),
		cancel: cancel,
	}
	d.dialog.SetWindowTitle("Session")
	d.dialog.Resize(720, 620)
	d.dialog.SetWindowModality(qt.WindowModal)

	layout := qt.NewQVBoxLayout(d.dialog.QWidget)
	d.dialog.SetLayout(layout.QLayout)

	d.status = qt.NewQLabel5("Starting session...", d.dialog.QWidget)
	d.status.SetWordWrap(true)
	layout.AddWidget(d.status.QWidget)

	d.telemetry = qt.NewQLabel5("", d.dialog.QWidget)
	d.telemetry.SetWordWrap(true)
	layout.AddWidget(d.telemetry.QWidget)

	d.monitor = newTNCMonitorPanel(d.dialog.QWidget)
	layout.AddWidget(d.monitor.root)

	d.progress = qt.NewQProgressBar(d.dialog.QWidget)
	d.progress.SetRange(0, 0)
	d.progress.SetTextVisible(true)
	layout.AddWidget(d.progress.QWidget)

	d.log = qt.NewQPlainTextEdit(d.dialog.QWidget)
	d.log.SetReadOnly(true)
	d.log.SetMaximumBlockCount(2000)
	layout.AddWidget(d.log.QWidget)

	d.abort = qt.NewQPushButton3("Abort / Disconnect")
	layout.AddWidget(d.abort.QWidget)
	d.abort.OnClicked(func() {
		if d.finished {
			d.dialog.Accept()
			return
		}
		d.abort.SetEnabled(false)
		if !d.errShown && !d.stuckShown && !d.completed {
			d.status.SetText("Aborting...")
		}
		if d.cancel != nil {
			d.cancel()
		}
	})

	d.dialog.OnFinished(func(int) {
		d.closed = true
		if !d.finished && d.cancel != nil {
			d.cancel()
			return
		}
		d.notifyClosed()
	})
	return d
}

func (d *sessionDialog) notifyClosed() {
	if d.onClosed != nil {
		cb := d.onClosed
		d.onClosed = nil
		cb()
	}
}

func (d *sessionDialog) applyTelemetry(ev telemetry.Event) {
	if d != nil && d.monitor != nil {
		d.monitor.applyEvent(ev)
	}
}

func (d *sessionDialog) applyIonLinkStatus(text string, tel ionlink.Telemetry) {
	if d == nil {
		return
	}
	if d.telemetry != nil {
		d.telemetry.SetText(text)
	}
	if text != "" && text != d.lastIonLinkStatus {
		if d.log != nil {
			d.log.AppendPlainText(text)
		}
		d.lastIonLinkStatus = text
	}
	if d.monitor != nil {
		d.monitor.applyIonLink(tel)
	}
}

func (d *sessionDialog) apply(ev session.Event) {
	if ev.Message != "" {
		d.log.AppendPlainText(ev.Message)
	}
	switch ev.Kind {
	case session.KindTelemetry:
		if ev.Telemetry != "" {
			d.telemetry.SetText(ev.Telemetry)
		} else if ev.Message != "" {
			d.telemetry.SetText(ev.Message)
		}
	case session.KindConnecting, session.KindHandshaking:
		d.status.SetText(ev.Message)
		d.progress.SetRange(0, 0)
	case session.KindSending, session.KindReceiving:
		d.status.SetText(ev.Message)
		if ev.BytesTotal > 0 {
			d.progress.SetRange(0, ev.BytesTotal)
			d.progress.SetValue(ev.BytesTransferred)
		}
	case session.KindCompleted:
		d.completed = true
		d.status.SetText(ev.Message)
		d.progress.SetRange(0, 1)
		d.progress.SetValue(1)
	case session.KindError, session.KindAborted:
		d.errShown = true
		d.status.SetText(ev.Message)
		d.progress.SetRange(0, 1)
		d.progress.SetValue(0)
	}
}

func (d *sessionDialog) warnStuckTransmit() {
	if d == nil {
		return
	}
	text := session.StuckTransmitWarning()
	d.stuckShown = true
	d.status.SetText(text)
	d.log.AppendPlainText(text)
}

func (d *sessionDialog) finish(err error) {
	d.finished = true
	d.failed = err != nil
	d.abort.SetText("Close")
	d.abort.SetEnabled(true)
	if err != nil {
		d.progress.SetRange(0, 1)
		d.progress.SetValue(0)
		status, logLine := finishErrorText(err, d.errShown, d.stuckShown)
		if status != "" {
			d.status.SetText(status)
		}
		if logLine != "" {
			d.log.AppendPlainText(logLine)
		}
	} else {
		d.progress.SetRange(0, 1)
		d.progress.SetValue(1)
	}
	if d.closed {
		d.notifyClosed()
	}
}

// finishErrorText decides what finish() should show for a failed session.
// An empty status means the current status text stays in place.
func finishErrorText(err error, errShown, stuckShown bool) (status, logLine string) {
	if err == nil || errShown {
		return "", ""
	}
	reason := err.Error()
	if errors.Is(err, context.Canceled) {
		reason = "Session aborted"
	}
	if stuckShown {
		return "", reason
	}
	return reason, reason
}
