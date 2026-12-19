package prop

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/e14tech/hammail/internal/version"
)

const (
	// DefaultSFI is used when NOAA data and the local cache are both unavailable.
	DefaultSFI = 120.0
	// DefaultKp is a quiet-field fallback when Kp cannot be fetched or cached.
	DefaultKp = 2.0

	// FluxJSONURL is NOAA SWPC's observed 10.7 cm flux time series.
	FluxJSONURL = "https://services.swpc.noaa.gov/json/f107_cm_flux.json"
	// FluxSummaryURL is the compact current 10.7 cm flux summary.
	FluxSummaryURL = "https://services.swpc.noaa.gov/products/summary/10cm-flux.json"
	// Kp1mURL is NOAA SWPC's estimated planetary K-index (1-minute).
	Kp1mURL = "https://services.swpc.noaa.gov/json/planetary_k_index_1m.json"
	// Kp3hURL is NOAA SWPC's official 3-hour planetary K-index.
	Kp3hURL = "https://services.swpc.noaa.gov/products/noaa-planetary-k-index.json"

	cacheFilePerm = 0o600
	cacheDirPerm  = 0o700
	freshFor      = 3 * time.Hour
)

// Conditions holds solar and geomagnetic inputs for the estimator.
type Conditions struct {
	SFI     float64   `json:"sfi"`
	SSN     float64   `json:"ssn"`
	Kp      float64   `json:"kp"`
	HasKp   bool      `json:"has_kp"`
	FluxAt  time.Time `json:"flux_at,omitempty"`
	KpAt    time.Time `json:"kp_at,omitempty"`
	Fetched time.Time `json:"fetched_at,omitempty"`
	Source  string    `json:"source,omitempty"`
	Offline bool      `json:"offline,omitempty"`
	Default bool      `json:"default,omitempty"`
}

// Cache is the on-disk solar snapshot.
type Cache struct {
	FetchedAt time.Time `json:"fetched_at"`
	Source    string    `json:"source"`
	SFI       float64   `json:"sfi"`
	SSN       float64   `json:"ssn"`
	Kp        float64   `json:"kp"`
	HasKp     bool      `json:"has_kp"`
	FluxAt    time.Time `json:"flux_at,omitempty"`
	KpAt      time.Time `json:"kp_at,omitempty"`
}

// Client downloads and caches NOAA solar flux and Kp.
type Client struct {
	HTTP           *http.Client
	FluxURL        string
	FluxSummaryURL string
	KpURL          string
	Kp3hURL        string
	CachePath      string
	Now            func() time.Time
}

// NewClient returns a Client pointed at the public NOAA SWPC JSON endpoints.
func NewClient(cachePath string) *Client {
	return &Client{
		HTTP:           &http.Client{Timeout: 15 * time.Second},
		FluxURL:        FluxJSONURL,
		FluxSummaryURL: FluxSummaryURL,
		KpURL:          Kp1mURL,
		Kp3hURL:        Kp3hURL,
		CachePath:      cachePath,
		Now:            func() time.Time { return time.Now().UTC() },
	}
}

// DefaultConditions returns the offline fallback solar conditions.
func DefaultConditions() Conditions {
	sfi := DefaultSFI
	return Conditions{
		SFI:     sfi,
		SSN:     SSNFromSFI(sfi),
		Kp:      DefaultKp,
		HasKp:   false,
		Source:  "default",
		Offline: true,
		Default: true,
	}
}

// SSNFromSFI converts 10.7 cm solar flux to a sunspot-number estimate.
func SSNFromSFI(sfi float64) float64 {
	ssn := (sfi - 63.7) / 0.727
	if ssn < 0 {
		return 0
	}
	return ssn
}

func (c *Client) now() time.Time {
	if c != nil && c.Now != nil {
		return c.Now().UTC()
	}
	return time.Now().UTC()
}

// Load returns cached solar data unless force is set or the cache is stale.
// Fetch failures fall back to cache, then to DefaultSFI.
func (c *Client) Load(ctx context.Context, force bool) Conditions {
	cached, cacheErr := c.ReadCache()
	if !force && cacheErr == nil && cached.SFI > 0 {
		age := c.now().Sub(cached.FetchedAt)
		if cached.FetchedAt.IsZero() || age < freshFor {
			return cacheToConditions(cached, false)
		}
	}
	got, err := c.Fetch(ctx)
	if err != nil {
		if cacheErr == nil && cached.SFI > 0 {
			cond := cacheToConditions(cached, true)
			return cond
		}
		return DefaultConditions()
	}
	_ = c.WriteCache(conditionsToCache(got))
	return got
}

// Fetch downloads current SFI and Kp from NOAA SWPC.
func (c *Client) Fetch(ctx context.Context) (Conditions, error) {
	sfi, fluxAt, source, err := c.fetchFlux(ctx)
	if err != nil {
		return Conditions{}, err
	}
	cond := Conditions{
		SFI:     sfi,
		SSN:     SSNFromSFI(sfi),
		FluxAt:  fluxAt,
		Fetched: c.now(),
		Source:  source,
	}
	if kp, kpAt, kpErr := c.fetchKp(ctx); kpErr == nil {
		cond.Kp = kp
		cond.HasKp = true
		cond.KpAt = kpAt
	} else {
		cond.Kp = DefaultKp
		cond.HasKp = false
	}
	return cond, nil
}

func (c *Client) fetchFlux(ctx context.Context) (float64, time.Time, string, error) {
	urls := []string{c.FluxURL, c.FluxSummaryURL}
	if c.FluxURL == "" {
		urls[0] = FluxJSONURL
	}
	if c.FluxSummaryURL == "" {
		urls[1] = FluxSummaryURL
	}
	var last error
	for i, url := range urls {
		if strings.TrimSpace(url) == "" {
			continue
		}
		body, err := c.get(ctx, url)
		if err != nil {
			last = err
			continue
		}
		sfi, at, err := ParseFluxJSON(body)
		if err != nil {
			last = err
			continue
		}
		source := "noaa-f107"
		if i == 1 {
			source = "noaa-10cm-summary"
		}
		return sfi, at, source, nil
	}
	if last == nil {
		last = fmt.Errorf("no NOAA flux endpoint configured")
	}
	return 0, time.Time{}, "", last
}

func (c *Client) fetchKp(ctx context.Context) (float64, time.Time, error) {
	urls := []string{c.KpURL, c.Kp3hURL}
	if c.KpURL == "" {
		urls[0] = Kp1mURL
	}
	if c.Kp3hURL == "" {
		urls[1] = Kp3hURL
	}
	var last error
	for _, url := range urls {
		if strings.TrimSpace(url) == "" {
			continue
		}
		body, err := c.get(ctx, url)
		if err != nil {
			last = err
			continue
		}
		kp, at, err := ParseKpJSON(body)
		if err != nil {
			last = err
			continue
		}
		return kp, at, nil
	}
	if last == nil {
		last = fmt.Errorf("no NOAA Kp endpoint configured")
	}
	return 0, time.Time{}, last
}

func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", version.UserAgent())
	req.Header.Set("Accept", "application/json")
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("NOAA HTTP %s", resp.Status)
	}
	return body, nil
}

// ParseFluxJSON extracts the latest usable 10.7 cm flux from NOAA JSON.
// It accepts the f107_cm_flux time series and the 10cm-flux summary formats.
func ParseFluxJSON(data []byte) (float64, time.Time, error) {
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		var one map[string]any
		if err2 := json.Unmarshal(data, &one); err2 != nil {
			return 0, time.Time{}, fmt.Errorf("parse flux JSON: %w", err)
		}
		rows = []map[string]any{one}
	}
	var (
		bestFlux float64
		bestAt   time.Time
		bestNoon bool
		found    bool
	)
	for _, row := range rows {
		flux, ok := jsonFloat(row, "flux", "Flux", "f107", "observed_flux")
		if !ok || flux <= 0 || flux > 500 {
			continue
		}
		at := jsonTime(row, "time_tag", "timeTag", "TimeTag")
		noon := strings.EqualFold(jsonString(row, "reporting_schedule"), "Noon")
		if !found || at.After(bestAt) || (at.Equal(bestAt) && noon && !bestNoon) {
			bestFlux = flux
			bestAt = at
			bestNoon = noon
			found = true
		}
	}
	if !found {
		return 0, time.Time{}, fmt.Errorf("no usable solar flux in NOAA JSON")
	}
	return bestFlux, bestAt, nil
}

// ParseKpJSON extracts the latest usable planetary K-index from NOAA JSON.
func ParseKpJSON(data []byte) (float64, time.Time, error) {
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		return 0, time.Time{}, fmt.Errorf("parse Kp JSON: %w", err)
	}
	var (
		bestKp float64
		bestAt time.Time
		found  bool
	)
	for _, row := range rows {
		kp, ok := jsonFloat(row, "estimated_kp", "Kp", "kp_index", "kp")
		if !ok || kp < 0 || kp > 9 {
			continue
		}
		at := jsonTime(row, "time_tag", "timeTag")
		if !found || at.After(bestAt) || (at.Equal(bestAt) && !found) {
			bestKp = kp
			bestAt = at
			found = true
		}
	}
	if !found {
		return 0, time.Time{}, fmt.Errorf("no usable Kp in NOAA JSON")
	}
	return bestKp, bestAt, nil
}

func jsonFloat(row map[string]any, keys ...string) (float64, bool) {
	for _, key := range keys {
		v, ok := row[key]
		if !ok || v == nil {
			continue
		}
		switch n := v.(type) {
		case float64:
			return n, true
		case json.Number:
			f, err := n.Float64()
			if err == nil {
				return f, true
			}
		case string:
			var f float64
			if _, err := fmt.Sscanf(strings.TrimSpace(n), "%f", &f); err == nil {
				return f, true
			}
		}
	}
	return 0, false
}

func jsonString(row map[string]any, keys ...string) string {
	for _, key := range keys {
		if v, ok := row[key]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
	}
	return ""
}

func jsonTime(row map[string]any, keys ...string) time.Time {
	s := jsonString(row, keys...)
	if s == "" {
		return time.Time{}
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05Z",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// ReadCache loads the local solar JSON cache.
func (c *Client) ReadCache() (Cache, error) {
	if c == nil || c.CachePath == "" {
		return Cache{}, fmt.Errorf("cache path is empty")
	}
	data, err := os.ReadFile(c.CachePath)
	if err != nil {
		return Cache{}, err
	}
	var cache Cache
	if err := json.Unmarshal(data, &cache); err != nil {
		return Cache{}, err
	}
	if cache.SFI <= 0 {
		return Cache{}, fmt.Errorf("cached SFI is empty")
	}
	if cache.SSN == 0 {
		cache.SSN = SSNFromSFI(cache.SFI)
	}
	return cache, nil
}

// WriteCache stores solar conditions as JSON in the cache path.
func (c *Client) WriteCache(cache Cache) error {
	if c == nil || c.CachePath == "" {
		return fmt.Errorf("cache path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(c.CachePath), cacheDirPerm); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(c.CachePath, data, cacheFilePerm); err != nil {
		return err
	}
	return os.Chmod(c.CachePath, cacheFilePerm)
}

func cacheToConditions(cache Cache, offline bool) Conditions {
	ssn := cache.SSN
	if ssn == 0 {
		ssn = SSNFromSFI(cache.SFI)
	}
	src := cache.Source
	if src == "" {
		src = "cache"
	}
	return Conditions{
		SFI:     cache.SFI,
		SSN:     ssn,
		Kp:      cache.Kp,
		HasKp:   cache.HasKp,
		FluxAt:  cache.FluxAt,
		KpAt:    cache.KpAt,
		Fetched: cache.FetchedAt,
		Source:  src,
		Offline: offline,
	}
}

func conditionsToCache(cond Conditions) Cache {
	return Cache{
		FetchedAt: cond.Fetched,
		Source:    cond.Source,
		SFI:       cond.SFI,
		SSN:       cond.SSN,
		Kp:        cond.Kp,
		HasKp:     cond.HasKp,
		FluxAt:    cond.FluxAt,
		KpAt:      cond.KpAt,
	}
}

// Summary is a short status string for the RMS picker header.
func (c Conditions) Summary(now time.Time) string {
	age := formatAge(c.Age(now))
	switch {
	case c.Default || c.SFI <= 0:
		return fmt.Sprintf("SFI %.0f (default, offline)", DefaultSFI)
	case c.Offline:
		return fmt.Sprintf("SFI %.0f (cached %s, offline)", c.SFI, age)
	default:
		extra := ""
		if c.HasKp {
			extra = fmt.Sprintf(", Kp %.1f", c.Kp)
		}
		if age == "just now" {
			return fmt.Sprintf("SFI %.0f%s (NOAA)", c.SFI, extra)
		}
		return fmt.Sprintf("SFI %.0f%s (NOAA, %s)", c.SFI, extra, age)
	}
}

func formatAge(d time.Duration) string {
	if d < time.Minute {
		return "just now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	if d < 48*time.Hour {
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}

// Age returns how old the cached or fetched solar snapshot is.
func (c Conditions) Age(now time.Time) time.Duration {
	if c.Fetched.IsZero() {
		return 0
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	d := now.UTC().Sub(c.Fetched.UTC())
	if d < 0 {
		return 0
	}
	return d
}
