// Package rmslist fetches, caches, and filters public Winlink ARDOP RMS gateways.
package rmslist

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/e14tech/hammail/internal/version"
)

const (
	// PublicListingURL is Winlink's public ARDOP RMS channel listing.
	PublicListingURL = "https://cms.winlink.org:444/listings/RmsArdopListing.aspx?serviceCodes=PUBLIC"
	// GatewayStatusURL is the Winlink CMS gateway status JSON API.
	GatewayStatusURL = "https://api.winlink.org/gateway/status.json"

	hfOffsetHz = 1500
)

// Channel is one ARDOP RMS gateway frequency.
type Channel struct {
	Callsign    string  `json:"callsign"`
	Grid        string  `json:"grid"`
	CenterHz    int64   `json:"center_hz"`
	DialHz      int64   `json:"dial_hz"`
	Band        string  `json:"band"`
	Mode        string  `json:"mode"`
	Bandwidth   string  `json:"bandwidth,omitempty"`
	DistanceKm  float64 `json:"distance_km,omitempty"`
	DistanceMi  float64 `json:"distance_mi,omitempty"`
	BearingDeg  float64 `json:"bearing_deg,omitempty"`
	HasDistance bool    `json:"has_distance,omitempty"`
}

// Cache is the on-disk RMS list snapshot.
type Cache struct {
	FetchedAt time.Time `json:"fetched_at"`
	Source    string    `json:"source"`
	Channels  []Channel `json:"channels"`
}

// Client downloads and caches the public ARDOP RMS list.
type Client struct {
	HTTP       *http.Client
	ListingURL string
	StatusURL  string
	APIKey     string
	CachePath  string
}

// NewClient returns a Client with Winlink public endpoints.
func NewClient(cachePath string) *Client {
	return &Client{
		HTTP:       &http.Client{Timeout: 20 * time.Second},
		ListingURL: PublicListingURL,
		StatusURL:  GatewayStatusURL,
		CachePath:  cachePath,
	}
}

// Load returns channels from cache unless force is set or the cache is missing.
// A download failure falls back to the cache when one exists.
func (c *Client) Load(ctx context.Context, force bool) ([]Channel, error) {
	if !force {
		if cached, err := c.ReadCache(); err == nil && len(cached.Channels) > 0 {
			return cached.Channels, nil
		}
	}
	channels, source, err := c.Fetch(ctx)
	if err != nil {
		if cached, cerr := c.ReadCache(); cerr == nil && len(cached.Channels) > 0 {
			return cached.Channels, nil
		}
		return nil, err
	}
	_ = c.WriteCache(Cache{FetchedAt: time.Now().UTC(), Source: source, Channels: channels})
	return channels, nil
}

// Fetch downloads the latest ARDOP gateway list.
func (c *Client) Fetch(ctx context.Context) ([]Channel, string, error) {
	if strings.TrimSpace(c.APIKey) != "" && c.StatusURL != "" {
		channels, err := c.fetchJSON(ctx)
		if err == nil && len(channels) > 0 {
			return channels, "json", nil
		}
	}
	channels, err := c.fetchListing(ctx)
	if err != nil {
		return nil, "", err
	}
	return channels, "listing", nil
}

func (c *Client) fetchJSON(ctx context.Context) ([]Channel, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.StatusURL, strings.NewReader(
		"Mode=ARDOP&HistoryHours=6&ServiceCodes=PUBLIC&key="+c.APIKey,
	))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", version.UserAgent())
	req.Header.Set("Accept", "application/json")
	return c.doParse(req, ParseJSON)
}

func (c *Client) fetchListing(ctx context.Context) ([]Channel, error) {
	url := c.ListingURL
	if url == "" {
		url = PublicListingURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", version.UserAgent())
	return c.doParse(req, ParseListing)
}

func (c *Client) doParse(req *http.Request, parse func([]byte) ([]Channel, error)) ([]Channel, error) {
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("RMS list HTTP %s", resp.Status)
	}
	channels, err := parse(body)
	if err != nil {
		return nil, err
	}
	if len(channels) == 0 {
		return nil, fmt.Errorf("RMS list contained no ARDOP channels")
	}
	return channels, nil
}

// ReadCache loads the local JSON cache.
func (c *Client) ReadCache() (Cache, error) {
	if c.CachePath == "" {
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
	return cache, nil
}

// WriteCache stores channels as JSON in the cache path.
func (c *Client) WriteCache(cache Cache) error {
	if c.CachePath == "" {
		return fmt.Errorf("cache path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(c.CachePath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(c.CachePath, data, 0o600)
}

// ParseJSON parses a Winlink gateway status JSON document.
func ParseJSON(data []byte) ([]Channel, error) {
	var status struct {
		Gateways []struct {
			Callsign string `json:"Callsign"`
			Channels []struct {
				SupportedModes string  `json:"SupportedModes"`
				Frequency      float64 `json:"Frequency"`
				Gridsquare     string  `json:"Gridsquare"`
			} `json:"GatewayChannels"`
		} `json:"Gateways"`
	}
	if err := json.Unmarshal(data, &status); err != nil {
		return nil, fmt.Errorf("parse gateway JSON: %w", err)
	}
	var out []Channel
	for _, gw := range status.Gateways {
		call := strings.ToUpper(strings.TrimSpace(gw.Callsign))
		for _, ch := range gw.Channels {
			mode := strings.TrimSpace(ch.SupportedModes)
			if mode != "" && !strings.Contains(strings.ToUpper(mode), "ARDOP") {
				continue
			}
			center := int64(ch.Frequency + 0.5)
			if center > 0 && center < 1_000_000 {
				// Some dumps store kHz.
				center *= 1000
			}
			out = append(out, newChannel(call, ch.Gridsquare, center, mode))
		}
	}
	return out, nil
}

// ParseListing parses Winlink's public ARDOP channel listing text.
func ParseListing(data []byte) ([]Channel, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var (
		out     []Channel
		call    string
		grid    string
		inEntry bool
	)
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if !strings.HasPrefix(line, " ") && strings.Contains(trim, ".WINLINK") {
			call, grid = parseListingHeader(trim)
			inEntry = call != ""
			continue
		}
		if !inEntry {
			continue
		}
		if strings.HasPrefix(trim, "-") {
			for _, tok := range strings.Fields(strings.TrimPrefix(trim, "-")) {
				center, ok := parseListingFreq(tok)
				if !ok {
					continue
				}
				out = append(out, newChannel(call, grid, center, "ARDOP"))
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no ARDOP channels found in listing")
	}
	return out, nil
}

func parseListingHeader(line string) (call, grid string) {
	// AA5RL-10.WINLINK, Rolf Lagerquist/AA5RL, [EM10AH: Lakeway, TX], (...)
	parts := strings.Split(line, ",")
	if len(parts) < 1 {
		return "", ""
	}
	head := strings.TrimSpace(parts[0])
	call = strings.TrimSuffix(strings.ToUpper(head), ".WINLINK")
	if i := strings.Index(line, "["); i >= 0 {
		rest := line[i+1:]
		if j := strings.IndexAny(rest, ":]"); j >= 0 {
			grid = strings.ToUpper(strings.TrimSpace(rest[:j]))
		}
	}
	return call, grid
}

func parseListingFreq(tok string) (int64, bool) {
	tok = strings.TrimSpace(tok)
	tok = strings.TrimRight(tok, "#*")
	if tok == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(tok, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	// Listing frequencies are kHz. Values below 500 are treated as MHz.
	kHz := v
	if v < 500 {
		kHz = v * 1000
	}
	return int64(kHz*1000 + 0.5), true
}

func newChannel(call, grid string, centerHz int64, mode string) Channel {
	if mode == "" {
		mode = "ARDOP"
	}
	bw := bandwidthFromMode(mode)
	dial := DialHz(centerHz)
	return Channel{
		Callsign:  strings.ToUpper(strings.TrimSpace(call)),
		Grid:      strings.ToUpper(strings.TrimSpace(grid)),
		CenterHz:  centerHz,
		DialHz:    dial,
		Band:      BandName(centerHz),
		Mode:      mode,
		Bandwidth: bw,
	}
}

func bandwidthFromMode(mode string) string {
	fields := strings.Fields(strings.ToUpper(mode))
	if len(fields) >= 2 {
		switch fields[1] {
		case "200", "500", "1000", "2000":
			return fields[1] + "MAX"
		}
	}
	return ""
}

// DialHz converts an ARDOP center frequency to the radio dial frequency.
// HF USB channels sit 1500 Hz above the dial; VHF/UHF FM uses the channel frequency.
func DialHz(centerHz int64) int64 {
	if centerHz >= 30_000_000 {
		return centerHz
	}
	if centerHz > hfOffsetHz {
		return centerHz - hfOffsetHz
	}
	return centerHz
}

// BandName returns a conventional amateur band label for a frequency in Hz.
func BandName(hz int64) string {
	mhz := float64(hz) / 1e6
	switch {
	case mhz >= 1.8 && mhz < 2.0:
		return "160m"
	case mhz >= 3.5 && mhz < 4.0:
		return "80m"
	case mhz >= 5.0 && mhz < 5.5:
		return "60m"
	case mhz >= 7.0 && mhz < 7.3:
		return "40m"
	case mhz >= 10.1 && mhz < 10.15:
		return "30m"
	case mhz >= 14.0 && mhz < 14.35:
		return "20m"
	case mhz >= 18.068 && mhz < 18.168:
		return "17m"
	case mhz >= 21.0 && mhz < 21.45:
		return "15m"
	case mhz >= 24.89 && mhz < 24.99:
		return "12m"
	case mhz >= 28.0 && mhz < 29.7:
		return "10m"
	case mhz >= 50.0 && mhz < 54.0:
		return "6m"
	case mhz >= 144.0 && mhz < 148.0:
		return "2m"
	case mhz >= 420.0 && mhz < 450.0:
		return "70cm"
	default:
		return ""
	}
}

// WithDistance fills distance and bearing from the operator grid square.
func WithDistance(channels []Channel, grid string) []Channel {
	me, err := GridToPoint(grid)
	out := make([]Channel, len(channels))
	copy(out, channels)
	if err != nil {
		return out
	}
	for i := range out {
		them, err := GridToPoint(out[i].Grid)
		if err != nil {
			continue
		}
		out[i].DistanceKm = DistanceKm(me, them)
		out[i].DistanceMi = DistanceMi(me, them)
		out[i].BearingDeg = BearingDeg(me, them)
		out[i].HasDistance = true
	}
	return out
}

// Filter keeps channels matching an optional band and search string.
func Filter(channels []Channel, query, band string) []Channel {
	query = strings.ToUpper(strings.TrimSpace(query))
	band = strings.TrimSpace(band)
	var out []Channel
	for _, ch := range channels {
		if band != "" && band != "All" && band != "All bands" && ch.Band != band {
			continue
		}
		if query != "" && !channelMatches(ch, query) {
			continue
		}
		out = append(out, ch)
	}
	return out
}

func channelMatches(ch Channel, query string) bool {
	hay := strings.ToUpper(strings.Join([]string{
		ch.Callsign, ch.Grid, ch.Band, ch.Mode, ch.Bandwidth,
		strconv.FormatFloat(float64(ch.DialHz)/1000, 'f', 1, 64),
	}, " "))
	return strings.Contains(hay, query)
}

// SortByDistance orders channels nearest first. Channels without a distance
// sort after those with a computed range, then by callsign.
func SortByDistance(channels []Channel) {
	sort.SliceStable(channels, func(i, j int) bool {
		a, b := channels[i], channels[j]
		switch {
		case a.HasDistance && b.HasDistance:
			if a.DistanceKm != b.DistanceKm {
				return a.DistanceKm < b.DistanceKm
			}
		case a.HasDistance != b.HasDistance:
			return a.HasDistance
		}
		if a.Callsign != b.Callsign {
			return a.Callsign < b.Callsign
		}
		return a.DialHz < b.DialHz
	})
}

// BandOrder returns the amateur-band sort key used by the gateway list.
func BandOrder(band string) int {
	return bandOrder(band)
}

// Bands returns the distinct band labels present in channels, plus "All bands".
func Bands(channels []Channel) []string {
	seen := map[string]bool{}
	var bands []string
	for _, ch := range channels {
		if ch.Band == "" || seen[ch.Band] {
			continue
		}
		seen[ch.Band] = true
		bands = append(bands, ch.Band)
	}
	sort.Slice(bands, func(i, j int) bool {
		return bandOrder(bands[i]) < bandOrder(bands[j])
	})
	return append([]string{"All bands"}, bands...)
}

func bandOrder(band string) int {
	order := []string{"160m", "80m", "60m", "40m", "30m", "20m", "17m", "15m", "12m", "10m", "6m", "2m", "70cm"}
	for i, b := range order {
		if b == band {
			return i
		}
	}
	return len(order)
}
