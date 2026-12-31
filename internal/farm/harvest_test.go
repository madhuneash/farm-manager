package farm

import (
	"context"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

func TestHarvestIsCountedInTheCropsOwnUnit(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	p, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 4000, CropID: "custom", CropName: "Coconut", CropInfo: infoOf("coconut"), Status: "growing", PlantedOn: ptrTo("2020-06-01")})
	if err != nil {
		t.Fatal(err)
	}
	add := func(d map[string]any) (PlotLog, error) {
		return s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "harvest", Data: d})
	}
	units := func() []catalog.HarvestUnit {
		t.Helper()
		m, err := s.HarvestUnits(ctx, f, p)
		if err != nil {
			t.Fatal(err)
		}
		return m[""]
	}
	if x := units()[0]; x.Label != "nuts" || x.Grams != 600 || x.Own {
		t.Fatalf("first unit %+v", x)
	}
	for _, c := range []struct {
		in         map[string]any
		qty, g, kg float64
		unit       string
	}{
		{map[string]any{"qty": 100.0, "unit": "nuts", "unit_g": 600.0}, 100, 600, 60, "nuts"},
		{map[string]any{"qty": 100.0, "unit": "nuts", "unit_g": 600.0, "qty_kg": 50.0}, 100, 500, 50, "nuts"}, // weighed
		{map[string]any{"qty": 2.5, "unit": "tons"}, 2.5, 1e6, 2500, "tonnes"},
		{map[string]any{"qty": 12.0, "unit": "logs"}, 12, 0, 0, "logs"}, // nobody knows what one weighs
		{map[string]any{"qty_kg": 14.0}, 0, 0, 14, ""},                  // as it was before units
	} {
		l, err := add(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if d := l.Data; num(d, "qty") != c.qty || num(d, "unit_g") != c.g || num(d, "qty_kg") != c.kg || dataStr(d, "unit") != c.unit {
			t.Errorf("want %+v, got %+v", c, d)
		}
	}
	for _, bad := range []map[string]any{{"unit": "nuts"}, {"qty": -1.0, "unit": "nuts"}, {"qty": 1.0, "unit": "nuts", "unit_g": 1e9}} {
		if _, err := add(bad); err == nil {
			t.Errorf("%v was taken", bad)
		}
	}
	l, err := add(map[string]any{"qty": 200.0, "unit": "nuts", "unit_g": 550.0})
	if err != nil {
		t.Fatal(err)
	}
	fix := func(d map[string]any) map[string]any {
		t.Helper()
		if err := s.EditLog(ctx, f, u, "INR", "plot", l.ID, Edit{Data: d}); err != nil {
			t.Fatal(err)
		}
		g, err := s.getPlotLog(ctx, f, l.ID)
		if err != nil {
			t.Fatal(err)
		}
		return g.Data
	}
	if d := fix(map[string]any{"qty": 100.0}); num(d, "qty_kg") != 55 { // a new count: the weight follows
		t.Errorf("after a new count: %v", d)
	}
	if d := fix(map[string]any{"qty_kg": 65.0}); num(d, "unit_g") != 650 || num(d, "qty") != 100 { // weighed after all
		t.Errorf("after a new weight: %v", d)
	}
}

func TestAgentsHarvestUnits(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	p, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 4000, CropID: "custom", CropName: "Palmyra", CropInfo: &catalog.CropInfo{Name: "Palmyra", Category: "fruit", Kind: "perennial"}, Status: "growing", PlantedOn: ptrTo("2020-06-01")})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCropFind(ctx, f, FindKey("custom", "palmyra"), []catalog.HarvestUnit{{Label: "Fruit bunches", Grams: 9000}, {Label: "Tons"}}, nil); err != nil {
		t.Fatal(err)
	}
	m, err := s.HarvestUnits(ctx, f, p)
	if err != nil {
		t.Fatal(err)
	}
	if x := m[""]; x[0].Label != "fruit bunches" || !x[0].Guess || x[1].Label != "tonnes" || x[2].Label != "kg" {
		t.Fatalf("%+v", x)
	}
	// Once the farmer has weighed it, that weight is offered and is no guess.
	if _, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "harvest", Data: map[string]any{"qty": 10.0, "unit": "fruit bunches", "qty_kg": 70.0}}); err != nil {
		t.Fatal(err)
	}
	if m, err = s.HarvestUnits(ctx, f, p); err != nil || m[""][0].Grams != 7000 || m[""][0].Guess || !m[""][0].Own {
		t.Fatalf("%+v %v", m[""], err)
	}
	if x := catalog.MoreHarvest("custom", "Coconut", "", []catalog.HarvestUnit{{Label: "nuts", Grams: 1800}, {Label: "bunches"}}); x[0].Grams != 600 || x[len(x)-1].Label != "bunches" {
		t.Fatalf("the agent's weight replaced the list's: %+v", x)
	}
}
