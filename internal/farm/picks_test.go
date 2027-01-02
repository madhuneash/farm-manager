package farm

import (
	"context"
	sl "slices"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// What was typed before comes first in the list, once, and only on the farm that typed it.
func TestPicksOfferEarlierAnswersFirst(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	for _, breed := range []string{"Kangayam", "Hill cross", "hill cross"} {
		if _, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", Breed: breed}}); err != nil {
			t.Fatal(err)
		}
	}
	p, err := s.Picks(ctx, f, true)
	if err != nil {
		t.Fatal(err)
	}
	cows := p["breed:cow"]
	if cows[0] != "Hill cross" || cows[1] != "Kangayam" || !sl.Contains(cows, "Gir") {
		t.Errorf("breeds: %v", cows)
	}
	if n := len(sl.DeleteFunc(sl.Clone(cows), func(x string) bool { return x != "Kangayam" })); n != 1 {
		t.Errorf("Kangayam is listed %d times", n)
	}
	if other, _ := s.Picks(ctx, "another-farm", true); sl.Contains(other["breed:cow"], "Hill cross") {
		t.Error("another farm sees this farm's answers")
	}
	if sl.Contains(catalog.Picks("")["breed:cow"], "Hill cross") {
		t.Error("the shared list was changed")
	}
}

// Workers don't see who buys from the farm.
func TestPicksHideBuyersFromWorkers(t *testing.T) {
	s, f, u := setup(t)
	mustExec(t, s, `INSERT INTO orders(id,farm_id,customer,item,category,amount_minor,due_on,created_by,created_at) VALUES('o1','`+f+`','Asha Sample','Eggs','egg_sale',100,'2026-05-01','`+u+`','2026-05-01')`)
	boss, err := s.Picks(context.Background(), f, true)
	if err != nil {
		t.Fatal(err)
	}
	hand, _ := s.Picks(context.Background(), f, false)
	if !sl.Contains(boss["buyer"], "Asha Sample") || sl.Contains(hand["buyer"], "Asha Sample") {
		t.Errorf("manager %v, worker %v", boss["buyer"], hand["buyer"])
	}
}

func TestUsualAnswersAreTidy(t *testing.T) {
	for k, list := range catalog.Picks("") {
		seen := map[string]bool{}
		for _, v := range list {
			if v == "" || v != strings.TrimSpace(v) || seen[strings.ToLower(v)] {
				t.Errorf("%s: %q is empty, untrimmed or listed twice", k, v)
			}
			seen[strings.ToLower(v)] = true
		}
	}
}
