package farm

import (
	"context"
	"strings"
	"testing"
)

func TestApiary(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01
	ctx := context.Background()
	h, err := s.CreateHive(ctx, f, u, Hive{Name: "Mango tree", Bee: "apis_cerana", BoxType: "newton", Site: "Orchard",
		ColonyStartedOn: str("2025-03-01"), ColonySource: "swarm", QueenBornOn: str("2025-04-01"), Frames: 8})
	if err != nil {
		t.Fatal(err)
	}
	if h.Code != "HIV-01" || h.BeeName == "" || h.ColonyAgeDays == nil || *h.ColonyAgeDays != 457 || h.RequeenDue != "2026-04-01" || !h.Kept {
		t.Fatalf("new hive: %+v", h)
	}
	if _, err := s.CreateHive(ctx, f, u, Hive{Bee: "bumblebee"}); err == nil {
		t.Error("unknown bee accepted")
	}
	if _, err := s.CreateHive(ctx, f, u, Hive{QueenBornOn: str("2027-01-01")}); err == nil {
		t.Error("future queen date accepted")
	}

	// The box and colony were bought: the apiary's investment.
	if _, err := s.AddMoney(ctx, f, u, "INR", MoneyEntry{Kind: "setup", Category: "beehives", AmountMinor: 250000, Date: "2025-03-01", LinkType: "hive", LinkID: h.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMoney(ctx, f, u, "INR", MoneyEntry{Kind: "setup", Category: "equipment", AmountMinor: 800000, Date: "2025-03-01", LinkType: "apiary"}); err != nil {
		t.Fatal(err)
	}

	// An inspection with queen cells: swarm risk.
	if _, err := s.AddHiveLog(ctx, f, u, "INR", HiveLog{HiveID: h.ID, Type: "inspection", Date: "2026-05-25",
		Data: map[string]any{"queen_seen": true, "eggs_seen": true, "brood_frames": 5.0, "strength": "strong", "queen_cells": 3.0}}); err != nil {
		t.Fatal(err)
	}
	// Honey from two years, one sold.
	for _, d := range []struct {
		date string
		kg   float64
		sold float64
	}{{"2025-11-10", 4, 0}, {"2026-04-20", 6.5, 390000}} {
		if _, err := s.AddHiveLog(ctx, f, u, "INR", HiveLog{HiveID: h.ID, Type: "harvest", Date: d.date, Data: map[string]any{"honey_kg": d.kg, "wax_kg": 0.3, "price_minor": d.sold}}); err != nil {
			t.Fatal(err)
		}
	}
	// A treatment locks the honey.
	if _, err := s.AddHiveLog(ctx, f, u, "INR", HiveLog{HiveID: h.ID, Type: "treatment", Date: "2026-05-30", Data: map[string]any{"product": "Formic acid", "withdrawal_days": 14.0, "cost_minor": 45000.0}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddHiveLog(ctx, f, u, "INR", HiveLog{HiveID: h.ID, Type: "harvest", Data: map[string]any{"honey_kg": 2.0}}); err == nil || !strings.Contains(err.Error(), "2026-06-13") {
		t.Errorf("harvest during the lock: %v", err)
	}
	h, _ = s.GetHive(ctx, f, h.ID)
	if !h.SwarmRisk || h.Strength != "strong" || h.LastInspection != "2026-05-25" || h.NextInspection != "2026-06-04" || h.HarvestLockTill != "2026-06-13" ||
		h.HoneyKgTotal != 10.5 || h.HoneyKgByYear["2025"] != 4 || h.WaxKgTotal != 0.6 {
		t.Fatalf("after logs: %+v", h)
	}

	// A new queen resets her age; the requeen reminder goes away.
	if _, err := s.AddHiveLog(ctx, f, u, "INR", HiveLog{HiveID: h.ID, Type: "queen", Data: map[string]any{"source": "reared", "mark": "white"}}); err != nil {
		t.Fatal(err)
	}
	h, _ = s.GetHive(ctx, f, h.ID)
	if h.QueenBornOn == nil || *h.QueenBornOn != "2026-06-01" || h.QueenMark != "white" || *h.QueenAgeDays != 0 {
		t.Errorf("new queen: %+v", h)
	}

	// A split makes a queenless child hive and notes it on both.
	child, err := s.SplitHive(ctx, f, u, h.ID, Hive{Name: "Split"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if child.Code != "HIV-02" || child.ParentCode != "HIV-01" || child.Status != "queenless" || child.Bee != "apis_cerana" || child.Site != "Orchard" {
		t.Fatalf("split: %+v", child)
	}
	logs, _ := s.ListHiveLogs(ctx, f, h.ID)
	if logs[0].Type != "split" && logs[1].Type != "split" {
		t.Errorf("split not logged on parent: %+v", logs[:2])
	}

	rs, err := s.Reminders(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]bool{}
	for _, r := range rs {
		if r.SubjectType == "hive" {
			kinds[r.Kind+":"+r.SubjectTag] = true
		}
	}
	for _, k := range []string{"hive_swarm:HIV-01", "withdrawal:HIV-01", "hive_queenless:HIV-02"} {
		if !kinds[k] {
			t.Errorf("missing reminder %s in %v", k, kinds)
		}
	}
	if kinds["hive_requeen:HIV-01"] {
		t.Error("requeen reminder after a new queen")
	}

	// The summary: honey per box per year and the money.
	a, err := s.Apiary(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if a.Kept != 2 || a.Queenless != 1 || len(a.Years) != 2 || a.Years[0].Year != "2026" || a.Years[0].KgPerBox != 6.5 || a.Years[0].IncomeMinor != 390000 {
		t.Fatalf("summary: %+v", a)
	}
	if a.SetupMinor != 1050000 || a.RunningMinor != 45000 || a.IncomeMinor != 390000 || a.ProfitMinor != 390000-45000-1050000 {
		t.Errorf("money: setup %d running %d income %d profit %d", a.SetupMinor, a.RunningMinor, a.IncomeMinor, a.ProfitMinor)
	}
	rep, err := s.Profit(ctx, f, "INR", "2025-01-01", "2026-12-31")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rep.Species {
		found = found || (r.SpeciesID == ApiaryKey && r.Income == 390000)
	}
	if !found {
		t.Errorf("apiary missing from the profit report: %+v", rep.Species)
	}

	// A lost colony stops being counted and reminded.
	if _, err := s.AddHiveLog(ctx, f, u, "INR", HiveLog{HiveID: child.ID, Type: "loss", Data: map[string]any{"status": "absconded"}}); err != nil {
		t.Fatal(err)
	}
	a, _ = s.Apiary(ctx, f)
	if a.Kept != 1 || a.Lost != 1 || a.Hives[len(a.Hives)-1].Code != "HIV-02" {
		t.Errorf("after loss: kept %d lost %d", a.Kept, a.Lost)
	}
}
