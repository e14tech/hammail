package ui

import (
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/e14tech/hammail/internal/rmslist"
)

const (
	sortCustomLabel = "Custom"
	bandAllLabel    = "All bands"
)

var sortDropdownColumns = map[string]int{
	"Reliability": colReliab,
	"Distance":    colDistance,
	"Frequency":   colDial,
	"Callsign":    colCallsign,
}

func sortDropdownLabel(col int) string {
	switch col {
	case colReliab:
		return "Reliability"
	case colDistance:
		return "Distance"
	case colDial:
		return "Frequency"
	case colCallsign:
		return "Callsign"
	default:
		return sortCustomLabel
	}
}

func defaultSortDescending(col int) bool {
	return col == colReliab || col == colQuality
}

func sortGatewayRows(rows []gatewayRow, col int, desc bool) {
	sort.SliceStable(rows, func(i, j int) bool {
		return gatewayLess(rows[i], rows[j], col, desc)
	})
}

func gatewayLess(a, b gatewayRow, col int, desc bool) bool {
	aMiss := gatewayMissing(a, col)
	bMiss := gatewayMissing(b, col)
	if aMiss != bMiss {
		return !aMiss
	}
	cmp := 0
	if !aMiss {
		cmp = compareGatewayColumn(a, b, col)
	}
	if desc {
		cmp = -cmp
	}
	if cmp != 0 {
		return cmp < 0
	}
	if a.Callsign != b.Callsign {
		return a.Callsign < b.Callsign
	}
	return a.DialHz < b.DialHz
}

func gatewayMissing(row gatewayRow, col int) bool {
	switch col {
	case colDistance, colBearing:
		return !row.HasDistance
	case colReliab, colQuality:
		return !row.HasProp
	default:
		return false
	}
}

func compareGatewayColumn(a, b gatewayRow, col int) int {
	switch col {
	case colCallsign:
		return strings.Compare(a.Callsign, b.Callsign)
	case colDial:
		return compareInt64(a.DialHz, b.DialHz)
	case colBand:
		return compareInt(rmslist.BandOrder(a.Band), rmslist.BandOrder(b.Band))
	case colMode:
		if c := strings.Compare(modeName(a), modeName(b)); c != 0 {
			return c
		}
		return compareInt(bandwidthNumber(a), bandwidthNumber(b))
	case colGrid:
		return strings.Compare(a.Grid, b.Grid)
	case colDistance:
		return compareFloat(a.DistanceKm, b.DistanceKm)
	case colBearing:
		return compareFloat(a.BearingDeg, b.BearingDeg)
	case colReliab, colQuality:
		return compareInt(a.Prop.Reliability, b.Prop.Reliability)
	default:
		return 0
	}
}

func modeName(row gatewayRow) string {
	return strings.ToUpper(strings.TrimSpace(row.Mode))
}

func bandwidthNumber(row gatewayRow) int {
	if n := firstInt(row.Bandwidth); n > 0 {
		return n
	}
	fields := strings.Fields(row.Mode)
	if len(fields) >= 2 {
		if n := firstInt(fields[1]); n > 0 {
			return n
		}
	}
	return firstInt(row.Mode)
}

func firstInt(s string) int {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
			continue
		}
		if b.Len() > 0 {
			break
		}
	}
	if b.Len() == 0 {
		return 0
	}
	n, _ := strconv.Atoi(b.String())
	return n
}

func compareInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func fitConnectWindowSize(savedW, savedH, availW, availH int) (int, int) {
	const (
		defaultW = 1180
		defaultH = 740
	)
	w, h := defaultW, defaultH
	if savedW > 0 && savedH > 0 && (availW <= 0 || savedW <= availW) && (availH <= 0 || savedH <= availH) {
		w, h = savedW, savedH
	}
	if availW > 0 && w > availW {
		w = availW
	}
	if availH > 0 && h > availH {
		h = availH
	}
	if w < 1 {
		w = defaultW
	}
	if h < 1 {
		h = defaultH
	}
	return w, h
}

func bandFilterIsAll(band string) bool {
	band = strings.TrimSpace(band)
	return band == "" || band == "All" || band == bandAllLabel
}
