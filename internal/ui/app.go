// Package ui implements the native Qt 6 mailbox window.
package ui

import (
	"context"
	"fmt"
	"strings"
	"sync"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"

	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/mailstore"
	"github.com/e14tech/hammail/internal/session"
)

const version = "0.1"

// App is the main mailbox window and its supporting dialogs.
type App struct {
	cfg   config.Config
	store *mailstore.Store

	window *qt.QMainWindow
	status *qt.QStatusBar

	folders *qt.QListWidget
	table   *qt.QTableWidget
	reader  *qt.QTextEdit
	header  *qt.QLabel

	replyBtn   *qt.QPushButton
	forwardBtn *qt.QPushButton
	archiveBtn *qt.QPushButton
	deleteBtn  *qt.QPushButton

	connectAct *qt.QAction

	currentFolder mailstore.Folder
	currentMID    string
	messages      []mailstore.Summary

	sessionMu     sync.Mutex
	sessionCancel context.CancelFunc
	sessionDlg    *sessionDialog
}

// New loads configuration, opens the mailbox, and builds the main window.
func New() (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		def, derr := config.Default()
		if derr != nil {
			return nil, err
		}
		cfg = def
	}
	cfg = cfg.Normalize()

	store, err := mailstore.Open(cfg.MailboxDir)
	if err != nil {
		return nil, err
	}

	a := &App{
		cfg:           cfg,
		store:         store,
		currentFolder: mailstore.Inbox,
	}
	a.build()
	a.refresh()
	if len(cfg.MissingConnectFields()) > 0 {
		a.status.ShowMessage("Set callsign and Winlink password in Settings before connecting")
	}
	return a, nil
}

// Show displays the main window.
func (a *App) Show() {
	a.window.Show()
}

func (a *App) build() {
	a.window = qt.NewQMainWindow2()
	a.window.SetWindowTitle("HamMail")
	a.window.Resize(1100, 720)

	a.buildMenus()
	a.buildToolbar()

	central := qt.NewQWidget2()
	root := qt.NewQVBoxLayout(central)
	central.SetLayout(root.QLayout)

	hsplit := qt.NewQSplitter3(qt.Horizontal)
	root.AddWidget(hsplit.QWidget)

	a.folders = qt.NewQListWidget(hsplit.QWidget)
	a.folders.SetMinimumWidth(180)
	hsplit.AddWidget(a.folders.QWidget)
	a.folders.OnCurrentRowChanged(func(row int) {
		if row < 0 || row >= len(mailstore.Folders) {
			return
		}
		a.currentFolder = mailstore.Folders[row]
		a.currentMID = ""
		a.loadFolder()
	})

	vsplit := qt.NewQSplitter3(qt.Vertical)
	hsplit.AddWidget(vsplit.QWidget)

	a.table = qt.NewQTableWidget(vsplit.QWidget)
	a.table.SetColumnCount(4)
	a.table.SetHorizontalHeaderLabels([]string{"From / To", "Subject", "Date", "Size"})
	a.table.SetSelectionBehavior(qt.QAbstractItemView__SelectRows)
	a.table.SetSelectionMode(qt.QAbstractItemView__SingleSelection)
	a.table.SetEditTriggers(qt.QAbstractItemView__NoEditTriggers)
	a.table.SetSortingEnabled(true)
	a.table.SetAlternatingRowColors(true)
	a.table.VerticalHeader().SetVisible(false)
	a.table.HorizontalHeader().SetStretchLastSection(false)
	a.table.HorizontalHeader().SetSectionResizeMode2(1, qt.QHeaderView__Stretch)
	vsplit.AddWidget(a.table.QWidget)
	a.table.OnCurrentCellChanged(func(row, _, _, _ int) {
		a.showRow(row)
	})

	readerPane := qt.NewQWidget2()
	readerLayout := qt.NewQVBoxLayout(readerPane)
	readerPane.SetLayout(readerLayout.QLayout)

	a.header = qt.NewQLabel(readerPane)
	a.header.SetWordWrap(true)
	a.header.SetTextInteractionFlags(qt.TextSelectableByMouse)
	readerLayout.AddWidget(a.header.QWidget)

	a.reader = qt.NewQTextEdit(readerPane)
	a.reader.SetReadOnly(true)
	readerLayout.AddWidget(a.reader.QWidget)

	btnRow := qt.NewQHBoxLayout2()
	readerLayout.AddLayout(btnRow.QLayout)
	a.replyBtn = qt.NewQPushButton3("Reply")
	a.forwardBtn = qt.NewQPushButton3("Forward")
	a.archiveBtn = qt.NewQPushButton3("Archive")
	a.deleteBtn = qt.NewQPushButton3("Delete")
	btnRow.AddWidget(a.replyBtn.QWidget)
	btnRow.AddWidget(a.forwardBtn.QWidget)
	btnRow.AddWidget(a.archiveBtn.QWidget)
	btnRow.AddWidget(a.deleteBtn.QWidget)
	btnRow.AddStretch()
	a.replyBtn.OnClicked(a.replySelected)
	a.forwardBtn.OnClicked(a.forwardSelected)
	a.archiveBtn.OnClicked(a.archiveSelected)
	a.deleteBtn.OnClicked(a.deleteSelected)
	a.setReaderEnabled(false)

	vsplit.AddWidget(readerPane)
	vsplit.SetSizes([]int{320, 280})
	hsplit.SetSizes([]int{200, 900})

	a.window.SetCentralWidget(central)
	a.status = qt.NewQStatusBar2()
	a.window.SetStatusBar(a.status)
	a.status.ShowMessage("Ready")
}

func (a *App) buildMenus() {
	bar := qt.NewQMenuBar2()

	fileMenu := bar.AddMenuWithTitle("&File")
	compose := fileMenu.QWidget.AddActionWithText("&Compose")
	compose.SetShortcut(qt.NewQKeySequence2("Ctrl+N"))
	compose.OnTriggered(a.composeNew)
	refresh := fileMenu.QWidget.AddActionWithText("&Refresh")
	refresh.SetShortcut(qt.NewQKeySequence2("F5"))
	refresh.OnTriggered(a.refresh)
	fileMenu.AddSeparator()
	settings := fileMenu.QWidget.AddActionWithText("&Settings...")
	settings.OnTriggered(a.openSettings)
	fileMenu.AddSeparator()
	quit := fileMenu.QWidget.AddActionWithText("E&xit")
	quit.SetShortcut(qt.NewQKeySequence2("Ctrl+Q"))
	quit.OnTriggered(func() { a.window.Close() })

	sessionMenu := bar.AddMenuWithTitle("&Session")
	connect := sessionMenu.QWidget.AddActionWithText("&Connect (Telnet)")
	connect.SetShortcut(qt.NewQKeySequence2("Ctrl+K"))
	connect.OnTriggered(a.connectTelnet)

	helpMenu := bar.AddMenuWithTitle("&Help")
	about := helpMenu.QWidget.AddActionWithText("&About HamMail")
	about.OnTriggered(func() {
		qt.QMessageBox_Information(a.window.QWidget, "About HamMail",
			"HamMail "+version+"\nNative Winlink mailbox\nPure Go + Qt 6 + wl2k-go")
	})

	a.window.SetMenuBar(bar)
}

func (a *App) buildToolbar() {
	tb := a.window.AddToolBarWithTitle("Main")
	tb.SetMovable(false)

	compose := tb.QWidget.AddActionWithText("Compose")
	compose.OnTriggered(a.composeNew)
	a.connectAct = tb.QWidget.AddActionWithText("Connect (Telnet)")
	a.connectAct.OnTriggered(a.connectTelnet)
	refresh := tb.QWidget.AddActionWithText("Refresh")
	refresh.OnTriggered(a.refresh)
	settings := tb.QWidget.AddActionWithText("Settings")
	settings.OnTriggered(a.openSettings)
}

func (a *App) refresh() {
	a.reloadFolders()
	a.loadFolder()
}

func (a *App) reloadFolders() {
	counts, err := a.store.Counts()
	if err != nil {
		a.errorBox("Mailbox", err.Error())
		return
	}
	row := 0
	for i, folder := range mailstore.Folders {
		if folder == a.currentFolder {
			row = i
		}
	}
	a.folders.Clear()
	for _, c := range counts {
		label := fmt.Sprintf("%s (%d)", c.Folder, c.Count)
		if c.Folder == mailstore.Inbox && c.Unread > 0 {
			label = fmt.Sprintf("%s (%d unread / %d)", c.Folder, c.Unread, c.Count)
		}
		a.folders.AddItem(label)
	}
	a.folders.SetCurrentRow(row)
}

func (a *App) loadFolder() {
	msgs, err := a.store.List(a.currentFolder)
	if err != nil {
		a.errorBox("Mailbox", err.Error())
		return
	}
	a.messages = msgs
	a.table.SetSortingEnabled(false)
	a.table.SetRowCount(len(msgs))
	showTo := a.currentFolder == mailstore.Outbox || a.currentFolder == mailstore.Sent
	for i, msg := range msgs {
		peer := msg.From
		if showTo {
			peer = msg.To
		}
		values := []string{peer, msg.Subject, msg.Date.Local().Format("2006-01-02 15:04"), formatSize(msg.Size)}
		for col, text := range values {
			item := qt.NewQTableWidgetItem2(text)
			if col == 0 {
				item.SetData(int(qt.UserRole), qt.NewQVariant11(msg.MID))
			}
			if msg.Unread {
				font := item.Font()
				font.SetBold(true)
				item.SetFont(font)
			}
			a.table.SetItem(i, col, item)
		}
	}
	a.table.SetSortingEnabled(true)
	a.clearReader()
	a.status.ShowMessage(fmt.Sprintf("%s: %d message(s)", a.currentFolder, len(msgs)))
}

func (a *App) showRow(row int) {
	if row < 0 || row >= a.table.RowCount() {
		a.clearReader()
		return
	}
	item := a.table.Item(row, 0)
	if item == nil {
		a.clearReader()
		return
	}
	mid := item.Data(int(qt.UserRole)).ToString()
	if mid == "" {
		a.clearReader()
		return
	}
	detail, err := a.store.Read(a.currentFolder, mid)
	if err != nil {
		a.errorBox("Read message", err.Error())
		return
	}
	if detail.Unread {
		_ = a.store.MarkRead(a.currentFolder, mid)
		a.reloadFolders()
	}
	a.currentMID = mid
	a.header.SetText(formatHeaders(detail))
	body := detail.Body
	if len(detail.Attachments) > 0 {
		body += "\n\nAttachments:\n- " + strings.Join(detail.Attachments, "\n- ")
	}
	a.reader.SetPlainText(body)
	a.setReaderEnabled(true)
}

func (a *App) clearReader() {
	a.currentMID = ""
	a.header.SetText("Select a message")
	a.reader.SetPlainText("")
	a.setReaderEnabled(false)
}

func (a *App) setReaderEnabled(on bool) {
	a.replyBtn.SetEnabled(on)
	a.forwardBtn.SetEnabled(on)
	a.archiveBtn.SetEnabled(on && a.currentFolder != mailstore.Archive)
	a.deleteBtn.SetEnabled(on)
}

func (a *App) selectedDetail() (mailstore.Detail, bool) {
	if a.currentMID == "" {
		return mailstore.Detail{}, false
	}
	detail, err := a.store.Read(a.currentFolder, a.currentMID)
	if err != nil {
		a.errorBox("Read message", err.Error())
		return mailstore.Detail{}, false
	}
	return detail, true
}

func (a *App) composeNew() {
	a.openCompose(mailstore.Compose{From: a.cfg.Callsign})
}

func (a *App) replySelected() {
	detail, ok := a.selectedDetail()
	if !ok {
		return
	}
	a.openCompose(mailstore.Reply(detail, a.cfg.Callsign))
}

func (a *App) forwardSelected() {
	detail, ok := a.selectedDetail()
	if !ok {
		return
	}
	a.openCompose(mailstore.Forward(detail, a.cfg.Callsign))
}

func (a *App) archiveSelected() {
	if a.currentMID == "" {
		return
	}
	if err := a.store.Archive(a.currentFolder, a.currentMID); err != nil {
		a.errorBox("Archive", err.Error())
		return
	}
	a.refresh()
}

func (a *App) deleteSelected() {
	if a.currentMID == "" {
		return
	}
	answer := qt.QMessageBox_Question2(a.window.QWidget, "Delete message",
		"Delete this message permanently?", qt.QMessageBox__Yes, qt.QMessageBox__No)
	if answer != int(qt.QMessageBox__Yes) {
		return
	}
	if err := a.store.Delete(a.currentFolder, a.currentMID); err != nil {
		a.errorBox("Delete", err.Error())
		return
	}
	a.refresh()
}

func (a *App) openCompose(initial mailstore.Compose) {
	if strings.TrimSpace(a.cfg.Callsign) == "" {
		a.errorBox("Compose", "Set your callsign in Settings before composing.")
		a.openSettings()
		return
	}
	if initial.From == "" {
		initial.From = a.cfg.Callsign
	}
	dlg := newComposeDialog(a.window.QWidget, initial)
	if dlg.Exec() != int(qt.QDialog__Accepted) {
		return
	}
	if _, err := a.store.Post(dlg.compose()); err != nil {
		a.errorBox("Post to Outbox", err.Error())
		return
	}
	a.currentFolder = mailstore.Outbox
	a.refresh()
	a.status.ShowMessage("Message posted to Outbox")
}

func (a *App) openSettings() {
	dlg := newSettingsDialog(a.window.QWidget, a.cfg)
	if dlg.Exec() != int(qt.QDialog__Accepted) {
		return
	}
	next := dlg.config()
	if err := next.Validate(); err != nil {
		a.errorBox("Settings", err.Error())
		return
	}
	if err := next.Save(); err != nil {
		a.errorBox("Settings", err.Error())
		return
	}
	if next.MailboxDir != a.cfg.MailboxDir {
		store, err := mailstore.Open(next.MailboxDir)
		if err != nil {
			a.errorBox("Mailbox", err.Error())
			return
		}
		a.store = store
	}
	a.cfg = next
	a.refresh()
	a.status.ShowMessage("Settings saved")
}

func (a *App) connectTelnet() {
	a.sessionMu.Lock()
	running := a.sessionCancel != nil
	a.sessionMu.Unlock()
	if running {
		if a.sessionDlg != nil {
			a.sessionDlg.dialog.Show()
			a.sessionDlg.dialog.Raise()
		}
		return
	}

	if err := a.cfg.ValidateForConnect(); err != nil {
		a.errorBox("Connect", "Set callsign and Winlink password in Settings before connecting.")
		a.openSettings()
		if err := a.cfg.ValidateForConnect(); err != nil {
			return
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	dlg := newSessionDialog(a.window.QWidget, cancel)
	a.sessionMu.Lock()
	a.sessionCancel = cancel
	a.sessionDlg = dlg
	a.sessionMu.Unlock()
	a.connectAct.SetEnabled(false)
	dlg.dialog.Show()

	cfg := a.cfg
	store := a.store
	go func() {
		_, err := session.Run(ctx, session.Options{
			Callsign:   cfg.Callsign,
			Password:   cfg.Password,
			GridSquare: cfg.GridSquare,
			Mailbox:    store,
			Dialer:     session.TelnetDialer{},
			Address:    cfg.CMSAddress(),
			OnEvent: func(ev session.Event) {
				mainthread.Start(func() {
					dlg.apply(ev)
				})
			},
		})
		mainthread.Start(func() {
			a.sessionMu.Lock()
			a.sessionCancel = nil
			a.sessionMu.Unlock()
			a.connectAct.SetEnabled(true)
			dlg.finish(err)
			a.refresh()
		})
	}()
}

func (a *App) errorBox(title, text string) {
	qt.QMessageBox_Critical(a.window.QWidget, title, text)
}

func formatHeaders(d mailstore.Detail) string {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\n", d.From)
	fmt.Fprintf(&b, "To: %s\n", d.To)
	if d.Cc != "" {
		fmt.Fprintf(&b, "Cc: %s\n", d.Cc)
	}
	fmt.Fprintf(&b, "Subject: %s\n", d.Subject)
	fmt.Fprintf(&b, "Date: %s\n", d.Date.Local().Format("2006-01-02 15:04"))
	fmt.Fprintf(&b, "MID: %s", d.MID)
	if d.AttachmentCount > 0 {
		fmt.Fprintf(&b, "\nAttachments: %d", d.AttachmentCount)
	}
	return b.String()
}

func formatSize(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}
