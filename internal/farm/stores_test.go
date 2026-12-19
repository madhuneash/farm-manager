package farm

import (
	"context"
	"strings"
	"testing"
)

func TestStores(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if _, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female"}}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 4; i++ {
		if _, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "sheep", Sex: "female"}}); err != nil {
			t.Fatal(err)
		}
	}

	// A vermicompost bed started 60 days ago: past its ready date, not yet harvested.
	bed, err := s.CreateStore(ctx, f, u, FarmStore{Kind: "vermicompost", Name: "Bed 1", Crop: "cow dung and leaves", StartedOn: "2026-04-02", InputKg: 500, WormsKg: 2})
	if err != nil {
		t.Fatal(err)
	}
	if bed.Code != "CMP-01" || bed.ReadyOn == nil || *bed.ReadyOn != "2026-05-27" || bed.Stage != "ready" || bed.Group != "compost" || bed.NextWater == "" {
		t.Fatalf("new bed: %+v", bed)
	}
	if _, err := s.AddStoreLog(ctx, f, u, "INR", StoreLog{StoreID: bed.ID, Type: "use", QtyKg: 10}); err == nil {
		t.Error("used compost before harvesting")
	}
	if _, err := s.AddStoreLog(ctx, f, u, "INR", StoreLog{StoreID: bed.ID, Type: "harvest", QtyKg: 300}); err != nil {
		t.Fatal(err)
	}
	sale, err := s.AddStoreLog(ctx, f, u, "INR", StoreLog{StoreID: bed.ID, Type: "sell", QtyKg: 100, Data: map[string]any{"price_minor": 100000.0}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddStoreLog(ctx, f, u, "INR", StoreLog{StoreID: bed.ID, Type: "use", QtyKg: 250}); err == nil || !strings.Contains(err.Error(), "200") {
		t.Errorf("used more than was left: %v", err)
	}
	bed, _ = s.GetStore(ctx, f, bed.ID)
	if bed.MadeKg != 300 || bed.SoldKg != 100 || bed.LeftKg != 200 || bed.Stage != "in_use" {
		t.Fatalf("after harvest and sale: %+v", bed)
	}
	var income int64
	s.DB.QueryRow(`SELECT COALESCE(SUM(amount_minor),0) FROM money_entries WHERE category='vermicompost' AND voided_at IS NULL`).Scan(&income)
	if income != 100000 {
		t.Errorf("vermicompost income %d", income)
	}
	if err := s.VoidStoreLog(ctx, f, u, sale.ID, "typo"); err != nil {
		t.Fatal(err)
	}
	s.DB.QueryRow(`SELECT COALESCE(SUM(amount_minor),0) FROM money_entries WHERE category='vermicompost' AND voided_at IS NULL`).Scan(&income)
	if bed, _ = s.GetStore(ctx, f, bed.ID); bed.LeftKg != 300 || income != 0 {
		t.Errorf("after void: left %v, income %d", bed.LeftKg, income)
	}

	// Silage sealed a week ago is still fermenting; hay is ready at once.
	sil, err := s.CreateStore(ctx, f, u, FarmStore{Kind: "silage", Crop: "maize", StartedOn: "2026-05-25", InputKg: 3000})
	if err != nil {
		t.Fatal(err)
	}
	if sil.Code != "FOD-01" || sil.Stage != "making" || *sil.ReadyOn != "2026-07-09" {
		t.Fatalf("silage: %+v", sil)
	}
	hay, _ := s.CreateStore(ctx, f, u, FarmStore{Kind: "hay", InputKg: 100})
	green, _ := s.CreateStore(ctx, f, u, FarmStore{Kind: "green_fodder", InputKg: 400})
	if _, err := s.AddStoreLog(ctx, f, u, "INR", StoreLog{StoreID: hay.ID, Type: "harvest", QtyKg: 10}); err == nil {
		t.Error("harvested fodder")
	}
	if _, err := s.AddStoreLog(ctx, f, u, "INR", StoreLog{StoreID: hay.ID, Type: "add", QtyKg: 50, Data: map[string]any{"cost_minor": 50000.0}}); err != nil {
		t.Fatal(err)
	}
	sum, err := s.Stores(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	b := sum.Fodder
	// 2 cows (25 green, 6 dry) and 4 sheep (3.5 green, 0.5 dry): 64 kg green and 14 kg dry a day.
	if b.GreenNeedKg != 64 || b.DryNeedKg != 14 || b.GreenLeftKg != 400 || b.DryLeftKg != 150 || b.GreenComing != 3000 ||
		b.GreenDays == nil || *b.GreenDays != 6 || *b.DryDays != 10 || b.CompostLeft != 300 {
		t.Fatalf("fodder budget: %+v", b)
	}
	_ = green
	rs, err := s.Reminders(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]string{}
	for _, r := range rs {
		kinds[r.Kind+":"+r.Level] = r.Title
	}
	if kinds["fodder_low:warn"] == "" {
		t.Errorf("no low fodder warning: %v", kinds)
	}
	if _, err := s.CreateStore(ctx, f, u, FarmStore{Kind: "mulch"}); err == nil {
		t.Error("unknown kind accepted")
	}
}
