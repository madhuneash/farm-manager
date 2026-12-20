package farm

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestGrowthStagesAndFeedSwitch(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01
	ctx := context.Background()
	str := func(v string) *string { return &v }
	// Layer chicks hatched 50 days ago: chicks, moving to grower feed at 8 weeks (day 56), in 6 days.
	chicks, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 100, Purpose: "layer", Stage: "brooding", BornOn: str("2026-04-12")}})
	if err != nil {
		t.Fatal(err)
	}
	// A goat kid born 100 days ago: weaned, on grower feed from day 180.
	kid, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "goat", Sex: "female", DOB: str("2026-02-21")}})
	if err != nil {
		t.Fatal(err)
	}
	// Tilapia stocked as fry 35 days ago: fry last 30 days, so they are due to be fingerlings.
	fish, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "nile_tilapia", LiveCount: 500, Stage: "fry", StartDate: "2026-04-27"}})
	if err != nil {
		t.Fatal(err)
	}
	growth, err := s.FarmGrowth(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Growth{}
	for _, g := range growth {
		by[g.SubjectID] = g
	}
	c := by[chicks.ID]
	if c.Stage.ID != "chick" || c.AgeDays != 50 || c.Next == nil || c.Next.ID != "grower" || c.DaysToNext != 6 || c.NextOn != "2026-06-07" || !c.SwitchSoon() {
		t.Errorf("chicks: %+v", c)
	}
	if c.StageKg != 1.7 || c.StageLeftKg != 0.2 || c.CycleKg < 7 || c.CycleKg > 8.5 { // 0.03 x 56; about 7–8 kg to point of lay
		t.Errorf("chick feed totals: stage %v left %v cycle %v", c.StageKg, c.StageLeftKg, c.CycleKg)
	}
	if k := by[kid.ID]; k.Stage.ID != "weaned" || k.Next.ID != "grower" || k.SwitchSoon() {
		t.Errorf("kid: %+v", k)
	}
	if fi := by[fish.ID]; !fi.InStage || fi.Stage.ID != "fry" || fi.Next.ID != "fingerling" || fi.DaysToNext != -5 {
		t.Errorf("fish: %+v", fi)
	}

	// The chicks get a feed-switch task a week ahead.
	rem, err := s.Reminders(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rem {
		if r.Kind == "feed_switch" && r.SubjectID == chicks.ID {
			found = strings.Contains(r.Title, "grower feed by 7 Jun") && strings.Contains(r.Detail, "Grower or developer feed")
		}
	}
	if !found {
		t.Errorf("no switch task: %+v", rem)
	}

	// The tilapia move on to fingerlings by themselves; the chicks are still chicks (brooding).
	moved, err := s.AdvanceStages(ctx, f)
	if err != nil || len(moved) != 1 || !strings.Contains(moved[0], "fingerling") {
		t.Fatalf("moved %v %v", moved, err)
	}
	if b, _ := s.GetBatch(ctx, f, fish.ID); b.Stage != "fingerling" {
		t.Errorf("fish stage %s", b.Stage)
	}
	if again, _ := s.AdvanceStages(ctx, f); len(again) != 0 {
		t.Errorf("moved twice: %v", again)
	}
	// Ten days on, the chicks are growers.
	s.Now = func() time.Time { return time.Date(2026, 6, 11, 9, 0, 0, 0, time.UTC) }
	if moved, _ := s.AdvanceStages(ctx, f); len(moved) != 1 || !strings.Contains(moved[0], "growing") {
		t.Errorf("chicks not moved: %v", moved)
	}
	// Someone puts them back to brooding by hand: the app leaves that alone.
	if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: chicks.ID, Type: "stage", Date: "2026-06-11", Data: map[string]any{"stage": "brooding"}}); err != nil {
		t.Fatal(err)
	}
	if moved, _ := s.AdvanceStages(ctx, f); len(moved) != 0 {
		t.Errorf("overrode the farmer: %v", moved)
	}
}

func TestFeedExcess(t *testing.T) {
	it := StockItem{Name: "Layer mash", Kind: "feed", Unit: "kg", UseBasis: "logs", AvgDailyUse: 15, TypicalDailyUse: 11.5, Head: 100}
	r, ok := excessReminder(it)
	if !ok || !strings.Contains(r.Title, "about 30% more") || !strings.Contains(r.Detail, "11.5 kg") {
		t.Errorf("excess: %v %+v", ok, r)
	}
	it.AvgDailyUse = 12
	if _, ok := excessReminder(it); ok {
		t.Errorf("12 vs 11.5 is not excess")
	}
}
