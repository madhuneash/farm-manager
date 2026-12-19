package plantcare

import (
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

func plant(t *testing.T, id string) catalog.HousePlant {
	t.Helper()
	p, ok := catalog.GetHousePlant(id)
	if !ok {
		t.Fatalf("no plant %s", id)
	}
	return p
}

func f(v float64) *float64 { return &v }

func TestSeason(t *testing.T) {
	cases := []struct {
		today    string
		lat      *float64
		southern bool
		want     string
	}{
		{"2026-07-01", f(51.5), false, "growing"},
		{"2026-12-18", f(51.5), false, "rest"},
		{"2026-12-18", f(-33.9), false, "growing"}, // Sydney summer
		{"2026-07-01", nil, true, "rest"},          // southern winter, no location
		{"2026-12-18", f(11.0), false, "tropical"},
	}
	for _, c := range cases {
		if got := Season(c.today, c.lat, c.southern); got != c.want {
			t.Errorf("%s lat %v: %s, want %s", c.today, c.lat, got, c.want)
		}
	}
}

func TestWateringAdjustsForSeasonLightAndPot(t *testing.T) {
	pothos := plant(t, "pothos") // water_days 7 / 12, medium light
	base := Input{Plant: pothos, Today: "2026-07-10", Latitude: f(51.5), LastWatered: "2026-07-05"}
	s := Build(base)
	if s.WaterEvery != 7 || s.NextWater != "2026-07-12" || s.WaterStatus != "ok" {
		t.Errorf("summer: %+v", s)
	}
	winter := base
	winter.Today, winter.LastWatered = "2026-12-10", "2026-11-28"
	if s := Build(winter); s.WaterEvery != 12 || s.WaterStatus != "due" || s.FeedStatus != "resting" {
		t.Errorf("winter: every %d status %s feed %s", s.WaterEvery, s.WaterStatus, s.FeedStatus)
	}
	bright := base
	bright.Light, bright.PotCm = "direct", 10 // two steps brighter, small pot: dries faster
	if s := Build(bright); s.WaterEvery >= 5 {
		t.Errorf("bright small pot should water more often, got every %d", s.WaterEvery)
	}
	big := base
	big.Light, big.PotCm = "low", 30
	if s := Build(big); s.WaterEvery <= 7 {
		t.Errorf("dim big pot should water less often, got every %d", s.WaterEvery)
	}
	never := base
	never.LastWatered = ""
	if s := Build(never); s.WaterStatus != "unknown" || s.NextWater != base.Today {
		t.Errorf("no record: %+v", s)
	}
}

func TestFeedingAndRepot(t *testing.T) {
	snake := plant(t, "snake_plant") // cactus feed every 45 days, repot every 3 years
	in := Input{Plant: snake, Today: "2026-06-01", Latitude: f(40), LastFed: "2026-04-01", AcquiredOn: "2023-03-01", OrganicFeed: true}
	s := Build(in)
	if s.FeedStatus != "due" || s.FeedEvery != 45 || !strings.Contains(s.FeedNote, "worm castings") {
		t.Errorf("feed: %+v", s)
	}
	if s.RepotStatus != "due" {
		t.Errorf("repot after 3 years should be due: %s %s", s.RepotStatus, s.RepotDue)
	}
	fresh := Input{Plant: snake, Today: "2026-06-01", Latitude: f(40), AcquiredOn: "2026-05-20"}
	if s := Build(fresh); s.FeedStatus != "ok" || !strings.Contains(s.FeedNote, "wait a month") {
		t.Errorf("new plant shouldn't be fed yet: %+v", s)
	}
}

func TestLightWarnings(t *testing.T) {
	aloe := plant(t, "aloe_vera") // wants direct sun
	if s := Build(Input{Plant: aloe, Today: "2026-06-01", Light: "low"}); s.LightMatch != "too_dark" {
		t.Errorf("aloe in low light: %s", s.LightMatch)
	}
	calathea := plant(t, "calathea")
	if s := Build(Input{Plant: calathea, Today: "2026-06-01", Light: "direct"}); s.LightMatch != "too_bright" {
		t.Errorf("calathea in sun: %s", s.LightMatch)
	}
	if s := Build(Input{Plant: calathea, Today: "2026-06-01"}); !strings.Contains(strings.Join(s.Tips, " "), "humid") {
		t.Errorf("calathea should get a humidity tip: %v", s.Tips)
	}
}
