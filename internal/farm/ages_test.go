package farm

import (
	"context"
	"testing"
)

// Each animal and flock is listed with the age group its birth date puts it in, and one that has given birth is grown.
func TestAgeGroups(t *testing.T) {
	s, farmID, user := setup(t)
	ctx := context.Background()
	add := func(sp, sex, born string, dam *string) Animal {
		t.Helper()
		in := NewAnimal{Animal: Animal{SpeciesID: sp, Sex: sex, DamID: dam}}
		if born != "" {
			in.DOB = &born
		}
		a, err := s.CreateAnimal(ctx, farmID, user, "INR", in)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	want := map[string]string{}
	want[add("cow", "female", "2026-03-01", nil).ID] = "Calves"
	want[add("cow", "female", "2025-01-01", nil).ID] = "Heifers and young bulls"
	want[add("cow", "female", "2020-01-01", nil).ID] = "Adults"
	want[add("cow", "male", "", nil).ID] = ""
	mother := add("cow", "female", "", nil) // no birth date, but she has a calf
	want[mother.ID] = "Adults"
	want[add("cow", "female", "2026-05-01", &mother.ID).ID] = "Calves"
	want[add("goat", "female", "2026-05-01", nil).ID] = "Kids"
	list, err := s.ListAnimals(ctx, farmID, AnimalFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != len(want) {
		t.Fatalf("%d animals, want %d", len(list), len(want))
	}
	for _, a := range list {
		if a.AgeName != want[a.ID] {
			t.Errorf("%s: %q, want %q", a.Tag, a.AgeName, want[a.ID])
		}
	}

	flock := func(start, stage, purpose string) {
		t.Helper()
		if _, err := s.CreateBatch(ctx, farmID, user, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", StartDate: start, Stage: stage, Purpose: purpose, LiveCount: 10, Name: start + stage}}); err != nil {
			t.Fatal(err)
		}
	}
	flock("2026-05-28", "brooding", "layer")
	flock("2026-05-28", "laying", "layer") // bought grown a few days ago
	flock("2025-01-01", "growing", "layer")
	batches, err := s.ListBatches(ctx, farmID, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{"2026-05-28brooding": "Chicks", "2026-05-28laying": "Adults", "2025-01-01growing": "Adults"}
	for _, b := range batches {
		if b.AgeName != names[b.Name] {
			t.Errorf("%s: %q, want %q", b.Name, b.AgeName, names[b.Name])
		}
	}
}
