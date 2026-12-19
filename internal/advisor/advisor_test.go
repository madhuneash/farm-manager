package advisor

import (
	"math"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/weather"
)

func crop(t *testing.T, id string) catalog.Crop {
	t.Helper()
	c, ok := catalog.GetCrop(id)
	if !ok {
		t.Fatalf("no crop %s", id)
	}
	return c
}

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func TestSplitsAddUpTo100(t *testing.T) {
	for _, c := range catalog.Crops() {
		var n, p, k float64
		for _, s := range c.FertSplits() {
			n, p, k = n+s[1], p+s[2], k+s[3]
		}
		for i, v := range []float64{n, p, k} {
			if c.NPK[i] > 0 && !near(v, 100, 1.5) {
				t.Errorf("%s: nutrient %d splits add to %.1f%%", c.ID, i, v)
			}
		}
	}
}

func TestStageAndKc(t *testing.T) {
	tomato := crop(t, "tomato") // stages 30/40/40/25, kc 0.6 / 1.15 / 0.8
	cases := []struct {
		day   int
		stage int
		kc    float64
	}{
		{5, 0, 0.6}, {50, 1, 0.6 + (1.15-0.6)*0.5}, {80, 2, 1.15}, {135, 4, 0.8},
	}
	for _, c := range cases {
		p := Build(Input{Crop: tomato, AreaM2: 100, PlantedOn: "2026-01-01", Today: addDays("2026-01-01", c.day), Method: "organic"})
		if p.Stage.Index != c.stage || !near(p.Stage.Kc, c.kc, 0.01) {
			t.Errorf("day %d: stage %d kc %.2f, want %d %.2f", c.day, p.Stage.Index, p.Stage.Kc, c.stage, c.kc)
		}
	}
	p := Build(Input{Crop: tomato, AreaM2: 100, Today: "2026-01-01"})
	if p.Planted || p.Stage.Index != -1 || p.Harvest != nil {
		t.Errorf("unplanted plot should have no stage or harvest: %+v", p.Stage)
	}
}

func TestInorganicProductMaths(t *testing.T) {
	// 1 ha of maize: 135 N, 62 P2O5, 50 K2O. Basal: all P as DAP, half the K as MOP, half the N less DAP's N as urea.
	p := Build(Input{Crop: crop(t, "maize"), AreaM2: 10000, PlantedOn: "2026-06-01", Today: "2026-06-01", Method: "inorganic", Irrigation: "flood"})
	basal := p.Fertilizer.Doses[0]
	got := map[string]float64{}
	for _, it := range basal.Items {
		got[it.Name] = it.Kg
	}
	dap := 62 / 0.46
	if !near(got["DAP (18-46-0)"], dap, 0.05) {
		t.Errorf("DAP %.2f, want %.2f", got["DAP (18-46-0)"], dap)
	}
	if !near(got["Urea (46-0-0)"], (135*0.5-dap*0.18)/0.46, 0.05) {
		t.Errorf("urea %.2f", got["Urea (46-0-0)"])
	}
	if !near(got["Muriate of potash (0-0-60)"], 25/0.6, 0.05) {
		t.Errorf("MOP %.2f", got["Muriate of potash (0-0-60)"])
	}
	if basal.Status != "due" {
		t.Errorf("basal on planting day should be due, got %s", basal.Status)
	}
	// Total urea + DAP nitrogen over all doses equals the crop's need.
	var n float64
	for _, d := range p.Fertilizer.Doses {
		for _, it := range d.Items {
			switch it.Name {
			case "DAP (18-46-0)":
				n += it.Kg * 0.18
			case "Urea (46-0-0)":
				n += it.Kg * 0.46
			}
		}
	}
	if !near(n, 135, 0.2) {
		t.Errorf("nitrogen applied %.1f, want 135", n)
	}
}

func TestOrganicAndMixedUseTheHerd(t *testing.T) {
	herd := map[string]int{"cow": 3, "chicken": 100, "nile_tilapia": 500}
	cat := map[string]string{"cow": "livestock", "chicken": "poultry", "nile_tilapia": "fish_edible"}
	in := Input{Crop: crop(t, "tomato"), AreaM2: 1000, PlantedOn: "2026-06-01", Today: "2026-06-10", Method: "organic", Herd: herd, HerdCat: cat}
	p := Build(in)
	names := ""
	for _, d := range p.Fertilizer.Doses {
		for _, it := range d.Items {
			names += it.Name + "|"
			if strings.Contains(it.Name, "DAP") || strings.Contains(it.Name, "Urea") {
				t.Errorf("organic plan has chemical %s", it.Name)
			}
		}
	}
	if !strings.Contains(names, "from your cattle") || !strings.Contains(names, "poultry litter") {
		t.Errorf("organic plan should use the farm's own manure: %s", names)
	}
	notes := strings.Join(p.Fertilizer.Notes, " ")
	if !strings.Contains(notes, "jeevamrutha") || !strings.Contains(notes, "fish amino") {
		t.Errorf("notes should offer jeevamrutha and fish amino: %s", notes)
	}
	have := map[string]bool{}
	for _, r := range p.FarmMade.Recipes {
		have[r.ID] = r.Have
	}
	if !have["jeevamrutha"] || !have["poultry_compost"] || !have["fish_amino"] || have["manure_tea"] {
		t.Errorf("recipes available wrong: %v", have)
	}
	if p.FarmMade.MonthKg < 3*25*30 {
		t.Errorf("monthly manure %.0f too low", p.FarmMade.MonthKg)
	}
	// Mixed: chemicals carry P and K, so no rock phosphate or wood ash.
	in.Method = "mixed"
	m := Build(in)
	for _, d := range m.Fertilizer.Doses {
		for _, it := range d.Items {
			if strings.Contains(it.Name, "Rock phosphate") || strings.Contains(it.Name, "Wood ash") {
				t.Errorf("mixed plan double-counts P/K with %s", it.Name)
			}
		}
	}
}

func TestDoneDoseAndLegume(t *testing.T) {
	p := Build(Input{Crop: crop(t, "groundnut"), AreaM2: 4000, PlantedOn: "2026-06-01", Today: "2026-06-02", Method: "inorganic",
		DoneDoses: map[string]bool{"c0-d0": true}})
	if len(p.Fertilizer.Doses) != 1 || p.Fertilizer.Doses[0].Status != "done" {
		t.Fatalf("legume should have one basal dose marked done: %+v", p.Fertilizer.Doses)
	}
}

func wx(rainNext, et0 float64) *weather.Summary {
	s := &weather.Summary{Today: "2026-06-20"}
	for i := 0; i < 7; i++ {
		s.Past = append(s.Past, weather.Day{Date: "2026-06-1" + string(rune('3'+i)), TMaxC: 30, TMinC: 22})
		s.Forecast = append(s.Forecast, weather.Day{Date: "x", TMaxC: 31, TMinC: 22, ET0MM: et0, RainMM: rainNext / 3, RainPct: 100})
	}
	return s
}

func TestWateringFollowsRain(t *testing.T) {
	base := Input{Crop: crop(t, "tomato"), AreaM2: 100, PlantedOn: "2026-04-01", Today: "2026-06-20", Method: "organic", Irrigation: "manual", Soil: "loam"}
	dry := base
	dry.Weather = wx(0, 6)
	w := Build(dry).Water
	if w.Skip || w.Estimated || w.IntervalDays != 3 {
		t.Fatalf("dry week: %+v", w)
	}
	// mid-season tomato: kc 1.15 × 6 mm = 6.9 mm/day; 3 days = 20.7 mm over 100 m² at 70% = ~2957 L
	if !near(w.CropMMDay, 6.9, 0.05) || !near(w.PerWateringL, 20.7*100/0.7, 2) {
		t.Errorf("water maths: %+v", w)
	}
	wet := base
	wet.Weather = wx(40, 4)
	if ww := Build(wet).Water; !ww.Skip || !strings.Contains(ww.Advice, "skip") {
		t.Errorf("rain ahead should skip watering: %+v", ww)
	}
	none := base
	if wn := Build(none).Water; !wn.Estimated || wn.ET0 != 5 {
		t.Errorf("no weather should use a typical ET0: %+v", wn)
	}
	rice := base
	rice.Crop = crop(t, "rice")
	if wr := Build(rice).Water; !wr.Flooded || !strings.Contains(wr.Advice, "standing water") {
		t.Errorf("rice should get flooded-field advice: %+v", wr)
	}
}

func TestFodderRegrowthCycle(t *testing.T) {
	napier := crop(t, "napier") // first cut at 80 days, then every 45
	p := Build(Input{Crop: napier, AreaM2: 2000, PlantedOn: "2026-01-01", Today: addDays("2026-01-01", 80+45+10), Method: "inorganic", Irrigation: "flood"})
	if p.Cycle != 2 || !strings.Contains(p.Stage.Name, "cut 2") {
		t.Fatalf("cycle %d stage %q", p.Cycle, p.Stage.Name)
	}
	if len(p.Fertilizer.Doses) != 1 || !near(p.Fertilizer.NeedKg[0], 75*0.2, 0.01) {
		t.Errorf("regrowth should get one nitrogen dose per cut: %+v", p.Fertilizer)
	}
	if p.Harvest == nil || p.Harvest.DaysLeft != 35 {
		t.Errorf("next cut in 35 days, got %+v", p.Harvest)
	}
}

func TestWeatherWarnings(t *testing.T) {
	s := wx(60, 5)
	for i := range s.Forecast {
		s.Forecast[i].TMaxC = 41
		s.Forecast[i].TMinC = 1
	}
	p := Build(Input{Crop: crop(t, "lettuce"), AreaM2: 50, PlantedOn: "2026-06-01", Today: "2026-06-10", Weather: s, Method: "organic"})
	text := ""
	for _, tip := range p.Care {
		text += tip.Text + " "
	}
	for _, want := range []string{"Hot days", "Frost", "Heavy rain"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
}

func TestCustomCrop(t *testing.T) {
	p := Build(Input{Custom: true, CropName: "Taro", AreaM2: 100, PlantedOn: "2026-06-01", Today: "2026-06-10"})
	if p.CropName != "Taro" || len(p.Fertilizer.Doses) != 0 || p.Water.CropMMDay == 0 {
		t.Errorf("custom crop plan: %+v", p)
	}
}
