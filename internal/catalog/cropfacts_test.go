package catalog

import "testing"

func info(t *testing.T, id string) CropInfo {
	t.Helper()
	i, ok := GetCropInfo(id)
	if !ok {
		t.Fatalf("no facts for %s", id)
	}
	return i
}

func TestEveryCropHasFacts(t *testing.T) {
	for _, c := range Crops() {
		if i := info(t, c.ID); i.Name != c.Name || i.Family == "" || i.Water == "" || i.Sun == "" || i.HeightM == 0 {
			t.Errorf("%s: %+v", c.ID, i)
		}
	}
	for _, i := range CropInfos() {
		if c := CleanCropInfo(i); c.Kind != i.Kind || c.Category != i.Category || c.Water != i.Water || c.Sun != i.Sun || c.FirstHarvest != i.FirstHarvest || i.FirstHarvest == 0 || c.Spacing != i.Spacing {
			t.Errorf("%s has a value the app doesn't know: %+v", i.ID, i)
		}
	}
	for k, p := range cropPairs {
		info(t, p.A)
		info(t, p.B)
		if p.Source == "" {
			t.Errorf("%s has no source", k)
		}
	}
}

func TestCheckMix(t *testing.T) {
	for _, c := range []struct{ a, b, want string }{
		{"maize", "blackgram", "good"},     // advised by TNAU
		{"coconut", "rice", "avoid"},       // advised against
		{"coconut", "turmeric", "good"},    // advised
		{"rice", "tomato", "avoid"},        // standing water
		{"tomato", "potato", "caution"},    // same family
		{"tomato", "beans", "good"},        // a legume beside a feeder
		{"eucalyptus", "maize", "caution"}, // holds others back
		{"wheat", "sandalwood", "caution"},
	} {
		for _, m := range []Mix{CheckMix(info(t, c.a), info(t, c.b)), CheckMix(info(t, c.b), info(t, c.a))} {
			if m.Level != c.want || len(m.Reasons) == 0 {
				t.Errorf("%s with %s: %+v, want %s", c.a, c.b, m, c.want)
			}
		}
	}
	if m := CheckMix(info(t, "tomato"), CropInfo{Name: "Something"}); m.Level != "unknown" {
		t.Errorf("an unknown plant can't be judged: %+v", m)
	}
}

func TestFindCrops(t *testing.T) {
	for q, want := range map[string]string{"teak": "teak", "Thekku": "teak", "drumstick": "moringa", "ulundhu": "blackgram", "Cocos nucifera": "coconut", "malai vembu": "melia_dubia"} {
		if l := FindCrops(q); len(l) == 0 || l[0].ID != want {
			t.Errorf("%q: %+v", q, l)
		}
	}
	if l := FindCrops("zzzz"); len(l) != 0 {
		t.Error(l)
	}
}
