package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farmsync"
	"github.com/madhuneash/farm-manager/internal/weather"
)

// spot is one answer to a place search, from whichever source found it.
type spot struct {
	Name      string  `json:"name"`
	Address   string  `json:"address,omitempty"`
	State     string  `json:"state"`
	District  string  `json:"district"`
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Source    string  `json:"source"` // google | open-meteo | pin
}

// geocode finds a typed village, town or district, so a farm can be placed for weather, local alerts and nearby
// shops. It also takes a point: "10.8773, 79.0943" or a Google Maps link to a dropped pin. A paired phone asks
// its laptop, which holds the Google key.
func (s *Server) geocode(w http.ResponseWriter, r *http.Request, u account.User) {
	q, country := r.URL.Query().Get("q"), r.URL.Query().Get("country")
	if s.Places == nil && s.linkPaired(r.Context()) {
		if _, _, ok := s.pointIn(r.Context(), q); !ok {
			body, _ := json.Marshal(map[string]string{"q": q, "country": country})
			code, reply, err := s.LinkClient.Ask(r.Context(), "geocode", body)
			if err == nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(code)
				w.Write(reply)
				return
			}
			if !errors.Is(err, farmsync.ErrNotPaired) && s.Log != nil {
				s.Log.Warn("place search on the laptop", "err", err)
			}
		}
	}
	code, out := s.findPlace(r.Context(), q, country)
	writeJSON(w, code, out)
}

func (s *Server) findPlace(ctx context.Context, q, country string) (int, any) {
	q = strings.TrimSpace(q)
	if len(q) > 500 {
		q = q[:500]
	}
	if lat, lon, ok := s.pointIn(ctx, q); ok {
		return http.StatusOK, []spot{{Name: fmt.Sprintf("Pinned point %.5f, %.5f", lat, lon), Latitude: lat, Longitude: lon, Source: "pin"}}
	}
	if s.Places != nil {
		found, err := s.Places.Find(ctx, q, country)
		if err == nil && len(found) > 0 {
			out := []spot{}
			for _, f := range found {
				out = append(out, spot{Name: f.Name, Address: f.Address, State: f.State, District: f.District, Country: f.Country,
					Latitude: f.Latitude, Longitude: f.Longitude, Source: "google"})
			}
			return http.StatusOK, out
		}
		if err != nil && s.Log != nil {
			s.Log.Warn("Google place search", "err", err)
		}
	}
	places, err := weather.Geocode(ctx, q, country)
	if err != nil {
		var ue *weather.UnreachableError
		if errors.As(err, &ue) && s.Log != nil {
			s.Log.Warn("place search unreachable", "err", ue.Err)
		}
		return http.StatusBadGateway, map[string]string{"error": err.Error()}
	}
	out := []spot{}
	for _, p := range places {
		out = append(out, spot{Name: p.Name, State: p.State, District: p.District, Country: p.Country, Latitude: p.Latitude, Longitude: p.Longitude, Source: "open-meteo"})
	}
	return http.StatusOK, out
}

// linkGeocode answers a paired phone's place search.
func (s *Server) linkGeocode(ctx context.Context, body []byte) (int, []byte) {
	var in struct{ Q, Country string }
	if err := json.Unmarshal(body, &in); err != nil {
		b, _ := json.Marshal(map[string]string{"error": "the request is malformed"})
		return http.StatusBadRequest, b
	}
	code, out := s.findPlace(ctx, in.Q, in.Country)
	b, _ := json.Marshal(out)
	return code, b
}

var (
	plainPoint = regexp.MustCompile(`^\s*(-?\d{1,2}(?:\.\d+)?)\s*[,\s]\s*(-?\d{1,3}(?:\.\d+)?)\s*$`)
	linkPoints = []*regexp.Regexp{
		regexp.MustCompile(`!3d(-?\d+\.\d+)!4d(-?\d+\.\d+)`), // the pin itself, in place links
		regexp.MustCompile(`[?&](?:q|query|ll|destination|center)=(-?\d+\.\d+)(?:,|%2C)\s*(-?\d+\.\d+)`),
		regexp.MustCompile(`/(?:place|search|dir)/(-?\d+\.\d+)(?:,|%2C)\+?(-?\d+\.\d+)`),
		regexp.MustCompile(`@(-?\d+\.\d+),(-?\d+\.\d+)`), // where the map was looking
	}
)

// pointIn reads a latitude and longitude from typed numbers or a Google Maps link, following a short link
// (maps.app.goo.gl) to the full one.
func (s *Server) pointIn(ctx context.Context, q string) (float64, float64, bool) {
	if m := plainPoint.FindStringSubmatch(q); m != nil {
		return checkPoint(m[1], m[2])
	}
	if !strings.Contains(q, "google.") && !strings.Contains(q, "goo.gl") {
		return 0, 0, false
	}
	if lat, lon, ok := pointInLink(q); ok {
		return lat, lon, true
	}
	if u, err := url.Parse(strings.TrimSpace(q)); err == nil && (u.Host == "maps.app.goo.gl" || u.Host == "goo.gl") {
		if full := expandShort(ctx, u.String()); full != "" {
			return pointInLink(full)
		}
	}
	return 0, 0, false
}

func pointInLink(link string) (float64, float64, bool) {
	for _, re := range linkPoints {
		if m := re.FindStringSubmatch(link); m != nil {
			return checkPoint(m[1], m[2])
		}
	}
	return 0, 0, false
}

func checkPoint(a, b string) (float64, float64, bool) {
	lat, err1 := strconv.ParseFloat(a, 64)
	lon, err2 := strconv.ParseFloat(b, 64)
	if err1 != nil || err2 != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 || (lat == 0 && lon == 0) {
		return 0, 0, false
	}
	return lat, lon, true
}

// expandShort follows a short Maps link's redirects, only between Google's own hosts, to the full link.
func expandShort(ctx context.Context, link string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	last := ""
	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		h := req.URL.Hostname()
		if len(via) > 5 || !(h == "goo.gl" || strings.HasSuffix(h, ".goo.gl") || h == "google.com" || strings.HasSuffix(h, ".google.com") || strings.HasPrefix(h, "www.google.")) {
			return http.ErrUseLastResponse
		}
		last = req.URL.String()
		if _, _, ok := pointInLink(last); ok {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return ""
	}
	resp, err := client.Do(req)
	if err == nil {
		resp.Body.Close()
	}
	return last
}
