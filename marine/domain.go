package marine

import (
	"context"
	"fmt"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes the Open-Meteo Marine API as a kit Domain: a driver that
// a multi-domain host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/openmeteo-marine-cli/marine"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then dereferences
// marine:// URIs by routing to the operations Register installs. The same
// Domain also builds the standalone marine binary (see cli.NewApp), so the
// binary and a host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the Open-Meteo Marine driver.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "marine",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "marine",
			Short:  "Fetch marine weather from the Open-Meteo Marine API.",
			Long: `marine reads public marine weather data from marine-api.open-meteo.com,
shapes it into clean records, and prints output that pipes into the rest of
your tools. No API key, nothing to run alongside it.`,
			Site: Host,
			Repo: "https://github.com/tamnd/openmeteo-marine-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// current: fetch real-time marine conditions for a location.
	kit.Handle(app, kit.OpMeta{
		Name:    "current",
		Group:   "read",
		Single:  true,
		Summary: "Current marine conditions (wave height, wind wave, swell) for a coordinate",
	}, getCurrent)

	// forecast: hourly marine forecast rows for a location.
	kit.Handle(app, kit.OpMeta{
		Name:    "forecast",
		Group:   "read",
		List:    true,
		Summary: "Hourly marine forecast (wave, wind wave, swell) for a coordinate",
	}, getForecast)
}

// newClient builds the client from the host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type currentInput struct {
	Latitude  float64 `kit:"flag" help:"latitude" default:"48.8566"`
	Longitude float64 `kit:"flag" help:"longitude" default:"2.3522"`
	Client    *Client `kit:"inject"`
}

type forecastInput struct {
	Latitude     float64 `kit:"flag" help:"latitude" default:"48.8566"`
	Longitude    float64 `kit:"flag" help:"longitude" default:"2.3522"`
	ForecastDays int     `kit:"flag" help:"days to forecast (1-7)" default:"3"`
	Limit        int     `kit:"flag,inherit"`
	Client       *Client `kit:"inject"`
}

// --- handlers ---

func getCurrent(ctx context.Context, in currentInput, emit func(*CurrentMarine) error) error {
	m, err := in.Client.GetCurrentMarine(ctx, in.Latitude, in.Longitude)
	if err != nil {
		return mapErr(err)
	}
	return emit(m)
}

func getForecast(ctx context.Context, in forecastInput, emit func(*HourlyMarine) error) error {
	rows, err := in.Client.GetForecastMarine(ctx, in.Latitude, in.Longitude, in.ForecastDays, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, row := range rows {
		if err := emit(row); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: pure string functions, network-free ---

// Classify turns a "lat,lon" string into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	if input == "" {
		return "", "", errs.Usage("marine requires a lat,lon coordinate")
	}
	var lat, lon float64
	if _, err := fmt.Sscanf(input, "%f,%f", &lat, &lon); err != nil {
		return "", "", errs.Usage("marine reference must be lat,lon; got %q", input)
	}
	return "point", fmt.Sprintf("%g,%g", lat, lon), nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	if uriType != "point" {
		return "", errs.Usage("marine has no resource type %q", uriType)
	}
	var lat, lon float64
	if _, err := fmt.Sscanf(id, "%f,%f", &lat, &lon); err != nil {
		return "", errs.Usage("invalid marine point id %q", id)
	}
	return fmt.Sprintf("%s/v1/marine?latitude=%g&longitude=%g&current=wave_height", BaseURL, lat, lon), nil
}

// mapErr converts a library error into the kit error kind that carries the right
// exit code.
func mapErr(err error) error {
	return err
}
