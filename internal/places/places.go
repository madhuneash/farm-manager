// Package places finds shops near the farm with Google's Places API (New): name, address, phone,
// star rating, number of reviews and a few review texts.
//
// It needs a Google Cloud key with the Places API (New) turned on and billing set up; Google gives a
// free monthly allowance. Google's terms don't let apps store this data, so callers show it and pass it
// on as it comes, and keep nothing but each place's ID.
package places

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

// DefaultURL is Google's Places API (New).
const DefaultURL = "https://places.googleapis.com"

// ErrKey means Google refused the key: wrong, restricted to other APIs, or billing not set up.
var ErrKey = errors.New("Google refused the Maps key: check that it is right, that Places API (New) is turned on for its project, and that billing is set up")

// fields are what each search returns. Phone numbers, ratings and reviews are in Google's higher price
// tiers; the free monthly allowance covers a weekly check easily.
const fields = "places.id,places.displayName,places.formattedAddress,places.nationalPhoneNumber,places.internationalPhoneNumber," +
	"places.rating,places.userRatingCount,places.googleMapsUri,places.location,places.businessStatus,places.reviews"

// Client calls the Places API with one key.
type Client struct {
	key  string
	base string
	http *http.Client
}

// New makes a client; base may be empty for Google's service.
func New(key, base string) *Client {
	if base == "" {
		base = DefaultURL
	}
	return &Client{key: key, base: strings.TrimRight(base, "/"), http: &http.Client{Timeout: 30 * time.Second}}
}

// Review is one customer review as Google shows it.
type Review struct {
	Rating int    `json:"rating"`
	Text   string `json:"text"`
	When   string `json:"when"` // e.g. "2 months ago"
}

// Shop is one place Google found.
type Shop struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Address    string   `json:"address"`
	Phone      string   `json:"phone"`
	Rating     float64  `json:"rating"`
	Reviews    int      `json:"reviews"`
	MapsURL    string   `json:"maps_url"`
	DistanceKm float64  `json:"distance_km"`
	Closed     bool     `json:"closed"` // closed for good or for now
	Said       []Review `json:"said"`
}

// Search finds places for a text query such as "poultry feed shop", near a point, nearest first. radiusKm
// biases the search toward that circle (Google allows up to 50 km).
func (c *Client) Search(ctx context.Context, query string, lat, lon, radiusKm float64) ([]Shop, error) {
	body := map[string]any{"textQuery": query, "pageSize": 10,
		"locationBias": map[string]any{"circle": map[string]any{
			"center": map[string]float64{"latitude": lat, "longitude": lon}, "radius": math.Min(radiusKm, 50) * 1000}}}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/places:searchText", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", c.key)
	req.Header.Set("X-Goog-FieldMask", fields)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Google Maps didn't answer: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized ||
		(resp.StatusCode == http.StatusBadRequest && bytes.Contains(raw, []byte("API key"))) {
		return nil, ErrKey
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, errors.New("Google Maps says the key's daily limit is used up; it resets tomorrow")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Google Maps answered %d", resp.StatusCode)
	}
	var out struct {
		Places []struct {
			ID          string `json:"id"`
			DisplayName struct {
				Text string `json:"text"`
			} `json:"displayName"`
			Address  string  `json:"formattedAddress"`
			National string  `json:"nationalPhoneNumber"`
			Intl     string  `json:"internationalPhoneNumber"`
			Rating   float64 `json:"rating"`
			Count    int     `json:"userRatingCount"`
			Maps     string  `json:"googleMapsUri"`
			Status   string  `json:"businessStatus"`
			Location struct {
				Lat float64 `json:"latitude"`
				Lon float64 `json:"longitude"`
			} `json:"location"`
			Reviews []struct {
				Rating int    `json:"rating"`
				When   string `json:"relativePublishTimeDescription"`
				Text   struct {
					Text string `json:"text"`
				} `json:"text"`
				Original struct {
					Text string `json:"text"`
				} `json:"originalText"`
			} `json:"reviews"`
		} `json:"places"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("Google Maps sent an answer the app couldn't read")
	}
	shops := []Shop{}
	for _, p := range out.Places {
		if p.ID == "" || p.DisplayName.Text == "" {
			continue
		}
		s := Shop{ID: p.ID, Name: p.DisplayName.Text, Address: p.Address, Phone: p.National, Rating: p.Rating, Reviews: p.Count,
			MapsURL: p.Maps, Closed: p.Status == "CLOSED_PERMANENTLY" || p.Status == "CLOSED_TEMPORARILY"}
		if s.Phone == "" {
			s.Phone = p.Intl
		}
		if p.Location.Lat != 0 || p.Location.Lon != 0 {
			s.DistanceKm = math.Round(km(lat, lon, p.Location.Lat, p.Location.Lon)*10) / 10
		}
		for _, r := range p.Reviews {
			t := strings.TrimSpace(r.Text.Text)
			if t == "" {
				t = strings.TrimSpace(r.Original.Text)
			}
			if t == "" {
				continue
			}
			if len([]rune(t)) > 300 {
				t = string([]rune(t)[:300]) + "…"
			}
			s.Said = append(s.Said, Review{Rating: r.Rating, Text: t, When: r.When})
			if len(s.Said) == 3 {
				break
			}
		}
		shops = append(shops, s)
	}
	return shops, nil
}

// Merge joins results of several searches: each place once, open ones first, then nearest.
func Merge(lists ...[]Shop) []Shop {
	seen := map[string]bool{}
	out := []Shop{}
	for _, l := range lists {
		for _, s := range l {
			if !seen[s.ID] {
				seen[s.ID] = true
				out = append(out, s)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Closed != out[j].Closed {
			return !out[i].Closed
		}
		return out[i].DistanceKm < out[j].DistanceKm
	})
	return out
}

// km is the straight-line distance between two points.
func km(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371.0
	p1, p2 := lat1*math.Pi/180, lat2*math.Pi/180
	dp, dl := (lat2-lat1)*math.Pi/180, (lon2-lon1)*math.Pi/180
	a := math.Sin(dp/2)*math.Sin(dp/2) + math.Cos(p1)*math.Cos(p2)*math.Sin(dl/2)*math.Sin(dl/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}
