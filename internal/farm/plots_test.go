package farm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestLandAndPlots(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	lat, lon := 11.0168, 76.9558
	land, err := s.SetLand(ctx, f, u, Land{TotalAreaM2: 4046.86, AreaUnit: "acre", Latitude: &lat, Longitude: &lon, Soil: "loam"})
	if err != nil || land.TotalAreaM2 != 4046.86 {
		t.Fatalf("set land: %v %+v", err, land)
	}
	if _, err := s.SetLand(ctx, f, u, Land{TotalAreaM2: 10, AreaUnit: "furlong"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad unit accepted: %v", err)
	}
	p1, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 2000, CropID: "tomato", PlantedOn: str("2026-05-01")})
	if err != nil {
		t.Fatal(err)
	}
	if p1.Code != "PLT-01" || p1.Status != "growing" || p1.CropName != "Tomato" {
		t.Errorf("plot 1: %+v", p1)
	}
	p2, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 1500, CropID: "custom", CropName: "Taro", Method: "mixed"})
	if err != nil || p2.Code != "PLT-02" {
		t.Fatalf("plot 2: %v %+v", err, p2)
	}
	if _, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 1000, CropID: "okra"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("plots larger than the land were accepted: %v", err)
	}
	if _, err := s.SetLand(ctx, f, u, Land{TotalAreaM2: 3000, AreaUnit: "acre"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("land shrunk below the plots: %v", err)
	}
	if _, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 100, CropID: "cassava_unknown"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown crop accepted: %v", err)
	}
	// Resize p2 within its own space.
	p2.AreaM2 = 2000
	if _, err := s.UpdatePlot(ctx, f, u, p2.ID, p2); err != nil {
		t.Errorf("resize within free land: %v", err)
	}
	got, _ := s.GetLand(ctx, f)
	if got.UsedAreaM2 != 4000 || got.PlotCount != 2 {
		t.Errorf("used area: %+v", got)
	}
	res, _ := s.Lookup(ctx, f, "taro")
	if len(res) != 1 || res[0].Type != "plot" {
		t.Errorf("search should find the plot: %+v", res)
	}
}

func TestPlotLogsMoneyAndPlan(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	p, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 1000, CropID: "tomato", PlantedOn: str("2026-05-01"), Method: "inorganic", Irrigation: "drip"})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlotPlan(ctx, f, p.ID, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.DayOfCrop != 31 || plan.Stage.Index != 1 {
		t.Errorf("day %d stage %d", plan.DayOfCrop, plan.Stage.Index)
	}
	var basal string
	for _, d := range plan.Fertilizer.Doses {
		if d.Day == 0 {
			basal = d.Key
			if d.Status != "missed" {
				t.Errorf("basal 31 days ago should be missed, got %s", d.Status)
			}
		}
	}
	if _, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "fertilizer", Date: "2026-05-01",
		Data: map[string]any{"dose": basal, "product": "DAP", "cost_minor": float64(150000)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "watering", Date: "2026-05-31"}); err != nil {
		t.Fatal(err)
	}
	h, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "harvest", Data: map[string]any{"qty_kg": float64(120), "price_minor": float64(360000)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "harvest", Date: "2027-01-01"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("future date accepted: %v", err)
	}
	plan, _ = s.PlotPlan(ctx, f, p.ID, "", false)
	for _, d := range plan.Fertilizer.Doses {
		if d.Key == basal && d.Status != "done" {
			t.Errorf("logged basal should be done, got %s", d.Status)
		}
	}
	if plan.Water.NextDate == "" || plan.Water.NextDate <= "2026-05-31" {
		t.Errorf("next watering should follow the last one: %+v", plan.Water)
	}
	rep, err := s.Profit(ctx, f, "INR", "2026-01-01", "2026-06-30")
	if err != nil {
		t.Fatal(err)
	}
	var row *SpeciesMoney
	for i := range rep.Species {
		if rep.Species[i].SpeciesID == "crop:tomato" {
			row = rep.Species[i]
		}
	}
	if row == nil || row.Income != 360000 || row.Running != 150000 {
		t.Fatalf("tomato profit row: %+v", rep.Species)
	}
	if err := s.VoidPlotLog(ctx, f, u, h.ID, "wrong weight"); err != nil {
		t.Fatal(err)
	}
	rep, _ = s.Profit(ctx, f, "INR", "2026-01-01", "2026-06-30")
	for _, r := range rep.Species {
		if r.SpeciesID == "crop:tomato" && r.Income != 0 {
			t.Errorf("voided harvest still counted: %+v", r)
		}
	}
	// Reminders include the plot (fertilizer due in the development stage).
	rems, err := s.Reminders(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rems {
		found = found || r.SubjectType == "plot"
	}
	if !found {
		t.Errorf("no plot reminders: %+v", rems)
	}
}

func TestAdviceLifecycle(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	p, _ := s.CreatePlot(ctx, f, u, Plot{AreaM2: 500, CropID: "okra"})
	a, err := s.CreateAdvice(ctx, f, p.ID, u, "Which pests are common now?")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateAdvice(ctx, f, p.ID, u, ""); !errors.Is(err, ErrConflict) {
		t.Errorf("second pending request allowed: %v", err)
	}
	if err := s.FinishAdvice(ctx, a.ID, json.RawMessage(`{"summary":"ok"}`), ""); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetAdvice(ctx, f, a.ID)
	if got.Status != "done" || string(got.Result) != `{"summary":"ok"}` {
		t.Errorf("advice: %+v", got)
	}
	b, _ := s.CreateAdvice(ctx, f, p.ID, u, "")
	if err := s.FailStaleAdvice(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetAdvice(ctx, f, b.ID)
	if got.Status != "failed" {
		t.Errorf("stale advice should fail: %+v", got)
	}
}

func TestIrrigationKitAndWaterings(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	p, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 100, CropID: "tomato", PlantedOn: str(addDays(s.today(""), -80)), Irrigation: "drip", EmitterLPH: 2, Emitters: 250})
	if err != nil {
		t.Fatal(err)
	}
	if p.EmitterLPH != 2 || p.Emitters != 250 {
		t.Fatalf("kit not stored: %+v", p)
	}
	p.Emitters = -1
	if _, err := s.UpdatePlot(ctx, f, u, p.ID, p); !errors.Is(err, ErrInvalid) {
		t.Errorf("negative dripper count accepted: %v", err)
	}
	if _, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "watering", Date: s.today(""), Data: map[string]any{"litres": 50.0}}); err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlotPlan(ctx, f, p.ID, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Water.Status != "watered" || plan.Water.Kit.Emitters != 250 || len(plan.Water.Schedule) == 0 || plan.Water.Schedule[0].Minutes == 0 {
		t.Errorf("plan should know today's watering and give drip run times: %+v", plan.Water)
	}
}

// A farm of 3 acres takes plots until every bit is used, then says the land is exhausted.
func TestPlotsFillTheLand(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	acre := AreaUnits["acre"]
	add := func(acres float64, crop string) (Plot, error) {
		return s.CreatePlot(ctx, f, u, Plot{AreaM2: acres * acre, CropID: crop})
	}
	if l, _ := s.GetLand(ctx, f); l.Full || l.FreeAreaM2 != 0 {
		t.Errorf("no total set yet: %+v", l)
	}
	if _, err := s.SetLand(ctx, f, u, Land{TotalAreaM2: 3 * acre, AreaUnit: "acre"}); err != nil {
		t.Fatal(err)
	}
	first, err := add(1.5, "tomato")
	if err != nil {
		t.Fatal(err)
	}
	if l, _ := s.GetLand(ctx, f); l.Full || AreaText(l.FreeAreaM2, "acre") != "1.5 acres" {
		t.Errorf("after one plot: %+v", l)
	}
	if _, err := add(2, "okra"); err == nil || !strings.Contains(err.Error(), "only 1.5 acres of land is free") {
		t.Errorf("too big a plot: %v", err)
	}
	first.AreaM2 = 3.5 * acre
	if _, err := s.UpdatePlot(ctx, f, u, first.ID, first); err == nil || !strings.Contains(err.Error(), "this plot can be at most 3 acres") {
		t.Errorf("growing a plot past the land: %v", err)
	}
	if _, err := add(1, "okra"); err != nil {
		t.Fatal(err)
	}
	if _, err := add(0.5, "maize"); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.GetLand(ctx, f); !l.Full || l.PlotCount != 3 {
		t.Errorf("all used: %+v", l)
	}
	if _, err := add(0.1, "maize"); err == nil || !strings.Contains(err.Error(), "total land area is exhausted: all 3 acres") {
		t.Errorf("no land left: %v", err)
	}
	first.AreaM2 = 1.6 * acre
	if _, err := s.UpdatePlot(ctx, f, u, first.ID, first); err == nil || !strings.Contains(err.Error(), "exhausted") {
		t.Errorf("growing a plot on full land: %v", err)
	}
	first.AreaM2, first.Name = 1.5*acre, "North field"
	if _, err := s.UpdatePlot(ctx, f, u, first.ID, first); err != nil {
		t.Errorf("renaming a plot on full land: %v", err)
	}
	// Sharing a plot takes no more land.
	if _, err := s.AddPlotCrop(ctx, f, u, first.ID, PlotCrop{CropID: "okra"}); err != nil {
		t.Errorf("a second crop in a plot on full land: %v", err)
	}
	if _, err := s.SetLand(ctx, f, u, Land{TotalAreaM2: 4 * acre, AreaUnit: "acre"}); err != nil {
		t.Fatal(err)
	}
	if _, err := add(1, "maize"); err != nil {
		t.Errorf("after buying land: %v", err)
	}
}
