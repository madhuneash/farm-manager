package catalog

import (
	"slices"
	"testing"
)

// The drop-downs offer what is used where the farm is: no India Post or PPR for a British farm, no Royal Mail for an Indian one.
func TestPicksFitTheCountry(t *testing.T) {
	gb, in := Picks("GB"), Picks("IN")
	for _, c := range []struct{ list, british, indian string }{
		{"courier", "Royal Mail", "India Post"}, {"illness:sheep", "Flystrike", "PPR"}, {"feed_name", "Ewe nuts", "Groundnut cake"},
		{"fodder_crop", "Haylage", "Agathi"}, {"tax", "20", "18"}, {"fee", "3.50", "100"},
	} {
		if !slices.Contains(gb[c.list], c.british) || slices.Contains(gb[c.list], c.indian) {
			t.Error("Britain", c.list, gb[c.list])
		}
		if !slices.Contains(in[c.list], c.indian) || slices.Contains(in[c.list], c.british) {
			t.Error("India", c.list, in[c.list])
		}
	}
	if len(gb) != len(in) {
		t.Error("lists:", len(gb), len(in))
	}
}
