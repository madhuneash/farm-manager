package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Place is one match for a typed place name: a village, town or district.
type Place struct {
	Name      string  `json:"name"`
	State     string  `json:"state"`    // admin1
	District  string  `json:"district"` // admin2
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// GeocodeURL is Open-Meteo's free place search (no key), the same service the forecasts come from.
var GeocodeURL = "https://geocoding-api.open-meteo.com/v1/search"

// Geocode finds places by name, limited to one country when country (ISO code) is given.
// Only the typed place name and country leave the server.
func Geocode(ctx context.Context, name, country string) ([]Place, error) {
	name = strings.TrimSpace(name)
	if len([]rune(name)) < 2 {
		return nil, fmt.Errorf("type at least two letters of the place")
	}
	q := url.Values{"name": {name}, "count": {"8"}, "language": {"en"}, "format": {"json"}}
	if country != "" {
		q.Set("countryCode", strings.ToUpper(country))
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, GeocodeURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, &UnreachableError{Err: err}
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the place search answered %d", res.StatusCode)
	}
	var body struct {
		Results []struct {
			Name      string  `json:"name"`
			Admin1    string  `json:"admin1"`
			Admin2    string  `json:"admin2"`
			Country   string  `json:"country"`
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("the place search answered in an unexpected way")
	}
	out := []Place{}
	for _, r := range body.Results {
		out = append(out, Place{Name: r.Name, State: r.Admin1, District: plainDistrict(r.Admin2), Country: r.Country, Latitude: r.Latitude, Longitude: r.Longitude})
	}
	return out, nil
}

// plainDistrict drops a trailing "district" ("Coimbatore district" -> "Coimbatore"), as alerts and
// searches add the word themselves.
func plainDistrict(s string) string {
	s = strings.TrimSpace(s)
	if l := strings.ToLower(s); strings.HasSuffix(l, " district") {
		return strings.TrimSpace(s[:len(s)-len(" district")])
	}
	return s
}

// UnreachableError is a place search that never got an answer; its message is for people, Err for the log.
type UnreachableError struct{ Err error }

func (e *UnreachableError) Error() string {
	return "the place search couldn't be reached: check the internet connection, or type the district and location yourself"
}

func (e *UnreachableError) Unwrap() error { return e.Err }
