package farm

import (
	"context"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

func TestTreesAreCountedAndKeptOnRecord(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	n := 100
	p, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 8000, CropID: "custom", CropName: "Mango", CropInfo: infoOf("mango"), Status: "growing", PlantedOn: ptrTo("2024-06-01"), Trees: &n})
	if err != nil {
		t.Fatal(err)
	}
	have := func(want, lost, replaced int) {
		t.Helper()
		g, err := s.GetPlot(ctx, f, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !g.TreeCrop || g.Trees == nil || *g.Trees != want || g.TreesLost != lost || g.TreesReplaced != replaced {
			t.Fatalf("want %d trees, %d lost, %d replaced; got %+v %v %d %d", want, lost, replaced, g.TreeCrop, g.Trees, g.TreesLost, g.TreesReplaced)
		}
	}
	add := func(d map[string]any) (PlotLog, error) {
		return s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "trees", Data: d})
	}
	must := func(d map[string]any) PlotLog {
		t.Helper()
		l, err := add(d)
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	have(100, 0, 0)
	died := must(map[string]any{"change": "died", "count": 5.0, "cause": "stem borer"})
	have(95, 5, 0)
	must(map[string]any{"change": "removed", "count": 3.0, "replanted": 2.0, "replanted_with": "same"})
	have(94, 8, 2)
	must(map[string]any{"change": "planted", "count": 6.0})
	have(100, 8, 2)

	for name, d := range map[string]map[string]any{
		"more than there are":      {"change": "died", "count": 101.0},
		"none":                     {"change": "died", "count": 0.0},
		"half a tree":              {"change": "died", "count": 1.5},
		"below zero":               {"change": "count", "count": -1.0},
		"more replaced than lost":  {"change": "died", "count": 1.0, "replanted": 2.0},
		"no name for the new one":  {"change": "died", "count": 1.0, "replanted": 1.0, "replanted_with": "other"},
		"a crop that isn't there":  {"change": "died", "count": 1.0, "replanted": 1.0, "replanted_with": "nope"},
		"nothing that can be done": {"change": "eaten", "count": 1.0},
	} {
		if _, err := add(d); err == nil {
			t.Errorf("%s should be refused", name)
		}
	}
	have(100, 8, 2)

	// Another tree in the same plot is counted by itself, and gains the ones that replace the first.
	teak := 10
	c, err := s.AddPlotCrop(ctx, f, u, p.ID, PlotCrop{CropID: "custom", CropName: "Teak", CropInfo: infoOf("teak"), Status: "growing", PlantedOn: ptrTo("2024-06-01"), Trees: &teak})
	if err != nil {
		t.Fatal(err)
	}
	must(map[string]any{"change": "died", "count": 4.0, "replanted": 4.0, "replanted_with": c.ID})
	have(96, 12, 6)
	g, _ := s.GetPlot(ctx, f, p.ID)
	if len(g.Crops) != 1 || g.Crops[0].Trees == nil || *g.Crops[0].Trees != 14 {
		t.Fatalf("teak: %+v", g.Crops)
	}
	must(map[string]any{"change": "died", "count": 1.0, "plot_crop_id": c.ID, "replanted": 1.0, "replanted_with": "main"})
	have(97, 12, 6)

	// A correction and a deletion both put the number right.
	if err := s.EditLog(ctx, f, u, "INR", "plot", died.ID, Edit{Data: map[string]any{"count": 7.0}}); err != nil {
		t.Fatal(err)
	}
	have(95, 14, 6)
	if s.EditLog(ctx, f, u, "INR", "plot", died.ID, Edit{Data: map[string]any{"count": 500.0}}) == nil {
		t.Error("more lost than there were should be refused")
	}
	if s.EditLog(ctx, f, u, "INR", "plot", died.ID, Edit{Data: map[string]any{"change": "planted"}}) == nil {
		t.Error("a death can't become a planting")
	}
	if err := s.VoidPlotLog(ctx, f, u, died.ID, "mistake"); err != nil {
		t.Fatal(err)
	}
	have(102, 7, 6)

	// The next crop starts uncounted, while the lost trees stay on record under their own name.
	up, _ := s.GetPlot(ctx, f, p.ID)
	up.CropID, up.CropName, up.CropInfo, up.Trees = "custom", "Cashew", infoOf("cashew"), nil
	if _, err := s.UpdatePlot(ctx, f, u, p.ID, up); err != nil {
		t.Fatal(err)
	}
	if g, _ = s.GetPlot(ctx, f, p.ID); !g.TreeCrop || g.Trees != nil || g.TreesLost != 0 {
		t.Errorf("cashew should start uncounted: %+v", g)
	}
	if _, err := add(map[string]any{"change": "died", "count": 1.0}); err == nil {
		t.Error("the number is needed first")
	}
	lost, err := s.ListLostTrees(ctx, f)
	if err != nil || len(lost) != 3 {
		t.Fatalf("lost: %v %+v", err, lost)
	}
	names := map[string]int{}
	for _, l := range lost {
		names[dataStr(l.Data, "crop_name")]++
		if l.PlotCode == "" {
			t.Error("the plot is missing")
		}
	}
	if names["Mango"] != 2 || names["Teak"] != 1 {
		t.Errorf("names: %v", names)
	}
	if s.RemovePlotCrop(ctx, f, u, c.ID) == nil {
		t.Error("a crop with lost trees on record must stay")
	}
}

func infoOf(id string) *catalog.CropInfo {
	i, _ := catalog.GetCropInfo(id)
	return &i
}

func ptrTo(v string) *string { return &v }

func TestWhichCropsAreTrees(t *testing.T) {
	for _, i := range catalog.CropInfos() {
		want := false
		switch i.ID {
		case "teak", "melia_dubia", "casuarina", "eucalyptus", "mahogany", "sandalwood", "silver_oak", "neem", "bamboo", "gliricidia", "agathi", "subabul",
			"coconut", "arecanut", "coffee", "black_pepper", "cocoa", "rubber", "cashew", "mango", "guava", "lemon", "orange", "pomegranate", "sapota", "jackfruit",
			"amla", "custard_apple", "grapes", "dragon_fruit", "curry_leaf", "banana", "papaya", "moringa":
			want = true
		}
		if i.Tree != want {
			t.Errorf("%s: tree %v", i.ID, i.Tree)
		}
	}
	if catalog.CleanCropInfo(catalog.CropInfo{Name: "Safflower", Kind: "annual"}).Tree || !catalog.CleanCropInfo(catalog.CropInfo{Name: "Red sanders", Kind: "timber"}).Tree {
		t.Error("looked-up crops")
	}
}
