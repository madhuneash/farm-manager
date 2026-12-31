package catalog

import (
	"strings"
	"testing"
)

func TestUsualProduce(t *testing.T) {
	first := func(id, name, cat string) string { return UsualProduce(id, name, cat)[0].Name }
	for _, c := range [][4]string{{"custom", "Coconuts", "", "Coconut"}, {"coconut", "", "plantation", "Coconut"}, {"custom", "Dendrobium orchid", "flower", "Orchid flowers"}, {"custom", "Spinach (palak)", "", "Whole plants"},
		{"custom", "Casuarina", "timber", "Timber logs"}, {"tomato", "Tomato", "vegetable", "Fresh vegetable"}, {"custom", "Something new", "", "Harvest"}} {
		if got := first(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("%s: %q, want %q", c[1], got, c[3])
		}
	}
	for _, p := range produceBook.Plants {
		main := 0
		for _, i := range CleanProduce(p.Items) {
			if i.Main {
				main++
			}
		}
		if main != 1 || len(CleanProduce(p.Items)) != len(p.Items) {
			t.Errorf("%v: %d are the harvest, %d of %d kept", p.Match, main, len(CleanProduce(p.Items)), len(p.Items))
		}
	}
}

func TestCleanProduce(t *testing.T) {
	got := CleanProduce([]Produce{{Name: " Coir  pith ", Category: "soil", Main: true, Needs: "a coir machine", Units: []SoldAs{{Label: "Kg", Grams: 3}, {Label: "5 kg", Grams: 0}, {Label: "5 KG", Grams: 0}, {Label: "", Grams: 1}, {Label: "block", Grams: -4}}}, {Name: "coir pith"}, {Name: ""}, {Name: "Coconut"}})
	if len(got) != 2 || got[0].Name != "Coir pith" || got[0].Category != "produce" || got[0].Main || !got[0].Made {
		t.Fatalf("%+v", got)
	}
	u := got[0].Units
	if len(u) != 3 || u[0] != (SoldAs{Label: "1 kg", Grams: 1000}) || u[1] != (SoldAs{Label: "5 kg", Grams: 5000}) || u[2] != (SoldAs{Label: "block", Grams: 0}) || got[1].Units[0].Grams != 1000 {
		t.Errorf("units: %+v %+v", u, got[1].Units)
	}
	for label, g := range map[string]int64{"1 tonne": 1_000_000, "2.5 kg": 2500, "quintal": 100_000, "250 g jar": 0, "bunch of 10": 0} {
		if LabelGrams(label) != g {
			t.Errorf("%s: %d", label, LabelGrams(label))
		}
	}
	more := MoreProduce("coconut", "", "", []Produce{{Name: "Mature coconuts", Main: true}, {Name: "Fresh coir pith"}})
	n := map[string]bool{}
	for _, p := range more {
		n[p.Name] = true
	}
	if more[0].Name != "Mature coconuts" || n["Coconut"] || n["Coir pith"] || !n["Coconut oil"] || !n["Coir rope"] {
		t.Errorf("merged: %v", n)
	}
}

func TestSeedsAreNotTheHarvest(t *testing.T) {
	got := CleanProduce([]Produce{{Name: "Cut flowers", Category: "produce", Main: true}, {Name: "Orchid seeds", Category: "plants", Main: true}})
	if len(got) != 2 || !got[0].Main || got[1].Main {
		t.Errorf("%+v", got)
	}
}

func TestTreesTypedByHand(t *testing.T) {
	for name, want := range map[string]string{"Teak": "Timber logs", "Malabar neem": "Timber logs", "Neem": "Neem seeds", "Rosewood": "Timber logs", "Guava": "Fruit"} {
		if got := UsualProduce("custom", name, "")[0].Name; got != want {
			t.Errorf("%s: %s, not %s", name, got, want)
		}
	}
}

// A real answer for coconut: too heavy a nut, and leaves counted as the harvest.
func TestTheListKnowsBetterThanTheAgent(t *testing.T) {
	each := func(g int64) []SoldAs { return []SoldAs{{Label: "each", Grams: g}} }
	got := MoreProduce("custom", "Coconut", "", []Produce{{Name: "Tender coconut with water", Main: true, Units: each(1500)}, {Name: "Mature dry coconut", Main: true, Units: each(1800)},
		{Name: "Fresh coconut leaf bundle", Category: "other", Main: true, Units: []SoldAs{{Label: "bundle", Grams: 500}}}})
	if got[0].Name != "Mature dry coconut" || got[0].Units[0] != (SoldAs{Label: "each", Grams: 600}) || len(got[0].Units) != 3 || !got[0].Found {
		t.Errorf("the nut: %+v", got[0])
	}
	for _, p := range got[1:] {
		if p.Main || p.Name == "Coconut" || p.Name == "Tender coconut" {
			t.Errorf("not the harvest, or twice: %+v", p)
		}
	}
	copra := 0
	for _, p := range MoreProduce("custom", "Coconut", "", []Produce{{Name: "Copra (dried kernel)"}}) {
		if strings.HasPrefix(p.Name, "Copra") {
			copra++
		}
	}
	if copra != 1 {
		t.Errorf("copra is there %d times", copra)
	}
	got = MoreProduce("custom", "Rambutan", "", []Produce{{Name: "Fresh rambutan", Main: true, Units: []SoldAs{{Label: "each", Grams: 40}, {Label: "1 kg", Grams: 1000}}}, {Name: "Leaves", Main: true, Units: each(5)}})
	if u := got[0].Units; !got[0].Main || !u[0].Guess || u[1].Guess || got[1].Main || got[0].Name != "Fresh rambutan" {
		t.Errorf("a plant outside the list: %+v", got)
	}
	for _, p := range got {
		if p.Name == "Harvest" {
			t.Error("the harvest is there twice")
		}
	}
}
