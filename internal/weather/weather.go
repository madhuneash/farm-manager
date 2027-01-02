// Package weather fetches the local daily forecast and recent weather (rain, temperature, wind,
// sunrise and sunset, and reference evapotranspiration) from Open-Meteo, which needs no key.
// Results are cached.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Day is one day of weather.
type Day struct {
	Date    string  `json:"date"`
	TMaxC   float64 `json:"tmax_c"`
	TMinC   float64 `json:"tmin_c"`
	RainMM  float64 `json:"rain_mm"`
	RainPct float64 `json:"rain_pct"`          // chance of rain (forecast days)
	ET0MM   float64 `json:"et0_mm"`            // FAO-56 reference evapotranspiration
	WindKmh float64 `json:"wind_kmh"`          // strongest wind of the day
	RHMin   float64 `json:"rh_min,omitempty"`  // % humidity at its lowest, about when it is hottest
	Sunrise string  `json:"sunrise,omitempty"` // local time, HH:MM
	Sunset  string  `json:"sunset,omitempty"`
}

// PastDays is how many days of past weather are fetched: enough to follow the soil since the last watering.
const PastDays = 14

// Summary is the last two weeks and the next 7 days around today.
type Summary struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Today     string  `json:"today"`
	Past      []Day   `json:"past"`     // before today, oldest first
	Forecast  []Day   `json:"forecast"` // today and after
	FetchedAt string  `json:"fetched_at"`
	Source    string  `json:"source"`
}

// RainPast sums rain over the last n days.
func (s *Summary) RainPast(n int) float64 {
	t := 0.0
	for i := len(s.Past) - 1; i >= 0 && i >= len(s.Past)-n; i-- {
		t += s.Past[i].RainMM
	}
	return t
}

// RainNext sums forecast rain over the next n days, weighted by the chance of rain.
func (s *Summary) RainNext(n int) float64 {
	t := 0.0
	for i := 0; i < n && i < len(s.Forecast); i++ {
		d := s.Forecast[i]
		p := d.RainPct / 100
		if d.RainPct == 0 {
			p = 1
		}
		t += d.RainMM * p
	}
	return t
}

// ET0 is the average reference evapotranspiration over the next n forecast days.
func (s *Summary) ET0(n int) float64 {
	t, c := 0.0, 0
	for i := 0; i < n && i < len(s.Forecast); i++ {
		t += s.Forecast[i].ET0MM
		c++
	}
	if c == 0 {
		return 0
	}
	return t / float64(c)
}

// Client fetches and caches weather.
type Client struct {
	BaseURL string // default https://api.open-meteo.com/v1/forecast
	HTTP    *http.Client
	TTL     time.Duration
	Made    func(lat, lon float64) *Summary // answers instead of the service, for the demo

	mu    sync.Mutex
	cache map[string]cached
}

type cached struct {
	at  time.Time
	sum *Summary
}

// ErrUnavailable means no weather could be fetched.
var ErrUnavailable = errors.New("weather unavailable")

// New returns a client with sensible defaults.
func New() *Client {
	return &Client{BaseURL: "https://api.open-meteo.com/v1/forecast", HTTP: &http.Client{Timeout: 8 * time.Second}, TTL: 3 * time.Hour}
}

// Round keeps a coordinate to 2 decimals (about 1 km), so an exact farm position never leaves the server.
func Round(v float64) float64 { return math.Round(v*100) / 100 }

func key(lat, lon float64) string { return fmt.Sprintf("%.2f,%.2f", Round(lat), Round(lon)) }

// Cached returns a cached summary without any network call, or nil.
func (c *Client) Cached(lat, lon float64) *Summary {
	if c == nil {
		return nil
	}
	if c.Made != nil {
		return c.Made(Round(lat), Round(lon))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.cache[key(lat, lon)]; ok && time.Since(e.at) < c.TTL {
		return e.sum
	}
	return nil
}

// Put takes in weather another computer of the same farm fetched, so both give the same advice.
func (c *Client) Put(lat, lon float64, sum *Summary) {
	if c == nil || sum == nil || len(sum.Forecast) == 0 {
		return
	}
	at, err := time.Parse(time.RFC3339, sum.FetchedAt)
	if err != nil || time.Since(at) >= c.TTL || time.Until(at) > time.Minute {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cache == nil {
		c.cache = map[string]cached{}
	}
	c.cache[key(lat, lon)] = cached{at: at, sum: sum}
}

// Get returns the weather around a place, from cache when fresh.
func (c *Client) Get(ctx context.Context, lat, lon float64) (*Summary, error) {
	if c == nil {
		return nil, ErrUnavailable
	}
	if s := c.Cached(lat, lon); s != nil {
		return s, nil
	}
	lat, lon = Round(lat), Round(lon)
	q := url.Values{}
	q.Set("latitude", fmt.Sprintf("%.2f", lat))
	q.Set("longitude", fmt.Sprintf("%.2f", lon))
	q.Set("daily", "temperature_2m_max,temperature_2m_min,precipitation_sum,precipitation_probability_max,et0_fao_evapotranspiration,wind_speed_10m_max,relative_humidity_2m_min,sunrise,sunset")
	q.Set("past_days", fmt.Sprint(PastDays))
	q.Set("forecast_days", "7")
	q.Set("timezone", "auto")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "farm-manager (open source)")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrUnavailable, res.StatusCode)
	}
	var body struct {
		UTCOffset int `json:"utc_offset_seconds"`
		Daily     struct {
			Time    []string   `json:"time"`
			TMax    []*float64 `json:"temperature_2m_max"`
			TMin    []*float64 `json:"temperature_2m_min"`
			Rain    []*float64 `json:"precipitation_sum"`
			RainPct []*float64 `json:"precipitation_probability_max"`
			ET0     []*float64 `json:"et0_fao_evapotranspiration"`
			Wind    []*float64 `json:"wind_speed_10m_max"`
			RHMin   []*float64 `json:"relative_humidity_2m_min"`
			Sunrise []string   `json:"sunrise"`
			Sunset  []string   `json:"sunset"`
		} `json:"daily"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	at := func(list []*float64, i int) float64 {
		if i < len(list) && list[i] != nil {
			return *list[i]
		}
		return 0
	}
	clock := func(list []string, i int) string {
		// Open-Meteo gives local ISO times such as 2026-12-19T06:24.
		if i < len(list) && len(list[i]) >= 16 {
			return list[i][11:16]
		}
		return ""
	}
	today := time.Now().UTC().Add(time.Duration(body.UTCOffset) * time.Second).Format("2006-01-02")
	sum := &Summary{Latitude: lat, Longitude: lon, Today: today, FetchedAt: time.Now().UTC().Format(time.RFC3339), Source: "Open-Meteo"}
	for i, d := range body.Daily.Time {
		day := Day{Date: d, TMaxC: at(body.Daily.TMax, i), TMinC: at(body.Daily.TMin, i), RainMM: at(body.Daily.Rain, i),
			RainPct: at(body.Daily.RainPct, i), ET0MM: at(body.Daily.ET0, i), WindKmh: at(body.Daily.Wind, i), RHMin: at(body.Daily.RHMin, i),
			Sunrise: clock(body.Daily.Sunrise, i), Sunset: clock(body.Daily.Sunset, i)}
		if d < today {
			sum.Past = append(sum.Past, day)
		} else {
			sum.Forecast = append(sum.Forecast, day)
		}
	}
	if len(sum.Forecast) == 0 {
		return nil, fmt.Errorf("%w: empty forecast", ErrUnavailable)
	}
	c.mu.Lock()
	if c.cache == nil {
		c.cache = map[string]cached{}
	}
	c.cache[key(lat, lon)] = cached{at: time.Now(), sum: sum}
	c.mu.Unlock()
	return sum, nil
}
