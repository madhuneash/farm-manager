package farm

import (
	"context"
	"testing"
)

func TestMonthlyPayBuildsUpByItself(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	today := s.today(f)
	start := today[:7] + "-01"
	w, err := s.SaveWorker(ctx, f, u, Worker{Name: "Monthly", Pay: "month", RateMinor: 3100000, StartedOn: start})
	if err != nil {
		t.Fatal(err)
	}
	owed := func() (int64, float64) {
		list, err := s.Workers(ctx, f, today[:7])
		if err != nil || len(list) != 1 {
			t.Fatal(list, err)
		}
		return list[0].Owed, list[0].MonthDays
	}
	days := daysBetween(start, today) + 1
	day := int64(3100000 / monthLength(today))
	got, n := owed()
	if n != float64(days) || got < day*int64(days)-50 || got > (day+1)*int64(days)+50 {
		t.Fatalf("owed %d for %.0f days", got, n)
	}
	if err := s.MarkWork(ctx, f, u, []WorkDay{{WorkerID: w.ID, Date: today, Part: 0}}); err != nil {
		t.Fatal(err)
	}
	if less, n2 := owed(); n2 != n-1 || less >= got {
		t.Errorf("an absent day must come off: %d then %d", got, less)
	}
}

func TestAFeedForSeveralKinds(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	for _, sp := range []string{"cow", "buffalo"} {
		for i := 0; i < 2; i++ {
			if _, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: sp, Sex: "female"}}); err != nil {
				t.Fatal(err)
			}
		}
	}
	it, err := s.AddStockItem(ctx, f, u, StockItem{Name: "Cattle feed", Kind: "feed", Unit: "kg", SpeciesID: "cow", AlsoFor: "buffalo, cow"})
	if err != nil {
		t.Fatal(err)
	}
	if it.AlsoFor != "buffalo" {
		t.Errorf("also for %q", it.AlsoFor)
	}
	list, err := s.ListStock(ctx, f)
	if err != nil || len(list) != 1 || list[0].Head != 4 {
		t.Fatalf("%+v %v", list, err)
	}
	if _, err := s.AddStockItem(ctx, f, u, StockItem{Name: "Odd", Kind: "feed", Unit: "kg", SpeciesID: "cow", AlsoFor: "dragon"}); err == nil {
		t.Error("an unknown kind must be refused")
	}
}

func TestPruningAndWeedingCostsReachTheBooks(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	p, err := s.CreatePlot(ctx, f, u, Plot{Name: "Grove", AreaM2: 400, CropID: "tomato", Status: "growing"})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"weeding", "pruning"} {
		if _, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: kind, Date: s.today(f), Data: map[string]any{"cost_minor": float64(60000)}}); err != nil {
			t.Fatal(err)
		}
	}
	var n, sum int64
	s.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(amount_minor),0) FROM money_entries WHERE farm_id=? AND category='labour' AND link_type='plot'`, f).Scan(&n, &sum)
	if n != 2 || sum != 120000 {
		t.Errorf("%d entries, %d", n, sum)
	}
}
