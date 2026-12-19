package farm

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

func TestHousePlantsCareAndSchedule(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01, farm in India (tropical once a location is set)
	ctx := context.Background()
	p, err := s.CreateHousePlant(ctx, f, u, HousePlant{PlantID: "pothos", Nickname: "Goldie", Room: "Hall", Light: "medium", AcquiredOn: str("2026-01-10")})
	if err != nil {
		t.Fatal(err)
	}
	if p.Code != "HP-01" || p.Name != "Pothos (money plant)" || p.Schedule == nil || p.Schedule.WaterStatus != "unknown" {
		t.Fatalf("new plant: %+v %+v", p, p.Schedule)
	}
	if _, err := s.AddHousePlantLog(ctx, f, u, "INR", HousePlantLog{HousePlantID: p.ID, Type: "water", Date: "2026-05-30"}); err != nil {
		t.Fatal(err)
	}
	fed, err := s.AddHousePlantLog(ctx, f, u, "INR", HousePlantLog{HousePlantID: p.ID, Type: "feed", Data: map[string]any{"cost_minor": float64(9900)}})
	if err != nil {
		t.Fatal(err)
	}
	p, _ = s.GetHousePlant(ctx, f, p.ID)
	if p.Schedule.WaterStatus != "ok" || p.Schedule.NextWater != "2026-06-06" || p.Schedule.FeedStatus != "ok" {
		t.Errorf("after care: %+v", p.Schedule)
	}
	rep, err := s.Profit(ctx, f, "INR", "2026-01-01", "2026-06-30")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rep.Species {
		found = found || (r.SpeciesID == PlantsKey && r.Running == 9900)
	}
	if !found {
		t.Errorf("plant costs missing from profit: %+v", rep.Species)
	}
	if err := s.VoidHousePlantLog(ctx, f, u, fed.ID, "wrong plant"); err != nil {
		t.Fatal(err)
	}

	// A plant identified by the agent, not in the catalog, keeps its (cleaned) care guide.
	care := &catalog.HousePlant{Name: "Weeping fig", Scientific: "Ficus benjamina", Light: "sunny-ish", WaterDays: [2]int{0, 400}, Fertilizer: catalog.PlantFeed{Kind: "magic", EveryDays: 1}}
	fig, err := s.CreateHousePlant(ctx, f, u, HousePlant{Care: care, Light: "bright_indirect"})
	if err != nil {
		t.Fatal(err)
	}
	if fig.Name != "Weeping fig" || fig.Care.Light != "medium" || fig.Care.WaterDays != [2]int{1, 90} || fig.Care.Fertilizer.Kind != "balanced" || fig.Schedule == nil {
		t.Errorf("custom plant: %+v care %+v", fig, fig.Care)
	}
	if _, err := s.CreateHousePlant(ctx, f, u, HousePlant{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("plant without a name accepted: %v", err)
	}
	res, _ := s.Lookup(ctx, f, "goldie")
	if len(res) != 1 || res[0].Type != "houseplant" {
		t.Errorf("search: %+v", res)
	}
	rems, err := s.Reminders(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	water := 0
	for _, r := range rems {
		if r.Kind == "plant_water" {
			water++
		}
	}
	if water != 1 { // the fig has never been watered on record; Goldie was watered 2 days ago
		t.Errorf("want 1 watering reminder, got %d: %+v", water, rems)
	}
}

func TestPropagationAndSales(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	mother, _ := s.CreateHousePlant(ctx, f, u, HousePlant{PlantID: "pothos", Purpose: "mother"})
	b, err := s.CreatePropagation(ctx, f, u, Propagation{ParentID: &mother.ID, Method: "Stem cuttings in water", Started: 20, StartedOn: "2026-03-01"})
	if err != nil {
		t.Fatal(err)
	}
	if b.Code != "PRP-01" || b.PlantID != "pothos" || b.ParentCode != "HP-01" || b.ReadyAround != "2026-04-26" || b.Available != 20 {
		t.Fatalf("batch: %+v", b)
	}
	b.Rooted, b.Lost, b.Stage = 18, 2, "ready"
	if b, err = s.UpdatePropagation(ctx, f, u, b.ID, b); err != nil || b.Available != 18 {
		t.Fatalf("update: %v %+v", err, b)
	}
	if b, err = s.SellPropagation(ctx, f, u, "INR", b.ID, 10, 150000, "", "Saturday market"); err != nil || b.Sold != 10 || b.Available != 8 || b.IncomeMinor != 150000 {
		t.Fatalf("sell: %v %+v", err, b)
	}
	if _, err := s.SellPropagation(ctx, f, u, "INR", b.ID, 9, 0, "", ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("sold more than available: %v", err)
	}
	b.Kept = 20
	if _, err := s.UpdatePropagation(ctx, f, u, b.ID, b); !errors.Is(err, ErrInvalid) {
		t.Errorf("counts over the total accepted: %v", err)
	}
	// Only rooted plants can be sold: 12 started, 9 rooted, 8 sold leaves 1 to sell, not 4.
	c, _ := s.CreatePropagation(ctx, f, u, Propagation{PlantID: "pothos", Started: 12, Rooted: 9})
	if _, err := s.SellPropagation(ctx, f, u, "INR", c.ID, 8, 0, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SellPropagation(ctx, f, u, "INR", c.ID, 2, 0, "", ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("sold unrooted cuttings: %v", err)
	}
	c, _ = s.GetPropagation(ctx, f, c.ID)
	if c.Sellable != 1 || c.Available != 4 {
		t.Errorf("sellable %d available %d", c.Sellable, c.Available)
	}
	c.Rooted = 5
	if _, err := s.UpdatePropagation(ctx, f, u, c.ID, c); !errors.Is(err, ErrInvalid) {
		t.Errorf("rooted below sold accepted: %v", err)
	}

	list, _ := s.ListPropagations(ctx, f)
	if len(list) != 2 || list[1].IncomeMinor != 150000 {
		t.Errorf("list: %+v", list)
	}
}

func TestPlantIDLifecycle(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	a, _ := s.CreatePlantID(ctx, f, u, "photo", "")
	b, _ := s.CreatePlantID(ctx, f, u, "name", "Monstera")
	if _, err := s.CreatePlantID(ctx, f, u, "name", "x"); !errors.Is(err, ErrConflict) {
		t.Errorf("third pending allowed: %v", err)
	}
	_ = s.FinishPlantID(ctx, a.ID, json.RawMessage(`{"is_plant":true}`), "")
	_ = s.FailStalePlantIDs(ctx)
	got, _ := s.GetPlantID(ctx, f, b.ID)
	if got.Status != "failed" {
		t.Errorf("stale: %+v", got)
	}
	list, _ := s.ListPlantIDs(ctx, f)
	if len(list) != 2 {
		t.Errorf("list: %d", len(list))
	}
}

func TestReminderWording(t *testing.T) {
	if got := thousands(19335.4); got != "19,335" {
		t.Fatalf("thousands: %q", got)
	}
	if got := thousands(999); got != "999" {
		t.Fatalf("thousands: %q", got)
	}
	if got := notBefore("2026-06-01", "2026-12-19"); got != "2026-12-19" {
		t.Fatalf("notBefore: %q", got)
	}
	if got := notBefore("2027-01-05", "2026-12-19"); got != "2027-01-05" {
		t.Fatalf("notBefore: %q", got)
	}
}
