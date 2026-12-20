package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farmsync"
	"github.com/madhuneash/farm-manager/internal/places"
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
// shops. It also takes a point: "10.8773, 79.0943" or a Google Maps link to a dropped pin.
func (s *Server) geocode(w http.ResponseWriter, r *http.Request, u account.User) {
	s.geoRoute(w, r, "find")
}

// geocodeSuggest offers places while the farmer types: Google's suggestions, or for an Indian PIN code the
// villages under it.
func (s *Server) geocodeSuggest(w http.ResponseWriter, r *http.Request, u account.User) {
	s.geoRoute(w, r, "suggest")
}

// geocodePlace gives the position of a picked suggestion.
func (s *Server) geocodePlace(w http.ResponseWriter, r *http.Request, u account.User) {
	s.geoRoute(w, r, "place")
}

// geoRoute answers a place request here, or on the paired laptop, which holds the Google key, when this
// is a phone without one.
func (s *Server) geoRoute(w http.ResponseWriter, r *http.Request, op string) {
	q := r.URL.Query()
	_, _, isPoint := s.pointIn(r.Context(), q.Get("q"))
	if s.Places == nil && !(op == "find" && isPoint) && s.linkPaired(r.Context()) {
		body, _ := json.Marshal(map[string]string{"op": op, "query": q.Encode()})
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
	code, out := s.geoDo(r.Context(), op, q)
	writeJSON(w, code, out)
}

// geoDo runs one place request.
func (s *Server) geoDo(ctx context.Context, op string, q url.Values) (int, any) {
	text := strings.TrimSpace(q.Get("q"))
	switch op {
	case "suggest":
		return s.suggestPlaces(ctx, text, q)
	case "place":
		return s.pickedPlace(ctx, q)
	}
	return s.findPlace(ctx, text, q.Get("country"))
}

// suggestion is one offer while typing: a Google place (id) or a village under a PIN code.
type suggestion struct {
	Kind      string  `json:"kind"` // google | pin
	ID        string  `json:"id,omitempty"`
	Main      string  `json:"main"`
	Secondary string  `json:"secondary"`
	Km        float64 `json:"km,omitempty"` // from the farm, when known
	Taluk     string  `json:"taluk,omitempty"`
	District  string  `json:"district,omitempty"`
	State     string  `json:"state,omitempty"`
	Pin       string  `json:"pin,omitempty"`
}

func (s *Server) suggestPlaces(ctx context.Context, text string, q url.Values) (int, any) {
	out := []suggestion{}
	country := strings.ToUpper(q.Get("country"))
	if pin, ok := places.IsPin(text); ok && (country == "" || country == "IN") {
		offices, err := places.PinOffices(ctx, pin)
		if err != nil {
			return http.StatusBadGateway, map[string]string{"error": err.Error()}
		}
		for _, o := range offices {
			out = append(out, suggestion{Kind: "pin", Main: o.Name, Secondary: joinNonEmpty(o.Taluk, o.District, o.State+" "+o.Pin),
				Taluk: o.Taluk, District: o.District, State: o.State, Pin: o.Pin})
		}
		return http.StatusOK, out
	}
	if len([]rune(text)) < 3 || s.Places == nil {
		return http.StatusOK, out
	}
	if _, _, ok := s.pointIn(ctx, text); ok {
		return http.StatusOK, out // a pasted link or point needs no suggestions: Find reads it
	}
	var lat, lon float64
	fmt.Sscanf(q.Get("near"), "%f,%f", &lat, &lon)
	list, err := s.Places.Suggest(ctx, text, country, q.Get("session"), lat, lon)
	if err != nil {
		return http.StatusBadGateway, map[string]string{"error": err.Error()}
	}
	for _, g := range list {
		out = append(out, suggestion{Kind: "google", ID: g.ID, Main: g.Main, Secondary: g.Secondary, Km: math.Round(g.Km)})
	}
	return http.StatusOK, out
}

// pickedPlace gives a suggestion's position: a Google place by id, or a village under a PIN code, found by name
// and kept to the PIN code's own district and state.
func (s *Server) pickedPlace(ctx context.Context, q url.Values) (int, any) {
	if id := q.Get("id"); id != "" {
		if s.Places == nil {
			return http.StatusBadGateway, map[string]string{"error": "place search needs a Google Maps key on the laptop"}
		}
		sp, err := s.Places.Place(ctx, id, q.Get("session"))
		if err != nil {
			return http.StatusBadGateway, map[string]string{"error": err.Error()}
		}
		return http.StatusOK, spot{Name: sp.Name, Address: sp.Address, State: sp.State, District: sp.District, Country: sp.Country,
			Latitude: sp.Latitude, Longitude: sp.Longitude, Source: "google"}
	}
	name, district, state, pin := q.Get("name"), q.Get("district"), q.Get("state"), q.Get("pin")
	if name == "" || len(name) > 120 {
		return http.StatusBadRequest, map[string]string{"error": "pick a place from the list"}
	}
	code, found := s.findPlace(ctx, joinNonEmpty(name, q.Get("taluk"), district, state+" "+pin), "IN")
	list, _ := found.([]spot)
	if code != http.StatusOK || len(list) == 0 {
		// Retry with the village and district only: some taluk names confuse the search.
		code, found = s.findPlace(ctx, joinNonEmpty(name, district, state), "IN")
		list, _ = found.([]spot)
	}
	if code != http.StatusOK || len(list) == 0 {
		return http.StatusNotFound, map[string]string{"error": "couldn't find " + name + " on the map: paste a Google Maps pin of the farm, or use the phone's location"}
	}
	best := list[0]
	if district != "" {
		best.District = district
	}
	if state != "" {
		best.State = state
	}
	best.Name = name
	if best.Address == "" {
		best.Address = joinNonEmpty(name, district, state+" "+pin)
	}
	return http.StatusOK, best
}

func joinNonEmpty(parts ...string) string {
	keep := []string{}
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			keep = append(keep, p)
		}
	}
	return strings.Join(keep, ", ")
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

// linkGeocode answers a paired phone's place request.
func (s *Server) linkGeocode(ctx context.Context, body []byte) (int, []byte) {
	var in struct{ Op, Query, Q, Country string }
	if err := json.Unmarshal(body, &in); err != nil {
		b, _ := json.Marshal(map[string]string{"error": "the request is malformed"})
		return http.StatusBadRequest, b
	}
	q, err := url.ParseQuery(in.Query)
	if err != nil {
		q = url.Values{}
	}
	if in.Op == "" { // an older phone
		in.Op = "find"
		q.Set("q", in.Q)
		q.Set("country", in.Country)
	}
	code, out := s.geoDo(ctx, in.Op, q)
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
