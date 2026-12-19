package farm

import (
	"context"
	"testing"
)

// Removing an animal or flock takes it off the farm's lists but keeps its history; voiding the entry brings it back.
func TestRemoveKeepsHistory(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	cow, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female"}})
	if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: cow.ID, Type: "vaccination", Data: map[string]any{"vaccine": "FMD"}}); err != nil {
		t.Fatal(err)
	}
	res, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: cow.ID, Type: "removed", Data: map[string]any{"reason": "entered twice"}})
	if err != nil {
		t.Fatal(err)
	}
	onFarm, _ := s.ListAnimals(ctx, f, AnimalFilter{})
	past, _ := s.ListAnimals(ctx, f, AnimalFilter{Status: "past"})
	if len(onFarm) != 0 || len(past) != 1 || past[0].Status != "removed" {
		t.Fatalf("on farm %d, past %d", len(onFarm), len(past))
	}
	events, _ := s.ListEvents(ctx, f, EventFilter{SubjectType: "animal", SubjectID: cow.ID})
	if len(events) != 2 {
		t.Fatalf("history lost: %d events", len(events))
	}
	if err := s.VoidEvent(ctx, f, u, res.Event.ID, "put back"); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.GetAnimal(ctx, f, cow.ID); a.Status != "active" {
		t.Fatalf("restored status %q", a.Status)
	}

	flock, _ := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 30}})
	if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: flock.ID, Type: "removed"}); err != nil {
		t.Fatal(err)
	}
	active, _ := s.ListBatches(ctx, f, "", "", "")
	gone, _ := s.ListBatches(ctx, f, "", "past", "")
	if len(active) != 0 || len(gone) != 1 {
		t.Fatalf("active %d, past %d", len(active), len(gone))
	}
}

// Adding the first animal of a species turns the species on for the farm.
func TestFirstAnimalEnablesSpecies(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	if _, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "dog", Sex: "female"}}); err != nil {
		t.Fatal(err)
	}
	cfg, err := s.SpeciesFor(ctx, s.DB, f, "dog")
	if err != nil || !cfg.Enabled || cfg.Mode != "individual" {
		t.Fatalf("dog not enabled: %+v %v", cfg.Enabled, err)
	}
}
