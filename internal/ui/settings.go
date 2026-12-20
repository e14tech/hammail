package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"

	"github.com/e14tech/hammail/internal/audio"
	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/rig"
	"github.com/e14tech/hammail/internal/tnc"
)

const (
	rigModeNoneLabel     = "None"
	rigModeManagedLabel  = "Hamlib (Managed)"
	rigModeExternalLabel = "Hamlib (External rigctld)"
	rigModeXMLRPCLabel   = "XML-RPC (flrig / generic)"
)

type settingsDialog struct {
	dialog   *qt.QDialog
	call     *qt.QLineEdit
	password *qt.QLineEdit
	grid     *qt.QLineEdit
	mailbox  *qt.QLineEdit
	telnet   *qt.QLineEdit

	ardopAddr *qt.QLineEdit
	ardopBW   *qt.QComboBox
	ardopCWID *qt.QCheckBox

	gardopPath       *qt.QLineEdit
	gardopAudio      *qt.QComboBox
	gardopRX         *qt.QComboBox
	gardopTX         *qt.QComboBox
	gardopRig        *qt.QComboBox
	gardopRigAddr    *qt.QLineEdit
	gardopDelay      *qt.QLineEdit
	gardopStatusAddr *qt.QLineEdit
	gardopCapture    []audio.Device
	gardopPlayback   []audio.Device

	ionAddr     *qt.QLineEdit
	ionBW       *qt.QComboBox
	ionManaged  *qt.QCheckBox
	ionPath     *qt.QLineEdit
	ionRX       *qt.QComboBox
	ionTX       *qt.QComboBox
	ionFlags    *qt.QLineEdit
	ionCapture  []audio.Device
	ionPlayback []audio.Device

	rigMode      *qt.QComboBox
	rigAddr      *qt.QLineEdit
	rigPTT       *qt.QCheckBox
	rigForm      *qt.QFormLayout
	rigManaged   *qt.QGroupBox
	rigFilter    *qt.QLineEdit
	rigModel     *qt.QComboBox
	rigModelID   *qt.QLineEdit
	rigDevice    *qt.QComboBox
	rigBaud      *qt.QComboBox
	rigPTTMethod *qt.QComboBox
	rigPTTPort   *qt.QLineEdit
	rigctldPath  *qt.QLineEdit
	rigctldPort  *qt.QLineEdit
	rigctldArgs  *qt.QLineEdit
	rigInitBtn   *qt.QPushButton
	rigStatus    *qt.QLabel
	rigModels    []rig.Model

	propEngine *qt.QComboBox

	onInitialize func(config.Config) (string, error)
}

func newSettingsDialog(parent *qt.QWidget, cfg config.Config, onInitialize func(config.Config) (string, error)) *settingsDialog {
	cfg = cfg.Normalize()
	d := &settingsDialog{
		dialog:       qt.NewQDialog(parent),
		onInitialize: onInitialize,
	}
	d.dialog.SetWindowTitle("Settings")
	d.dialog.Resize(680, 860)

	layout := qt.NewQVBoxLayout(d.dialog.QWidget)
	d.dialog.SetLayout(layout.QLayout)

	scroll := qt.NewQScrollArea(d.dialog.QWidget)
	scroll.SetWidgetResizable(true)
	inner := qt.NewQWidget2()
	innerLayout := qt.NewQVBoxLayout(inner)
	inner.SetLayout(innerLayout.QLayout)
	scroll.SetWidget(inner)
	layout.AddWidget(scroll.QWidget)

	form := qt.NewQFormLayout2()
	innerLayout.AddLayout(form.QLayout)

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

	ardopBox := qt.NewQGroupBox3("ARDOP / gardop")
	ardopForm := qt.NewQFormLayout2()
	ardopBox.QWidget.SetLayout(ardopForm.QLayout)
	d.ardopAddr = qt.NewQLineEdit3(cfg.ARDOPAddress)
	d.ardopAddr.SetPlaceholderText(config.DefaultARDOPAddress)
	d.ardopBW = qt.NewQComboBox2()
	d.ardopBW.AddItems(config.ARDOPBandwidths)
	d.ardopBW.SetCurrentText(cfg.ARDOPBandwidth)
	d.ardopCWID = qt.NewQCheckBox3("Send CW ID")
	d.ardopCWID.SetChecked(cfg.ARDOPCWID)
	ardopForm.AddRow3("TNC Address", d.ardopAddr.QWidget)
	ardopForm.AddRow3("ARQ Bandwidth", d.ardopBW.QWidget)
	ardopForm.AddRow3("CW ID", d.ardopCWID.QWidget)
	innerLayout.AddWidget(ardopBox.QWidget)

	gardopBox := qt.NewQGroupBox3("gardop companion TNC")
	gardopForm := qt.NewQFormLayout2()
	gardopBox.QWidget.SetLayout(gardopForm.QLayout)
	d.gardopPath = qt.NewQLineEdit3(cfg.GardopPath)
	d.gardopPath.SetPlaceholderText("companion gardop next to hammail, then PATH")
	d.gardopAudio = qt.NewQComboBox2()
	d.gardopAudio.AddItems(config.GardopAudioBackends)
	d.gardopAudio.SetCurrentText(cfg.GardopAudio)
	d.gardopRX = newAudioCombo()
	d.gardopTX = newAudioCombo()
	gardopRefreshIn := qt.NewQPushButton3("Refresh")
	gardopRefreshOut := qt.NewQPushButton3("Refresh")
	gardopRXRow := audioDeviceRow(d.gardopRX, gardopRefreshIn)
	gardopTXRow := audioDeviceRow(d.gardopTX, gardopRefreshOut)
	d.gardopRig = qt.NewQComboBox2()
	d.gardopRig.AddItems(config.GardopRigModes)
	d.gardopRig.SetCurrentText(cfg.GardopRig)
	d.gardopRigAddr = qt.NewQLineEdit3(cfg.GardopRigAddr)
	d.gardopRigAddr.SetPlaceholderText("127.0.0.1:4532 or 127.0.0.1:12345")
	d.gardopDelay = qt.NewQLineEdit3(strconv.Itoa(cfg.GardopTXDelayMs))
	d.gardopStatusAddr = qt.NewQLineEdit3(cfg.GardopStatusAddr)
	d.gardopStatusAddr.SetPlaceholderText("optional NDJSON TCP, e.g. 127.0.0.1:8517")
	gardopForm.AddRow3("Binary Path", d.gardopPath.QWidget)
	gardopForm.AddRow3("Audio Backend", d.gardopAudio.QWidget)
	gardopForm.AddRow3("Audio Input", gardopRXRow)
	gardopForm.AddRow3("Audio Output", gardopTXRow)
	gardopForm.AddRow3("Rig", d.gardopRig.QWidget)
	gardopForm.AddRow3("Rig Address", d.gardopRigAddr.QWidget)
	gardopForm.AddRow3("TX Delay (ms)", d.gardopDelay.QWidget)
	gardopForm.AddRow3("Status JSON Address", d.gardopStatusAddr.QWidget)
	innerLayout.AddWidget(gardopBox.QWidget)
	d.reloadGardopAudio(cfg.GardopRXDevice, cfg.GardopTXDevice)
	reloadGardop := func() {
		d.reloadGardopAudio(comboText(d.gardopRX), comboText(d.gardopTX))
	}
	gardopRefreshIn.OnClicked(reloadGardop)
	gardopRefreshOut.OnClicked(reloadGardop)
	d.gardopPath.OnEditingFinished(func() {
		d.reloadGardopAudio(comboText(d.gardopRX), comboText(d.gardopTX))
	})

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
	d.ionRX = newAudioCombo()
	d.ionTX = newAudioCombo()
	ionRefreshIn := qt.NewQPushButton3("Refresh")
	ionRefreshOut := qt.NewQPushButton3("Refresh")
	ionRXRow := audioDeviceRow(d.ionRX, ionRefreshIn)
	ionTXRow := audioDeviceRow(d.ionTX, ionRefreshOut)
	d.ionFlags = qt.NewQLineEdit3(cfg.IonLinkFlags)
	d.ionFlags.SetPlaceholderText("Extra ionlink flags")
	ionForm.AddRow3("TNC Address", d.ionAddr.QWidget)
	ionForm.AddRow3("Bandwidth (Hz)", d.ionBW.QWidget)
	ionForm.AddRow3("Managed", d.ionManaged.QWidget)
	ionForm.AddRow3("Binary Path", d.ionPath.QWidget)
	ionForm.AddRow3("Audio Input", ionRXRow)
	ionForm.AddRow3("Audio Output", ionTXRow)
	ionForm.AddRow3("Extra Flags", d.ionFlags.QWidget)
	innerLayout.AddWidget(ionBox.QWidget)
	d.reloadIonLinkAudio(cfg.IonLinkInDev, cfg.IonLinkOutDev)
	reloadIonLink := func() {
		d.reloadIonLinkAudio(comboText(d.ionRX), comboText(d.ionTX))
	}
	ionRefreshIn.OnClicked(reloadIonLink)
	ionRefreshOut.OnClicked(reloadIonLink)
	d.ionPath.OnEditingFinished(func() {
		d.reloadIonLinkAudio(comboText(d.ionRX), comboText(d.ionTX))
	})

	d.buildRigControls(innerLayout, cfg)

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
	innerLayout.AddWidget(propBox.QWidget)

	buttons := qt.NewQDialogButtonBox7(qt.QDialogButtonBox__Save|qt.QDialogButtonBox__Cancel, d.dialog.QWidget)
	layout.AddWidget(buttons.QWidget)
	buttons.OnAccepted(func() { d.dialog.Accept() })
	buttons.OnRejected(func() { d.dialog.Reject() })
	return d
}

func (d *settingsDialog) buildRigControls(parent *qt.QVBoxLayout, cfg config.Config) {
	rigBox := qt.NewQGroupBox3("Rig Control")
	d.rigForm = qt.NewQFormLayout2()
	rigBox.QWidget.SetLayout(d.rigForm.QLayout)

	d.rigMode = qt.NewQComboBox2()
	d.rigMode.AddItem(rigModeNoneLabel)
	d.rigMode.AddItem(rigModeManagedLabel)
	d.rigMode.AddItem(rigModeExternalLabel)
	d.rigMode.AddItem(rigModeXMLRPCLabel)
	d.rigMode.SetCurrentText(rigModeLabel(cfg.RigMode))

	d.rigAddr = qt.NewQLineEdit3(cfg.RigAddress)
	d.rigPTT = qt.NewQCheckBox3("PTT via rig")
	d.rigPTT.SetChecked(cfg.RigPTT)

	d.rigForm.AddRow3("Mode", d.rigMode.QWidget)
	d.rigForm.AddRow3("Address", d.rigAddr.QWidget)

	d.rigManaged = qt.NewQGroupBox3("Hamlib rigctld")
	managedForm := qt.NewQFormLayout2()
	d.rigManaged.QWidget.SetLayout(managedForm.QLayout)

	d.rigFilter = qt.NewQLineEdit2()
	d.rigFilter.SetPlaceholderText("Filter by manufacturer, model, or ID")
	d.rigModel = qt.NewQComboBox2()
	d.rigModel.SetEditable(true)
	d.rigModel.SetInsertPolicy(qt.QComboBox__NoInsert)
	d.rigModel.SetMaxVisibleItems(16)
	d.rigModelID = qt.NewQLineEdit2()
	d.rigModelID.SetPlaceholderText("Numeric Hamlib model ID")
	if cfg.RigModel > 0 {
		d.rigModelID.SetText(strconv.Itoa(cfg.RigModel))
	}

	deviceRow := qt.NewQWidget2()
	deviceLayout := qt.NewQHBoxLayout(deviceRow)
	deviceRow.SetLayout(deviceLayout.QLayout)
	d.rigDevice = qt.NewQComboBox2()
	d.rigDevice.SetEditable(true)
	d.rigDevice.SetInsertPolicy(qt.QComboBox__NoInsert)
	refreshPorts := qt.NewQPushButton3("Refresh")
	deviceLayout.AddWidget(d.rigDevice.QWidget)
	deviceLayout.AddWidget(refreshPorts.QWidget)

	d.rigBaud = qt.NewQComboBox2()
	d.rigBaud.SetEditable(true)
	d.rigBaud.SetInsertPolicy(qt.QComboBox__NoInsert)
	d.rigBaud.AddItems(config.RigBaudRates)
	if cfg.RigBaud != "" {
		d.rigBaud.SetCurrentText(cfg.RigBaud)
	} else {
		d.rigBaud.SetCurrentText(config.DefaultRigBaud)
	}

	d.rigPTTMethod = qt.NewQComboBox2()
	d.rigPTTMethod.AddItems(config.RigPTTMethods)
	d.rigPTTMethod.SetCurrentText(config.RigPTTMethodLabel(cfg.RigPTTMethod))
	d.rigPTTPort = qt.NewQLineEdit3(cfg.RigPTTPort)
	d.rigPTTPort.SetPlaceholderText("Same as CAT port when blank")

	d.rigctldPath = qt.NewQLineEdit3(cfg.RigctldPath)
	d.rigctldPath.SetPlaceholderText(config.DefaultRigctldPath)
	port := cfg.RigctldPort
	if port <= 0 {
		port = config.DefaultRigctldPort
	}
	d.rigctldPort = qt.NewQLineEdit3(strconv.Itoa(port))
	d.rigctldArgs = qt.NewQLineEdit3(cfg.RigctldArgs)
	d.rigctldArgs.SetPlaceholderText("Optional extra rigctld arguments")

	d.rigInitBtn = qt.NewQPushButton3("Initialize")
	d.rigStatus = qt.NewQLabel3("")
	d.rigStatus.SetWordWrap(true)

	managedForm.AddRow3("Filter", d.rigFilter.QWidget)
	managedForm.AddRow3("Rig Model", d.rigModel.QWidget)
	managedForm.AddRow3("Model ID", d.rigModelID.QWidget)
	managedForm.AddRow3("Serial Device", deviceRow)
	managedForm.AddRow3("Baud Rate", d.rigBaud.QWidget)
	managedForm.AddRow3("PTT Method", d.rigPTTMethod.QWidget)
	managedForm.AddRow3("PTT Port", d.rigPTTPort.QWidget)
	managedForm.AddRow3("rigctld Path", d.rigctldPath.QWidget)
	managedForm.AddRow3("TCP Port", d.rigctldPort.QWidget)
	managedForm.AddRow3("Extra Arguments", d.rigctldArgs.QWidget)
	managedForm.AddRow3("Initialize", d.rigInitBtn.QWidget)
	managedForm.AddRowWithWidget(d.rigStatus.QWidget)

	d.rigForm.AddRowWithWidget(d.rigManaged.QWidget)
	d.rigForm.AddRow3("PTT", d.rigPTT.QWidget)
	parent.AddWidget(rigBox.QWidget)

	d.reloadRigModels()
	d.reloadSerialPorts(cfg.RigDevice)
	d.selectRigModel(cfg.RigModel)
	d.updateRigModeVisibility(d.rigMode.CurrentText())

	d.rigMode.OnCurrentTextChanged(func(text string) {
		d.updateRigModeVisibility(text)
		if strings.TrimSpace(d.rigAddr.Text()) != "" &&
			d.rigAddr.Text() != config.DefaultRigctldAddress &&
			d.rigAddr.Text() != config.DefaultXMLRPCAddress {
			return
		}
		switch text {
		case rigModeExternalLabel:
			d.rigAddr.SetText(config.DefaultRigctldAddress)
			d.rigAddr.SetPlaceholderText(config.DefaultRigctldAddress)
		case rigModeXMLRPCLabel:
			d.rigAddr.SetText(config.DefaultXMLRPCAddress)
			d.rigAddr.SetPlaceholderText(config.DefaultXMLRPCAddress)
		default:
			if text == rigModeNoneLabel {
				d.rigAddr.SetText("")
			}
		}
	})
	d.rigFilter.OnTextChanged(func(string) { d.applyRigModelFilter() })
	d.rigModel.OnCurrentTextChanged(func(text string) {
		if id := parseRigModelID(text); id > 0 {
			d.rigModelID.SetText(strconv.Itoa(id))
		}
	})
	d.rigModelID.OnEditingFinished(func() {
		if id, err := strconv.Atoi(strings.TrimSpace(d.rigModelID.Text())); err == nil {
			d.selectRigModel(id)
		}
	})
	refreshPorts.OnClicked(func() { d.reloadSerialPorts(d.rigDevice.CurrentText()) })
	d.rigctldPath.OnEditingFinished(d.reloadRigModels)
	d.rigInitBtn.OnClicked(d.initializeRig)
}

func (d *settingsDialog) updateRigModeVisibility(mode string) {
	managed := mode == rigModeManagedLabel
	external := mode == rigModeExternalLabel || mode == rigModeXMLRPCLabel
	d.rigManaged.SetVisible(managed)
	d.rigForm.SetRowVisible2(d.rigAddr.QWidget, external)
	d.rigPTT.SetVisible(mode != rigModeNoneLabel)
	d.rigForm.SetRowVisible2(d.rigPTT.QWidget, mode != rigModeNoneLabel)
	if mode == rigModeXMLRPCLabel {
		d.rigAddr.SetPlaceholderText(config.DefaultXMLRPCAddress)
	} else {
		d.rigAddr.SetPlaceholderText(config.DefaultRigctldAddress)
	}
}

func (d *settingsDialog) reloadRigModels() {
	path := strings.TrimSpace(d.rigctldPath.Text())
	if path == "" {
		path = config.DefaultRigctldPath
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	models, err := rig.ListModels(ctx, path)
	d.rigModels = models
	d.applyRigModelFilter()
	if err != nil {
		d.rigStatus.SetText(err.Error() + " You can still type a numeric model ID.")
		return
	}
	if d.rigStatus.Text() == "" || strings.Contains(d.rigStatus.Text(), "rigctld") {
		d.rigStatus.SetText(fmt.Sprintf("Loaded %d Hamlib models from %s.", len(models), path))
	}
}

func (d *settingsDialog) applyRigModelFilter() {
	currentID := parseRigModelID(d.rigModel.CurrentText())
	if currentID == 0 {
		currentID, _ = strconv.Atoi(strings.TrimSpace(d.rigModelID.Text()))
	}
	filtered := rig.FilterModels(d.rigModels, d.rigFilter.Text())
	d.rigModel.Clear()
	for _, model := range filtered {
		d.rigModel.AddItem(model.Label())
	}
	d.selectRigModel(currentID)
}

func (d *settingsDialog) selectRigModel(id int) {
	if id <= 0 {
		return
	}
	d.rigModelID.SetText(strconv.Itoa(id))
	for i := 0; i < d.rigModel.Count(); i++ {
		if parseRigModelID(d.rigModel.ItemText(i)) == id {
			d.rigModel.SetCurrentIndex(i)
			return
		}
	}
	d.rigModel.SetEditText(strconv.Itoa(id))
}

func (d *settingsDialog) reloadSerialPorts(selected string) {
	selected = strings.TrimSpace(selected)
	ports := rig.DiscoverSerialPorts()
	d.rigDevice.Clear()
	for _, port := range ports {
		d.rigDevice.AddItem(port)
	}
	if selected != "" {
		if idx := d.rigDevice.FindText(selected); idx >= 0 {
			d.rigDevice.SetCurrentIndex(idx)
		} else {
			d.rigDevice.SetEditText(selected)
		}
		return
	}
	if d.rigDevice.Count() > 0 {
		d.rigDevice.SetCurrentIndex(0)
	}
}

func (d *settingsDialog) initializeRig() {
	if d.onInitialize == nil {
		d.rigStatus.SetText("Initialize is not available.")
		return
	}
	cfg := d.config()
	d.rigStatus.SetText("Initializing rig control...")
	d.rigInitBtn.SetEnabled(false)
	go func() {
		msg, err := d.onInitialize(cfg)
		mainthread.Start(func() {
			d.rigInitBtn.SetEnabled(true)
			if err != nil {
				d.rigStatus.SetText(err.Error())
				return
			}
			d.rigStatus.SetText(msg)
		})
	}()
}

func (d *settingsDialog) Exec() int {
	return d.dialog.Exec()
}

func (d *settingsDialog) config() config.Config {
	mode := rigModeFromLabel(d.rigMode.CurrentText())
	delay, _ := strconv.Atoi(strings.TrimSpace(d.gardopDelay.Text()))
	modelID, _ := strconv.Atoi(strings.TrimSpace(d.rigModelID.Text()))
	if modelID <= 0 {
		modelID = parseRigModelID(d.rigModel.CurrentText())
	}
	port, _ := strconv.Atoi(strings.TrimSpace(d.rigctldPort.Text()))
	addr := d.rigAddr.Text()
	if mode == config.RigModeHamlibManaged {
		if port <= 0 {
			port = config.DefaultRigctldPort
		}
		addr = config.ManagedRigctldAddress(port)
	}
	return config.Config{
		Callsign:         d.call.Text(),
		Password:         d.password.Text(),
		GridSquare:       d.grid.Text(),
		MailboxDir:       d.mailbox.Text(),
		TelnetAddress:    d.telnet.Text(),
		ARDOPAddress:     d.ardopAddr.Text(),
		ARDOPBandwidth:   d.ardopBW.CurrentText(),
		ARDOPCWID:        d.ardopCWID.IsChecked(),
		GardopPath:       d.gardopPath.Text(),
		GardopAudio:      d.gardopAudio.CurrentText(),
		GardopRXDevice:   audio.ConfigValue(comboText(d.gardopRX), d.gardopCapture),
		GardopTXDevice:   audio.ConfigValue(comboText(d.gardopTX), d.gardopPlayback),
		GardopRig:        d.gardopRig.CurrentText(),
		GardopRigAddr:    d.gardopRigAddr.Text(),
		GardopTXDelayMs:  delay,
		GardopStatusAddr: d.gardopStatusAddr.Text(),
		IonLinkAddress:   d.ionAddr.Text(),
		IonLinkBandwidth: d.ionBW.CurrentText(),
		IonLinkManaged:   d.ionManaged.IsChecked(),
		IonLinkPath:      d.ionPath.Text(),
		IonLinkInDev:     audio.ConfigValue(comboText(d.ionRX), d.ionCapture),
		IonLinkOutDev:    audio.ConfigValue(comboText(d.ionTX), d.ionPlayback),
		IonLinkFlags:     d.ionFlags.Text(),
		RigMode:          mode,
		RigAddress:       addr,
		RigPTT:           d.rigPTT.IsChecked(),
		RigctldPath:      d.rigctldPath.Text(),
		RigModel:         modelID,
		RigDevice:        comboText(d.rigDevice),
		RigBaud:          comboText(d.rigBaud),
		RigPTTMethod:     config.RigPTTMethodFromLabel(d.rigPTTMethod.CurrentText()),
		RigPTTPort:       d.rigPTTPort.Text(),
		RigctldPort:      port,
		RigctldArgs:      d.rigctldArgs.Text(),
		PropEngine:       propEngineFromLabel(d.propEngine.CurrentText()),
	}.Normalize()
}

func newAudioCombo() *qt.QComboBox {
	box := qt.NewQComboBox2()
	box.SetEditable(true)
	box.SetInsertPolicy(qt.QComboBox__NoInsert)
	box.SetMaxVisibleItems(16)
	return box
}

func audioDeviceRow(box *qt.QComboBox, refresh *qt.QPushButton) *qt.QWidget {
	row := qt.NewQWidget2()
	layout := qt.NewQHBoxLayout(row)
	row.SetLayout(layout.QLayout)
	layout.AddWidget(box.QWidget)
	if refresh != nil {
		layout.AddWidget(refresh.QWidget)
	}
	box.SetSizePolicy2(qt.QSizePolicy__Expanding, qt.QSizePolicy__Fixed)
	return row
}

func (d *settingsDialog) reloadGardopAudio(rx, tx string) {
	path := strings.TrimSpace(d.gardopPath.Text())
	if path == "" {
		path = config.DefaultGardopPath
	}
	if resolved, err := tnc.DiscoverGardop(path, ""); err == nil && resolved != "" {
		path = resolved
	}
	cat := audio.List(audio.ListOptions{Modem: audio.ModemGardop, Binary: path})
	d.gardopCapture = cat.Capture
	d.gardopPlayback = cat.Playback
	fillAudioCombo(d.gardopRX, cat.Capture, rx)
	fillAudioCombo(d.gardopTX, cat.Playback, tx)
}

func (d *settingsDialog) reloadIonLinkAudio(rx, tx string) {
	path := strings.TrimSpace(d.ionPath.Text())
	if path == "" {
		path = config.DefaultIonLinkPath
	}
	cat := audio.List(audio.ListOptions{Modem: audio.ModemIonLink, Binary: path})
	d.ionCapture = cat.Capture
	d.ionPlayback = cat.Playback
	fillAudioCombo(d.ionRX, cat.Capture, rx)
	fillAudioCombo(d.ionTX, cat.Playback, tx)
}

func fillAudioCombo(box *qt.QComboBox, devices []audio.Device, saved string) {
	if box == nil {
		return
	}
	choices := audio.Choices(devices, saved)
	selected := audio.SelectedChoice(devices, saved)
	box.Clear()
	for _, choice := range choices {
		box.AddItem(choice.Label)
	}
	if selected == "" {
		box.SetCurrentIndex(0)
		return
	}
	if idx := box.FindText(selected); idx >= 0 {
		box.SetCurrentIndex(idx)
		return
	}
	box.SetEditText(selected)
}

func comboText(box *qt.QComboBox) string {
	if box == nil {
		return ""
	}
	if box.IsEditable() {
		if edit := box.LineEdit(); edit != nil {
			return edit.Text()
		}
	}
	return box.CurrentText()
}

func parseRigModelID(text string) int {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0
	}
	fields := strings.Fields(text)
	if id, err := strconv.Atoi(fields[0]); err == nil && id > 0 {
		return id
	}
	id, _ := strconv.Atoi(text)
	if id > 0 {
		return id
	}
	return 0
}

func rigModeLabel(mode string) string {
	switch mode {
	case config.RigModeHamlibManaged:
		return rigModeManagedLabel
	case config.RigModeRigctld:
		return rigModeExternalLabel
	case config.RigModeXMLRPC:
		return rigModeXMLRPCLabel
	default:
		return rigModeNoneLabel
	}
}

func rigModeFromLabel(label string) string {
	switch label {
	case rigModeManagedLabel:
		return config.RigModeHamlibManaged
	case rigModeExternalLabel:
		return config.RigModeRigctld
	case rigModeXMLRPCLabel:
		return config.RigModeXMLRPC
	default:
		return config.RigModeNone
	}
}

func propEngineFromLabel(label string) string {
	if strings.Contains(strings.ToLower(label), "voacap") {
		return config.PropEngineVOACAP
	}
	return config.PropEngineBuiltin
}
