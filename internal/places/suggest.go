package places

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Suggestion is one place Google offers while the farmer is still typing.
type Suggestion struct {
	ID        string  `json:"id"`
	Km        float64 `json:"km,omitempty"`
	Main      string  `json:"main"`
	Secondary string  `json:"secondary"`
}

// Suggest offers places for what has been typed so far, favouring ones within about 100 km of lat, lon when
// known. Pass the same session for one search, ended by Place, so Google bills it as one lookup.
func (c *Client) Suggest(ctx context.Context, input, country, session string, lat, lon float64) ([]Suggestion, error) {
	body := map[string]any{"input": input, "languageCode": "en"}
	if country != "" {
		body["includedRegionCodes"] = []string{strings.ToLower(country)}
	}
	if session != "" {
		body["sessionToken"] = session
	}
	if lat != 0 || lon != 0 {
		body["locationBias"] = map[string]any{"circle": map[string]any{"center": map[string]float64{"latitude": lat, "longitude": lon}, "radius": 50000.0}}
		body["origin"] = map[string]float64{"latitude": lat, "longitude": lon} // so each suggestion carries its distance
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/places:autocomplete", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", c.key)
	var out struct {
		Suggestions []struct {
			Place *struct {
				ID       string `json:"placeId"`
				Distance int    `json:"distanceMeters"`
				Format   struct {
					Main struct {
						Text string `json:"text"`
					} `json:"mainText"`
					Secondary struct {
						Text string `json:"text"`
					} `json:"secondaryText"`
				} `json:"structuredFormat"`
			} `json:"placePrediction"`
		} `json:"suggestions"`
	}
	if err := c.do(req, &out); err != nil {
		return nil, err
	}
	list := []Suggestion{}
	for _, s := range out.Suggestions {
		if s.Place != nil && s.Place.ID != "" {
			list = append(list, Suggestion{ID: s.Place.ID, Km: float64(s.Place.Distance) / 1000, Main: s.Place.Format.Main.Text, Secondary: s.Place.Format.Secondary.Text})
		}
	}
	// Nearest to the farm first; places with no distance keep Google's order after them.
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i].Km, list[j].Km
		return a > 0 && (b == 0 || a < b)
	})
	return list, nil
}

var placeID = regexp.MustCompile(`^[A-Za-z0-9_-]{10,300}$`)

// Place gives a suggested place's position, state and district, ending the session.
func (c *Client) Place(ctx context.Context, id, session string) (Spot, error) {
	if !placeID.MatchString(id) {
		return Spot{}, errors.New("that place isn't known")
	}
	u := c.base + "/v1/places/" + id + "?languageCode=en"
	if session != "" {
		u += "&sessionToken=" + url.QueryEscape(session)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return Spot{}, err
	}
	req.Header.Set("X-Goog-Api-Key", c.key)
	req.Header.Set("X-Goog-FieldMask", "displayName,formattedAddress,location,addressComponents")
	var p gPlace
	if err := c.do(req, &p); err != nil {
		return Spot{}, err
	}
	sp, ok := p.spot()
	if !ok {
		return Spot{}, errors.New("Google Maps has no position for that place")
	}
	return sp, nil
}

// do sends a request and reads its JSON answer, turning Google's refusals into plain errors.
func (c *Client) do(req *http.Request, into any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("Google Maps didn't answer: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	switch {
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized:
		return ErrKey
	case resp.StatusCode == http.StatusTooManyRequests:
		return errors.New("Google Maps' daily limit for this key is used up")
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("Google Maps answered %d", resp.StatusCode)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return errors.New("Google Maps sent an answer the app couldn't read")
	}
	return nil
}
