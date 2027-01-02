package advisor

import (
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

func palm(planted string, trees int) Input {
	c := catalog.Crop{ID: "custom", Name: "Coconut", Category: "fruit", Perennial: true, CycleDays: 45, StageDays: [4]int{365, 547, 602, 311}, Kc: [3]float64{0.6, 1.15, 0.95}, TempC: [2]float64{15, 38}, StageTips: []string{"", "", "", ""}}
	return Input{Crop: c, CropName: "Coconut", Custom: true, PlantedOn: planted, AreaM2: 4000, Soil: "loam", Irrigation: "drip", Method: "inorganic",
		Today: "2026-12-10", Tree: true, Trees: trees, FirstYield: 1825}
}

func TestPalmsAreWateredByAge(t *testing.T) {
	old, young := Build(palm("2002-05-22", 30)), Build(palm("2025-08-12", 20))
	if len(old.Water.Schedule) == 0 || len(young.Water.Schedule) == 0 {
		t.Fatalf("no watering: %+v %+v", old.Water.Headline, young.Water.Headline)
	}
	each := func(p Plan, n float64) float64 { return p.Water.Schedule[0].Litres / n }
	if o, y := each(old, 30), each(young, 20); o < 40 || o > 90 || y >= o || y <= 0 {
		t.Errorf("litres a tree: old %.0f, young %.0f", o, y)
	}
	if old.Age != "24 years" || old.Stage.Name != "Bearing" || len(old.Stages) != 0 {
		t.Errorf("age %q stage %q", old.Age, old.Stage.Name)
	}
	if young.Stage.Name != "Growing" || young.Stage.DaysLeft <= 0 {
		t.Errorf("young: %+v", young.Stage)
	}
}

func TestDripNeverRunsAllDay(t *testing.T) {
	in := palm("2002-05-22", 30)
	in.Kit = Kit{EmitterLPH: 4, Emitters: 20}
	for _, e := range Build(in).Water.Schedule {
		if e.Minutes > longestDrip || !strings.Contains(e.How, "check the number of drippers") {
			t.Fatalf("%d minutes: %s", e.Minutes, e.How)
		}
	}
}

func TestPalmFeedFollowsAge(t *testing.T) {
	urea := func(planted string) float64 {
		t.Helper()
		total := 0.0
		doses := Build(palm(planted, 1)).Fertilizer.Doses
		for _, d := range doses {
			if d.Date == "2026-06-15" || d.Date == "2026-12-01" {
				for _, i := range d.Items {
					if strings.HasPrefix(i.Name, "Urea") {
						total += i.Kg
					}
				}
			}
		}
		return total
	}
	for planted, want := range map[string]float64{"2002-05-22": 1.3, "2024-11-01": 0.65, "2026-01-05": 0.308} {
		if got := urea(planted); got < want*0.97 || got > want*1.03 {
			t.Errorf("planted %s: %.3f kg urea, want %.3f", planted, got, want)
		}
	}
}

func TestGrownTimberLivesOnRain(t *testing.T) {
	in := palm("2010-06-01", 200)
	in.CropName, in.Crop.Name, in.Timber, in.Irrigation = "Teak", "Teak", true, "rainfed"
	w := Build(in).Water
	if w.PerWateringL != 0 || !strings.Contains(w.Headline, "find their own water") {
		t.Errorf("%.0f litres, %q", w.PerWateringL, w.Headline)
	}
}

func TestNextHarvestFollowsTheLastOne(t *testing.T) {
	in := palm("2002-05-22", 30)
	in.LastHarvest = "2026-12-05"
	if h := Build(in).Harvest; h == nil || h.From != "2027-01-19" {
		t.Errorf("harvest %+v", h)
	}
}
