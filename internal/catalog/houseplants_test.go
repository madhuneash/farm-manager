package catalog

import "testing"

func TestMatchHousePlant(t *testing.T) {
	cases := map[string]string{
		"Monstera deliciosa":         "monstera",
		"Epipremnum aureum":          "pothos",
		"Money Plant":                "pothos",
		"Sansevieria trifasciata":    "snake_plant",
		"Dracaena trifasciata":       "snake_plant",
		"Echeveria elegans":          "echeveria",
		"Phalaenopsis amabilis":      "phalaenopsis",
		"Mother-in-law's tongue":     "snake_plant",
		"Spathiphyllum (peace lily)": "peace_lily",
	}
	for name, want := range cases {
		got, ok := MatchHousePlant(name)
		if !ok || got.ID != want {
			t.Errorf("%q matched %q (%v), want %q", name, got.ID, ok, want)
		}
	}
	if p, ok := MatchHousePlant("Ficus benjamina", "Weeping fig"); ok {
		t.Errorf("unrelated plant matched %s", p.ID)
	}
}
