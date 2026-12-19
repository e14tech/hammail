package prop

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testSolar() Conditions {
	return Conditions{SFI: 120, SSN: SSNFromSFI(120), Kp: 2, HasKp: true, Source: "test"}
}

func noonUTC(lat, lon float64) time.Time {
	// Pick 18:00 UTC on the June solstice so mid-latitudes are in daylight,
	// then shift hours so local solar noon is near the path midpoint.
	_ = lat
	hour := 12.0 - lon/15.0
	for hour < 0 {
		hour += 24
	}
	for hour >= 24 {
		hour -= 24
	}
	h := int(hour)
	m := int((hour - float64(h)) * 60)
	return time.Date(2026, 6, 21, h, m, 0, 0, time.UTC)
}

func nightUTC(lon float64) time.Time {
	hour := 1.0 - lon/15.0
	for hour < 0 {
		hour += 24
	}
	for hour >= 24 {
		hour -= 24
	}
	h := int(hour)
	m := int((hour - float64(h)) * 60)
	return time.Date(2026, 6, 21, h, m, 0, 0, time.UTC)
}

func pathAt(distKm float64) (Point, Point) {
	from := Point{Lat: 35.0, Lon: -97.0}
	to := PointAlong(from, Point{Lat: 35.0, Lon: -80.0}, distKm)
	return from, to
}

func TestQualityTierThresholds(t *testing.T) {
	cases := []struct {
		rel  int
		want string
	}{
		{100, QualityGood},
		{60, QualityGood},
		{59, QualityFair},
		{30, QualityFair},
		{29, QualityPoor},
		{0, QualityPoor},
	}
	for _, tc := range cases {
		if got := QualityFor(tc.rel); got != tc.want {
			t.Errorf("QualityFor(%d) = %q, want %q", tc.rel, got, tc.want)
		}
	}
}

func TestSSNFromSFI(t *testing.T) {
	if got := SSNFromSFI(63.7); got != 0 {
		t.Fatalf("SSN at SFI 63.7 = %v, want 0", got)
	}
	if got := SSNFromSFI(50); got != 0 {
		t.Fatalf("SSN below floor = %v, want 0", got)
	}
	got := SSNFromSFI(120)
	want := (120 - 63.7) / 0.727
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("SSN = %v, want %v", got, want)
	}
}

func TestDaytime20mHighReliabilityAt1500km(t *testing.T) {
	from, to := pathAt(1500)
	when := noonUTC(35, -97)
	got := EstimateBuiltin(Request{From: from, To: to, Freq: 14.1e6, When: when, Solar: testSolar()})
	if got.Reliability < 70 || got.Reliability > 95 {
		t.Fatalf("20m noon 1500 km reliability = %d (%s, SNR %.1f, MUF %.1f, note %q), want ~70-95",
			got.Reliability, got.Quality, got.EstSNR, got.MUF, got.Note)
	}
	if got.Quality != QualityGood {
		t.Fatalf("quality = %q, want Good", got.Quality)
	}
}

func TestShortRange20mSkipZone(t *testing.T) {
	from, to := pathAt(250)
	when := noonUTC(35, -97)
	got := EstimateBuiltin(Request{From: from, To: to, Freq: 14.1e6, When: when, Solar: testSolar()})
	if got.Reliability >= 30 {
		t.Fatalf("20m 250 km reliability = %d (%s, SNR %.1f, MUF %.1f, note %q), want skip-zone low score",
			got.Reliability, got.Quality, got.EstSNR, got.MUF, got.Note)
	}
	if got.Note != "Skip zone" && got.Quality != QualityPoor {
		t.Fatalf("expected skip zone / Poor, got note %q quality %q", got.Note, got.Quality)
	}
}

func Test80mNoonLowThenNightRecovery(t *testing.T) {
	from, to := pathAt(1500)
	noon := EstimateBuiltin(Request{From: from, To: to, Freq: 3.58e6, When: noonUTC(35, -97), Solar: testSolar()})
	night := EstimateBuiltin(Request{From: from, To: to, Freq: 3.58e6, When: nightUTC(-97), Solar: testSolar()})
	if noon.Reliability >= 30 {
		t.Fatalf("80m noon reliability = %d (%s, SNR %.1f, note %q), want low daytime score",
			noon.Reliability, noon.Quality, noon.EstSNR, noon.Note)
	}
	if night.Reliability < noon.Reliability+25 {
		t.Fatalf("80m night reliability = %d (SNR %.1f), noon = %d (SNR %.1f); want a significant jump after sunset",
			night.Reliability, night.EstSNR, noon.Reliability, noon.EstSNR)
	}
}

func TestDaytime20mBeats80m(t *testing.T) {
	from, to := pathAt(1500)
	when := noonUTC(35, -97)
	hi := EstimateBuiltin(Request{From: from, To: to, Freq: 14.1e6, When: when, Solar: testSolar()})
	lo := EstimateBuiltin(Request{From: from, To: to, Freq: 3.58e6, When: when, Solar: testSolar()})
	if hi.Reliability <= lo.Reliability {
		t.Fatalf("daytime 20m %d should beat 80m %d", hi.Reliability, lo.Reliability)
	}
}

func TestNighttime80mBeats15m(t *testing.T) {
	from, to := pathAt(1500)
	when := nightUTC(-97)
	lo := EstimateBuiltin(Request{From: from, To: to, Freq: 3.58e6, When: when, Solar: testSolar()})
	hi := EstimateBuiltin(Request{From: from, To: to, Freq: 21.07e6, When: when, Solar: testSolar()})
	if lo.Reliability <= hi.Reliability {
		t.Fatalf("night 80m %d (%s) should beat 15m %d (%s, MUF %.1f)",
			lo.Reliability, lo.Note, hi.Reliability, hi.Note, hi.MUF)
	}
}

func TestParseFluxJSONFormats(t *testing.T) {
	series, err := os.ReadFile(filepath.Join("testdata", "f107_cm_flux.json"))
	if err != nil {
		t.Fatal(err)
	}
	sfi, at, err := ParseFluxJSON(series)
	if err != nil {
		t.Fatal(err)
	}
	if sfi != 86 {
		t.Fatalf("series SFI = %v, want 86", sfi)
	}
	if at.Hour() != 22 {
		t.Fatalf("latest flux time = %s, want 22:00", at)
	}

	summary, err := os.ReadFile(filepath.Join("testdata", "10cm-flux-summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	sfi, _, err = ParseFluxJSON(summary)
	if err != nil {
		t.Fatal(err)
	}
	if sfi != 91 {
		t.Fatalf("summary SFI = %v, want 91", sfi)
	}
}

func TestParseKpJSON(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "planetary_k_index_1m.json"))
	if err != nil {
		t.Fatal(err)
	}
	kp, at, err := ParseKpJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if kp != 1.00 {
		t.Fatalf("Kp = %v, want 1.00", kp)
	}
	if at.Minute() != 31 {
		t.Fatalf("Kp time = %s", at)
	}
}

func TestSolarFetchAndOfflineFallback(t *testing.T) {
	flux, err := os.ReadFile(filepath.Join("testdata", "f107_cm_flux.json"))
	if err != nil {
		t.Fatal(err)
	}
	kp, err := os.ReadFile(filepath.Join("testdata", "planetary_k_index_1m.json"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/flux", func(w http.ResponseWriter, r *http.Request) { w.Write(flux) })
	mux.HandleFunc("/kp", func(w http.ResponseWriter, r *http.Request) { w.Write(kp) })
	srv := httptest.NewServer(mux)
	defer srv.Close()

	dir := t.TempDir()
	client := NewClient(filepath.Join(dir, "solar.json"))
	client.HTTP = srv.Client()
	client.FluxURL = srv.URL + "/flux"
	client.FluxSummaryURL = srv.URL + "/missing"
	client.KpURL = srv.URL + "/kp"
	client.Kp3hURL = srv.URL + "/missing"
	client.Now = func() time.Time { return time.Date(2026, 12, 19, 6, 0, 0, 0, time.UTC) }

	got := client.Load(context.Background(), true)
	if got.SFI != 86 {
		t.Fatalf("fetched SFI = %v, want 86", got.SFI)
	}
	if !got.HasKp || got.Kp != 1 {
		t.Fatalf("fetched Kp = %+v", got)
	}
	if got.Offline || got.Default {
		t.Fatalf("fresh fetch should not be offline/default: %+v", got)
	}

	srv.Close()
	cached := client.Load(context.Background(), true)
	if cached.SFI != 86 {
		t.Fatalf("offline cache SFI = %v, want 86", cached.SFI)
	}
	if !cached.Offline {
		t.Fatal("expected offline cache fallback")
	}

	empty := NewClient(filepath.Join(t.TempDir(), "missing.json"))
	empty.HTTP = srv.Client()
	empty.FluxURL = "http://127.0.0.1:1/flux"
	empty.FluxSummaryURL = "http://127.0.0.1:1/summary"
	empty.KpURL = "http://127.0.0.1:1/kp"
	empty.Kp3hURL = "http://127.0.0.1:1/kp3"
	def := empty.Load(context.Background(), true)
	if def.SFI != DefaultSFI || !def.Default {
		t.Fatalf("default fallback = %+v, want SFI %v", def, DefaultSFI)
	}
}

func TestKpStormDepressesHighLatitudeMUF(t *testing.T) {
	from := Point{Lat: 55.0, Lon: 10.0}
	to := Point{Lat: 60.0, Lon: 25.0}
	when := noonUTC(57, 17)
	quiet := testSolar()
	storm := testSolar()
	storm.Kp = 6
	a := EstimateBuiltin(Request{From: from, To: to, Freq: 14.1e6, When: when, Solar: quiet})
	b := EstimateBuiltin(Request{From: from, To: to, Freq: 14.1e6, When: when, Solar: storm})
	if b.MUF >= a.MUF {
		t.Fatalf("storm MUF %.2f should be below quiet MUF %.2f", b.MUF, a.MUF)
	}
}

func TestEstimateFallsBackWhenVoacaplMissing(t *testing.T) {
	from, to := pathAt(1500)
	got := Estimate(Request{
		From: from, To: to, Freq: 14.1e6, When: noonUTC(35, -97),
		Solar: testSolar(), Engine: EngineVOACAP,
	})
	if got.Engine != EngineBuiltin && !VoacaplAvailable() {
		t.Fatalf("engine = %q, want builtin fallback", got.Engine)
	}
	if got.Reliability == 0 && got.Note == "" {
		t.Fatal("expected a usable estimate")
	}
}

func TestFreqHzAndMHzAgree(t *testing.T) {
	from, to := pathAt(1500)
	when := noonUTC(35, -97)
	a := EstimateBuiltin(Request{From: from, To: to, Freq: 14.1e6, When: when, Solar: testSolar()})
	b := EstimateBuiltin(Request{From: from, To: to, Freq: 14.1, When: when, Solar: testSolar()})
	if a.Reliability != b.Reliability {
		t.Fatalf("Hz vs MHz reliability %d vs %d", a.Reliability, b.Reliability)
	}
}
