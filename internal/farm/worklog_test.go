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

// Work on an animal: a cost is money spent on it, follows a correction and goes with the entry; feed given to it is its own.
func TestWorkOnAnAnimal(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 50, StartDate: "2026-01-01"}})
	if err != nil {
		t.Fatal(err)
	}
	rec := func(typ string, data map[string]any) (EventResult, error) {
		return s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: typ, Data: data})
	}
	cost := func(cat string) (n int, sum int64) {
		if err := s.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(amount_minor),0) FROM money_entries WHERE farm_id=? AND category=? AND link_type='batch' AND link_id=? AND voided_at IS NULL`, f, cat, b.ID).Scan(&n, &sum); err != nil {
			t.Fatal(err)
		}
		return
	}
	l, err := rec("labour", map[string]any{"people": 2.0, "work": "Cleaning", "cost_minor": 50000.0})
	if err != nil {
		t.Fatal(err)
	}
	if n, sum := cost("labour"); n != 1 || sum != 50000 {
		t.Fatalf("labour: %d entries, %d", n, sum)
	}
	if _, err := s.EditEvent(ctx, f, u, "INR", l.Event.ID, Edit{Data: map[string]any{"cost_minor": 30000.0}}); err != nil {
		t.Fatal(err)
	}
	if n, sum := cost("labour"); n != 1 || sum != 30000 {
		t.Fatalf("corrected labour: %d entries, %d", n, sum)
	}
	if err := s.VoidEvent(ctx, f, u, l.Event.ID, "wrong"); err != nil {
		t.Fatal(err)
	}
	if n, _ := cost("labour"); n != 0 {
		t.Fatalf("a deleted entry kept its cost")
	}
	if _, err := rec("vaccination", map[string]any{"product_name": "Lasota", "cost_minor": 20000.0}); err != nil {
		t.Fatal(err)
	}
	if n, sum := cost("medicine"); n != 1 || sum != 20000 {
		t.Fatalf("vaccination: %d entries, %d", n, sum)
	}
	if _, err := rec("illness", map[string]any{"illness": "Fowl pox", "sick": 3.0}); err != nil {
		t.Fatal(err)
	}
	for typ, bad := range map[string]map[string]any{"illness": {}, "labour": {"people": 1.5}, "vet_visit": {"cost_minor": -5.0}} {
		if _, err := rec(typ, bad); err == nil {
			t.Fatalf("%s accepted %v", typ, bad)
		}
	}
	if got, err := s.GetBatch(ctx, f, b.ID); err != nil || got.LiveCount != 50 {
		t.Fatalf("work changed the flock: %+v %v", got, err)
	}
	it, err := s.AddStockItem(ctx, f, u, StockItem{Name: "Layer mash", Kind: "feed", Unit: "kg", SpeciesID: "chicken"})
	if err != nil {
		t.Fatal(err)
	}
	for _, mv := range []StockMove{{Direction: "in", Qty: 100}, {Direction: "out", Qty: 5, LinkType: "batch", LinkID: b.ID}, {Direction: "out", Qty: 7}} {
		mv.ItemID = it.ID
		if _, err := s.MoveStock(ctx, f, u, "INR", mv); err != nil {
			t.Fatal(err)
		}
	}
	fed, err := s.FeedGiven(ctx, f, "batch", b.ID, "chicken", b.StartDate)
	if err != nil || len(fed) != 2 || fed[0].Shared || fed[0].Data["kg"] != 5.0 || !fed[1].Shared || fed[1].Data["kg"] != 7.0 {
		t.Fatalf("feed given: %+v %v", fed, err)
	}
}

// Work on a house plant: labour costs, and flowers picked and sold earn.
func TestWorkOnAHousePlant(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	h, err := s.CreateHousePlant(ctx, f, u, HousePlant{CustomName: "Jasmine"})
	if err != nil {
		t.Fatal(err)
	}
	add := func(typ string, data map[string]any) (HousePlantLog, error) {
		return s.AddHousePlantLog(ctx, f, u, "INR", HousePlantLog{HousePlantID: h.ID, Type: typ, Data: data})
	}
	sum := func(kind, cat string) (v int64) {
		if err := s.DB.QueryRow(`SELECT COALESCE(SUM(amount_minor),0) FROM money_entries WHERE farm_id=? AND kind=? AND category=? AND link_id=? AND voided_at IS NULL`, f, kind, cat, h.ID).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return
	}
	if _, err := add("labour", map[string]any{"people": 1.0, "work": "Pruning", "cost_minor": 10000.0}); err != nil {
		t.Fatal(err)
	}
	p, err := add("harvest", map[string]any{"qty": 40.0, "unit": "flowers", "price_minor": 8000.0})
	if err != nil {
		t.Fatal(err)
	}
	if sum("running", "labour") != 10000 || sum("income", "plant_sale") != 8000 {
		t.Fatalf("labour %d, sold %d", sum("running", "labour"), sum("income", "plant_sale"))
	}
	if err := s.EditLog(ctx, f, u, "INR", "houseplant", p.ID, Edit{Data: map[string]any{"price_minor": 9000.0}}); err != nil {
		t.Fatal(err)
	}
	if sum("income", "plant_sale") != 9000 {
		t.Fatalf("corrected sale: %d", sum("income", "plant_sale"))
	}
	if _, err := add("harvest", map[string]any{}); err == nil {
		t.Fatal("a harvest of nothing was accepted")
	}
}
