package ui

import (
	"strconv"
	"strings"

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

	ardopMode *qt.QComboBox
	ardopAddr *qt.QLineEdit
	ardopBW   *qt.QComboBox
	ardopCWID *qt.QCheckBox

	gardopPath    *qt.QLineEdit
	gardopAudio   *qt.QComboBox
	gardopRX      *qt.QLineEdit
	gardopTX      *qt.QLineEdit
	gardopRig     *qt.QComboBox
	gardopRigAddr *qt.QLineEdit
	gardopDelay   *qt.QLineEdit

	ionAddr    *qt.QLineEdit
	ionBW      *qt.QComboBox
	ionManaged *qt.QCheckBox
	ionPath    *qt.QLineEdit
	ionFlags   *qt.QLineEdit

	rigMode *qt.QComboBox
	rigAddr *qt.QLineEdit
	rigPTT  *qt.QCheckBox

	propEngine *qt.QComboBox
}

func newSettingsDialog(parent *qt.QWidget, cfg config.Config) *settingsDialog {
	cfg = cfg.Normalize()
	d := &settingsDialog{dialog: qt.NewQDialog(parent)}
	d.dialog.SetWindowTitle("Settings")
	d.dialog.Resize(620, 820)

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
	d.telnet.SetPlaceholderText(config.DefaultCMSAddress)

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

	ardopBox := qt.NewQGroupBox3("ARDOP TNC")
	ardopForm := qt.NewQFormLayout2()
	ardopBox.QWidget.SetLayout(ardopForm.QLayout)
	d.ardopMode = qt.NewQComboBox2()
	d.ardopMode.AddItem("External ARDOP TNC")
	d.ardopMode.AddItem("Managed gardop")
	if cfg.ARDOPMode == config.ARDOPModeGardop {
		d.ardopMode.SetCurrentText("Managed gardop")
	} else {
		d.ardopMode.SetCurrentText("External ARDOP TNC")
	}
	d.ardopAddr = qt.NewQLineEdit3(cfg.ARDOPAddress)
	d.ardopAddr.SetPlaceholderText(config.DefaultARDOPAddress)
	d.ardopBW = qt.NewQComboBox2()
	d.ardopBW.AddItems(config.ARDOPBandwidths)
	d.ardopBW.SetCurrentText(cfg.ARDOPBandwidth)
	d.ardopCWID = qt.NewQCheckBox3("Send CW ID")
	d.ardopCWID.SetChecked(cfg.ARDOPCWID)
	ardopForm.AddRow3("TNC Mode", d.ardopMode.QWidget)
	ardopForm.AddRow3("TNC Address", d.ardopAddr.QWidget)
	ardopForm.AddRow3("ARQ Bandwidth", d.ardopBW.QWidget)
	ardopForm.AddRow3("CW ID", d.ardopCWID.QWidget)
	layout.AddWidget(ardopBox.QWidget)

	gardopBox := qt.NewQGroupBox3("gardop (managed local TNC)")
	gardopForm := qt.NewQFormLayout2()
	gardopBox.QWidget.SetLayout(gardopForm.QLayout)
	d.gardopPath = qt.NewQLineEdit3(cfg.GardopPath)
	d.gardopPath.SetPlaceholderText(config.DefaultGardopPath)
	d.gardopAudio = qt.NewQComboBox2()
	d.gardopAudio.AddItems(config.GardopAudioBackends)
	d.gardopAudio.SetCurrentText(cfg.GardopAudio)
	d.gardopRX = qt.NewQLineEdit3(cfg.GardopRXDevice)
	d.gardopRX.SetPlaceholderText("Capture device index or name")
	d.gardopTX = qt.NewQLineEdit3(cfg.GardopTXDevice)
	d.gardopTX.SetPlaceholderText("Playback device index or name")
	d.gardopRig = qt.NewQComboBox2()
	d.gardopRig.AddItems(config.GardopRigModes)
	d.gardopRig.SetCurrentText(cfg.GardopRig)
	d.gardopRigAddr = qt.NewQLineEdit3(cfg.GardopRigAddr)
	d.gardopRigAddr.SetPlaceholderText("127.0.0.1:4532 or 127.0.0.1:12345")
	d.gardopDelay = qt.NewQLineEdit3(strconv.Itoa(cfg.GardopTXDelayMs))
	gardopForm.AddRow3("Binary Path", d.gardopPath.QWidget)
	gardopForm.AddRow3("Audio Backend", d.gardopAudio.QWidget)
	gardopForm.AddRow3("RX Device", d.gardopRX.QWidget)
	gardopForm.AddRow3("TX Device", d.gardopTX.QWidget)
	gardopForm.AddRow3("Rig", d.gardopRig.QWidget)
	gardopForm.AddRow3("Rig Address", d.gardopRigAddr.QWidget)
	gardopForm.AddRow3("TX Delay (ms)", d.gardopDelay.QWidget)
	layout.AddWidget(gardopBox.QWidget)

	ionBox := qt.NewQGroupBox3("IonLink TNC")
	ionForm := qt.NewQFormLayout2()
	ionBox.QWidget.SetLayout(ionForm.QLayout)
	d.ionAddr = qt.NewQLineEdit3(cfg.IonLinkAddress)
	d.ionAddr.SetPlaceholderText(config.DefaultIonLinkAddress)
	d.ionBW = qt.NewQComboBox2()
	d.ionBW.AddItems(config.IonLinkBandwidths)
	d.ionBW.SetCurrentText(cfg.IonLinkBandwidth)
	d.ionManaged = qt.NewQCheckBox3("Auto-launch local ionlink")
	d.ionManaged.SetChecked(cfg.IonLinkManaged)
	d.ionPath = qt.NewQLineEdit3(cfg.IonLinkPath)
	d.ionPath.SetPlaceholderText(config.DefaultIonLinkPath)
	d.ionFlags = qt.NewQLineEdit3(cfg.IonLinkFlags)
	d.ionFlags.SetPlaceholderText("Extra ionlink flags")
	ionForm.AddRow3("TNC Address", d.ionAddr.QWidget)
	ionForm.AddRow3("Bandwidth (Hz)", d.ionBW.QWidget)
	ionForm.AddRow3("Managed", d.ionManaged.QWidget)
	ionForm.AddRow3("Binary Path", d.ionPath.QWidget)
	ionForm.AddRow3("Extra Flags", d.ionFlags.QWidget)
	layout.AddWidget(ionBox.QWidget)

	rigBox := qt.NewQGroupBox3("Rig Control")
	rigForm := qt.NewQFormLayout2()
	rigBox.QWidget.SetLayout(rigForm.QLayout)
	d.rigMode = qt.NewQComboBox2()
	d.rigMode.AddItem("None")
	d.rigMode.AddItem("rigctld")
	d.rigMode.AddItem("XML-RPC")
	switch cfg.RigMode {
	case config.RigModeRigctld:
		d.rigMode.SetCurrentText("rigctld")
	case config.RigModeXMLRPC:
		d.rigMode.SetCurrentText("XML-RPC")
	default:
		d.rigMode.SetCurrentText("None")
	}
	d.rigAddr = qt.NewQLineEdit3(cfg.RigAddress)
	d.rigPTT = qt.NewQCheckBox3("PTT via rig")
	d.rigPTT.SetChecked(cfg.RigPTT)
	rigForm.AddRow3("Mode", d.rigMode.QWidget)
	rigForm.AddRow3("Address", d.rigAddr.QWidget)
	rigForm.AddRow3("PTT", d.rigPTT.QWidget)
	layout.AddWidget(rigBox.QWidget)

	propBox := qt.NewQGroupBox3("HF Propagation")
	propForm := qt.NewQFormLayout2()
	propBox.QWidget.SetLayout(propForm.QLayout)
	d.propEngine = qt.NewQComboBox2()
	d.propEngine.AddItem("Built-in (Go)")
	d.propEngine.AddItem("voacapl (if installed)")
	if cfg.PropEngine == config.PropEngineVOACAP {
		d.propEngine.SetCurrentText("voacapl (if installed)")
	} else {
		d.propEngine.SetCurrentText("Built-in (Go)")
	}
	propForm.AddRow3("Estimator", d.propEngine.QWidget)
	layout.AddWidget(propBox.QWidget)

	d.rigMode.OnCurrentTextChanged(func(text string) {
		if strings.TrimSpace(d.rigAddr.Text()) != "" &&
			d.rigAddr.Text() != config.DefaultRigctldAddress &&
			d.rigAddr.Text() != config.DefaultXMLRPCAddress {
			return
		}
		switch text {
		case "rigctld":
			d.rigAddr.SetText(config.DefaultRigctldAddress)
		case "XML-RPC":
			d.rigAddr.SetText(config.DefaultXMLRPCAddress)
			d.rigAddr.SetPlaceholderText(config.DefaultXMLRPCAddress)
		default:
			d.rigAddr.SetText("")
		}
	})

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
	mode := config.RigModeNone
	switch d.rigMode.CurrentText() {
	case "rigctld":
		mode = config.RigModeRigctld
	case "XML-RPC":
		mode = config.RigModeXMLRPC
	}
	ardopMode := config.ARDOPModeExternal
	if d.ardopMode.CurrentText() == "Managed gardop" {
		ardopMode = config.ARDOPModeGardop
	}
	delay, _ := strconv.Atoi(strings.TrimSpace(d.gardopDelay.Text()))
	return config.Config{
		Callsign:         d.call.Text(),
		Password:         d.password.Text(),
		GridSquare:       d.grid.Text(),
		MailboxDir:       d.mailbox.Text(),
		TelnetAddress:    d.telnet.Text(),
		ARDOPAddress:     d.ardopAddr.Text(),
		ARDOPBandwidth:   d.ardopBW.CurrentText(),
		ARDOPCWID:        d.ardopCWID.IsChecked(),
		ARDOPMode:        ardopMode,
		GardopPath:       d.gardopPath.Text(),
		GardopAudio:      d.gardopAudio.CurrentText(),
		GardopRXDevice:   d.gardopRX.Text(),
		GardopTXDevice:   d.gardopTX.Text(),
		GardopRig:        d.gardopRig.CurrentText(),
		GardopRigAddr:    d.gardopRigAddr.Text(),
		GardopTXDelayMs:  delay,
		IonLinkAddress:   d.ionAddr.Text(),
		IonLinkBandwidth: d.ionBW.CurrentText(),
		IonLinkManaged:   d.ionManaged.IsChecked(),
		IonLinkPath:      d.ionPath.Text(),
		IonLinkFlags:     d.ionFlags.Text(),
		RigMode:          mode,
		RigAddress:       d.rigAddr.Text(),
		RigPTT:           d.rigPTT.IsChecked(),
		PropEngine:       propEngineFromLabel(d.propEngine.CurrentText()),
	}.Normalize()
}

func propEngineFromLabel(label string) string {
	if strings.Contains(strings.ToLower(label), "voacap") {
		return config.PropEngineVOACAP
	}
	return config.PropEngineBuiltin
}
