package ui

import (
	qt "github.com/mappu/miqt/qt6"

	"github.com/e14tech/hammail/internal/licenses"
	"github.com/e14tech/hammail/internal/version"
)

func showAbout(parent *qt.QWidget) {
	dlg := qt.NewQDialog(parent)
	dlg.SetWindowTitle("About HamMail")
	dlg.Resize(1040, 580)

	layout := qt.NewQVBoxLayout(dlg.QWidget)
	dlg.SetLayout(layout.QLayout)

	title := qt.NewQLabel3("HamMail " + version.String())
	title.SetTextInteractionFlags(qt.TextSelectableByMouse)
	layout.AddWidget(title.QWidget)

	copyLine := qt.NewQLabel3(licenses.Copyright())
	copyLine.SetTextInteractionFlags(qt.TextSelectableByMouse)
	layout.AddWidget(copyLine.QWidget)

	licenseLine := qt.NewQLabel3("License: " + licenses.License)
	licenseLine.SetTextInteractionFlags(qt.TextSelectableByMouse)
	layout.AddWidget(licenseLine.QWidget)

	tabs := qt.NewQTabWidget(dlg.QWidget)
	tabs.AddTab(aboutTab(dlg.QWidget, licenses.ShortComponents(), licenses.FormatLicenses(version.String())), "HamMail")
	tabs.AddTab(aboutTab(dlg.QWidget, licenses.GardopShortComponents(), licenses.GardopFullText()), "gardop")
	tabs.AddTab(aboutTab(dlg.QWidget, licenses.IonLinkShortComponents(), licenses.IonLinkFullText()), "IonLink")
	layout.AddWidget(tabs.QWidget)

	buttons := qt.NewQDialogButtonBox7(qt.QDialogButtonBox__Close, dlg.QWidget)
	layout.AddWidget(buttons.QWidget)
	buttons.OnRejected(func() { dlg.Reject() })
	buttons.OnAccepted(func() { dlg.Accept() })

	dlg.Exec()
}

func aboutTab(parent *qt.QWidget, comps []licenses.Component, fullText string) *qt.QWidget {
	page := qt.NewQWidget(parent)
	layout := qt.NewQVBoxLayout(page)
	page.SetLayout(layout.QLayout)

	built := qt.NewQLabel3("Built with:")
	layout.AddWidget(built.QWidget)

	table := qt.NewQTableWidget(page)
	table.SetColumnCount(3)
	table.SetHorizontalHeaderLabels([]string{"Component", "Version", "License"})
	table.SetRowCount(len(comps))
	table.SetSelectionBehavior(qt.QAbstractItemView__SelectRows)
	table.SetSelectionMode(qt.QAbstractItemView__SingleSelection)
	table.SetEditTriggers(qt.QAbstractItemView__NoEditTriggers)
	table.VerticalHeader().SetVisible(false)
	table.HorizontalHeader().SetSectionResizeMode2(0, qt.QHeaderView__ResizeToContents)
	table.HorizontalHeader().SetSectionResizeMode2(1, qt.QHeaderView__ResizeToContents)
	table.HorizontalHeader().SetStretchLastSection(true)
	for i, c := range comps {
		table.SetItem(i, 0, qt.NewQTableWidgetItem2(c.Name))
		table.SetItem(i, 1, qt.NewQTableWidgetItem2(c.Version))
		table.SetItem(i, 2, qt.NewQTableWidgetItem2(c.License))
	}
	table.ResizeColumnsToContents()
	if table.ColumnWidth(1) < 280 {
		table.SetColumnWidth(1, 280)
	}
	layout.AddWidget(table.QWidget)

	fullBtn := qt.NewQPushButton3("Full list and license texts")
	fullBtn.OnClicked(func() { showFullLicenses(parent, fullText) })
	layout.AddWidget(fullBtn.QWidget)
	return page
}

func showFullLicenses(parent *qt.QWidget, text string) {
	dlg := qt.NewQDialog(parent)
	dlg.SetWindowTitle("Full list and license texts")
	dlg.Resize(980, 680)

	layout := qt.NewQVBoxLayout(dlg.QWidget)
	dlg.SetLayout(layout.QLayout)

	view := qt.NewQTextEdit(dlg.QWidget)
	view.SetReadOnly(true)
	view.SetFontFamily("monospace")
	view.SetLineWrapMode(qt.QTextEdit__NoWrap)
	view.SetPlainText(text)
	layout.AddWidget(view.QWidget)

	buttons := qt.NewQDialogButtonBox7(qt.QDialogButtonBox__Close, dlg.QWidget)
	layout.AddWidget(buttons.QWidget)
	buttons.OnRejected(func() { dlg.Reject() })
	buttons.OnAccepted(func() { dlg.Accept() })

	dlg.Exec()
}
