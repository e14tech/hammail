package ui

import (
	"testing"

	"github.com/e14tech/hammail/internal/prop"
	"github.com/e14tech/hammail/internal/rmslist"
)

func TestSortGatewayRowsByRealValues(t *testing.T) {
	rows := []gatewayRow{
		{Channel: rmslist.Channel{Callsign: "K2BBB", DialHz: 14100000, Band: "20m", Mode: "ARDOP", Bandwidth: "500MAX", Grid: "FN20", DistanceKm: 800, BearingDeg: 40, HasDistance: true}, Prop: prop.Result{Reliability: 40}, HasProp: true},
		{Channel: rmslist.Channel{Callsign: "K1AAA", DialHz: 7100000, Band: "40m", Mode: "ARDOP", Bandwidth: "2000MAX", Grid: "EM12", DistanceKm: 200, BearingDeg: 10, HasDistance: true}, Prop: prop.Result{Reliability: 80}, HasProp: true},
		{Channel: rmslist.Channel{Callsign: "K3CCC", DialHz: 7070000, Band: "40m", Mode: "ARDOP", Bandwidth: "500MAX", Grid: "FM18"}},
	}

	sorted := append([]gatewayRow(nil), rows...)
	sortGatewayRows(sorted, colCallsign, false)
	if sorted[0].Callsign != "K1AAA" || sorted[2].Callsign != "K3CCC" {
		t.Fatalf("callsign order = %s %s %s", sorted[0].Callsign, sorted[1].Callsign, sorted[2].Callsign)
	}

	sorted = append([]gatewayRow(nil), rows...)
	sortGatewayRows(sorted, colDial, false)
	if sorted[0].DialHz != 7070000 || sorted[2].DialHz != 14100000 {
		t.Fatalf("dial order = %d %d %d", sorted[0].DialHz, sorted[1].DialHz, sorted[2].DialHz)
	}

	sorted = append([]gatewayRow(nil), rows...)
	sortGatewayRows(sorted, colBand, false)
	if sorted[0].Band != "40m" || sorted[2].Band != "20m" {
		t.Fatalf("band order = %s %s %s", sorted[0].Band, sorted[1].Band, sorted[2].Band)
	}

	sorted = append([]gatewayRow(nil), rows...)
	sortGatewayRows(sorted, colMode, false)
	if sorted[0].Bandwidth != "500MAX" || sorted[2].Bandwidth != "2000MAX" {
		t.Fatalf("mode/bw order = %s %s %s", sorted[0].Bandwidth, sorted[1].Bandwidth, sorted[2].Bandwidth)
	}

	sorted = append([]gatewayRow(nil), rows...)
	sortGatewayRows(sorted, colDistance, false)
	if !sorted[0].HasDistance || sorted[0].DistanceKm != 200 || sorted[2].HasDistance {
		t.Fatalf("distance order missing-last failed: %+v", sorted)
	}

	sorted = append([]gatewayRow(nil), rows...)
	sortGatewayRows(sorted, colDistance, true)
	if !sorted[0].HasDistance || sorted[0].DistanceKm != 800 || sorted[2].HasDistance {
		t.Fatalf("distance reverse still keeps missing last: %+v", sorted)
	}

	sorted = append([]gatewayRow(nil), rows...)
	sortGatewayRows(sorted, colReliab, true)
	if sorted[0].Prop.Reliability != 80 || sorted[1].Prop.Reliability != 40 || sorted[2].HasProp {
		t.Fatalf("reliability high first = %+v", sorted)
	}

	sorted = append([]gatewayRow(nil), rows...)
	sortGatewayRows(sorted, colQuality, true)
	if sorted[0].Prop.Reliability != 80 || sorted[1].Prop.Reliability != 40 || sorted[2].HasProp {
		t.Fatalf("path quality should follow reliability: %+v", sorted)
	}

	tie := []gatewayRow{
		{Channel: rmslist.Channel{Callsign: "K2BBB", DialHz: 7100000, Band: "40m"}, Prop: prop.Result{Reliability: 50}, HasProp: true},
		{Channel: rmslist.Channel{Callsign: "K1AAA", DialHz: 7070000, Band: "40m"}, Prop: prop.Result{Reliability: 50}, HasProp: true},
		{Channel: rmslist.Channel{Callsign: "K1AAA", DialHz: 7100000, Band: "40m"}, Prop: prop.Result{Reliability: 50}, HasProp: true},
	}
	sortGatewayRows(tie, colReliab, true)
	if tie[0].Callsign != "K1AAA" || tie[0].DialHz != 7070000 || tie[1].DialHz != 7100000 || tie[2].Callsign != "K2BBB" {
		t.Fatalf("tie break = %+v", tie)
	}
}

func TestDefaultSortDescending(t *testing.T) {
	if !defaultSortDescending(colReliab) || !defaultSortDescending(colQuality) {
		t.Fatal("reliability and path quality start highest first")
	}
	if defaultSortDescending(colCallsign) || defaultSortDescending(colDistance) {
		t.Fatal("other columns start lowest first")
	}
}

func TestFitConnectWindowSize(t *testing.T) {
	w, h := fitConnectWindowSize(0, 0, 1280, 800)
	if w > 1280 || h > 800 {
		t.Fatalf("default size %dx%d exceeds 1280x800", w, h)
	}
	w, h = fitConnectWindowSize(1400, 900, 1280, 800)
	if w > 1280 || h > 800 {
		t.Fatalf("saved size that no longer fits = %dx%d", w, h)
	}
	w, h = fitConnectWindowSize(1000, 700, 1280, 800)
	if w != 1000 || h != 700 {
		t.Fatalf("saved size that still fits = %dx%d", w, h)
	}
}

func TestBandFilterIsAll(t *testing.T) {
	if !bandFilterIsAll("All bands") || !bandFilterIsAll("All") || !bandFilterIsAll("") {
		t.Fatal("all-bands labels should mean no band filter")
	}
	if bandFilterIsAll("40m") {
		t.Fatal("40m is a real band filter")
	}
}
