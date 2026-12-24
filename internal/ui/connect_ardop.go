package ui

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"

	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/prop"
	"github.com/e14tech/hammail/internal/rmslist"
	"github.com/e14tech/hammail/internal/telemetry"
)

const (
	colCallsign = 0
	colDial     = 1
	colBand     = 2
	colMode     = 3
	colGrid     = 4
	colDistance = 5
	colBearing  = 6
	colReliab   = 7
	colQuality  = 8
)

type ardopConnectDialog struct {
	dialog    *qt.QDialog
	transport *qt.QComboBox
	search    *qt.QLineEdit
	band      *qt.QComboBox
	sortBy    *qt.QComboBox
	refresh   *qt.QPushButton
	status    *qt.QLabel
	solar     *qt.QLabel
	table     *qt.QTableWidget
	call      *qt.QLineEdit
	freq      *qt.QLineEdit
	bandwidth *qt.QComboBox
	connect   *qt.QPushButton

	monitorBox    *qt.QWidget
	monitorToggle *qt.QCheckBox
	monitorPop    *qt.QPushButton
	monitor       *tncMonitorPanel
	onPopOut      func()

	cfg      config.Config
	channels []gatewayRow
	visible  []gatewayRow
	solarNow prop.Conditions
}

type gatewayRow struct {
	rmslist.Channel
	Prop    prop.Result
	HasProp bool
}

type ardopTarget struct {
	Callsign  string
	DialKHz   float64
	Transport string
	Bandwidth string
}

const (
	transportLabelARDOP   = "gardop (ARDOP)"
	transportLabelIonLink = "IonLink"
)

func newARDOPConnectDialog(parent *qt.QWidget, cfg config.Config, transport string) *ardopConnectDialog {
	d := &ardopConnectDialog{
		dialog: qt.NewQDialog(parent),
		cfg:    cfg,
	}
	d.dialog.SetWindowTitle("Connect")
	d.dialog.Resize(1080, 860)

	layout := qt.NewQVBoxLayout(d.dialog.QWidget)
	d.dialog.SetLayout(layout.QLayout)

	transportRow := qt.NewQHBoxLayout2()
	layout.AddLayout(transportRow.QLayout)
	transportLabel := qt.NewQLabel5("Transport", d.dialog.QWidget)
	d.transport = qt.NewQComboBox2()
	d.transport.AddItems([]string{transportLabelARDOP, transportLabelIonLink})
	d.transport.SetCurrentText(transportLabelFor(transport, cfg))
	d.monitorToggle = qt.NewQCheckBox3("TNC Monitor")
	d.monitorToggle.SetChecked(true)
	d.monitorPop = qt.NewQPushButton3("Pop Out")
	transportRow.AddWidget(transportLabel.QWidget)
	transportRow.AddWidget(d.transport.QWidget)
	transportRow.AddStretch()
	transportRow.AddWidget(d.monitorToggle.QWidget)
	transportRow.AddWidget(d.monitorPop.QWidget)

	filterRow := qt.NewQHBoxLayout2()
	layout.AddLayout(filterRow.QLayout)
	d.search = qt.NewQLineEdit3("")
	d.search.SetPlaceholderText("Search callsign, grid, band, or frequency")
	d.band = qt.NewQComboBox2()
	d.band.AddItem("All")
	d.sortBy = qt.NewQComboBox2()
	d.sortBy.AddItems([]string{"Reliability", "Distance", "Frequency", "Callsign"})
	d.refresh = qt.NewQPushButton3("Refresh List & Solar")
	filterRow.AddWidget(d.search.QWidget)
	filterRow.AddWidget(d.band.QWidget)
	filterRow.AddWidget(d.sortBy.QWidget)
	filterRow.AddWidget(d.refresh.QWidget)

	d.solar = qt.NewQLabel5("Solar: loading NOAA SFI...", d.dialog.QWidget)
	d.solar.SetWordWrap(true)
	layout.AddWidget(d.solar.QWidget)

	d.status = qt.NewQLabel5("Loading RMS gateway list...", d.dialog.QWidget)
	d.status.SetWordWrap(true)
	layout.AddWidget(d.status.QWidget)

	d.table = qt.NewQTableWidget(d.dialog.QWidget)
	d.table.SetColumnCount(9)
	d.table.SetHorizontalHeaderLabels([]string{
		"Callsign", "Dial Freq", "Band", "Mode/BW", "Grid", "Distance", "Bearing", "Reliability %", "Path Quality",
	})
	d.table.SetSelectionBehavior(qt.QAbstractItemView__SelectRows)
	d.table.SetSelectionMode(qt.QAbstractItemView__SingleSelection)
	d.table.SetEditTriggers(qt.QAbstractItemView__NoEditTriggers)
	d.table.SetSortingEnabled(true)
	d.table.SetAlternatingRowColors(true)
	d.table.VerticalHeader().SetVisible(false)
	d.table.HorizontalHeader().SetStretchLastSection(true)
	layout.AddWidget(d.table.QWidget)

	form := qt.NewQFormLayout2()
	layout.AddLayout(form.QLayout)
	d.call = qt.NewQLineEdit3("")
	d.freq = qt.NewQLineEdit3("")
	d.freq.SetPlaceholderText("Dial frequency in kHz")
	d.bandwidth = qt.NewQComboBox2()
	form.AddRow3("Target Callsign", d.call.QWidget)
	form.AddRow3("Dial Frequency (kHz)", d.freq.QWidget)
	form.AddRow3("Bandwidth", d.bandwidth.QWidget)
	d.reloadBandwidthChoices()

	d.monitorBox = qt.NewQWidget(d.dialog.QWidget)
	monitorLayout := qt.NewQVBoxLayout(d.monitorBox)
	d.monitorBox.SetLayout(monitorLayout.QLayout)
	monitorTitle := qt.NewQLabel5("TNC Monitor", d.monitorBox)
	monitorTitle.SetStyleSheet("font-weight:600;")
	monitorLayout.AddWidget(monitorTitle.QWidget)
	d.monitor = newTNCMonitorPanel(d.monitorBox)
	monitorLayout.AddWidget(d.monitor.root)
	layout.AddWidget(d.monitorBox)

	btnRow := qt.NewQHBoxLayout2()
	layout.AddLayout(btnRow.QLayout)
	cancel := qt.NewQPushButton3("Cancel")
	d.connect = qt.NewQPushButton3("Connect")
	d.connect.SetDefault(true)
	btnRow.AddStretch()
	btnRow.AddWidget(cancel.QWidget)
	btnRow.AddWidget(d.connect.QWidget)

	d.transport.OnCurrentTextChanged(func(string) { d.reloadBandwidthChoices() })
	d.search.OnTextChanged(func(string) { d.applyFilter() })
	d.band.OnCurrentTextChanged(func(string) { d.applyFilter() })
	d.sortBy.OnCurrentTextChanged(func(string) { d.applyFilter() })
	d.refresh.OnClicked(func() { d.loadList(true) })
	d.table.OnCurrentCellChanged(func(row, _, _, _ int) { d.fillFromRow(row) })
	d.table.OnCellDoubleClicked(func(row, _ int) {
		d.fillFromRow(row)
		d.dialog.Accept()
	})
	d.monitorToggle.OnToggled(func(on bool) {
		d.monitorBox.SetVisible(on)
	})
	d.monitorPop.OnClicked(func() {
		if d.onPopOut != nil {
			d.onPopOut()
		}
	})
	cancel.OnClicked(func() { d.dialog.Reject() })
	d.connect.OnClicked(func() {
		if _, err := d.target(); err != nil {
			qt.QMessageBox_Warning(d.dialog.QWidget, "Connect", err.Error())
			return
		}
		d.dialog.Accept()
	})

	d.loadList(false)
	return d
}

func (d *ardopConnectDialog) Exec() int {
	return d.dialog.Exec()
}

func (d *ardopConnectDialog) target() (ardopTarget, error) {
	call := strings.ToUpper(strings.TrimSpace(d.call.Text()))
	if call == "" {
		return ardopTarget{}, fmt.Errorf("enter a target callsign or select a gateway")
	}
	freqText := strings.TrimSpace(d.freq.Text())
	var dial float64
	if freqText != "" {
		v, err := strconv.ParseFloat(freqText, 64)
		if err != nil || v <= 0 {
			return ardopTarget{}, fmt.Errorf("dial frequency must be a positive number in kHz")
		}
		dial = v
	}
	return ardopTarget{
		Callsign:  call,
		DialKHz:   dial,
		Transport: transportFromLabel(d.transport.CurrentText()),
		Bandwidth: strings.TrimSpace(d.bandwidth.CurrentText()),
	}, nil
}

func (d *ardopConnectDialog) reloadBandwidthChoices() {
	if d.bandwidth == nil {
		return
	}
	transport := transportFromLabel(d.transport.CurrentText())
	current := strings.TrimSpace(d.bandwidth.CurrentText())
	d.bandwidth.Clear()
	if transport == config.TransportIonLink {
		d.bandwidth.AddItems(config.IonLinkBandwidths)
		if current == "500" || current == "2300" {
			d.bandwidth.SetCurrentText(current)
			return
		}
		d.bandwidth.SetCurrentText(d.cfg.IonLinkBandwidth)
		return
	}
	d.bandwidth.AddItems(config.ARDOPBandwidths)
	if current != "" {
		for _, bw := range config.ARDOPBandwidths {
			if strings.EqualFold(current, bw) {
				d.bandwidth.SetCurrentText(bw)
				return
			}
		}
	}
	d.bandwidth.SetCurrentText(d.cfg.ARDOPBandwidth)
}

func transportLabelFor(transport string, cfg config.Config) string {
	if transport == config.TransportIonLink {
		return transportLabelIonLink
	}
	return transportLabelARDOP
}

func (d *ardopConnectDialog) applyTelemetry(ev telemetry.Event) {
	if d != nil && d.monitor != nil {
		d.monitor.applyEvent(ev)
	}
}

func transportFromLabel(label string) string {
	if label == transportLabelIonLink {
		return config.TransportIonLink
	}
	return config.TransportARDOP
}

func (d *ardopConnectDialog) loadList(force bool) {
	d.refresh.SetEnabled(false)
	d.status.SetText("Loading RMS gateway list...")
	d.solar.SetText("Solar: loading NOAA SFI...")
	cfg := d.cfg
	go func() {
		cachePath, err := config.RMSCachePath()
		if err != nil {
			mainthread.Start(func() {
				d.refresh.SetEnabled(true)
				d.status.SetText("Could not resolve cache path: " + err.Error())
			})
			return
		}
		client := rmslist.NewClient(cachePath)
		channels, loadErr := client.Load(context.Background(), force)

		solarPath, solarErr := config.SolarCachePath()
		var solar prop.Conditions
		if solarErr != nil {
			solar = prop.DefaultConditions()
		} else {
			solar = prop.NewClient(solarPath).Load(context.Background(), force)
		}

		mainthread.Start(func() {
			d.refresh.SetEnabled(true)
			d.solarNow = solar
			d.solar.SetText("Solar: " + solar.Summary(time.Now().UTC()))
			if loadErr != nil {
				d.channels = nil
				d.applyFilter()
				d.status.SetText("RMS list unavailable (" + loadErr.Error() + "). Enter a callsign and dial frequency manually.")
				return
			}
			d.channels = scoreGateways(channels, cfg, solar)
			d.reloadBands()
			d.applyFilter()
			src := "cache or network"
			if force {
				src = "refreshed list"
			}
			msg := fmt.Sprintf("%d ARDOP channel(s) from %s", len(d.channels), src)
			if cfg.GridSquare == "" {
				msg += ". Set a grid square in Settings to estimate path reliability."
			} else if cfg.PropEngine == config.PropEngineVOACAP && !prop.VoacaplAvailable() {
				msg += ". voacapl is not installed; using the built-in estimator."
			}
			d.status.SetText(msg)
		})
	}()
}

func scoreGateways(channels []rmslist.Channel, cfg config.Config, solar prop.Conditions) []gatewayRow {
	channels = rmslist.WithDistance(channels, cfg.GridSquare)
	rows := make([]gatewayRow, len(channels))
	me, meErr := rmslist.GridToPoint(cfg.GridSquare)
	now := time.Now().UTC()
	engine := cfg.PropEngine
	for i, ch := range channels {
		rows[i] = gatewayRow{Channel: ch}
		if meErr != nil {
			continue
		}
		them, err := rmslist.GridToPoint(ch.Grid)
		if err != nil {
			continue
		}
		rows[i].Prop = prop.Estimate(prop.Request{
			From:   prop.Point{Lat: me.Lat, Lon: me.Lon},
			To:     prop.Point{Lat: them.Lat, Lon: them.Lon},
			Freq:   float64(ch.DialHz),
			When:   now,
			Solar:  solar,
			Engine: engine,
		})
		rows[i].HasProp = true
	}
	return rows
}

func (d *ardopConnectDialog) reloadBands() {
	current := d.band.CurrentText()
	plain := make([]rmslist.Channel, len(d.channels))
	for i, row := range d.channels {
		plain[i] = row.Channel
	}
	d.band.Clear()
	for _, band := range rmslist.Bands(plain) {
		d.band.AddItem(band)
	}
	if current != "" {
		d.band.SetCurrentText(current)
	}
}

func (d *ardopConnectDialog) applyFilter() {
	plain := make([]rmslist.Channel, len(d.channels))
	index := map[string]int{}
	for i, row := range d.channels {
		plain[i] = row.Channel
		index[channelKey(row.Channel)] = i
	}
	filtered := rmslist.Filter(plain, d.search.Text(), d.band.CurrentText())
	d.visible = d.visible[:0]
	for _, ch := range filtered {
		if i, ok := index[channelKey(ch)]; ok {
			d.visible = append(d.visible, d.channels[i])
		}
	}
	d.sortVisible()

	dark := d.dialog.Palette().ColorWithCr(qt.QPalette__Window).Lightness() < 128
	d.table.SetSortingEnabled(false)
	d.table.SetRowCount(len(d.visible))
	for i, row := range d.visible {
		ch := row.Channel
		mode := ch.Mode
		if ch.Bandwidth != "" && !strings.Contains(strings.ToUpper(mode), strings.TrimSuffix(ch.Bandwidth, "MAX")) {
			mode = strings.TrimSpace(mode + " " + ch.Bandwidth)
		}
		dist := ""
		bearing := ""
		if ch.HasDistance {
			dist = fmt.Sprintf("%.0f km / %.0f mi", ch.DistanceKm, ch.DistanceMi)
			bearing = fmt.Sprintf("%.0f°", ch.BearingDeg)
		}
		reliab := "—"
		quality := "—"
		tip := "Set a grid square in Settings to estimate this path."
		if row.HasProp {
			reliab = fmt.Sprintf("%3d%%", row.Prop.Reliability)
			quality = row.Prop.Quality
			tip = fmt.Sprintf("Estimated SNR %.1f dB. %s. MUF %.1f MHz.", row.Prop.EstSNR, row.Prop.Note, row.Prop.MUF)
		}
		values := []string{
			ch.Callsign,
			fmt.Sprintf("%.1f", float64(ch.DialHz)/1000),
			ch.Band,
			mode,
			ch.Grid,
			dist,
			bearing,
			reliab,
			quality,
		}
		for col, text := range values {
			item := qt.NewQTableWidgetItem2(text)
			if col == 0 {
				item.SetData(int(qt.UserRole), qt.NewQVariant11(strconv.Itoa(i)))
			}
			if col == colReliab || col == colQuality {
				item.SetToolTip(tip)
			}
			if col == colQuality && row.HasProp {
				item.SetForeground(qt.NewQBrush3(qualityColor(row.Prop.Quality, dark)))
			}
			d.table.SetItem(i, col, item)
		}
	}
	d.table.SetSortingEnabled(true)
}

func (d *ardopConnectDialog) sortVisible() {
	switch d.sortBy.CurrentText() {
	case "Distance":
		sort.SliceStable(d.visible, func(i, j int) bool {
			a, b := d.visible[i], d.visible[j]
			switch {
			case a.HasDistance && b.HasDistance:
				if a.DistanceKm != b.DistanceKm {
					return a.DistanceKm < b.DistanceKm
				}
			case a.HasDistance != b.HasDistance:
				return a.HasDistance
			}
			return a.Callsign < b.Callsign
		})
	case "Frequency":
		sort.SliceStable(d.visible, func(i, j int) bool {
			if d.visible[i].DialHz != d.visible[j].DialHz {
				return d.visible[i].DialHz < d.visible[j].DialHz
			}
			return d.visible[i].Callsign < d.visible[j].Callsign
		})
	case "Callsign":
		sort.SliceStable(d.visible, func(i, j int) bool {
			if d.visible[i].Callsign != d.visible[j].Callsign {
				return d.visible[i].Callsign < d.visible[j].Callsign
			}
			return d.visible[i].DialHz < d.visible[j].DialHz
		})
	default:
		sort.SliceStable(d.visible, func(i, j int) bool {
			a, b := d.visible[i], d.visible[j]
			switch {
			case a.HasProp && b.HasProp:
				if a.Prop.Reliability != b.Prop.Reliability {
					return a.Prop.Reliability > b.Prop.Reliability
				}
			case a.HasProp != b.HasProp:
				return a.HasProp
			}
			if a.HasDistance && b.HasDistance && a.DistanceKm != b.DistanceKm {
				return a.DistanceKm < b.DistanceKm
			}
			return a.Callsign < b.Callsign
		})
	}
}

func channelKey(ch rmslist.Channel) string {
	return ch.Callsign + "|" + strconv.FormatInt(ch.DialHz, 10) + "|" + ch.Grid
}

func qualityColor(quality string, dark bool) *qt.QColor {
	if dark {
		switch quality {
		case prop.QualityGood:
			return qt.NewQColor3(92, 204, 128)
		case prop.QualityFair:
			return qt.NewQColor3(232, 184, 74)
		default:
			return qt.NewQColor3(240, 112, 112)
		}
	}
	switch quality {
	case prop.QualityGood:
		return qt.NewQColor3(22, 122, 56)
	case prop.QualityFair:
		return qt.NewQColor3(158, 106, 0)
	default:
		return qt.NewQColor3(176, 32, 32)
	}
}

func (d *ardopConnectDialog) fillFromRow(row int) {
	if row < 0 || row >= d.table.RowCount() {
		return
	}
	item := d.table.Item(row, 0)
	if item == nil {
		return
	}
	idx, err := strconv.Atoi(item.Data(int(qt.UserRole)).ToString())
	if err != nil || idx < 0 || idx >= len(d.visible) {
		d.call.SetText(d.table.Item(row, 0).Text())
		if freqItem := d.table.Item(row, 1); freqItem != nil {
			d.freq.SetText(freqItem.Text())
		}
		return
	}
	ch := d.visible[idx]
	d.call.SetText(ch.Callsign)
	d.freq.SetText(fmt.Sprintf("%.1f", float64(ch.DialHz)/1000))
}
