package ui

import (
	qt "github.com/mappu/miqt/qt6"

	"github.com/e14tech/hammail/internal/licenses"
	"github.com/e14tech/hammail/internal/version"
)

const aboutNoteHeight = 48

func showAbout(parent *qt.QWidget) {
	dlg := qt.NewQDialog(parent)
	dlg.SetWindowTitle("About HamMail")
	dlg.Resize(1120, 740)
	dlg.SetSizeGripEnabled(true)

	layout := qt.NewQVBoxLayout(dlg.QWidget)
	dlg.SetLayout(layout.QLayout)

	title := qt.NewQLabel3("HamMail " + version.String())
	title.SetTextInteractionFlags(qt.TextSelectableByMouse | qt.TextSelectableByKeyboard)
	layout.AddWidget(title.QWidget)

	credit := qt.NewQLabel3(licenses.Credit)
	credit.SetTextInteractionFlags(qt.TextSelectableByMouse | qt.TextSelectableByKeyboard)
	layout.AddWidget(credit.QWidget)

	desc := qt.NewQLabel3(licenses.Description)
	desc.SetWordWrap(true)
	desc.SetTextInteractionFlags(qt.TextSelectableByMouse | qt.TextSelectableByKeyboard)
	layout.AddWidget(desc.QWidget)

	licenseLine := qt.NewQLabel3("HamMail is BSD-3-Clause.")
	licenseLine.SetTextInteractionFlags(qt.TextSelectableByMouse | qt.TextSelectableByKeyboard)
	layout.AddWidget(licenseLine.QWidget)

	qtVersion := ""
	if v := qt.QLibraryInfo_Version(); v != nil {
		qtVersion = v.ToString()
	}

	hammailAll := licenses.AboutComponents(version.String(), qtVersion)
	gardopAll := licenses.GardopAboutComponents()
	ionlinkAll := licenses.IonLinkAboutComponents()
	widths := aboutColumnWidths(dlg.QWidget, hammailAll, gardopAll, ionlinkAll)

	tabs := qt.NewQTabWidget(dlg.QWidget)
	tabs.AddTab(aboutTab(hammailAll, licenses.ShortAboutComponents(hammailAll, licenses.HamMailShortNames()...), "", widths), "HamMail")
	tabs.AddTab(aboutTab(gardopAll, licenses.ShortAboutComponents(gardopAll, licenses.GardopShortNames()...), "gardop is shipped in the HamMail bundle.", widths), "gardop")
	tabs.AddTab(aboutTab(ionlinkAll, licenses.ShortAboutComponents(ionlinkAll, licenses.IonLinkShortNames()...), "IonLink is installed separately and is not shipped in the HamMail bundle.", widths), "IonLink")
	layout.AddWidget(tabs.QWidget)

	btnRow := qt.NewQHBoxLayout2()
	aboutQt := qt.NewQPushButton3("About Qt")
	aboutQt.OnClicked(func() { qt.QMessageBox_AboutQt(dlg.QWidget) })
	btnRow.AddWidget(aboutQt.QWidget)
	btnRow.AddStretch()
	closeBtn := qt.NewQPushButton3("Close")
	closeBtn.SetDefault(true)
	closeBtn.OnClicked(func() { dlg.Accept() })
	btnRow.AddWidget(closeBtn.QWidget)
	layout.AddLayout(btnRow.QLayout)

	dlg.Exec()
}

func aboutColumnWidths(widget *qt.QWidget, lists ...[]licenses.Component) [3]int {
	metrics := widget.FontMetrics()
	widths := [3]int{
		metrics.HorizontalAdvance("Component") + 24,
		metrics.HorizontalAdvance("Version") + 24,
		metrics.HorizontalAdvance("License") + 24,
	}
	if widths[1] < 220 {
		widths[1] = 220
	}
	for _, list := range lists {
		for _, c := range list {
			if w := metrics.HorizontalAdvance(c.Name) + 24; w > widths[0] {
				widths[0] = w
			}
			if w := metrics.HorizontalAdvance(c.Version) + 24; w > widths[1] {
				widths[1] = w
			}
			if w := metrics.HorizontalAdvance(c.License) + 24; w > widths[2] {
				widths[2] = w
			}
		}
	}
	return widths
}

func aboutTab(all, short []licenses.Component, note string, widths [3]int) *qt.QWidget {
	page := qt.NewQWidget2()
	layout := qt.NewQVBoxLayout(page)
	page.SetLayout(layout.QLayout)

	label := qt.NewQLabel3(note)
	label.SetWordWrap(true)
	label.SetAlignment(qt.AlignTop | qt.AlignLeft)
	label.SetFixedHeight(aboutNoteHeight)
	label.SetTextInteractionFlags(qt.TextSelectableByMouse | qt.TextSelectableByKeyboard)
	layout.AddWidget(label.QWidget)

	showAll := qt.NewQCheckBox3("Show all components")
	layout.AddWidget(showAll.QWidget)

	split := qt.NewQSplitter3(qt.Horizontal)
	table := qt.NewQTableWidget(split.QWidget)
	table.SetColumnCount(3)
	table.SetHorizontalHeaderLabels([]string{"Component", "Version", "License"})
	table.SetSelectionBehavior(qt.QAbstractItemView__SelectRows)
	table.SetSelectionMode(qt.QAbstractItemView__SingleSelection)
	table.SetEditTriggers(qt.QAbstractItemView__NoEditTriggers)
	table.VerticalHeader().SetVisible(false)
	table.HorizontalHeader().SetStretchLastSection(true)
	table.SetTabKeyNavigation(true)
	table.SetTextElideMode(qt.ElideNone)
	table.SetWordWrap(false)
	table.SetMinimumWidth(560)
	table.SetColumnWidth(0, widths[0])
	table.SetColumnWidth(1, widths[1])
	table.SetColumnWidth(2, widths[2])

	view := qt.NewQTextEdit(split.QWidget)
	view.SetReadOnly(true)
	view.SetFontFamily("monospace")
	view.SetLineWrapMode(qt.QTextEdit__WidgetWidth)
	view.SetTextInteractionFlags(qt.TextSelectableByMouse | qt.TextSelectableByKeyboard)

	comps := short
	fill := func(keep string) {
		if showAll.IsChecked() {
			comps = all
		} else {
			comps = short
		}
		table.SetRowCount(len(comps))
		selected := 0
		for i, c := range comps {
			table.SetItem(i, 0, qt.NewQTableWidgetItem2(c.Name))
			table.SetItem(i, 1, qt.NewQTableWidgetItem2(c.Version))
			table.SetItem(i, 2, qt.NewQTableWidgetItem2(c.License))
			if c.Name == keep {
				selected = i
			}
		}
		table.SetColumnWidth(0, widths[0])
		table.SetColumnWidth(1, widths[1])
		table.SetColumnWidth(2, widths[2])
		if len(comps) == 0 {
			view.SetPlainText("")
			return
		}
		table.SelectRow(selected)
		view.SetPlainText(licenses.ComponentText(comps[selected]))
	}
	table.OnCurrentCellChanged(func(row, _, _, _ int) {
		if row < 0 || row >= len(comps) {
			view.SetPlainText("")
			return
		}
		view.SetPlainText(licenses.ComponentText(comps[row]))
	})
	showAll.OnToggled(func(checked bool) {
		keep := ""
		if row := table.CurrentRow(); row >= 0 && row < len(comps) {
			keep = comps[row].Name
		}
		fill(keep)
	})
	fill("")

	split.AddWidget(table.QWidget)
	split.AddWidget(view.QWidget)
	split.SetStretchFactor(0, 3)
	split.SetStretchFactor(1, 2)
	split.SetSizes([]int{640, 440})
	layout.AddWidget(split.QWidget)
	table.SetFocus()
	return page
}
