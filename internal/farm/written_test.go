package farm

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestWrittenNotes(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	cow, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", Nickname: "Lakshmi", Notes: "Bought at the fair"}})
	if err != nil {
		t.Fatal(err)
	}
	flock, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 20, StartDate: "2026-01-01"}})
	if err != nil {
		t.Fatal(err)
	}
	plot, err := s.CreatePlot(ctx, f, u, Plot{CropID: "tomato", AreaM2: 100})
	if err != nil {
		t.Fatal(err)
	}
	add := func(id, typ, on, text string) WrittenNote {
		t.Helper()
		n, err := s.AddWrittenNote(ctx, f, u, WrittenNote{ID: id, SubjectType: typ, SubjectID: on, Text: text})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	kicks := add("n1", "animal", cow.ID, "  Kicks when milked from the left ")
	if kicks.Text != "Kicks when milked from the left" || kicks.CreatedByName != "Ann" || kicks.UpdatedAt != "" {
		t.Errorf("saved as %+v", kicks)
	}
	add("n1", "animal", cow.ID, "Kicks when milked from the left") // sent twice
	add("", "batch", flock.ID, "Bought from Ravi")
	add("", "plot", plot.ID, "The far end floods")
	if l, _ := s.WrittenNotes(ctx, f, "animal", cow.ID); len(l) != 1 {
		t.Errorf("only this cow's, once: %+v", l)
	}
	for _, bad := range []WrittenNote{{SubjectType: "animal", SubjectID: cow.ID, Text: " "}, {SubjectType: "moon", SubjectID: "x", Text: "a"},
		{SubjectType: "hive", SubjectID: cow.ID, Text: "a"}, {SubjectType: "animal", SubjectID: cow.ID, Text: strings.Repeat("a", MaxWrittenNote+1)}} {
		if _, err := s.AddWrittenNote(ctx, f, u, bad); err == nil {
			t.Errorf("accepted %.60v", bad)
		}
	}
	if n, err := s.UpdateWrittenNote(ctx, f, u, "n1", "Kicks from the right"); err != nil || n.Text != "Kicks from the right" || n.UpdatedAt == "" {
		t.Errorf("change: %+v %v", n, err)
	}
	if _, err := s.UpdateWrittenNote(ctx, "other", u, "n1", "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("another farm's note: %v", err)
	}

	count := func(about, words string, want, onIt int) {
		t.Helper()
		got, n, err := s.SearchNotes(ctx, f, about, words)
		if err != nil || len(got) != want || n != onIt {
			t.Errorf("%q %q: %d of %d %v %+v", about, words, len(got), n, err, got)
		}
	}
	count("", "", 4, 4) // three written, and the one on the cow's record
	count("lakshmi", "", 2, 2)
	count("the tomato plot", "", 1, 1)
	count("", "bought", 2, 4)
	count("Lakshmi", "KICKS right", 1, 2)
	count("Lakshmi", "horns", 0, 2)
	if got, _, _ := s.SearchNotes(ctx, f, "tomato", ""); len(got) != 1 || !strings.Contains(got[0].About, "Tomato") || got[0].Date != "2026-06-01" {
		t.Errorf("the plot's note: %+v", got)
	}
	if err := s.RemoveWrittenNote(ctx, f, u, "n1"); err != nil {
		t.Fatal(err)
	}
	count("lakshmi", "", 1, 1)
	if err := s.RemoveWrittenNote(ctx, f, u, "n1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("removed twice: %v", err)
	}
}
