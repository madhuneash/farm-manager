package advisor

import (
	"strings"
	"testing"
)

const today = "2026-06-20"

// tomato is a mid-season tomato on 100 m² of loam, hand-watered: crop factor 1.15, roots 0.5 m,
// so the root zone holds 75 mm and watering is due once about 14 mm is used.
func tomato(t *testing.T, irrigation string, et0 float64) Input {
	return Input{Crop: crop(t, "tomato"), AreaM2: 100, PlantedOn: "2026-04-01", Today: today, Method: "organic",
		Irrigation: irrigation, Soil: "loam", Weather: wx(0, et0)}
}

func TestDrySpellMakesWateringDue(t *testing.T) {
	in := tomato(t, "manual", 6)
	in.Waterings = []Watering{{Date: addDays(today, -3)}}
	w := Build(in).Water
	if w.Status != "water_today" || len(w.Schedule) == 0 || w.Schedule[0].Date != today {
		t.Fatalf("3 dry days at 6.9 mm should make watering due today: %+v", w)
	}
	// The watering 3 days ago covered that day; 2 days used since (13.8 mm) + today's 6.9 mm = 20.7 mm net.
	// Hand watering reaches the roots at 70%.
	e := w.Schedule[0]
	if !near(e.NetMM, 20.7, 0.1) || !near(e.Litres, 20.7/0.7*100, 3) || e.Cans != 296 {
		t.Errorf("amount: %+v", e)
	}
	if e.Window != "5:30–8:30 am" || e.AltWindow != "4:30–6:15 pm" {
		t.Errorf("time of day from sunrise 6:00 and sunset 18:30: %q / %q", e.Window, e.AltWindow)
	}
	if len(w.Schedule) < 2 || w.Assumed || w.Estimated {
		t.Errorf("a dry week should have more waterings, from a known start: %+v", w)
	}
}

func TestPastRainPostponesWatering(t *testing.T) {
	in := tomato(t, "manual", 6)
	in.Waterings = []Watering{{Date: addDays(today, -3)}}
	in.Weather.Past[len(in.Weather.Past)-1].RainMM = 25 // yesterday
	w := Build(in).Water
	if w.Status != "ok" || len(w.Postponed) == 0 || !w.Postponed[0].Past {
		t.Fatalf("25 mm yesterday should push watering back: %+v", w)
	}
	pp := w.Postponed[0]
	if pp.From != today || pp.To <= today || pp.RainMM != 25 || !strings.Contains(pp.Text, "25 mm of rain") {
		t.Errorf("postponement: %+v", pp)
	}
	if w.NextDate != pp.To {
		t.Errorf("next watering %s should be where the rain moved it, %s", w.NextDate, pp.To)
	}
}

func TestForecastRainSkipsToday(t *testing.T) {
	in := tomato(t, "sprinkler", 6)
	in.Waterings = []Watering{{Date: addDays(today, -3)}}
	in.Weather.Forecast[0].RainMM, in.Weather.Forecast[0].RainPct = 30, 90
	w := Build(in).Water
	if w.Status != "rain_skip" || !w.Skip || len(w.Postponed) == 0 || w.Postponed[0].From != today {
		t.Fatalf("30 mm of likely rain today should hold watering back: %+v", w)
	}
	for _, e := range w.Schedule {
		if e.Date == today {
			t.Errorf("no watering today: %+v", e)
		}
	}
	// Unlikely rain doesn't hold it back.
	in.Weather.Forecast[0].RainPct = 20
	if w2 := Build(in).Water; w2.Status != "water_today" {
		t.Errorf("20%% chance of rain shouldn't skip: %+v", w2.Status)
	}
}

func TestDripRunTimeAndHeat(t *testing.T) {
	in := tomato(t, "drip", 6)
	in.Waterings = []Watering{{Date: addDays(today, -1)}}
	in.Kit = Kit{Emitters: 250, EmitterLPH: 2}
	in.Weather.Forecast[0].TMaxC = 39
	w := Build(in).Water
	if w.Status != "water_today" {
		t.Fatalf("drip waters little and often: %+v", w)
	}
	e := w.Schedule[0]
	// Yesterday's run covered yesterday, so today's 6.9 mm at 90% over 100 m² = 767 L;
	// 3.1 L per dripper at 2 L/h = 93 min.
	if !near(e.Litres, 6.9/0.9*100, 2) || !near(e.PerEmitL, 3.1, 0.05) || e.Minutes != 93 {
		t.Errorf("drip amount: %+v", e)
	}
	if e.Pulses != 2 || !e.Hot || e.Window != "5:30–7:30 am" || !strings.Contains(e.How, "1 h 33 min") {
		t.Errorf("very hot day should split the drip and finish early: %+v", e)
	}
	if !strings.Contains(strings.Join(w.Timing, " "), "Hot days ahead") {
		t.Errorf("heat timing tip missing: %v", w.Timing)
	}
}

func TestSprinklerAndFloodAmounts(t *testing.T) {
	in := tomato(t, "sprinkler", 6)
	in.Waterings = []Watering{{Date: addDays(today, -3)}}
	in.Weather.Forecast[0].WindKmh = 28
	e := Build(in).Water.Schedule[0]
	// 20.7 mm at 75% = 27.6 mm; at the typical 10 mm an hour that's 2 h 46 min.
	if !near(e.GrossMM, 27.6, 0.1) || e.Minutes != 166 || !strings.Contains(e.How, "Wind up to 28") {
		t.Errorf("sprinkler: %+v", e)
	}
	in.Irrigation = "flood"
	in.Waterings = []Watering{{Date: addDays(today, -5)}}
	w := Build(in).Water
	if len(w.Schedule) == 0 || w.Schedule[0].DepthCM < 4 || !strings.Contains(w.Schedule[0].How, "cm over the plot") {
		t.Errorf("flood should give a depth: %+v", w.Schedule)
	}
}

func TestLoggedLitresCount(t *testing.T) {
	in := tomato(t, "manual", 6)
	in.Waterings = []Watering{{Date: addDays(today, -4)}, {Date: addDays(today, -1), Litres: 100}}
	w := Build(in).Water
	// 100 L at 70% over 100 m² is only 0.7 mm: not enough to refill, so watering is still due.
	if w.Status != "water_today" {
		t.Errorf("a small top-up shouldn't count as a full watering: %+v", w.Status)
	}
	in.Waterings = []Watering{{Date: today}}
	if w := Build(in).Water; w.Status != "watered" || len(w.Schedule) == 0 || w.Schedule[0].Date == today {
		t.Errorf("watered today: %+v", w)
	}
}

func TestNoWeatherRainfedAndRice(t *testing.T) {
	in := tomato(t, "manual", 6)
	in.Weather = nil
	if w := Build(in).Water; !w.Estimated || w.ET0 != 5 || !w.Assumed || len(w.Schedule) == 0 {
		t.Errorf("no weather should plan with typical values: %+v", w)
	}
	in = tomato(t, "rainfed", 6)
	in.Waterings = nil
	if w := Build(in).Water; w.Status != "rainfed" || len(w.Schedule) != 0 || w.NextDate == "" {
		t.Errorf("rain-fed: no schedule, but a dry-spell warning: %+v", w)
	}
	rice := tomato(t, "flood", 6)
	rice.Crop = crop(t, "rice")
	rice.Weather = wx(60, 4)
	w := Build(rice).Water
	if !w.Flooded || !strings.Contains(w.Advice, "standing water") || !w.Skip {
		t.Errorf("rice: flooded-field advice, and rain does today's topping up: %+v", w)
	}
}

func TestNothingLoggedStartsSensibly(t *testing.T) {
	// No waterings logged: don't pretend the soil dried for two weeks.
	in := tomato(t, "drip", 6)
	w := Build(in).Water
	if !w.Assumed || len(w.Schedule) == 0 || w.Schedule[0].NetMM > 2*6.9+0.1 {
		t.Errorf("an unlogged drip plot should get a normal day's water, not a two-week backlog: %+v", w.Schedule)
	}
	// A soaking rain 4 days ago is a known full point.
	in = tomato(t, "manual", 6)
	in.Weather.Past[len(in.Weather.Past)-4].RainMM = 40
	if w := Build(in).Water; !w.Assumed || !near(w.DeficitMM, 3*6.9, 0.2) {
		t.Errorf("start from the soaking rain: deficit %.1f, want %.1f", w.DeficitMM, 3*6.9)
	}
}

// A watering logged without an amount right after the plan asked for one counts as that amount, so the
// next day only needs the next day's use (and not twice that).
func TestLoggedWateringMatchesThePlan(t *testing.T) {
	in := tomato(t, "drip", 6)
	in.Waterings = []Watering{{Date: addDays(today, -1)}}
	before := Build(in).Water
	if before.Status != "water_today" || len(before.Schedule) < 2 {
		t.Fatalf("drip should be due today: %+v", before)
	}
	tomorrow := before.Schedule[1].NetMM
	in.Waterings = append(in.Waterings, Watering{Date: today})
	after := Build(in).Water
	if after.Status != "watered" || len(after.Schedule) == 0 {
		t.Fatalf("watered today: %+v", after)
	}
	if after.Schedule[0].Date != addDays(today, 1) || !near(after.Schedule[0].NetMM, tomorrow, 0.1) {
		t.Errorf("tomorrow should stay at %.1f mm after watering today, got %+v", tomorrow, after.Schedule[0])
	}
}
