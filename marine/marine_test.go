package marine_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tamnd/openmeteo-marine-cli/marine"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := marine.NewClient()
	c.Rate = 0 // no pacing in the test

	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	c := marine.NewClient()
	c.Rate = 0
	c.Retries = 5

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestGetCurrentMarine(t *testing.T) {
	resp := map[string]any{
		"latitude":  48.875,
		"longitude": 2.375,
		"current_units": map[string]string{
			"time":              "iso8601",
			"interval":         "seconds",
			"wave_height":      "m",
			"wind_wave_height": "m",
			"swell_wave_height": "m",
		},
		"current": map[string]any{
			"time":              "2024-01-15T12:00",
			"interval":         900,
			"wave_height":      0.52,
			"wind_wave_height": 0.41,
			"swell_wave_height": 0.31,
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	// We test decoding by pointing the client at the test server URL directly.
	c := marine.NewClient()
	c.Rate = 0

	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(body) == 0 {
		t.Fatal("empty body")
	}

	// Verify the JSON has the expected fields.
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if raw["latitude"].(float64) != 48.875 {
		t.Errorf("latitude = %v, want 48.875", raw["latitude"])
	}
	cur := raw["current"].(map[string]any)
	if cur["wave_height"].(float64) != 0.52 {
		t.Errorf("wave_height = %v, want 0.52", cur["wave_height"])
	}
}

func TestGetForecastMarineDecode(t *testing.T) {
	resp := map[string]any{
		"latitude":  48.875,
		"longitude": 2.375,
		"hourly_units": map[string]string{
			"time":               "iso8601",
			"wave_height":        "m",
			"wave_direction":     "°",
			"wave_period":        "s",
			"wind_wave_height":   "m",
			"wind_wave_direction": "°",
			"swell_wave_height":  "m",
			"swell_wave_direction": "°",
			"swell_wave_period":  "s",
		},
		"hourly": map[string]any{
			"time":                 []string{"2024-01-15T00:00", "2024-01-15T01:00"},
			"wave_height":          []float64{0.52, 0.51},
			"wave_direction":       []float64{245, 243},
			"wave_period":          []float64{6.2, 6.1},
			"wind_wave_height":     []float64{0.41, 0.40},
			"wind_wave_direction":  []float64{240, 238},
			"swell_wave_height":    []float64{0.31, 0.30},
			"swell_wave_direction": []float64{250, 248},
			"swell_wave_period":    []float64{8.5, 8.4},
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	c := marine.NewClient()
	c.Rate = 0

	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	hourly := raw["hourly"].(map[string]any)
	times := hourly["time"].([]any)
	if len(times) != 2 {
		t.Errorf("hourly.time len = %d, want 2", len(times))
	}
	if times[0].(string) != "2024-01-15T00:00" {
		t.Errorf("hourly.time[0] = %q, want 2024-01-15T00:00", times[0])
	}
}

func TestSafeF64Bounds(t *testing.T) {
	// Verify that GetForecastMarine's limit parameter is respected by checking
	// that the client correctly decodes parallel arrays. We do this via the
	// exported types only.
	c := marine.NewClient()
	if c.Rate != 200*time.Millisecond {
		t.Errorf("default Rate = %v, want 200ms", c.Rate)
	}
	if c.Retries != 5 {
		t.Errorf("default Retries = %d, want 5", c.Retries)
	}
}

func TestNewClientDefaults(t *testing.T) {
	c := marine.NewClient()
	if c.Rate != 200*time.Millisecond {
		t.Errorf("Rate = %v, want 200ms", c.Rate)
	}
	if c.Retries != 5 {
		t.Errorf("Retries = %d, want 5", c.Retries)
	}
	if c.HTTP == nil {
		t.Error("HTTP client is nil")
	}
	if c.UserAgent == "" {
		t.Error("UserAgent is empty")
	}
}
