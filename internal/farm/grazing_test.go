package farm

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/advisor"
)

func inBritain(t *testing.T, s *Store, f string) {
	t.Helper()
	if _, err := s.DB.Exec(`UPDATE farms SET country='GB' WHERE id=?`, f); err != nil {
		t.Fatal(err)
	}
}

func TestPastureAndHayHaveNoHarvestDate(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	inBritain(t, s, f)
	for name, want := range map[string]string{"Permanent pasture": "Grazed pasture", "Hay meadow grass": "Hay meadow"} {
		p, err := s.CreatePlot(ctx, f, u, Plot{Name: name, AreaM2: 1000, CropID: "custom", CropName: name, Status: "growing", Irrigation: "rainfed", PlantedOn: str("2018-04-15")})
		if err != nil {
			t.Fatal(err)
		}
		var plan advisor.Plan
		if plan, err = s.PlotPlan(ctx, f, p.ID, "", false); err != nil {
			t.Fatal(err)
		}
		got, err := s.GetPlot(ctx, f, p.ID)
		if err != nil || plan.Harvest != nil || plan.Stage.Name != want || got.TreeCrop {
			t.Errorf("%s: %+v %+v tree %v %v", name, plan.Stage, plan.Harvest, got.TreeCrop, err)
		}
		r, err := s.Rotations(ctx, f, p.ID)
		if err != nil || !r[0].Grass || r[0].Trees || len(r[0].Good) == 0 {
			t.Fatalf("%+v %v", r, err)
		}
		for _, c := range append(r[0].Good, r[0].Avoid...) {
			if c.CropID == "blackgram" || c.CropID == "chickpea" {
				t.Errorf("%s doesn't grow in Britain", c.Name)
			}
		}
	}
}

func TestAThinPregnantEweIsAnAlert(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	today := s.today(f)
	a, err := s.CreateAnimal(ctx, f, u, "GBP", NewAnimal{Animal: Animal{SpeciesID: "sheep", Sex: "female", Nickname: "Clover", OwnTag: "UK 123", DOB: str(addDays(today, -900))}, Date: addDays(today, -200)})
	if err != nil {
		t.Fatal(err)
	}
	log := func(typ, day string, d map[string]any) {
		t.Helper()
		if _, err := s.RecordEvent(ctx, f, u, "GBP", Event{SubjectType: "animal", SubjectID: a.ID, Type: typ, Date: day, Data: d}); err != nil {
			t.Fatal(err)
		}
	}
	log("weigh", addDays(today, -40), map[string]any{"weight_kg": 68.0})
	log("weigh", addDays(today, -5), map[string]any{"weight_kg": 67.0})
	if got, _, err := s.EarlyWarnings(ctx, f); err != nil || len(got) != 0 {
		t.Fatalf("1%% is nothing: %+v %v", got, err)
	}
	log("service", addDays(today, -60), map[string]any{})
	log("weigh", addDays(today, -1), map[string]any{"weight_kg": 61.0})
	got, _, err := s.EarlyWarnings(ctx, f)
	if err != nil || len(got) != 1 || got[0].Level != "alert" || !strings.HasSuffix(got[0].Title, " lost 9% of the weight") || !strings.Contains(got[0].Checks[0], "vet") {
		t.Fatalf("%+v %v", got, err)
	}
	// The same ear tag again is asked about.
	_, err = s.CreateAnimal(WithQuestions(ctx, nil), f, u, "GBP", NewAnimal{Animal: Animal{SpeciesID: "sheep", Sex: "female", Nickname: "Moss", OwnTag: "uk 123"}})
	var un *Unsure
	if !errors.As(err, &un) || !strings.Contains(un.Question, "Clover") {
		t.Errorf("a second animal with one ear tag: %v", err)
	}
}

func TestGoatsInBritainHaveAVaccine(t *testing.T) {
	s, f, _ := setup(t)
	inBritain(t, s, f)
	picks, err := s.Picks(context.Background(), f, true)
	if err != nil || strings.Contains(strings.Join(picks["breed:sheep"], ","), "Mecheri") || !strings.Contains(strings.Join(picks["breed:sheep"], ","), "Suffolk") {
		t.Errorf("%v %v", picks["breed:sheep"], err)
	}
	_, list, err := s.FarmVaccines(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list {
		if strings.Contains(strings.Join(v.Species, ","), "goat") {
			return
		}
	}
	t.Error("no goat vaccine for Britain")
}

// Two days of entries in one week and seven in the next isn't a rise in eggs.
func TestWeeksWithFewerEntriesAreNotCompared(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 20, Stage: "laying", StartDate: addDays(s.today(f), -60)}})
	if err != nil {
		t.Fatal(err)
	}
	last := addDays(monday(s.today(f)), -7)
	add := func(day string) {
		t.Helper()
		if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: "production", Date: day, Data: map[string]any{"product": "eggs", "qty": 15.0}}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 7 {
		add(addDays(last, i))
	}
	add(addDays(last, -1))
	add(addDays(last, -2))
	r, err := s.WeeklyReport(ctx, f, "INR", last, false)
	if err != nil || len(r.Numbers) == 0 || r.Numbers[0].Value != 105 || r.Numbers[0].Before != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, g := range r.Good {
		if strings.Contains(g.Title, "went up") {
			t.Error(g.Title)
		}
	}
}

func TestWateringBeforeThePlantCameIsAsked(t *testing.T) {
	s, f, u := setup(t)
	h, err := s.CreateHousePlant(context.Background(), f, u, HousePlant{PlantID: "peace_lily", AcquiredOn: str(addDays(s.today(f), -30))})
	if err != nil {
		t.Fatal(err)
	}
	var un *Unsure
	if _, err = s.AddHousePlantLog(WithQuestions(context.Background(), nil), f, u, "INR", HousePlantLog{HousePlantID: h.ID, Type: "water", Date: "2020-01-01"}); !errors.As(err, &un) {
		t.Errorf("watered years before it came: %v", err)
	}
}

func TestAPlantKeepsItsPottingMixAndDraught(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	h, err := s.CreateHousePlant(ctx, f, u, HousePlant{PlantID: "mint", Soil: " Peat-free compost ", Draughty: true})
	if err != nil || h.Soil != "Peat-free compost" || !h.Draughty {
		t.Fatalf("%+v %v", h, err)
	}
	if _, err = s.AddHousePlantLog(ctx, f, u, "INR", HousePlantLog{HousePlantID: h.ID, Type: "mist"}); err != nil {
		t.Error(err)
	}
	h.Draughty, h.Soil = false, "Gritty mix"
	if h, err = s.UpdateHousePlant(ctx, f, u, h.ID, h); err != nil || h.Soil != "Gritty mix" || h.Draughty {
		t.Fatalf("%+v %v", h, err)
	}
}
