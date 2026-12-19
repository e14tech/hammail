package ui

import (
	qt "github.com/mappu/miqt/qt6"

	"github.com/e14tech/hammail/internal/config"
)

type settingsDialog struct {
	dialog   *qt.QDialog
	call     *qt.QLineEdit
	password *qt.QLineEdit
	grid     *qt.QLineEdit
	mailbox  *qt.QLineEdit
	telnet   *qt.QLineEdit
}

func newSettingsDialog(parent *qt.QWidget, cfg config.Config) *settingsDialog {
	d := &settingsDialog{dialog: qt.NewQDialog(parent)}
	d.dialog.SetWindowTitle("Settings")
	d.dialog.Resize(520, 260)

	layout := qt.NewQVBoxLayout(d.dialog.QWidget)
	d.dialog.SetLayout(layout.QLayout)

	form := qt.NewQFormLayout2()
	layout.AddLayout(form.QLayout)

	d.call = qt.NewQLineEdit3(cfg.Callsign)
	d.password = qt.NewQLineEdit3(cfg.Password)
	d.password.SetEchoMode(qt.QLineEdit__Password)
	d.grid = qt.NewQLineEdit3(cfg.GridSquare)
	d.mailbox = qt.NewQLineEdit3(cfg.MailboxDir)
	d.telnet = qt.NewQLineEdit3(cfg.TelnetAddress)
	d.telnet.SetPlaceholderText("server.winlink.org:8772")

	form.AddRow3("Callsign", d.call.QWidget)
	form.AddRow3("Winlink Password", d.password.QWidget)
	form.AddRow3("Grid Square", d.grid.QWidget)

	mboxRow := qt.NewQWidget2()
	mboxLayout := qt.NewQHBoxLayout(mboxRow)
	mboxRow.SetLayout(mboxLayout.QLayout)
	mboxLayout.AddWidget(d.mailbox.QWidget)
	browse := qt.NewQPushButton3("Browse...")
	mboxLayout.AddWidget(browse.QWidget)
	browse.OnClicked(func() {
		dir := qt.QFileDialog_GetExistingDirectory3(d.dialog.QWidget, "Mailbox Directory", d.mailbox.Text())
		if dir != "" {
			d.mailbox.SetText(dir)
		}
	})
	form.AddRow3("Mailbox Directory", mboxRow)
	form.AddRow3("Telnet Address", d.telnet.QWidget)

	buttons := qt.NewQDialogButtonBox7(qt.QDialogButtonBox__Save|qt.QDialogButtonBox__Cancel, d.dialog.QWidget)
	layout.AddWidget(buttons.QWidget)
	buttons.OnAccepted(func() { d.dialog.Accept() })
	buttons.OnRejected(func() { d.dialog.Reject() })
	return d
}

func (d *settingsDialog) Exec() int {
	return d.dialog.Exec()
}

func (d *settingsDialog) config() config.Config {
	return config.Config{
		Callsign:      d.call.Text(),
		Password:      d.password.Text(),
		GridSquare:    d.grid.Text(),
		MailboxDir:    d.mailbox.Text(),
		TelnetAddress: d.telnet.Text(),
	}.Normalize()
}
