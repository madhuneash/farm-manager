package demo

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/weather"
)

// The demo asks no outside service, so its places and its weather are made up too. The search offers these whatever is typed.

type spot struct {
	Kind      string  `json:"kind"`
	ID        string  `json:"id"`
	Main      string  `json:"main"`
	Secondary string  `json:"secondary"`
	Name      string  `json:"name"`
	District  string  `json:"district"`
	State     string  `json:"state"`
	Address   string  `json:"address"`
	Source    string  `json:"source"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	warmer    float64 // than the farm, in degrees
	rain      float64 // mm on its wet day
}

func made(name, about string, lat, warmer, rain float64) spot {
	return spot{Kind: "google", ID: name, Main: name, Secondary: about, Name: name, State: "Tamil Nadu", Address: name + ", " + about, Source: "demo",
		Latitude: lat, Longitude: 80, warmer: warmer, rain: rain}
}

var spots = []spot{
	made("Exampleville", "made-up town, where the farm is", 12, 0, 14),
	made("Sample Hills", "made-up hill town", 11, -11, 24),
	made("Port Example", "made-up town by the sea", 13, -3, 52),
}

func findPlaces(w http.ResponseWriter, r *http.Request) {
	q, out := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q"))), []spot{}
	for _, s := range spots {
		if q != "" && strings.Contains(strings.ToLower(s.Name), q) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		out = spots
	}
	tell(w, out)
}

func pickPlace(w http.ResponseWriter, r *http.Request) {
	for _, s := range spots {
		if s.ID == r.URL.Query().Get("id") {
			tell(w, s)
			return
		}
	}
	say(w, http.StatusNotFound, "Choose one of the made-up places in the list.")
}

func tell(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

// sky is the last two weeks and the next one: warm days, a hot spell the day after tomorrow, then rain.
func (h *Host) sky(lat, lon float64) *weather.Summary {
	at := spots[0]
	for _, s := range spots {
		if math.Abs(s.Latitude-lat) < math.Abs(at.Latitude-lat) {
			at = s
		}
	}
	now := h.Now()
	out := &weather.Summary{Latitude: lat, Longitude: lon, Today: now.Format("2006-01-02"), FetchedAt: now.UTC().Format(time.RFC3339), Source: "made up for this demo"}
	for n := -weather.PastDays; n < 7; n++ {
		d := weather.Day{Date: now.AddDate(0, 0, n).Format("2006-01-02"), TMaxC: 32 + at.warmer + float64((n+14)%3), TMinC: 23 + at.warmer + float64((n+14)%2),
			ET0MM: 4.6 + at.warmer/8, WindKmh: 14, RHMin: 48, RainPct: 10, Sunrise: "06:20", Sunset: "18:05"}
		switch n {
		case -9, -4:
			d.RainMM = 6
		case 2, 3:
			d.TMaxC += 5
		case 5:
			d.TMaxC -= 4
			d.RainMM, d.RainPct, d.RHMin = at.rain, 80, 70
		}
		if n < 0 {
			out.Past = append(out.Past, d)
		} else {
			out.Forecast = append(out.Forecast, d)
		}
	}
	return out
}
