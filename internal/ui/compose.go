package ui

import (
	qt "github.com/mappu/miqt/qt6"

	"github.com/e14tech/hammail/internal/mailstore"
)

type composeDialog struct {
	dialog  *qt.QDialog
	from    string
	to      *qt.QLineEdit
	cc      *qt.QLineEdit
	subject *qt.QLineEdit
	body    *qt.QTextEdit
}

func newComposeDialog(parent *qt.QWidget, initial mailstore.Compose) *composeDialog {
	d := &composeDialog{
		dialog: qt.NewQDialog(parent),
		from:   initial.From,
	}
	d.dialog.SetWindowTitle("Compose")
	d.dialog.Resize(640, 480)

	layout := qt.NewQVBoxLayout(d.dialog.QWidget)
	d.dialog.SetLayout(layout.QLayout)

	form := qt.NewQFormLayout2()
	layout.AddLayout(form.QLayout)

	d.to = qt.NewQLineEdit3(initial.To)
	d.cc = qt.NewQLineEdit3(initial.Cc)
	d.subject = qt.NewQLineEdit3(initial.Subject)
	form.AddRow3("To", d.to.QWidget)
	form.AddRow3("Cc", d.cc.QWidget)
	form.AddRow3("Subject", d.subject.QWidget)

	d.body = qt.NewQTextEdit(d.dialog.QWidget)
	d.body.SetPlainText(initial.Body)
	layout.AddWidget(d.body.QWidget)

	buttons := qt.NewQDialogButtonBox7(qt.QDialogButtonBox__Cancel, d.dialog.QWidget)
	post := buttons.AddButton2("Post to Outbox", qt.QDialogButtonBox__AcceptRole)
	post.SetDefault(true)
	layout.AddWidget(buttons.QWidget)
	buttons.OnAccepted(func() { d.dialog.Accept() })
	buttons.OnRejected(func() { d.dialog.Reject() })
	return d
}

func (d *composeDialog) Exec() int {
	return d.dialog.Exec()
}

func (d *composeDialog) compose() mailstore.Compose {
	return mailstore.Compose{
		From:    d.from,
		To:      d.to.Text(),
		Cc:      d.cc.Text(),
		Subject: d.subject.Text(),
		Body:    d.body.ToPlainText(),
	}
}
