package farm

import (
	"context"
	"strings"
	"testing"
)

func TestComingUp(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01
	ctx := context.Background()
	cow, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", Nickname: "Lakshmi", DOB: str("2022-02-01")}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: cow.ID, Type: "service", Date: "2025-10-01"}); err != nil {
		t.Fatal(err)
	}
	calf, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", DOB: str("2026-02-01")}})
	s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "male", DOB: str("2026-02-01")}})
	if _, err := s.SetLand(ctx, f, u, Land{TotalAreaM2: 5000, AreaUnit: "acre"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePlot(ctx, f, u, Plot{Name: "Well side", AreaM2: 2000, CropID: "tomato", PlantedOn: str("2026-03-15")}); err != nil {
		t.Fatal(err)
	}
	for title, day := range map[string]string{"Today's job": "2026-06-01", "Order chicks": "2026-06-20", "Next year": "2027-06-01"} {
		if _, err := s.CreateNote(ctx, f, u, Note{SubjectType: "farm", Title: title, DueOn: day}); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.ComingUp(ctx, f, ComingUpDays)
	if err != nil {
		t.Fatal(err)
	}
	kinds, last := map[string]Reminder{}, ""
	for _, r := range list {
		if r.DaysLeft < 1 || r.DaysLeft > ComingUpDays || r.Date < last {
			t.Errorf("out of range or order: %+v", r)
		}
		last = r.Date
		if r.Title == "Today's job" || r.Title == "Next year" {
			t.Errorf("not coming up: %+v", r)
		}
		if r.Kind != "vaccine_due" || r.Date == "2026-07-31" {
			kinds[r.Kind] = r
		}
	}
	if kinds["note"].Title != "Order chicks" || kinds["note"].DaysLeft != 19 {
		t.Errorf("own reminder: %+v", kinds["note"])
	}
	if !strings.Contains(kinds["birth_due"].Title, "Lakshmi") || kinds["birth_due"].SubjectID != cow.ID {
		t.Errorf("birth: %+v", kinds["birth_due"])
	}
	if !strings.Contains(kinds["harvest_due"].Title, "Well side") {
		t.Errorf("harvest: %+v", kinds["harvest_due"])
	}
	// Two calves need the same vaccine on the same day: one line that names both.
	if v := kinds["vaccine_due"]; strings.Count(v.Detail, "COW-") != 2 || v.SubjectID != "" || !strings.Contains(v.Detail, calf.Tag) {
		t.Errorf("vaccine: %+v", v)
	}
}
