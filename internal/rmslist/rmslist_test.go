package rmslist

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestGridToPointCenters(t *testing.T) {
	p, err := GridToPoint("EM12")
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(p.Lat-32.5) > 0.01 || math.Abs(p.Lon-(-97.0)) > 0.01 {
		t.Fatalf("EM12 center = %+v, want lat 32.5 lon -97", p)
	}

	p, err = GridToPoint("JO65")
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(p.Lat-55.5) > 0.01 || math.Abs(p.Lon-13.0) > 0.01 {
		t.Fatalf("JO65 center = %+v, want lat 55.5 lon 13", p)
	}

	if _, err := GridToPoint("ZZ99"); err == nil {
		t.Fatal("expected invalid grid error")
	}
}

func TestDistanceAndBearing(t *testing.T) {
	a, err := GridToPoint("EM12")
	if err != nil {
		t.Fatal(err)
	}
	b, err := GridToPoint("FN31")
	if err != nil {
		t.Fatal(err)
	}
	km := DistanceKm(a, b)
	if km < 2200 || km > 2500 {
		t.Fatalf("EM12-FN31 distance = %.1f km, want roughly 2340 km", km)
	}
	mi := DistanceMi(a, b)
	if math.Abs(mi-km*0.621371) > 0.01 {
		t.Fatalf("miles conversion mismatch: %.2f vs %.2f", mi, km*0.621371)
	}
	brg := BearingDeg(a, b)
	if brg < 40 || brg > 80 {
		t.Fatalf("EM12 to FN31 bearing = %.1f, want northeast", brg)
	}
	if DistanceKm(a, a) != 0 {
		t.Fatal("distance to self should be 0")
	}
}

func TestParseListing(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "ardop-listing.txt"))
	if err != nil {
		t.Fatal(err)
	}
	channels, err := ParseListing(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(channels) != 7 {
		t.Fatalf("channels = %d, want 7", len(channels))
	}
	var k4 *Channel
	for i := range channels {
		if channels[i].Callsign == "K4HVF" && channels[i].Band == "40m" {
			k4 = &channels[i]
			break
		}
	}
	if k4 == nil {
		t.Fatal("missing K4HVF 40m channel")
	}
	if k4.Grid != "EM63IS" {
		t.Errorf("grid = %q", k4.Grid)
	}
	if k4.CenterHz != 7101400 {
		t.Errorf("center = %d, want 7101400", k4.CenterHz)
	}
	if k4.DialHz != 7099900 {
		t.Errorf("dial = %d, want 7099900", k4.DialHz)
	}

	var vhf *Channel
	for i := range channels {
		if channels[i].Callsign == "K4HVF" && channels[i].Band == "2m" {
			vhf = &channels[i]
		}
	}
	if vhf == nil {
		t.Fatal("missing K4HVF 2m channel")
	}
	if vhf.DialHz != vhf.CenterHz {
		t.Errorf("VHF dial should equal channel frequency, got dial %d center %d", vhf.DialHz, vhf.CenterHz)
	}

	var mhz *Channel
	for i := range channels {
		if channels[i].Callsign == "W1AW" && channels[i].CenterHz == 3600000 {
			mhz = &channels[i]
		}
	}
	if mhz == nil {
		t.Fatal("expected 3.6 MHz listing value to parse as 3600 kHz")
	}
}

func TestParseJSON(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "gateway-status.json"))
	if err != nil {
		t.Fatal(err)
	}
	channels, err := ParseJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(channels) != 2 {
		t.Fatalf("ARDOP channels = %d, want 2 (VARA skipped)", len(channels))
	}
	if channels[0].Bandwidth != "2000MAX" {
		t.Errorf("bandwidth = %q", channels[0].Bandwidth)
	}
	if channels[0].DialHz != 7101400 {
		t.Errorf("dial = %d, want 7101400", channels[0].DialHz)
	}
}

func TestFilterSortAndCache(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "ardop-listing.txt"))
	if err != nil {
		t.Fatal(err)
	}
	channels, err := ParseListing(data)
	if err != nil {
		t.Fatal(err)
	}
	channels = WithDistance(channels, "EM12")
	filtered := Filter(channels, "K4HVF", "40m")
	if len(filtered) != 1 || filtered[0].Callsign != "K4HVF" {
		t.Fatalf("filter = %+v", filtered)
	}
	if got := Filter(channels, "", "All bands"); len(got) != len(channels) {
		t.Fatalf("All bands filter kept %d, want %d", len(got), len(channels))
	}
	if bands := Bands(channels); len(bands) == 0 || bands[0] != "All bands" {
		t.Fatalf("Bands = %v, want All bands first", bands)
	}
	SortByDistance(channels)
	if !channels[0].HasDistance {
		t.Fatal("expected distances from EM12")
	}
	for i := 1; i < len(channels); i++ {
		if channels[i-1].HasDistance && channels[i].HasDistance && channels[i-1].DistanceKm > channels[i].DistanceKm {
			t.Fatalf("not sorted by distance: %.1f then %.1f", channels[i-1].DistanceKm, channels[i].DistanceKm)
		}
	}

	dir := t.TempDir()
	client := NewClient(filepath.Join(dir, "rmslist.json"))
	if err := client.WriteCache(Cache{Source: "listing", Channels: channels}); err != nil {
		t.Fatal(err)
	}
	got, err := client.ReadCache()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Channels) != len(channels) {
		t.Fatalf("cached %d, want %d", len(got.Channels), len(channels))
	}
}

func TestFetchListingAndOfflineFallback(t *testing.T) {
	listing, err := os.ReadFile(filepath.Join("testdata", "ardop-listing.txt"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(listing)
	}))
	defer srv.Close()

	dir := t.TempDir()
	client := NewClient(filepath.Join(dir, "cache", "rmslist.json"))
	client.ListingURL = srv.URL
	client.HTTP = srv.Client()

	channels, err := client.Load(context.Background(), true)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(channels) == 0 {
		t.Fatal("expected channels from listing server")
	}

	srv.Close()
	cached, err := client.Load(context.Background(), true)
	if err != nil {
		t.Fatalf("offline fallback: %v", err)
	}
	if len(cached) != len(channels) {
		t.Fatalf("fallback channels = %d, want %d", len(cached), len(channels))
	}
}

func TestFetchJSONWithKey(t *testing.T) {
	payload, err := os.ReadFile(filepath.Join("testdata", "gateway-status.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("ParseForm: %v", err)
		}
		if r.Form.Get("key") != "test-key" {
			http.Error(w, "missing key", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(payload)
	}))
	defer srv.Close()

	client := NewClient(filepath.Join(t.TempDir(), "rmslist.json"))
	client.StatusURL = srv.URL
	client.APIKey = "test-key"
	client.HTTP = srv.Client()
	channels, source, err := client.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if source != "json" {
		t.Fatalf("source = %q", source)
	}
	if len(channels) != 2 {
		t.Fatalf("channels = %d", len(channels))
	}
}

func TestDialHzAndBand(t *testing.T) {
	if got := DialHz(7101500); got != 7100000 {
		t.Errorf("HF dial = %d", got)
	}
	if got := DialHz(145000000); got != 145000000 {
		t.Errorf("VHF dial = %d", got)
	}
	if BandName(7101500) != "40m" {
		t.Errorf("band = %q", BandName(7101500))
	}
	if BandName(145000000) != "2m" {
		t.Errorf("band = %q", BandName(145000000))
	}
}
