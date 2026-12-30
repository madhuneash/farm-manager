package catalog

import "testing"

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
	got := CleanProduce([]Produce{{Name: " Coir  pith ", Category: "soil", Main: true, Needs: "a coir machine", Units: []SoldAs{{"Kg", 3}, {"5 kg", 0}, {"5 KG", 0}, {"", 1}, {"block", -4}}}, {Name: "coir pith"}, {Name: ""}, {Name: "Coconut"}})
	if len(got) != 2 || got[0].Name != "Coir pith" || got[0].Category != "produce" || got[0].Main || !got[0].Made {
		t.Fatalf("%+v", got)
	}
	u := got[0].Units
	if len(u) != 3 || u[0] != (SoldAs{"1 kg", 1000}) || u[1] != (SoldAs{"5 kg", 5000}) || u[2] != (SoldAs{"block", 0}) || got[1].Units[0].Grams != 1000 {
		t.Errorf("units: %+v %+v", u, got[1].Units)
	}
	for label, g := range map[string]int64{"1 tonne": 1_000_000, "2.5 kg": 2500, "quintal": 100_000, "250 g jar": 0, "bunch of 10": 0} {
		if LabelGrams(label) != g {
			t.Errorf("%s: %d", label, LabelGrams(label))
		}
	}
	more := MoreProduce([]Produce{{Name: "Mature coconuts", Main: true}, {Name: "Fresh coir pith"}}, UsualProduce("coconut", "", ""))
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
