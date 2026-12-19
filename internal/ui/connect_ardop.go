package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/mainthread"

	"github.com/e14tech/hammail/internal/config"
	"github.com/e14tech/hammail/internal/rmslist"
)

type ardopConnectDialog struct {
	dialog  *qt.QDialog
	search  *qt.QLineEdit
	band    *qt.QComboBox
	refresh *qt.QPushButton
	status  *qt.QLabel
	table   *qt.QTableWidget
	call    *qt.QLineEdit
	freq    *qt.QLineEdit
	connect *qt.QPushButton

	cfg      config.Config
	channels []rmslist.Channel
	visible  []rmslist.Channel
}

type ardopTarget struct {
	Callsign string
	DialKHz  float64
}

func newARDOPConnectDialog(parent *qt.QWidget, cfg config.Config) *ardopConnectDialog {
	d := &ardopConnectDialog{
		dialog: qt.NewQDialog(parent),
		cfg:    cfg,
	}
	d.dialog.SetWindowTitle("Connect (ARDOP)")
	d.dialog.Resize(860, 560)

	layout := qt.NewQVBoxLayout(d.dialog.QWidget)
	d.dialog.SetLayout(layout.QLayout)

	filterRow := qt.NewQHBoxLayout2()
	layout.AddLayout(filterRow.QLayout)
	d.search = qt.NewQLineEdit3("")
	d.search.SetPlaceholderText("Search callsign, grid, band, or frequency")
	d.band = qt.NewQComboBox2()
	d.band.AddItem("All")
	d.refresh = qt.NewQPushButton3("Refresh List")
	filterRow.AddWidget(d.search.QWidget)
	filterRow.AddWidget(d.band.QWidget)
	filterRow.AddWidget(d.refresh.QWidget)

	d.status = qt.NewQLabel5("Loading RMS gateway list...", d.dialog.QWidget)
	d.status.SetWordWrap(true)
	layout.AddWidget(d.status.QWidget)

	d.table = qt.NewQTableWidget(d.dialog.QWidget)
	d.table.SetColumnCount(7)
	d.table.SetHorizontalHeaderLabels([]string{"Callsign", "Dial Freq", "Band", "Mode/BW", "Grid", "Distance", "Bearing"})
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
	form.AddRow3("Target Callsign", d.call.QWidget)
	form.AddRow3("Dial Frequency (kHz)", d.freq.QWidget)

	btnRow := qt.NewQHBoxLayout2()
	layout.AddLayout(btnRow.QLayout)
	cancel := qt.NewQPushButton3("Cancel")
	d.connect = qt.NewQPushButton3("Connect")
	d.connect.SetDefault(true)
	btnRow.AddStretch()
	btnRow.AddWidget(cancel.QWidget)
	btnRow.AddWidget(d.connect.QWidget)

	d.search.OnTextChanged(func(string) { d.applyFilter() })
	d.band.OnCurrentTextChanged(func(string) { d.applyFilter() })
	d.refresh.OnClicked(func() { d.loadList(true) })
	d.table.OnCurrentCellChanged(func(row, _, _, _ int) { d.fillFromRow(row) })
	d.table.OnCellDoubleClicked(func(row, _ int) {
		d.fillFromRow(row)
		d.dialog.Accept()
	})
	cancel.OnClicked(func() { d.dialog.Reject() })
	d.connect.OnClicked(func() {
		if _, err := d.target(); err != nil {
			qt.QMessageBox_Warning(d.dialog.QWidget, "Connect (ARDOP)", err.Error())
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
	return ardopTarget{Callsign: call, DialKHz: dial}, nil
}

func (d *ardopConnectDialog) loadList(force bool) {
	d.refresh.SetEnabled(false)
	d.status.SetText("Loading RMS gateway list...")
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
		mainthread.Start(func() {
			d.refresh.SetEnabled(true)
			if loadErr != nil {
				d.channels = nil
				d.applyFilter()
				d.status.SetText("RMS list unavailable (" + loadErr.Error() + "). Enter a callsign and dial frequency manually.")
				return
			}
			d.channels = rmslist.WithDistance(channels, cfg.GridSquare)
			rmslist.SortByDistance(d.channels)
			d.reloadBands()
			d.applyFilter()
			src := "cache or network"
			if force {
				src = "refreshed list"
			}
			msg := fmt.Sprintf("%d ARDOP channel(s) from %s", len(d.channels), src)
			if cfg.GridSquare == "" {
				msg += ". Set a grid square in Settings to sort by distance."
			}
			d.status.SetText(msg)
		})
	}()
}

func (d *ardopConnectDialog) reloadBands() {
	current := d.band.CurrentText()
	d.band.Clear()
	for _, band := range rmslist.Bands(d.channels) {
		d.band.AddItem(band)
	}
	if current != "" {
		d.band.SetCurrentText(current)
	}
}

func (d *ardopConnectDialog) applyFilter() {
	d.visible = rmslist.Filter(d.channels, d.search.Text(), d.band.CurrentText())
	d.table.SetSortingEnabled(false)
	d.table.SetRowCount(len(d.visible))
	for i, ch := range d.visible {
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
		values := []string{
			ch.Callsign,
			fmt.Sprintf("%.1f", float64(ch.DialHz)/1000),
			ch.Band,
			mode,
			ch.Grid,
			dist,
			bearing,
		}
		for col, text := range values {
			item := qt.NewQTableWidgetItem2(text)
			if col == 0 {
				item.SetData(int(qt.UserRole), qt.NewQVariant11(strconv.Itoa(i)))
			}
			d.table.SetItem(i, col, item)
		}
	}
	d.table.SetSortingEnabled(true)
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
