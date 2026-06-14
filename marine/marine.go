// Package marine is the library behind the marine command line:
// the HTTP client, request shaping, and the typed data models for the
// Open-Meteo Marine API (marine-api.open-meteo.com).
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public API throws under load.
// No API key is required.
package marine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DefaultUserAgent identifies the client to the Open-Meteo Marine API.
const DefaultUserAgent = "marine/dev (+https://github.com/tamnd/openmeteo-marine-cli)"

// Host is the Open-Meteo Marine API host.
const Host = "marine-api.open-meteo.com"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// Client talks to the Open-Meteo Marine API over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults: a 30s timeout, a 200ms
// minimum gap between requests, and five retries on transient errors.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   5,
	}
}

// Get fetches url and returns the response body. It paces and retries according
// to the client's settings. The caller owns nothing extra; the body is read
// fully and closed here.
func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// CurrentMarine holds the current marine conditions for a location.
type CurrentMarine struct {
	Latitude        float64 `kit:"id" json:"latitude"`
	Longitude       float64 `json:"longitude"`
	Time            string  `json:"time"`
	WaveHeight      float64 `json:"wave_height_m"`
	WindWaveHeight  float64 `json:"wind_wave_height_m"`
	SwellWaveHeight float64 `json:"swell_wave_height_m"`
}

// HourlyMarine holds one hourly marine forecast row.
type HourlyMarine struct {
	Latitude        float64 `kit:"id" json:"latitude"`
	Longitude       float64 `json:"longitude"`
	Time            string  `json:"time"`
	WaveHeight      float64 `json:"wave_height_m"`
	WaveDirection   float64 `json:"wave_direction_deg"`
	WavePeriod      float64 `json:"wave_period_s"`
	WindWaveHeight  float64 `json:"wind_wave_height_m"`
	WindWaveDir     float64 `json:"wind_wave_direction_deg"`
	SwellWaveHeight float64 `json:"swell_wave_height_m"`
	SwellWaveDir    float64 `json:"swell_wave_direction_deg"`
	SwellWavePeriod float64 `json:"swell_wave_period_s"`
}

// currentResponse is the raw JSON from the current conditions endpoint.
type currentResponse struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Current   struct {
		Time            string  `json:"time"`
		WaveHeight      float64 `json:"wave_height"`
		WindWaveHeight  float64 `json:"wind_wave_height"`
		SwellWaveHeight float64 `json:"swell_wave_height"`
	} `json:"current"`
}

// hourlyResponse is the raw JSON from the hourly forecast endpoint.
type hourlyResponse struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Hourly    struct {
		Time            []string  `json:"time"`
		WaveHeight      []float64 `json:"wave_height"`
		WaveDirection   []float64 `json:"wave_direction"`
		WavePeriod      []float64 `json:"wave_period"`
		WindWaveHeight  []float64 `json:"wind_wave_height"`
		WindWaveDir     []float64 `json:"wind_wave_direction"`
		SwellWaveHeight []float64 `json:"swell_wave_height"`
		SwellWaveDir    []float64 `json:"swell_wave_direction"`
		SwellWavePeriod []float64 `json:"swell_wave_period"`
	} `json:"hourly"`
}

// GetCurrentMarine fetches the current marine conditions for the given coordinates.
func (c *Client) GetCurrentMarine(ctx context.Context, lat, lon float64) (*CurrentMarine, error) {
	url := fmt.Sprintf("%s/v1/marine?latitude=%g&longitude=%g&current=wave_height,wind_wave_height,swell_wave_height", BaseURL, lat, lon)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp currentResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode current marine: %w", err)
	}
	return &CurrentMarine{
		Latitude:        resp.Latitude,
		Longitude:       resp.Longitude,
		Time:            resp.Current.Time,
		WaveHeight:      resp.Current.WaveHeight,
		WindWaveHeight:  resp.Current.WindWaveHeight,
		SwellWaveHeight: resp.Current.SwellWaveHeight,
	}, nil
}

// GetForecastMarine fetches hourly marine forecast rows for the given coordinates and days.
func (c *Client) GetForecastMarine(ctx context.Context, lat, lon float64, forecastDays, limit int) ([]*HourlyMarine, error) {
	url := fmt.Sprintf(
		"%s/v1/marine?latitude=%g&longitude=%g&hourly=wave_height,wave_direction,wave_period,wind_wave_height,wind_wave_direction,swell_wave_height,swell_wave_direction,swell_wave_period&forecast_days=%d",
		BaseURL, lat, lon, forecastDays,
	)
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	var resp hourlyResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode forecast marine: %w", err)
	}

	times := resp.Hourly.Time
	n := len(times)
	if limit > 0 && limit < n {
		n = limit
	}

	out := make([]*HourlyMarine, 0, n)
	for i := 0; i < n; i++ {
		row := &HourlyMarine{
			Latitude:  resp.Latitude,
			Longitude: resp.Longitude,
			Time:      safeStr(resp.Hourly.Time, i),
		}
		row.WaveHeight = safeF64(resp.Hourly.WaveHeight, i)
		row.WaveDirection = safeF64(resp.Hourly.WaveDirection, i)
		row.WavePeriod = safeF64(resp.Hourly.WavePeriod, i)
		row.WindWaveHeight = safeF64(resp.Hourly.WindWaveHeight, i)
		row.WindWaveDir = safeF64(resp.Hourly.WindWaveDir, i)
		row.SwellWaveHeight = safeF64(resp.Hourly.SwellWaveHeight, i)
		row.SwellWaveDir = safeF64(resp.Hourly.SwellWaveDir, i)
		row.SwellWavePeriod = safeF64(resp.Hourly.SwellWavePeriod, i)
		out = append(out, row)
	}
	return out, nil
}

func safeStr(s []string, i int) string {
	if i < len(s) {
		return s[i]
	}
	return ""
}

func safeF64(s []float64, i int) float64 {
	if i < len(s) {
		return s[i]
	}
	return 0
}
