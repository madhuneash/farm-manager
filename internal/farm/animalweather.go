package farm

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/weather"
)

// THI is the temperature-humidity index for the hottest hour. Studies of cattle and buffalo in India find comfort
// below about 72, moderate stress to 80 and severe stress above (e.g. Indian Journal of Animal Sciences).
func THI(c, rh float64) float64 {
	return (1.8*c + 32) - (0.55-0.0055*rh)*(1.8*c-26)
}

// WeatherDay is one day as the animals feel it.
type WeatherDay struct {
	weather.Day
	THI  int    `json:"thi"`
	Heat string `json:"heat"` // ok | warm | hot | danger, for the animals kept
	Rain string `json:"rain"` // ok | wet | heavy
}

// WeatherWarning is what to get ready before a hot, wet, cold or windy spell.
type WeatherWarning struct {
	Kind    string   `json:"kind"` // heat | rain | cold | wind
	Level   string   `json:"level"`
	Date    string   `json:"date"`
	Until   string   `json:"until"`
	Title   string   `json:"title"`
	Detail  string   `json:"detail"`
	Species []string `json:"species"`
	Steps   []string `json:"steps"`
	Remind  bool     `json:"remind"` // unusual enough to be told on Today
}

// AnimalWeather is the week ahead for the animals.
type AnimalWeather struct {
	Place     bool             `json:"place"`      // the farm's place is set, or another was asked for
	PlaceName string           `json:"place_name"` // where this forecast is for
	Elsewhere bool             `json:"elsewhere"`  // it is for a place looked up, not the farm's own
	FarmPlace string           `json:"farm_place"` // the farm's own place, empty when not set
	Latitude  *float64         `json:"latitude"`   // the farm's, rounded, so a search offers near places first
	Longitude *float64         `json:"longitude"`
	Days      []WeatherDay     `json:"days"`
	Warnings  []WeatherWarning `json:"warnings"`
	Source    string           `json:"source"`
}

var ruminants = map[string]bool{"cow": true, "buffalo": true, "goat": true, "sheep": true}

// heatFor is how hard a day is on a species, 0 to 3.
func heatFor(sp, category string, d weather.Day) int {
	if ruminants[sp] || sp == "horse" {
		thi := THI(d.TMaxC, d.RHMin)
		up := 0.0
		if sp == "goat" || sp == "sheep" || sp == "horse" {
			up = 3 // they stand heat better than cattle
		}
		switch {
		case thi >= 84+up:
			return 3
		case thi >= 80+up:
			return 2
		case thi >= 72+up:
			return 1
		}
		return 0
	}
	if category != "poultry" && sp != "pig" && sp != "rabbit" && sp != "dog" {
		return 0 // fish and bees are watched through water tests and hive checks
	}
	switch { // birds, pigs and rabbits hardly sweat: warm from 30 °C, in danger near 38
	case d.TMaxC >= 38:
		return 3
	case d.TMaxC >= 35:
		return 2
	case d.TMaxC >= 31:
		return 1
	}
	return 0
}

// Spot is another place whose weather the farmer wants to see. Looking changes nothing about the farm.
type Spot struct {
	Name                string
	Latitude, Longitude float64
}

// placeName is what to call the farm's place: its district, else its state, else the point itself.
func placeName(district, region string, lat, lon float64) string {
	for _, n := range []string{district, region} {
		if n = strings.TrimSpace(n); n != "" {
			return n
		}
	}
	return fmt.Sprintf("%.2f, %.2f", lat, lon)
}

// AnimalWeather judges the forecast for the animals on the farm, where the farm is or, with at, in another place.
// Without network only a forecast fetched before is used.
func (s *Store) AnimalWeather(ctx context.Context, farmID string, at *Spot, network bool) (AnimalWeather, error) {
	out := AnimalWeather{Days: []WeatherDay{}, Warnings: []WeatherWarning{}}
	land, err := s.GetLand(ctx, farmID)
	if err != nil {
		return out, err
	}
	var here Spot
	if land.Latitude != nil && land.Longitude != nil {
		var region string
		if err := s.DB.QueryRowContext(ctx, `SELECT region FROM farms WHERE id=?`, farmID).Scan(&region); err != nil {
			return out, err
		}
		here = Spot{Name: placeName(land.District, region, *land.Latitude, *land.Longitude), Latitude: *land.Latitude, Longitude: *land.Longitude}
		lat, lon := weather.Round(here.Latitude), weather.Round(here.Longitude)
		out.FarmPlace, out.Latitude, out.Longitude = here.Name, &lat, &lon
	} else if at == nil {
		return out, nil
	}
	if at != nil {
		if math.IsNaN(at.Latitude) || math.IsNaN(at.Longitude) || math.Abs(at.Latitude) > 90 || math.Abs(at.Longitude) > 180 {
			return out, Invalid("that place has no usable position; choose another")
		}
		here = Spot{Name: placeName(at.Name, "", at.Latitude, at.Longitude), Latitude: at.Latitude, Longitude: at.Longitude}
		out.Elsewhere = true
	}
	out.Place, out.PlaceName = true, here.Name
	if s.Weather == nil {
		return out, nil
	}
	sum := s.Weather.Cached(here.Latitude, here.Longitude)
	if sum == nil && network {
		if sum, err = s.Weather.Get(ctx, here.Latitude, here.Longitude); err != nil {
			return out, nil // shown as "no forecast right now"
		}
	}
	if sum == nil {
		return out, nil
	}
	counts, err := s.HeadCounts(ctx, farmID)
	if err != nil {
		return out, err
	}
	kept := map[string]string{}
	for sp, c := range counts {
		if c.Total > 0 {
			if x, err := s.SpeciesFor(ctx, s.DB, farmID, sp); err == nil {
				kept[sp] = x.Category
			}
		}
	}
	batches, err := s.ListBatches(ctx, farmID, "", "active", "")
	if err != nil {
		return out, err
	}
	chicks := false
	for _, b := range batches {
		chicks = chicks || b.Stage == "brooding" && b.LiveCount > 0
	}
	out.Source = sum.Source
	out.Days, out.Warnings = judgeWeather(sum, kept, chicks)
	return out, nil
}

func judgeWeather(sum *weather.Summary, kept map[string]string, chicks bool) ([]WeatherDay, []WeatherWarning) {
	days, warns := []WeatherDay{}, []WeatherWarning{}
	usual := 0.0
	for _, d := range sum.Past {
		usual += d.TMaxC
	}
	if n := len(sum.Past); n > 0 {
		usual /= float64(n)
	}
	words := []string{"ok", "warm", "hot", "danger"}
	var hot, wet, cold, windy []weather.Day
	worst := 0
	felt := map[string]bool{}
	unusual := false
	for _, d := range sum.Forecast {
		most := 0
		for sp, cat := range kept {
			h := heatFor(sp, cat, d)
			if h >= 2 {
				felt[sp] = true
			}
			most = max(most, h)
		}
		w := WeatherDay{Day: d, THI: int(math.Round(THI(d.TMaxC, d.RHMin))), Heat: words[most], Rain: "ok"}
		if most >= 2 {
			hot = append(hot, d)
			worst = max(worst, most)
			unusual = unusual || most == 3 || (usual > 0 && d.TMaxC >= usual+2)
		}
		likely := d.RainPct == 0 || d.RainPct >= 50
		switch {
		case d.RainMM >= 40 && likely:
			w.Rain = "heavy"
			wet = append(wet, d)
		case d.RainMM >= 10 && likely:
			w.Rain = "wet"
		}
		if chicks && d.TMinC < 18 {
			cold = append(cold, d)
		}
		if d.WindKmh >= 50 {
			windy = append(windy, d)
		}
		days = append(days, w)
	}
	if len(kept) == 0 {
		return days, warns
	}
	names := func(m map[string]bool) []string {
		out := []string{}
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	spell := func(list []weather.Day) (string, string, string) {
		from, to := list[0].Date, list[len(list)-1].Date
		if from == to {
			return from, to, "on " + shortDate(from)
		}
		return from, to, shortDate(from) + " to " + shortDate(to)
	}
	birds, big := false, false
	for sp, cat := range kept {
		birds = birds || cat == "poultry"
		big = big || ruminants[sp] || sp == "pig" || sp == "horse"
	}
	if len(hot) > 0 {
		from, to, when := spell(hot)
		top := 0.0
		for _, d := range hot {
			top = math.Max(top, d.TMaxC)
		}
		w := WeatherWarning{Kind: "heat", Level: "warn", Date: from, Until: to, Species: names(felt), Remind: unusual,
			Title: fmt.Sprintf("Hot for your animals %s: up to %.0f °C", when, top), Detail: "Heat cuts eating, milk and eggs before it makes animals ill. Get ready the evening before.",
			Steps: []string{"Give clean, cool water all day, and fill it again at noon", "Feed early in the morning and after sunset, not at midday", "Give shade and moving air, and don't crowd them"}}
		if worst == 3 {
			w.Level = "alert"
			w.Detail = "This heat can kill. Watch for open-mouth breathing, drooling and animals lying apart."
		}
		if birds && (felt["chicken"] || felt["duck"] || felt["quail"] || felt["turkey"]) {
			w.Steps = append(w.Steps, "Birds: wet the roof or hang wet sacks on the open sides, and add electrolytes to the water")
		}
		if felt["cow"] || felt["buffalo"] {
			w.Steps = append(w.Steps, "Cattle: sprinkle water on the back at noon. Buffaloes need a wallow or two baths a day")
		}
		w.Steps = append(w.Steps, "Don't move, vaccinate or deworm in the heat of the day")
		warns = append(warns, w)
	}
	if len(wet) > 0 {
		from, to, when := spell(wet)
		mm := 0.0
		for _, d := range wet {
			mm = math.Max(mm, d.RainMM)
		}
		w := WeatherWarning{Kind: "rain", Level: "warn", Date: from, Until: to, Species: names(boolKeys(kept)), Remind: true,
			Title: fmt.Sprintf("Heavy rain %s: about %.0f mm in a day", when, mm), Detail: "Wet floors and mouldy feed bring disease within days.",
			Steps: []string{"Mend roof leaks and clear the drains around the sheds", "Lift feed and litter off the floor and cover them", "Keep animals off low ground, and tie none near water or under a lone tree"}}
		if birds {
			w.Steps = append(w.Steps, "Birds: put down dry litter and stir it daily. Wet litter brings coccidiosis")
		}
		if big {
			w.Steps = append(w.Steps, "Give dry fodder: a sudden feed of wet young grass causes bloat", "After the rain, check feet, and ask the vet about HS and other rainy-season vaccines")
		}
		warns = append(warns, w)
	}
	if len(cold) > 0 {
		from, to, when := spell(cold)
		low := 99.0
		for _, d := range cold {
			low = math.Min(low, d.TMinC)
		}
		warns = append(warns, WeatherWarning{Kind: "cold", Level: "warn", Date: from, Until: to, Species: []string{}, Remind: true,
			Title: fmt.Sprintf("Cold nights for chicks %s: down to %.0f °C", when, low), Detail: "Chilled chicks crowd, stop eating and die in heaps.",
			Steps: []string{"Lower the lamp or add another, and watch how the chicks spread out", "Close the windward side, but leave air at the top", "Give dry litter 5 cm deep"}})
	}
	if len(windy) > 0 {
		from, to, when := spell(windy)
		warns = append(warns, WeatherWarning{Kind: "wind", Level: "warn", Date: from, Until: to, Species: names(boolKeys(kept)), Remind: true,
			Title: "Strong wind " + when, Detail: "Loose roof sheets injure animals.", Steps: []string{"Tie down roof sheets and nets", "Cut branches that hang over sheds", "Bring animals in early and store water in case the power fails"}})
	}
	return days, warns
}

func boolKeys(m map[string]string) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}
