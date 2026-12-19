// Package plantcare works out the care schedule for an indoor plant: when to water, feed and repot,
// adjusted for the season, the light where it stands and the pot size. It is pure and has no I/O.
package plantcare

import (
	"fmt"
	"math"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Input describes one plant in one home.
type Input struct {
	Plant        catalog.HousePlant
	Today        string
	Latitude     *float64 // home location, for the season; nil = guess from Southern
	Southern     bool     // southern hemisphere (used when Latitude is nil)
	Light        string   // where it stands: low, medium, bright_indirect, direct ('' = as recommended)
	PotCm        float64  // pot diameter; 0 = unknown
	LastWatered  string
	LastFed      string
	LastRepotted string
	AcquiredOn   string
	OrganicFeed  bool // show the organic feed first
}

// Schedule is the plant's care right now.
type Schedule struct {
	Season      string           `json:"season"` // growing | rest | tropical
	SeasonNote  string           `json:"season_note"`
	WaterEvery  int              `json:"water_every_days"`
	NextWater   string           `json:"next_water"`
	WaterStatus string           `json:"water_status"` // due | soon | ok | unknown
	WaterNote   string           `json:"water_note"`
	FeedEvery   int              `json:"feed_every_days"` // 0 = don't feed now
	NextFeed    string           `json:"next_feed"`
	FeedStatus  string           `json:"feed_status"` // due | ok | resting
	Feed        catalog.FeedType `json:"feed"`
	FeedNote    string           `json:"feed_note"`
	RepotDue    string           `json:"repot_due"`
	RepotStatus string           `json:"repot_status"` // due | ok | unknown
	LightMatch  string           `json:"light_match"`  // good | too_dark | too_bright
	LightNote   string           `json:"light_note"`
	Tips        []string         `json:"tips"`
}

var lightRank = map[string]int{"low": 0, "medium": 1, "bright_indirect": 2, "direct": 3}

func parse(d string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", d)
	return t, err == nil
}

func addDays(d string, n int) string {
	t, ok := parse(d)
	if !ok {
		return ""
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}

func daysBetween(a, b string) int {
	ta, ok1 := parse(a)
	tb, ok2 := parse(b)
	if !ok1 || !ok2 {
		return 0
	}
	return int(math.Round(tb.Sub(ta).Hours() / 24))
}

// Season says whether plants are actively growing. Near the equator there is no real rest season.
func Season(today string, lat *float64, southern bool) string {
	t, ok := parse(today)
	if !ok {
		return "growing"
	}
	if lat != nil {
		if math.Abs(*lat) < 23.5 {
			return "tropical"
		}
		southern = *lat < 0
	}
	m := int(t.Month())
	if southern {
		m = (m+5)%12 + 1 // shift by six months
	}
	if m >= 3 && m <= 9 { // March–September in the north
		return "growing"
	}
	return "rest"
}

// Build works out the schedule.
func Build(in Input) Schedule {
	p := in.Plant
	s := Schedule{Season: Season(in.Today, in.Latitude, in.Southern)}
	switch s.Season {
	case "growing":
		s.SeasonNote = "Growing season: plants drink more and use food."
	case "rest":
		s.SeasonNote = "Rest season (shorter, cooler days): water less and don't feed."
	default:
		s.SeasonNote = "Warm all year: plants grow most of the year. Water less during cool or cloudy spells."
	}

	// Watering interval: catalog value for the season, adjusted for light and pot size.
	base := float64(p.WaterDays[0])
	if s.Season == "rest" {
		base = float64(p.WaterDays[1])
	}
	f := 1.0
	where := in.Light
	if where == "" {
		where = p.Light
	}
	ref := p.Light
	if ref == "any" {
		ref = "medium"
	}
	if where != "any" {
		f *= math.Pow(0.88, float64(lightRank[where]-lightRank[ref])) // each step brighter dries the pot ~12% faster
	}
	switch {
	case in.PotCm > 0 && in.PotCm < 12:
		f *= 0.8
	case in.PotCm > 25:
		f *= 1.2
	}
	s.WaterEvery = int(math.Max(1, math.Round(base*f)))
	s.WaterNote = p.WaterHow + " Check the soil with a finger before watering: the days are a guide, not a rule."
	if in.LastWatered != "" {
		s.NextWater = addDays(in.LastWatered, s.WaterEvery)
		switch left := daysBetween(in.Today, s.NextWater); {
		case left <= 0:
			s.WaterStatus = "due"
		case left == 1:
			s.WaterStatus = "soon"
		default:
			s.WaterStatus = "ok"
		}
	} else {
		s.NextWater = in.Today
		s.WaterStatus = "unknown"
	}

	// Feeding: only while growing.
	s.Feed = catalog.HousePlants().Fertilizers[p.Fertilizer.Kind]
	if s.Season == "rest" {
		s.FeedStatus = "resting"
		s.FeedNote = "Don't feed in the rest season: the plant can't use it and salts build up. Start again in spring."
	} else {
		s.FeedEvery = p.Fertilizer.EveryDays
		last := in.LastFed
		if last == "" {
			last = in.AcquiredOn
		}
		if last == "" {
			s.NextFeed, s.FeedStatus = in.Today, "due"
		} else {
			s.NextFeed = addDays(last, s.FeedEvery)
			s.FeedStatus = "ok"
			if s.NextFeed <= in.Today {
				s.FeedStatus = "due"
			}
		}
		primary, alt := s.Feed.Name+", "+s.Feed.Dose, s.Feed.Organic
		if in.OrganicFeed {
			primary, alt = s.Feed.Organic, s.Feed.Name+", "+s.Feed.Dose
		}
		s.FeedNote = fmt.Sprintf("Every %d days: %s. Water first, then feed onto damp soil. Or instead: %s.", s.FeedEvery, primary, alt)
		if in.AcquiredOn != "" && daysBetween(in.AcquiredOn, in.Today) < 30 && in.LastFed == "" {
			s.FeedStatus = "ok"
			s.NextFeed = addDays(in.AcquiredOn, 30)
			s.FeedNote = "New plants come with fertilizer in the nursery soil: wait a month before the first feed. " + s.FeedNote
		}
	}

	// Repotting.
	last := in.LastRepotted
	if last == "" {
		last = in.AcquiredOn
	}
	if last != "" && p.RepotYears > 0 {
		s.RepotDue = addDays(last, p.RepotYears*365)
		s.RepotStatus = "ok"
		if s.RepotDue <= in.Today {
			s.RepotStatus = "due"
		}
	} else {
		s.RepotStatus = "unknown"
	}

	// Light.
	s.LightMatch = "good"
	if in.Light != "" && p.Light != "any" {
		switch d := lightRank[in.Light] - lightRank[p.Light]; {
		case d <= -2 || (d == -1 && p.Light == "direct"):
			s.LightMatch = "too_dark"
			s.LightNote = "This spot is darker than it likes: expect slow, leggy growth. Move it closer to a window."
		case d >= 1 && in.Light == "direct" && p.Light != "direct":
			s.LightMatch = "too_bright"
			s.LightNote = "Direct sun can scorch its leaves: shade it with a sheer curtain or move it back from the glass."
		}
	}
	if s.LightNote == "" {
		s.LightNote = catalog.HousePlants().Lights[p.Light] + "."
	}

	if s.Season == "rest" {
		s.Tips = append(s.Tips, "Keep it away from cold windows at night and from heaters and AC vents.")
	}
	if p.Humidity == "high" {
		s.Tips = append(s.Tips, "Likes humid air: group plants together, use a tray of wet pebbles, or keep it in a bright bathroom.")
	}
	if !p.PetSafe {
		s.Tips = append(s.Tips, "Not safe for pets or small children to chew: "+p.Toxicity)
	}
	s.Tips = append(s.Tips, p.Tips...)
	return s
}
