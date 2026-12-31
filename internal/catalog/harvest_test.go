package catalog

import "testing"

func TestHarvestUnits(t *testing.T) {
	for _, c := range []struct{ id, name, kind, first string }{
		{"custom", "Coconut", "plantation", "nuts"}, {"banana", "Banana", "fruit", "bunches"}, {"teak", "Teak", "timber", "tonnes"},
		{"casuarina", "Casuarina", "timber", "tonnes"}, {"rice", "Rice (paddy)", "cereal", "bags"}, {"custom", "Jackfruit", "fruit", "fruits"},
		{"rose", "Rose", "flower", "stems"}, {"jasmine", "Jasmine", "flower", "kg"}, {"custom", "Unknown tree", "timber", "tonnes"},
		{"custom", "Unknown", "", "kg"}, {"bamboo", "Bamboo", "timber", "poles"}, {"moringa", "Moringa", "vegetable", "pods"},
	} {
		if u := HarvestUnits(c.id, c.name, c.kind); u[0].Label != c.first {
			t.Errorf("%s: %q comes first, want %q", c.name, u[0].Label, c.first)
		}
	}
	for _, x := range CropInfos() {
		kg := false
		for _, u := range HarvestUnits(x.ID, x.Name, x.Category) {
			kg = kg || u == unitKg
		}
		if !kg {
			t.Errorf("%s can't be entered in kg", x.ID)
		}
	}
}

// One piece must weigh the same when it is picked and when the shop sells it, or the stock comes out wrong.
func TestHarvestWeighsWhatTheShopSells(t *testing.T) {
	for _, c := range []struct{ crop, unit, sold string }{{"coconut", "nuts", "each"}, {"jackfruit", "fruits", "each"}, {"lemon", "fruits", "each"},
		{"moringa", "pods", "each"}, {"maize", "cobs", "each"}, {"sugarcane", "canes", "cane"}, {"banana", "bunches", "whole bunch"},
		{"spinach", "bunches", "bunch"}, {"coriander", "bunches", "bunch"}, {"curry_leaf", "bunches", "bunch"}} {
		var picked, sold int64
		for _, u := range HarvestUnits(c.crop, "", "") {
			if u.Label == c.unit {
				picked = u.Grams
			}
		}
		for _, p := range UsualProduce(c.crop, "", "") {
			for _, u := range p.Units {
				if p.Main && u.Label == c.sold {
					sold = u.Grams
				}
			}
		}
		if picked == 0 || picked != sold {
			t.Errorf("%s: %d g picked, %d g sold", c.crop, picked, sold)
		}
	}
}

func TestWeightUnit(t *testing.T) {
	for in, want := range map[string]struct {
		label string
		times float64
	}{"kg": {"kg", 1}, "Tons": {"tonnes", 1}, "quintal": {"quintals", 1}, "500 g": {"kg", 0.5}, "50 kg": {"kg", 50}} {
		if u, n, ok := WeightUnit(in); !ok || u.Label != want.label || n != want.times {
			t.Errorf("%s: %v %v %v", in, u, n, ok)
		}
	}
	if _, _, ok := WeightUnit("bunches"); ok {
		t.Error("bunches isn't a weight")
	}
}
