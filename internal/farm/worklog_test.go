package farm

import (
	"context"
	"testing"
)

// Labour is work of its own: its cost is money spent on that plot, and follows a correction.
func TestLabourOnAPlot(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	p, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 1000, CropID: "tomato", PlantedOn: str("2026-05-01"), Method: "organic", Irrigation: "drip"})
	if err != nil {
		t.Fatal(err)
	}
	cost := func() (n int, sum int64) {
		if err := s.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(amount_minor),0) FROM money_entries WHERE farm_id=? AND category='labour' AND link_type='plot' AND link_id=? AND voided_at IS NULL`, f, p.ID).Scan(&n, &sum); err != nil {
			t.Fatal(err)
		}
		return
	}
	l, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "labour", Data: map[string]any{"people": 2.0, "work": "Harvesting", "cost_minor": 90000.0}})
	if err != nil {
		t.Fatal(err)
	}
	if n, sum := cost(); n != 1 || sum != 90000 {
		t.Fatalf("labour cost: %d entries, %d", n, sum)
	}
	if err := s.EditLog(ctx, f, u, "INR", "plot", l.ID, Edit{Data: map[string]any{"cost_minor": 60000.0}}); err != nil {
		t.Fatal(err)
	}
	if n, sum := cost(); n != 1 || sum != 60000 {
		t.Fatalf("corrected labour cost: %d entries, %d", n, sum)
	}
	for _, typ := range []string{"pruning", "ploughing"} {
		if _, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: typ}); err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
	}
	if n, _ := cost(); n != 1 {
		t.Fatalf("work without a cost added money: %d", n)
	}
	if _, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "labour", Data: map[string]any{"people": -1.0}}); err == nil {
		t.Fatal("minus one person was accepted")
	}
}
