package recognise

import (
	"slices"
	"testing"
)

func TestKinds(t *testing.T) {
	for name, want := range map[string][]string{
		"Cow": {"cattle"}, "Water buffalo": {"cattle"}, "Chickens": {"chicken"}, "Chilli / pepper": {"chilli"}, "Groundnut (peanut)": {"groundnut"}, "Brinjal (eggplant)": {"brinjal"}, "Sugarcane": {"sugarcane"}, "Honey bees": {}, "Black gram": {"blackgram"},
		"Rice (paddy)": {}, "Coconut": {"coconut"}, "Goat": {}, "Casuarina": {}, "Licorice": {}, "": {},
	} {
		if got := Kinds(name); !slices.Equal(got, want) {
			t.Errorf("%s: %v", name, got)
		}
	}
	if got := Kinds("Banana", "Chilli"); !slices.Equal(got, []string{"banana", "chilli"}) {
		t.Errorf("%v", got)
	}
	if _, err := New("nowhere", "nothing", "none"); err == nil {
		t.Error("accepted a recogniser that isn't there")
	}
}
