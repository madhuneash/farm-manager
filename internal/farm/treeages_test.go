package farm

import (
	"context"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

func TestTreeStagesByAge(t *testing.T) {
	at := func(id string, years float64) string { return treeStageAt(*infoOf(id), int(years*365)) }
	for _, c := range []struct {
		id    string
		years float64
		want  string
	}{
		{"coconut", 0.5, "sapling"}, {"coconut", 3.7, "growing"}, {"coconut", 26, "yielding"}, {"coconut", 61, "old"},
		{"mango", 2, "growing"}, {"mango", 80, "yielding"}, {"teak", 10, "growing"}, {"teak", 41, "yielding"}, {"rose", 0.05, "sapling"},
	} {
		if got := at(c.id, c.years); got != c.want {
			t.Errorf("%s at %v years: %q, want %q", c.id, c.years, got, c.want)
		}
	}
	if got := treeStageAt(catalog.CropInfo{Name: "Coconut", Kind: "perennial"}, 26*365); got != "yielding" {
		t.Errorf("a coconut typed by name: %q", got)
	}
	if got := treeStageAt(catalog.CropInfo{Name: "Some tree"}, 5*365); got != "" {
		t.Errorf("an unknown tree's stage is not guessed: %q", got)
	}
}

func TestTreesOfDifferentAges(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	day := func(d int) string { return addDays(s.today(""), -d) }
	young := 20
	p, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 4000, CropID: "custom", CropName: "Coconut", CropInfo: infoOf("coconut"), Status: "growing", PlantedOn: ptrTo(day(3 * 365)), Trees: &young})
	if err != nil {
		t.Fatal(err)
	}
	add := func(date string, d map[string]any) error {
		t.Helper()
		_, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "trees", Date: date, Data: d})
		return err
	}
	get := func() Plot {
		t.Helper()
		g, err := s.GetPlot(ctx, f, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	at := func(g Plot, stage string) PlotCrop {
		t.Helper()
		for _, c := range g.Crops {
			if c.Stage == stage {
				return c
			}
		}
		t.Fatalf("no %s group in %+v", stage, g.Crops)
		return PlotCrop{}
	}
	group := func(g Plot, trees int, stage string) {
		t.Helper()
		c := at(g, stage)
		if c.Trees == nil || *c.Trees != trees || c.CropName != "Coconut" {
			t.Fatalf("%s: want %d, got %v %s", stage, trees, c.Trees, c.CropName)
		}
	}
	// Older trees are a group of their own; the young ones keep their number.
	if err := add(day(26*365), map[string]any{"change": "planted", "count": 14.0, "new_group": true}); err != nil {
		t.Fatal(err)
	}
	g := get()
	if *g.Trees != 20 || g.TreeAge.Stage != "growing" || len(g.Crops) != 1 {
		t.Fatalf("the first group changed: %v %q %d", *g.Trees, g.TreeAge.Stage, len(g.Crops))
	}
	group(g, 14, "yielding")
	if len(PlotMix(g)) != 0 {
		t.Error("coconuts of two ages are not compared with each other")
	}
	old := g.Crops[0].ID
	// Two old ones die and saplings take their place: a third group.
	if err := add(s.today(""), map[string]any{"change": "died", "count": 2.0, "plot_crop_id": old, "replanted": 2.0, "replanted_with": "new"}); err != nil {
		t.Fatal(err)
	}
	g = get()
	group(g, 12, "yielding")
	group(g, 2, "sapling")
	// A refused entry plants nothing.
	if add(s.today(""), map[string]any{"change": "died", "count": 99.0, "plot_crop_id": old, "replanted": 1.0, "replanted_with": "new"}) == nil ||
		add(s.today(""), map[string]any{"change": "planted", "count": 0.0, "new_group": true}) == nil || len(get().Crops) != 2 {
		t.Error("a refused entry must not plant a group")
	}
	// The farmer's word goes over the age, stays when an older app saves the crop, and can be taken back.
	if err := s.SetTreeAge(ctx, f, u, p.ID, "", ptrTo(day(3*365)), "yielding"); err != nil {
		t.Fatal(err)
	}
	g = get()
	if g.TreeAge.Stage != "yielding" || g.ByAge != "growing" {
		t.Fatalf("chosen %q, by age %q", g.TreeAge.Stage, g.ByAge)
	}
	g.TreeStage = nil
	if g, err = s.UpdatePlot(ctx, f, u, p.ID, g); err != nil || g.TreeAge.Stage != "yielding" {
		t.Fatalf("an older app wiped the stage: %q %v", g.TreeAge.Stage, err)
	}
	if err := s.SetTreeAge(ctx, f, u, p.ID, "", ptrTo(day(100)), ""); err != nil || get().TreeAge.Stage != "sapling" {
		t.Error("the stage should go by age again", err)
	}
	for name, e := range map[string]error{
		"stage":  s.SetTreeAge(ctx, f, u, p.ID, "", ptrTo(day(1)), "huge"),
		"future": s.SetTreeAge(ctx, f, u, p.ID, "", ptrTo(addDays(s.today(""), 2)), ""),
		"no day": s.SetTreeAge(ctx, f, u, p.ID, "", nil, ""),
		"crop":   s.SetTreeAge(ctx, f, u, p.ID, "nope", ptrTo(day(1)), ""),
	} {
		if e == nil {
			t.Errorf("a wrong %s should be refused", name)
		}
	}
	// A group added by mistake can be removed again, with its count.
	if err := s.RemovePlotCrop(ctx, f, u, at(get(), "sapling").ID); err != nil {
		t.Error(err)
	}
}

func TestHousePlantStages(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	h, err := s.CreateHousePlant(ctx, f, u, HousePlant{CustomName: "Fern", PlantedOn: ptrTo(addDays(s.today(""), -400))})
	if err != nil || h.AgeStage != "growing" || h.AgeDays == nil || *h.AgeDays != 400 {
		t.Fatalf("%+v %v", h, err)
	}
	h.Growth = ptrTo("old")
	if h, err = s.UpdateHousePlant(ctx, f, u, h.ID, h); err != nil || h.AgeStage != "old" || h.ByAge != "growing" {
		t.Fatalf("%q %q %v", h.AgeStage, h.ByAge, err)
	}
	h.Growth = nil
	if h, err = s.UpdateHousePlant(ctx, f, u, h.ID, h); err != nil || h.AgeStage != "old" {
		t.Fatalf("an older app wiped the stage: %q %v", h.AgeStage, err)
	}
	if bare, err := s.CreateHousePlant(ctx, f, u, HousePlant{CustomName: "Palm"}); err != nil || bare.AgeStage != "" {
		t.Fatalf("no date, no stage: %q %v", bare.AgeStage, err)
	}
	h.PlantedOn = ptrTo(addDays(s.today(""), 3))
	if _, err := s.UpdateHousePlant(ctx, f, u, h.ID, h); err == nil {
		t.Error("a future date should be refused")
	}
}
