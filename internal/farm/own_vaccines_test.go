package farm

import (
	"context"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Today in the tests is 2026-06-01.
func TestEachBatchHasItsOwnSchedule(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	flock := func(born string) Batch {
		t.Helper()
		b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 50, StartDate: born, BornOn: str(born)}})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	young, old := flock("2026-05-20"), flock("2025-12-01")
	extra, err := s.AddFarmVaccine(ctx, f, u, "custom", catalog.Vaccine{Name: "Farm vaccine", Disease: "D", Species: []string{"chicken", "duck"}, FirstAge: 20})
	if err != nil {
		t.Fatal(err)
	}
	due := func(b Batch, id string) string {
		t.Helper()
		p, err := s.VaccinePlan(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, sv := range p.Subjects {
			for _, d := range sv.Doses {
				if sv.SubjectID == b.ID && d.VaccineID == id {
					return d.Name + " " + d.Due
				}
			}
		}
		return ""
	}

	// A changed age counts for that batch only, and not for the farm's list.
	if err := s.UpdateOwnVaccine(ctx, f, u, "batch", young.ID, extra.ID, catalog.Vaccine{Name: "Farm vaccine", Disease: "D", Species: []string{"duck"}, FirstAge: 30}); err != nil {
		t.Fatal(err)
	}
	if got := due(young, extra.ID); got != "Farm vaccine 2026-06-19" {
		t.Errorf("young batch: %q", got)
	}
	if got := due(old, extra.ID); got != "Farm vaccine 2025-12-21" {
		t.Errorf("the other batch keeps the farm's age: %q", got)
	}
	_, list, _ := s.FarmVaccines(ctx, f)
	for _, v := range list {
		if v.ID == extra.ID && (v.FirstAge != 20 || len(v.Species) != 2 || v.Own != "") {
			t.Errorf("the farm's list changed: %+v", v)
		}
	}

	// Off for one batch, still on for the other; the changed ages stay.
	if err := s.SetOwnVaccine(ctx, f, u, "batch", young.ID, extra.ID, false); err != nil {
		t.Fatal(err)
	}
	if due(young, extra.ID) != "" || due(old, extra.ID) == "" {
		t.Error("switching off must count for one batch only")
	}
	if err := s.SetOwnVaccine(ctx, f, u, "batch", young.ID, extra.ID, true); err != nil {
		t.Fatal(err)
	}

	// A vaccine only the young batch gets can be recorded for it, and not for the other.
	only, err := s.AddOwnVaccine(ctx, f, u, "batch", young.ID, catalog.Vaccine{Name: "Only here", Disease: "E", FirstAge: 5})
	if err != nil {
		t.Fatal(err)
	}
	if due(young, only.ID) != "Only here 2026-05-25" || due(old, only.ID) != "" {
		t.Errorf("only the young batch: %q %q", due(young, only.ID), due(old, only.ID))
	}
	if n, err := s.RecordVaccination(ctx, f, u, "INR", only.ID, "2026-06-01", "", "", []string{"batch|" + young.ID, "batch|" + old.ID}); err == nil || n != 0 {
		t.Errorf("the other batch doesn't have it, so nothing is recorded: %d %v", n, err)
	}
	if n, err := s.RecordVaccination(ctx, f, u, "INR", only.ID, "2026-06-01", "", "", []string{"batch|" + young.ID}); err != nil || n != 1 {
		t.Errorf("record: %d %v", n, err)
	}

	// A batch split off starts with the same schedule and then goes its own way.
	res, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: young.ID, Type: "split", Date: "2026-06-01", Data: map[string]any{"count": 10}})
	if err != nil {
		t.Fatal(err)
	}
	all, _ := s.ListBatches(ctx, f, "", "", "")
	var half Batch
	for _, b := range all {
		if b.Tag == res.Created[0] {
			half = b
		}
	}
	if got := due(half, extra.ID); got != "Farm vaccine 2026-06-19" {
		t.Errorf("split batch: %q", got)
	}
	if err := s.ResetOwnVaccine(ctx, f, u, "batch", half.ID, extra.ID); err != nil {
		t.Fatal(err)
	}
	if got := due(half, extra.ID); got != "Farm vaccine 2026-06-09" {
		t.Errorf("back to the farm's list: %q", got)
	}
	if got := due(young, extra.ID); got != "Farm vaccine 2026-06-19" {
		t.Errorf("the first batch is untouched: %q", got)
	}

	// The plan names only what differs, even with every vaccine off, so it can be turned on again.
	_, mine, _ := s.OwnVaccines(ctx, f, "batch", old.ID)
	for _, v := range mine {
		if err := s.SetOwnVaccine(ctx, f, u, "batch", old.ID, v.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := s.VaccinePlan(ctx, f)
	if len(p.Own["batch|"+old.ID]) != len(mine) || len(p.Own["batch|"+young.ID]) != 2 || len(p.Own["batch|"+half.ID]) != 1 {
		t.Errorf("differences: old %d of %d, young %d, half %d", len(p.Own["batch|"+old.ID]), len(mine), len(p.Own["batch|"+young.ID]), len(p.Own["batch|"+half.ID]))
	}
	if err := s.SetOwnVaccine(ctx, f, u, "batch", old.ID, "fmd", false); err != ErrNotFound {
		t.Errorf("a cattle vaccine has no place in a flock: %v", err)
	}
}

func TestEachAnimalHasItsOwnSchedule(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	cow := func(sex string) Animal {
		t.Helper()
		a, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: sex, DOB: str("2026-02-01")}})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	one, other := cow("female"), cow("female")
	due := func(id, vaccine string) string {
		t.Helper()
		p, err := s.VaccinePlan(ctx, f)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range subjectOf(t, p, id).Doses {
			if d.VaccineID == vaccine {
				return d.Due
			}
		}
		return "none"
	}
	usual := due(other.ID, "fmd")
	if err := s.UpdateOwnVaccine(ctx, f, u, "animal", one.ID, "fmd", catalog.Vaccine{Name: "FMD", Disease: "FMD", Sex: "male", FirstAge: 200, Repeat: 180}); err != nil {
		t.Fatal(err)
	}
	if got := due(one.ID, "fmd"); got != "2026-08-20" {
		t.Errorf("its own age, and it counts whatever sex was sent: %s", got)
	}
	if got := due(other.ID, "fmd"); got != usual {
		t.Errorf("the other animal keeps the farm's: %s, not %s", got, usual)
	}
	only, err := s.AddOwnVaccine(ctx, f, u, "animal", one.ID, catalog.Vaccine{Name: "Only hers", Disease: "E", FirstAge: 90})
	if err != nil {
		t.Fatal(err)
	}
	if due(one.ID, only.ID) != "2026-05-02" || due(other.ID, only.ID) != "none" {
		t.Error("a vaccine added for one animal is hers only")
	}
	if n, err := s.RecordVaccination(ctx, f, u, "INR", only.ID, "2026-06-01", "", "", []string{"animal|" + one.ID, "animal|" + other.ID}); err == nil || n != 0 {
		t.Errorf("not for the other: %d %v", n, err)
	}
	if n, err := s.RecordVaccination(ctx, f, u, "INR", only.ID, "2026-06-01", "", "", []string{"animal|" + one.ID}); err != nil || n != 1 {
		t.Errorf("record: %d %v", n, err)
	}
	// With everything off she stays in the plan, so it can be undone.
	_, list, _ := s.OwnVaccines(ctx, f, "animal", one.ID)
	for _, v := range list {
		if err := s.SetOwnVaccine(ctx, f, u, "animal", one.ID, v.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	if due(one.ID, "fmd") != "none" || due(other.ID, "fmd") != usual {
		t.Error("switched off for one animal only")
	}
	if err := s.ResetOwnVaccine(ctx, f, u, "animal", one.ID, "fmd"); err != nil {
		t.Fatal(err)
	}
	if got := due(one.ID, "fmd"); got != usual {
		t.Errorf("back to the farm's: %s", got)
	}
	if err := s.SetOwnVaccine(ctx, f, u, "hive", one.ID, "fmd", false); err == nil {
		t.Error("only batches and animals have schedules")
	}

	// A bird kept as a breeder starts with its flock's schedule.
	b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 20, StartDate: "2026-01-01", BornOn: str("2026-01-01")}})
	if err != nil {
		t.Fatal(err)
	}
	mine, err := s.AddOwnVaccine(ctx, f, u, "batch", b.ID, catalog.Vaccine{Name: "Flock's own", Disease: "E", FirstAge: 200})
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: "promote", Date: "2026-06-01", Data: map[string]any{"sex": "male"}})
	if err != nil {
		t.Fatal(err)
	}
	birds, _ := s.ListAnimals(ctx, f, AnimalFilter{Query: res.Created[0]})
	if len(birds) != 1 || due(birds[0].ID, mine.ID) != "2026-07-20" {
		t.Errorf("the breeder's schedule: %+v", birds)
	}
}
