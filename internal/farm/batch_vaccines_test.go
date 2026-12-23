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
	if err := s.UpdateBatchVaccine(ctx, f, u, young.ID, extra.ID, catalog.Vaccine{Name: "Farm vaccine", Disease: "D", Species: []string{"duck"}, FirstAge: 30}); err != nil {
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
		if v.ID == extra.ID && (v.FirstAge != 20 || len(v.Species) != 2 || v.Batch != "") {
			t.Errorf("the farm's list changed: %+v", v)
		}
	}

	// Off for one batch, still on for the other; the changed ages stay.
	if err := s.SetBatchVaccine(ctx, f, u, young.ID, extra.ID, false); err != nil {
		t.Fatal(err)
	}
	if due(young, extra.ID) != "" || due(old, extra.ID) == "" {
		t.Error("switching off must count for one batch only")
	}
	if err := s.SetBatchVaccine(ctx, f, u, young.ID, extra.ID, true); err != nil {
		t.Fatal(err)
	}

	// A vaccine only the young batch gets can be recorded for it, and not for the other.
	only, err := s.AddBatchVaccine(ctx, f, u, young.ID, catalog.Vaccine{Name: "Only here", Disease: "E", FirstAge: 5})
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
	if err := s.ResetBatchVaccine(ctx, f, u, half.ID, extra.ID); err != nil {
		t.Fatal(err)
	}
	if got := due(half, extra.ID); got != "Farm vaccine 2026-06-09" {
		t.Errorf("back to the farm's list: %q", got)
	}
	if got := due(young, extra.ID); got != "Farm vaccine 2026-06-19" {
		t.Errorf("the first batch is untouched: %q", got)
	}

	// The plan names only what differs, even with every vaccine off, so it can be turned on again.
	_, mine, _ := s.BatchVaccines(ctx, f, old.ID)
	for _, v := range mine {
		if err := s.SetBatchVaccine(ctx, f, u, old.ID, v.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := s.VaccinePlan(ctx, f)
	if len(p.Batches[old.ID]) != len(mine) || len(p.Batches[young.ID]) != 2 || len(p.Batches[half.ID]) != 1 {
		t.Errorf("differences: old %d of %d, young %d, half %d", len(p.Batches[old.ID]), len(mine), len(p.Batches[young.ID]), len(p.Batches[half.ID]))
	}
	if err := s.SetBatchVaccine(ctx, f, u, old.ID, "fmd", false); err != ErrNotFound {
		t.Errorf("a cattle vaccine has no place in a flock: %v", err)
	}
}
