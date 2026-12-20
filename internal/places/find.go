package places

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// Spot is a place found by name: a village, town or address, with its state and district.
type Spot struct {
	Name      string  `json:"name"`
	Address   string  `json:"address"`
	State     string  `json:"state"`
	District  string  `json:"district"`
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// Find looks a place up by name, such as a village, limited to one country when given (ISO code). It finds
// small villages that free place lists miss.
func (c *Client) Find(ctx context.Context, text, country string) ([]Spot, error) {
	body := map[string]any{"textQuery": text, "languageCode": "en", "pageSize": 5}
	if country != "" {
		body["regionCode"] = strings.ToUpper(country)
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/places:searchText", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", c.key)
	// Only names, addresses and positions: Google's cheapest tier for this search.
	req.Header.Set("X-Goog-FieldMask", "places.displayName,places.formattedAddress,places.location,places.addressComponents")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Google Maps didn't answer: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrKey
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Google Maps answered %d", resp.StatusCode)
	}
	var out struct {
		Places []gPlace `json:"places"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("Google Maps sent an answer the app couldn't read")
	}
	spots := []Spot{}
	for _, p := range out.Places {
		if sp, ok := p.spot(); ok {
			spots = append(spots, sp)
		}
	}
	return spots, nil
}

// gPlace is a place as Google sends it, with only the fields the app asks for.
type gPlace struct {
	DisplayName struct {
		Text string `json:"text"`
	} `json:"displayName"`
	Address  string `json:"formattedAddress"`
	Location struct {
		Lat float64 `json:"latitude"`
		Lon float64 `json:"longitude"`
	} `json:"location"`
	Parts []struct {
		Long  string   `json:"longText"`
		Short string   `json:"shortText"`
		Types []string `json:"types"`
	} `json:"addressComponents"`
}

func (p gPlace) spot() (Spot, bool) {
	{
		if p.Location.Lat == 0 && p.Location.Lon == 0 {
			return Spot{}, false
		}
		part := map[string]string{}
		for _, a := range p.Parts {
			for _, t := range a.Types {
				if t == "country" {
					part[t] = a.Short
				} else if part[t] == "" {
					part[t] = a.Long
				}
			}
		}
		// The district is the second level in most countries; in India Google puts it at the third.
		district := part["administrative_area_level_2"]
		if part["country"] == "IN" && part["administrative_area_level_3"] != "" || district == "" {
			district = part["administrative_area_level_3"]
		}
		return Spot{Name: p.DisplayName.Text, Address: plusCode.ReplaceAllString(p.Address, ""), State: part["administrative_area_level_1"],
			District: plainDistrict(district), Country: part["country"], Latitude: p.Location.Lat, Longitude: p.Location.Lon}, true
	}
}

// plusCode is the short grid code Google puts before some addresses ("9H9W+28J, Thiruvaiyaru…"): no help to a farmer.
var plusCode = regexp.MustCompile(`^[23456789CFGHJMPQRVWX]{4,8}\+[23456789CFGHJMPQRVWX]{2,3},?\s*`)

func plainDistrict(s string) string {
	s = strings.TrimSpace(s)
	for _, suf := range []string{" District", " district", " Division", " division"} {
		s = strings.TrimSuffix(s, suf)
	}
	return s
}
