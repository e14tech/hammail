// Package ui implements the native Qt 6 mailbox window.
package ui

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"time"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"

	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/ionlink"
	"github.com/e14tech/hammail/internal/mailstore"
	"github.com/e14tech/hammail/internal/rig"
	"github.com/e14tech/hammail/internal/session"
	"github.com/e14tech/hammail/internal/telemetry"
)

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

	replyBtn    *qt.QPushButton
	forwardBtn  *qt.QPushButton
	archiveBtn  *qt.QPushButton
	deleteBtn   *qt.QPushButton
	markReadBtn *qt.QPushButton

	connectAct         *qt.QAction
	connectARDOPAct    *qt.QAction
	connectIonLinkAct  *qt.QAction
	connectToolAct     *qt.QAction
	connectARDOPTool   *qt.QAction
	connectIonLinkTool *qt.QAction
	markReadAct        *qt.QAction
	replyAct           *qt.QAction
	forwardAct         *qt.QAction
	archiveAct         *qt.QAction
	deleteAct          *qt.QAction

	currentFolder     mailstore.Folder
	currentMID        string
	messages          []mailstore.Summary
	mailSortCol       int
	mailSortDesc      bool
	mailSortOn        bool
	sessionIonLink    bool
	lastIonLinkStatus string

	sessionMu          sync.Mutex
	sessionCancel      context.CancelFunc
	sessionDone        chan struct{}
	sessionDlg         *sessionDialog
	managedStop        func()
	connectPicker      *ardopConnectDialog
	tncHub             *telemetry.Hub
	tncPopout          *tncMonitorWindow
	statusCancel       context.CancelFunc
	closingApp         bool
	allowClose         bool
	sessionRig         rig.Controller
	sessionNeedsUnkey  bool
	sessionConfirmExit func() bool
	sessionKillModem   func()
	sessionStopModem   func() error
	sessionGen         uint64
	closeFlags         session.CloseFlags
	leftoverKill       func()
	leftoverGone       func() bool
	stuckBox           *qt.QMessageBox

	rigMu  sync.Mutex
	rigMgr *rig.Manager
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
		rigMgr:        &rig.Manager{},
		tncHub:        &telemetry.Hub{},
	}
	a.build()
	a.refresh()
	if len(cfg.MissingConnectFields()) > 0 {
		a.status.ShowMessage("Set callsign and Winlink password in Settings before connecting")
	}
	if cfg.ManagedHamlib() {
		go a.startManagedRigOnLaunch()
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
	if runtime.GOOS != "darwin" {
		a.buildToolbar()
	}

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
		if mailstore.Folders[row] == a.currentFolder && a.table.RowCount() > 0 {
			return
		}
		a.currentFolder = mailstore.Folders[row]
		a.currentMID = ""
		a.loadFolder()
	})

	vsplit := qt.NewQSplitter3(qt.Vertical)
	hsplit.AddWidget(vsplit.QWidget)

	a.table = qt.NewQTableWidget(vsplit.QWidget)
	a.table.SetColumnCount(5)
	a.table.SetHorizontalHeaderLabels([]string{"", "From / To", "Subject", "Date", "Size"})
	a.table.SetSelectionBehavior(qt.QAbstractItemView__SelectRows)
	a.table.SetSelectionMode(qt.QAbstractItemView__SingleSelection)
	a.table.SetEditTriggers(qt.QAbstractItemView__NoEditTriggers)
	a.table.SetSortingEnabled(false)
	a.table.SetAlternatingRowColors(true)
	a.table.VerticalHeader().SetVisible(false)
	a.table.HorizontalHeader().SetStretchLastSection(false)
	a.table.HorizontalHeader().SetSectionResizeMode2(2, qt.QHeaderView__Stretch)
	a.table.HorizontalHeader().SetSectionsClickable(true)
	a.table.HorizontalHeader().SetSortIndicatorShown(true)
	a.table.SetColumnWidth(0, 28)
	a.table.SetContextMenuPolicy(qt.CustomContextMenu)
	vsplit.AddWidget(a.table.QWidget)
	a.table.OnCurrentCellChanged(func(row, _, _, _ int) {
		a.showRow(row)
	})
	a.table.OnCustomContextMenuRequested(a.showMessageMenu)
	a.table.HorizontalHeader().OnSectionClicked(func(col int) { a.sortMailbox(col) })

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
	a.markReadBtn = qt.NewQPushButton3("Mark Unread")
	btnRow.AddWidget(a.replyBtn.QWidget)
	btnRow.AddWidget(a.forwardBtn.QWidget)
	btnRow.AddWidget(a.archiveBtn.QWidget)
	btnRow.AddWidget(a.deleteBtn.QWidget)
	btnRow.AddWidget(a.markReadBtn.QWidget)
	btnRow.AddStretch()
	a.replyBtn.OnClicked(a.replySelected)
	a.forwardBtn.OnClicked(a.forwardSelected)
	a.archiveBtn.OnClicked(a.archiveSelected)
	a.deleteBtn.OnClicked(a.deleteSelected)
	a.markReadBtn.OnClicked(a.toggleReadSelected)
	a.setReaderEnabled(false)

	vsplit.AddWidget(readerPane)
	vsplit.SetSizes([]int{320, 280})
	hsplit.SetSizes([]int{200, 900})

	a.window.SetCentralWidget(central)
	a.status = qt.NewQStatusBar2()
	a.window.SetStatusBar(a.status)
	a.status.ShowMessage("Ready")
	a.window.OnCloseEvent(func(super func(event *qt.QCloseEvent), event *qt.QCloseEvent) {
		if a.allowClose {
			a.stopManagedRig()
			super(event)
			return
		}
		if a.isClosing() {
			event.Ignore()
			return
		}
		a.sessionMu.Lock()
		running := a.sessionCancel != nil
		a.sessionMu.Unlock()
		if !running {
			if a.leftoverAlive() {
				event.Ignore()
				a.sessionMu.Lock()
				a.closingApp = true
				a.sessionMu.Unlock()
				a.status.ShowMessage("Closing, releasing the radio")
				go a.finishClose()
				return
			}
			a.stopIdleTelemetry()
			a.stopManagedRig()
			super(event)
			return
		}
		event.Ignore()
		a.sessionMu.Lock()
		a.closingApp = true
		a.sessionMu.Unlock()
		a.status.ShowMessage("Closing, releasing the radio")
		go a.finishClose()
	})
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
	settings.SetShortcut(qt.NewQKeySequence2("Ctrl+,"))
	settings.SetMenuRole(qt.QAction__PreferencesRole)
	settings.OnTriggered(a.openSettings)
	fileMenu.AddSeparator()
	quit := fileMenu.QWidget.AddActionWithText("&Quit")
	quit.SetShortcut(qt.NewQKeySequence2("Ctrl+Q"))
	quit.SetMenuRole(qt.QAction__QuitRole)
	quit.OnTriggered(func() { a.window.Close() })

	messageMenu := bar.AddMenuWithTitle("&Message")
	a.markReadAct = messageMenu.QWidget.AddActionWithText("Mark &Unread")
	a.markReadAct.SetShortcut(qt.NewQKeySequence2("Ctrl+U"))
	a.markReadAct.OnTriggered(a.toggleReadSelected)
	a.markReadAct.SetEnabled(false)
	messageMenu.AddSeparator()
	a.replyAct = messageMenu.QWidget.AddActionWithText("&Reply")
	a.replyAct.OnTriggered(a.replySelected)
	a.replyAct.SetEnabled(false)
	a.forwardAct = messageMenu.QWidget.AddActionWithText("&Forward")
	a.forwardAct.OnTriggered(a.forwardSelected)
	a.forwardAct.SetEnabled(false)
	a.archiveAct = messageMenu.QWidget.AddActionWithText("&Archive")
	a.archiveAct.OnTriggered(a.archiveSelected)
	a.archiveAct.SetEnabled(false)
	a.deleteAct = messageMenu.QWidget.AddActionWithText("&Delete")
	a.deleteAct.OnTriggered(a.deleteSelected)
	a.deleteAct.SetEnabled(false)

	sessionMenu := bar.AddMenuWithTitle("&Session")
	a.connectAct = sessionMenu.QWidget.AddActionWithText("&Connect (Telnet)")
	a.connectAct.SetShortcut(qt.NewQKeySequence2("Ctrl+K"))
	a.connectAct.OnTriggered(a.connectTelnet)
	a.connectARDOPAct = sessionMenu.QWidget.AddActionWithText("Connect (&ARDOP)")
	a.connectARDOPAct.SetShortcut(qt.NewQKeySequence2("Ctrl+Shift+K"))
	a.connectARDOPAct.OnTriggered(func() { a.connectRadio("") })
	a.connectIonLinkAct = sessionMenu.QWidget.AddActionWithText("Connect (&IonLink)")
	a.connectIonLinkAct.SetShortcut(qt.NewQKeySequence2("Ctrl+Alt+K"))
	a.connectIonLinkAct.OnTriggered(func() { a.connectRadio(config.TransportIonLink) })

	helpMenu := bar.AddMenuWithTitle("&Help")
	about := helpMenu.QWidget.AddActionWithText("&About HamMail")
	about.SetMenuRole(qt.QAction__AboutRole)
	about.OnTriggered(func() {
		showAbout(a.window.QWidget)
	})

	a.window.SetMenuBar(bar)
}

func (a *App) buildToolbar() {
	tb := a.window.AddToolBarWithTitle("Main")
	tb.SetMovable(false)

	compose := tb.QWidget.AddActionWithText("Compose")
	compose.OnTriggered(a.composeNew)
	a.connectToolAct = tb.QWidget.AddActionWithText("Connect (Telnet)")
	a.connectToolAct.OnTriggered(a.connectTelnet)
	a.connectARDOPTool = tb.QWidget.AddActionWithText("Connect (ARDOP)")
	a.connectARDOPTool.OnTriggered(func() { a.connectRadio("") })
	a.connectIonLinkTool = tb.QWidget.AddActionWithText("Connect (IonLink)")
	a.connectIonLinkTool.OnTriggered(func() { a.connectRadio(config.TransportIonLink) })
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
	if a.folders.Count() != len(counts) {
		a.folders.Clear()
		for range counts {
			a.folders.AddItem("")
		}
	}
	for i, c := range counts {
		label := fmt.Sprintf("%s (%d)", c.Folder, c.Count)
		if c.Unread > 0 {
			label = fmt.Sprintf("%s (%d unread / %d)", c.Folder, c.Unread, c.Count)
		}
		if item := a.folders.Item(i); item != nil {
			item.SetText(label)
		}
	}
	if a.folders.CurrentRow() != row {
		a.folders.SetCurrentRow(row)
	}
}

func (a *App) loadFolder() {
	msgs, err := a.store.List(a.currentFolder)
	if err != nil {
		a.errorBox("Mailbox", err.Error())
		return
	}
	a.messages = msgs
	if a.mailSortOn {
		sortMailboxRows(a.messages, a.mailSortCol, a.mailSortDesc, a.currentFolder == mailstore.Outbox || a.currentFolder == mailstore.Sent)
	}
	a.fillMailboxTable()
	a.clearReader()
	a.status.ShowMessage(fmt.Sprintf("%s: %d message(s)", a.currentFolder, len(msgs)))
}

func (a *App) sortMailbox(col int) {
	if col < 0 || col > mailColSize {
		return
	}
	if a.mailSortOn && a.mailSortCol == col {
		a.mailSortDesc = !a.mailSortDesc
	} else {
		a.mailSortCol = col
		a.mailSortDesc = false
		a.mailSortOn = true
	}
	keep := a.currentMID
	sortMailboxRows(a.messages, a.mailSortCol, a.mailSortDesc, a.currentFolder == mailstore.Outbox || a.currentFolder == mailstore.Sent)
	a.fillMailboxTable()
	a.table.HorizontalHeader().SetSortIndicator(a.mailSortCol, sortOrder(a.mailSortDesc))
	a.reselectMailbox(keep)
}

func (a *App) fillMailboxTable() {
	msgs := a.messages
	a.table.SetRowCount(len(msgs))
	showTo := a.currentFolder == mailstore.Outbox || a.currentFolder == mailstore.Sent
	for i, msg := range msgs {
		peer := msg.From
		if showTo {
			peer = msg.To
		}
		values := []string{unreadIndicator(msg.Unread), peer, msg.Subject, msg.Date.Local().Format("2006-01-02 15:04"), formatSize(msg.Size)}
		for col, text := range values {
			item := qt.NewQTableWidgetItem2(text)
			if col == 0 {
				item.SetData(int(qt.UserRole), qt.NewQVariant11(msg.MID))
				item.SetTextAlignment(int(qt.AlignCenter))
			}
			if msg.Unread {
				font := item.Font()
				font.SetBold(true)
				item.SetFont(font)
			}
			a.table.SetItem(i, col, item)
		}
	}
}

func (a *App) reselectMailbox(mid string) {
	if mid == "" {
		return
	}
	for row := 0; row < a.table.RowCount(); row++ {
		item := a.table.Item(row, 0)
		if item != nil && item.Data(int(qt.UserRole)).ToString() == mid {
			a.table.SelectRow(row)
			a.showRow(row)
			return
		}
	}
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
		if err := a.store.MarkRead(a.currentFolder, mid); err != nil {
			a.errorBox("Mark Read", err.Error())
		} else {
			detail.Unread = false
			a.setRowUnread(row, false)
			a.reloadFolders()
			a.updateMessageSummary(mid, false)
		}
	}
	a.currentMID = mid
	a.header.SetText(formatHeaders(detail))
	body := detail.Body
	if len(detail.Attachments) > 0 {
		body += "\n\nAttachments:\n- " + strings.Join(detail.Attachments, "\n- ")
	}
	a.reader.SetPlainText(body)
	a.setReaderEnabled(true)
	a.updateMarkReadAction(false)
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
	a.markReadBtn.SetEnabled(on)
	if a.markReadAct != nil {
		a.markReadAct.SetEnabled(on)
	}
	if a.replyAct != nil {
		a.replyAct.SetEnabled(on)
	}
	if a.forwardAct != nil {
		a.forwardAct.SetEnabled(on)
	}
	if a.archiveAct != nil {
		a.archiveAct.SetEnabled(on && a.currentFolder != mailstore.Archive)
	}
	if a.deleteAct != nil {
		a.deleteAct.SetEnabled(on)
	}
	if !on {
		a.updateMarkReadAction(false)
	}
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

func (a *App) toggleReadSelected() {
	if a.currentMID == "" {
		return
	}
	detail, err := a.store.Read(a.currentFolder, a.currentMID)
	if err != nil {
		a.errorBox("Read message", err.Error())
		return
	}
	unread := !detail.Unread
	if err := a.store.SetUnread(a.currentFolder, a.currentMID, unread); err != nil {
		a.errorBox("Mark Read", err.Error())
		return
	}
	a.updateMessageSummary(a.currentMID, unread)
	if row := a.table.CurrentRow(); row >= 0 {
		a.setRowUnread(row, unread)
	}
	a.reloadFolders()
	a.updateMarkReadAction(unread)
	if unread {
		a.status.ShowMessage("Message marked unread")
	} else {
		a.status.ShowMessage("Message marked read")
	}
}

func (a *App) showMessageMenu(pos *qt.QPoint) {
	item := a.table.ItemAt(pos)
	if item == nil {
		return
	}
	a.table.SetCurrentCell(item.Row(), 0)
	menu := qt.NewQMenu(a.table.QWidget)
	unread := a.currentMessageUnread()
	label := "Mark Unread"
	if unread {
		label = "Mark Read"
	}
	toggle := menu.QWidget.AddActionWithText(label)
	toggle.OnTriggered(a.toggleReadSelected)
	menu.AddSeparator()
	reply := menu.QWidget.AddActionWithText("Reply")
	reply.OnTriggered(a.replySelected)
	forward := menu.QWidget.AddActionWithText("Forward")
	forward.OnTriggered(a.forwardSelected)
	archive := menu.QWidget.AddActionWithText("Archive")
	archive.OnTriggered(a.archiveSelected)
	archive.SetEnabled(a.currentFolder != mailstore.Archive)
	del := menu.QWidget.AddActionWithText("Delete")
	del.OnTriggered(a.deleteSelected)
	menu.ExecWithPos(a.table.MapToGlobalWithQPoint(pos))
}

func (a *App) currentMessageUnread() bool {
	if a.currentMID == "" {
		return false
	}
	for _, msg := range a.messages {
		if msg.MID == a.currentMID {
			return msg.Unread
		}
	}
	return false
}

func (a *App) updateMessageSummary(mid string, unread bool) {
	for i := range a.messages {
		if a.messages[i].MID == mid {
			a.messages[i].Unread = unread
			return
		}
	}
}

func (a *App) setRowUnread(row int, unread bool) {
	if row < 0 || row >= a.table.RowCount() {
		return
	}
	for col := 0; col < a.table.ColumnCount(); col++ {
		item := a.table.Item(row, col)
		if item == nil {
			continue
		}
		if col == 0 {
			item.SetText(unreadIndicator(unread))
		}
		font := item.Font()
		font.SetBold(unread)
		item.SetFont(font)
	}
}

func (a *App) updateMarkReadAction(unread bool) {
	label := "Mark Unread"
	if unread {
		label = "Mark Read"
	}
	if a.markReadBtn != nil {
		a.markReadBtn.SetText(label)
	}
	if a.markReadAct != nil {
		a.markReadAct.SetText(label)
	}
}

func unreadIndicator(unread bool) string {
	if unread {
		return "●"
	}
	return ""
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
	dlg := newSettingsDialog(a.window.QWidget, a.cfg, a.initializeManagedRig)
	if dlg.Exec() != int(qt.QDialog__Accepted) {
		a.restoreManagedRig()
		return
	}
	next := dlg.config()
	if err := next.Validate(); err != nil {
		a.errorBox("Settings", err.Error())
		a.restoreManagedRig()
		return
	}
	if err := next.Save(); err != nil {
		a.errorBox("Settings", err.Error())
		a.restoreManagedRig()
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
	a.connectPicker = nil
	a.refresh()
	a.status.ShowMessage("Settings saved")
	go a.applyManagedRigFromConfig(next, true)
}

func (a *App) connectTelnet() {
	if a.isClosing() {
		return
	}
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
	if dlg.monitor != nil {
		dlg.monitor.root.SetVisible(false)
	}
	done := make(chan struct{})
	var gen uint64
	if a.leftoverAlive() {
		gen = a.closeFlags.BeginKeepExit()
	} else {
		gen = a.closeFlags.Begin()
	}
	a.sessionMu.Lock()
	a.sessionGen = gen
	a.sessionCancel = cancel
	a.sessionDone = done
	a.sessionDlg = dlg
	a.sessionMu.Unlock()
	a.setConnectEnabled(false)
	dlg.dialog.Show()

	cfg := a.cfg
	store := a.store
	go func() {
		defer close(done)
		_, err := session.Run(ctx, session.TelnetConnectOptions(cfg, store, func(ev session.Event) {
			mainthread.Start(func() {
				dlg.apply(ev)
			})
		}))
		mainthread.Start(func() {
			a.sessionMu.Lock()
			a.sessionCancel = nil
			a.sessionDone = nil
			a.sessionMu.Unlock()
			if !a.isClosing() {
				a.setConnectEnabled(true)
			}
			dlg.finish(err)
			a.refresh()
		})
	}()
}

func (a *App) connectRadio(transport string) {
	if a.isClosing() {
		return
	}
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

	picker := a.ensureRadioPicker(transport)
	a.startIdleTelemetry()
	a.runRadioConnect(picker)
}

func (a *App) ensureRadioPicker(transport string) *ardopConnectDialog {
	if a.connectPicker == nil {
		a.connectPicker = newARDOPConnectDialog(a.window.QWidget, a.cfg, transport)
		a.connectPicker.onPopOut = a.showTNCMonitorPopout
	} else {
		a.connectPicker.cfg = a.cfg
		a.connectPicker.transport.SetCurrentText(transportLabelFor(transport, a.cfg))
		a.connectPicker.reloadBandwidthChoices()
	}
	a.connectPicker.onPopOut = a.showTNCMonitorPopout
	a.connectPicker.onSize = a.saveConnectSize
	return a.connectPicker
}

func (a *App) runRadioConnect(picker *ardopConnectDialog) {
	if picker.Exec() != int(qt.QDialog__Accepted) {
		return
	}
	if a.isClosing() {
		return
	}
	if !a.prepareRadioSession() {
		return
	}
	target, err := picker.target()
	if err != nil {
		a.errorBox("Connect", err.Error())
		return
	}
	if err := a.saveConnectBandwidth(target); err != nil {
		a.errorBox("Connect", err.Error())
		return
	}

	a.stopIdleTelemetry()
	ctx, cancel := context.WithCancel(context.Background())
	dlg := newSessionDialog(a.window.QWidget, cancel)
	a.sessionIonLink = target.Transport == config.TransportIonLink
	a.lastIonLinkStatus = ""
	if a.sessionIonLink && dlg.monitor != nil {
		dlg.monitor.setIonLinkMode(true)
	}
	dlg.onClosed = func() {
		if a.isClosing() || dlg.stuckShown {
			return
		}
		if shouldReopenConnectPicker(true, pickerSessionErr(dlg.failed)) {
			a.runRadioConnect(picker)
		}
	}
	done := make(chan struct{})
	gen := a.closeFlags.Begin()
	a.sessionMu.Lock()
	a.sessionGen = gen
	a.sessionCancel = cancel
	a.sessionDone = done
	a.sessionDlg = dlg
	a.sessionMu.Unlock()
	a.setConnectEnabled(false)
	dlg.dialog.Show()

	cfg := a.cfg
	store := a.store
	go func() {
		defer close(done)
		var controller rig.Controller = rig.Noop{}
		if cfg.RigEnabled() {
			if cfg.ManagedHamlib() {
				if startErr := a.ensureManagedRig(ctx, cfg); startErr != nil {
					mainthread.Start(func() {
						a.sessionMu.Lock()
						a.sessionCancel = nil
						a.sessionDone = nil
						a.sessionMu.Unlock()
						if !a.isClosing() {
							a.setConnectEnabled(true)
						}
						dlg.finish(startErr)
						a.refresh()
					})
					return
				}
			}
			opened, openErr := rig.Open(cfg.RigMode, cfg.RigAddress)
			if openErr != nil {
				mainthread.Start(func() {
					a.sessionMu.Lock()
					a.sessionCancel = nil
					a.sessionDone = nil
					a.sessionMu.Unlock()
					if !a.isClosing() {
						a.setConnectEnabled(true)
					}
					dlg.finish(openErr)
					a.refresh()
				})
				return
			}
			controller = opened
		}
		defer controller.Close()

		logf := func(msg string) {
			mainthread.Start(func() {
				dlg.apply(session.Event{Kind: session.KindLog, Message: msg})
			})
		}

		var runErr error
		switch target.Transport {
		case config.TransportIonLink:
			runErr = a.runIonLinkSession(ctx, cfg, store, controller, target, dlg, logf)
		default:
			runErr = a.runARDOPSession(ctx, cfg, store, controller, target, dlg, logf)
		}

		mainthread.Start(func() {
			a.sessionMu.Lock()
			a.sessionCancel = nil
			a.sessionDone = nil
			a.managedStop = nil
			a.sessionRig = nil
			a.sessionNeedsUnkey = false
			a.sessionIonLink = false
			a.sessionConfirmExit = nil
			a.sessionKillModem = nil
			if a.leftoverGone != nil && a.leftoverGone() {
				a.leftoverKill = nil
				a.leftoverGone = nil
			}
			a.sessionStopModem = nil
			a.sessionMu.Unlock()
			if !a.isClosing() {
				a.setConnectEnabled(true)
			}
			dlg.finish(runErr)
			a.refresh()
		})
	}()
}

func (a *App) saveConnectSize(width, height int) {
	if width <= 0 || height <= 0 {
		return
	}
	if a.cfg.ConnectWidth == width && a.cfg.ConnectHeight == height {
		return
	}
	a.cfg.ConnectWidth = width
	a.cfg.ConnectHeight = height
	if a.connectPicker != nil {
		a.connectPicker.cfg.ConnectWidth = width
		a.connectPicker.cfg.ConnectHeight = height
	}
	_ = a.cfg.Save()
}

func (a *App) saveConnectBandwidth(target ardopTarget) error {
	next := a.cfg
	switch target.Transport {
	case config.TransportIonLink:
		if target.Bandwidth != "" {
			next.IonLinkBandwidth = target.Bandwidth
		}
	default:
		if target.Bandwidth != "" {
			next.ARDOPBandwidth = target.Bandwidth
		}
	}
	next = next.Normalize()
	if next.ARDOPBandwidth == a.cfg.ARDOPBandwidth && next.IonLinkBandwidth == a.cfg.IonLinkBandwidth {
		return nil
	}
	if err := next.Save(); err != nil {
		return err
	}
	a.cfg = next
	if a.connectPicker != nil {
		a.connectPicker.cfg = next
	}
	return nil
}

func (a *App) runARDOPSession(ctx context.Context, cfg config.Config, store *mailstore.Store, controller rig.Controller, target ardopTarget, dlg *sessionDialog, logf func(string)) (err error) {
	decision, err := session.DecideGardopLaunch(cfg)
	if err != nil {
		return err
	}
	plan := session.PlanRadioKeying(cfg, config.TransportARDOP, decision.Launch, false)
	managed := session.ManagedARDOPFromConfig(cfg, logf)
	managed.Enabled = true
	managed.Decision = decision
	managed.Decided = true
	managed.Rig = plan.GardopRig
	managed.RigAddr = plan.GardopAddr
	managed.OnEvent = a.handleTNCEvent
	dialer := &session.ARDOPDialer{
		Addr:       cfg.ARDOPAddress,
		MyCall:     cfg.Callsign,
		GridSquare: cfg.GridSquare,
		Bandwidth:  target.Bandwidth,
		CWID:       cfg.ARDOPCWID,
		Rig:        controller,
		DialHz:     int64(target.DialKHz*1000 + 0.5),
		PTTViaRig:  plan.HamMailKeys,
		FaultUnkey: plan.ModemKeys && session.RigPTTActive(cfg),
		OnLog:      logf,
	}
	needUnkey := func() bool {
		return session.NeedFinalUnkey(cfg, config.TransportARDOP, managed.Launched(), plan)
	}
	defer func() {
		gen := a.sessionGeneration()
		unkeyErr, exitErr := session.FinishARDOPSessionParts(needUnkey(), dialer, managed)
		if unkeyErr != nil || exitErr != nil {
			if unkeyErr != nil {
				a.closeFlags.NoteUnkey(gen)
			}
			if exitErr != nil {
				a.closeFlags.NoteExit(gen)
			}
			logf(session.StuckTransmitWarning())
			a.showSessionStuck(dlg)
			if err == nil {
				err = errors.Join(unkeyErr, exitErr)
			}
		}
		if managed.Launched() && !managed.ProcessGone() {
			a.noteExitFailure(gen)
			a.rememberLeftover(func() { _ = managed.KillProcess() }, managed.ProcessGone)
			a.showSessionStuck(dlg)
		}
	}()
	a.sessionMu.Lock()
	a.sessionRig = controller
	a.sessionNeedsUnkey = session.NeedFinalUnkey(cfg, config.TransportARDOP, decision.Launch, plan)
	a.sessionConfirmExit = managed.ProcessGone
	a.sessionKillModem = func() { _ = managed.KillProcess() }
	a.sessionStopModem = func() error { return managed.Stop() }
	a.managedStop = func() { _ = session.StopARDOPModem(dialer, managed) }
	a.sessionMu.Unlock()
	if err := managed.Start(ctx); err != nil {
		return err
	}
	a.sessionMu.Lock()
	a.sessionNeedsUnkey = needUnkey()
	a.sessionMu.Unlock()
	logf(plan.Summary)

	_, err = session.Run(ctx, session.ARDOPConnectOptions(cfg, store, dialer, target.Callsign, func(ev session.Event) {
		mainthread.Start(func() {
			dlg.apply(ev)
		})
	}))
	return err
}

func (a *App) runIonLinkSession(ctx context.Context, cfg config.Config, store *mailstore.Store, controller rig.Controller, target ardopTarget, dlg *sessionDialog, logf func(string)) (err error) {
	supportsRigctld := false
	if path, err := session.ResolveIonLinkBinary(cfg.IonLinkPath); err == nil {
		supportsRigctld = session.IonLinkSupportsRigctld(path)
	}
	decision, err := session.DecideIonLinkLaunch(cfg)
	if err != nil {
		return err
	}
	plan := session.PlanRadioKeying(cfg, config.TransportIonLink, decision.Launch, supportsRigctld)
	logf(plan.Summary)

	dialer := &session.IonLinkDialer{
		Addr:        cfg.IonLinkAddress,
		MyCall:      cfg.Callsign,
		Bandwidth:   target.Bandwidth,
		Managed:     true,
		BinaryPath:  cfg.IonLinkPath,
		InDev:       cfg.IonLinkInDev,
		OutDev:      cfg.IonLinkOutDev,
		Flags:       cfg.IonLinkFlags,
		Rig:         controller,
		DialHz:      int64(target.DialKHz*1000 + 0.5),
		PTTMode:     plan.IonPTTMode,
		XMLRPCURL:   plan.IonXMLRPC,
		RigctldAddr: plan.IonRigctld,
		Decision:    decision,
		Decided:     true,
		OnLog:       logf,
		OnTelemetry: func(tel ionlink.Telemetry) {
			text := session.FormatTelemetry(tel)
			mainthread.Start(func() {
				dlg.applyIonLinkStatus(text, tel)
				if a.tncPopout != nil && a.tncPopout.panel != nil {
					a.tncPopout.panel.applyIonLink(tel)
				}
				if a.connectPicker != nil {
					a.connectPicker.applyIonLink(tel)
				}
			})
		},
	}
	stopTCP := session.StartStatusTCP(ctx, cfg.GardopStatusAddr, a.handleTNCEvent, logf)
	defer stopTCP()
	needUnkey := func() bool {
		return session.NeedFinalUnkey(cfg, config.TransportIonLink, dialer.Started(), plan)
	}
	defer func() {
		gen := a.sessionGeneration()
		unkeyErr, exitErr := session.FinishIonLinkSessionParts(needUnkey(), dialer, controller, logf)
		if unkeyErr != nil || exitErr != nil {
			if unkeyErr != nil {
				a.closeFlags.NoteUnkey(gen)
			}
			if exitErr != nil {
				a.closeFlags.NoteExit(gen)
			}
			logf(session.StuckTransmitWarning())
			a.showSessionStuck(dlg)
			if err == nil {
				err = errors.Join(unkeyErr, exitErr)
			}
		}
		if dialer.Started() && !dialer.ProcessGone() {
			a.noteExitFailure(gen)
			a.rememberLeftover(func() { _ = dialer.KillProcess() }, dialer.ProcessGone)
			a.showSessionStuck(dlg)
		}
	}()
	a.sessionMu.Lock()
	a.sessionRig = controller
	a.sessionNeedsUnkey = session.NeedFinalUnkey(cfg, config.TransportIonLink, decision.Launch, plan)
	a.sessionConfirmExit = dialer.ProcessGone
	a.sessionKillModem = func() { _ = dialer.KillProcess() }
	a.sessionStopModem = func() error { return dialer.Close() }
	a.managedStop = func() { _ = dialer.Close() }
	a.sessionMu.Unlock()

	_, err = session.Run(ctx, session.IonLinkConnectOptions(cfg, store, dialer, target.Callsign, func(ev session.Event) {
		mainthread.Start(func() {
			dlg.apply(ev)
		})
	}))
	return err
}

func (a *App) startManagedRigOnLaunch() {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if err := a.ensureManagedRig(ctx, a.cfg); err != nil {
		mainthread.Start(func() {
			a.status.ShowMessage("Managed Hamlib: " + err.Error())
		})
		return
	}
	mainthread.Start(func() {
		a.status.ShowMessage("Managed rigctld listening on " + a.cfg.RigAddress)
	})
}

func (a *App) initializeManagedRig(cfg config.Config) (string, error) {
	cfg = cfg.Normalize()
	if !cfg.ManagedHamlib() {
		return "", fmt.Errorf("Initialize is available for Hamlib (Managed)")
	}
	if err := cfg.Validate(); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if err := a.ensureManagedRig(ctx, cfg); err != nil {
		return "", err
	}
	result, err := rig.ProbeRigctld(ctx, cfg.RigAddress)
	if err != nil {
		return "", fmt.Errorf("rigctld started, but frequency/mode query failed: %w", err)
	}
	return "Rig control ready: " + result.Summary(), nil
}

func (a *App) applyManagedRigFromConfig(cfg config.Config, report bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	err := a.ensureManagedRig(ctx, cfg)
	if !report {
		return
	}
	mainthread.Start(func() {
		if err != nil {
			a.status.ShowMessage("Managed Hamlib: " + err.Error())
			return
		}
		if cfg.ManagedHamlib() {
			a.status.ShowMessage("Managed rigctld listening on " + cfg.RigAddress)
		}
	})
}

func (a *App) restoreManagedRig() {
	go a.applyManagedRigFromConfig(a.cfg, false)
}

func (a *App) ensureManagedRig(ctx context.Context, cfg config.Config) error {
	cfg = cfg.Normalize()
	a.rigMu.Lock()
	defer a.rigMu.Unlock()
	if a.rigMgr == nil {
		a.rigMgr = &rig.Manager{}
	}
	if !cfg.ManagedHamlib() {
		return a.rigMgr.Stop()
	}
	return a.rigMgr.Apply(ctx, managedRigFromConfig(cfg))
}

func (a *App) stopManagedRig() {
	a.rigMu.Lock()
	mgr := a.rigMgr
	a.rigMu.Unlock()
	if mgr != nil {
		_ = mgr.Stop()
	}
}

func managedRigFromConfig(cfg config.Config) rig.ManagedConfig {
	cfg = cfg.Normalize()
	return rig.ManagedConfig{
		Path:      cfg.RigctldPath,
		Model:     cfg.RigModel,
		Device:    cfg.RigDevice,
		Baud:      cfg.RigBaud,
		PTTMethod: cfg.RigPTTMethod,
		PTTPort:   cfg.RigPTTPort,
		Port:      cfg.RigctldPort,
		ExtraArgs: cfg.RigctldArgs,
	}
}

func (a *App) handleTNCEvent(ev telemetry.Event) {
	if a.tncHub != nil {
		a.tncHub.Handle(ev)
	}
	mainthread.Start(func() {
		if a.connectPicker != nil {
			a.connectPicker.applyTelemetry(ev)
		}
		a.sessionMu.Lock()
		dlg := a.sessionDlg
		a.sessionMu.Unlock()
		if dlg != nil {
			dlg.applyTelemetry(ev)
		}
		if a.tncPopout != nil && a.tncPopout.panel != nil {
			a.tncPopout.panel.applyEvent(ev)
		}
	})
}

func (a *App) showTNCMonitorPopout() {
	if a.tncPopout == nil {
		a.tncPopout = newTNCMonitorWindow(a.window.QWidget)
		if a.sessionIonLink && a.tncPopout.panel != nil {
			a.tncPopout.panel.setIonLinkMode(true)
		}
		if a.tncHub != nil {
			snap := a.tncHub.Snapshot()
			if snap.HasStatus {
				a.tncPopout.panel.applyStatus(snap.Status)
			}
			for _, fr := range snap.Frames {
				a.tncPopout.panel.applyEvent(telemetry.Event{Type: telemetry.TypeFrame, Frame: &fr})
			}
			if snap.HasFFT {
				a.tncPopout.panel.applyEvent(telemetry.Event{Type: telemetry.TypeFFT, FFT: &snap.FFT})
			}
		}
	}
	a.tncPopout.show()
}

func (a *App) startIdleTelemetry() {
	a.stopIdleTelemetry()
	addr := strings.TrimSpace(a.cfg.GardopStatusAddr)
	if addr == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.statusCancel = cancel
	session.StartStatusTCP(ctx, addr, a.handleTNCEvent, nil)
}

func (a *App) stopIdleTelemetry() {
	if a.statusCancel != nil {
		a.statusCancel()
		a.statusCancel = nil
	}
}

const closeCap = 25 * time.Second

func (a *App) isClosing() bool {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	return a.closingApp
}

func (a *App) sessionGeneration() uint64 {
	a.sessionMu.Lock()
	defer a.sessionMu.Unlock()
	return a.sessionGen
}

func (a *App) noteExitFailure(gen uint64) {
	a.closeFlags.NoteExit(gen)
}

func (a *App) rememberLeftover(kill func(), gone func() bool) {
	a.sessionMu.Lock()
	a.leftoverKill = kill
	a.leftoverGone = gone
	a.sessionMu.Unlock()
}

func (a *App) showSessionStuck(dlg *sessionDialog) {
	if a.isClosing() || dlg == nil {
		return
	}
	mainthread.Start(func() {
		if a.isClosing() || dlg.stuckShown {
			return
		}
		dlg.stuckShown = true
		if dlg.closed {
			box := qt.NewQMessageBox(a.window.QWidget)
			box.SetIcon(qt.QMessageBox__Warning)
			box.SetWindowTitle("Radio")
			box.SetText(session.StuckTransmitWarning())
			box.SetModal(false)
			box.Show()
			a.stuckBox = box
			return
		}
		dlg.warnStuckTransmit()
	})
}

func (a *App) leftoverAlive() bool {
	a.sessionMu.Lock()
	gone := a.leftoverGone
	a.sessionMu.Unlock()
	return gone != nil && !gone()
}

func (a *App) prepareRadioSession() bool {
	a.sessionMu.Lock()
	kill := a.leftoverKill
	gone := a.leftoverGone
	a.sessionMu.Unlock()
	if gone == nil || gone() {
		return true
	}
	if kill != nil {
		kill()
	}
	if gone() {
		a.sessionMu.Lock()
		a.leftoverKill = nil
		a.leftoverGone = nil
		a.sessionMu.Unlock()
		return true
	}
	a.errorBox("Connect", session.StuckTransmitWarning())
	return false
}

func (a *App) shutdownSession() {
	a.stopIdleTelemetry()
	a.sessionMu.Lock()
	cancel := a.sessionCancel
	stop := a.managedStop
	a.sessionMu.Unlock()
	if cancel != nil {
		cancel()
	}
	if stop != nil {
		go stop()
	}
}

func (a *App) finishClose() {
	deadline := time.Now().Add(closeCap)
	a.shutdownSession()
	a.sessionMu.Lock()
	done := a.sessionDone
	a.sessionMu.Unlock()
	timedOut := false
	if done != nil {
		remain := time.Until(deadline)
		if remain < 0 {
			remain = 0
		}
		select {
		case <-done:
		case <-time.After(remain):
			timedOut = true
		}
	}
	warn := false
	if timedOut {
		a.sessionMu.Lock()
		need := a.sessionNeedsUnkey
		controller := a.sessionRig
		confirm := a.sessionConfirmExit
		kill := a.sessionKillModem
		stop := a.managedStop
		a.sessionMu.Unlock()
		if stop != nil {
			stop()
		}
		exited := confirm == nil || confirm()
		if !exited && kill != nil {
			kill()
			if stop != nil {
				stop()
			}
			exited = confirm == nil || confirm()
		}
		unkeyFailed := false
		skipped := false
		if need {
			if controller == nil {
				skipped = true
			} else {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				unkeyFailed = controller.SetPTT(ctx, false) != nil
				cancel()
			}
		}
		warn = unkeyFailed || skipped || !exited || a.closeFlags.Warn() || a.leftoverAlive()
	} else {
		warn = a.closeFlags.Warn()
		if a.leftoverAlive() {
			warn = true
		}
	}
	if warn {
		a.showStuckTransmitClose()
	}
	a.stopManagedRig()
	mainthread.Start(func() {
		a.allowClose = true
		a.window.Close()
	})
}

func (a *App) showStuckTransmitClose() {
	done := make(chan struct{})
	mainthread.Start(func() {
		qt.QMessageBox_Warning(a.window.QWidget, "Radio", session.StuckTransmitWarning())
		close(done)
	})
	<-done
}

func (a *App) setConnectEnabled(on bool) {
	if a.connectAct != nil {
		a.connectAct.SetEnabled(on)
	}
	if a.connectARDOPAct != nil {
		a.connectARDOPAct.SetEnabled(on)
	}
	if a.connectIonLinkAct != nil {
		a.connectIonLinkAct.SetEnabled(on)
	}
	if a.connectToolAct != nil {
		a.connectToolAct.SetEnabled(on)
	}
	if a.connectARDOPTool != nil {
		a.connectARDOPTool.SetEnabled(on)
	}
	if a.connectIonLinkTool != nil {
		a.connectIonLinkTool.SetEnabled(on)
	}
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
