package markets

import (
	"fmt"
	"strings"
	"testing"
)

func answers(p Product) map[string]string {
	out := map[string]string{}
	for _, v := range Judge(KindOf(p), p.Days, "IN") {
		out[v.Market] = v.Answer
	}
	return out
}

func TestEverythingFromACoconut(t *testing.T) {
	for name, want := range map[string]string{"Coconut": "fresh", "Tender coconut": "fresh", "Copra": "packed_food", "Coconut oil": "packed_food", "Coir fibre": "craft", "Coir pith": "soil", "Coir rope": "craft",
		"Coconut husk": "craft", "Husk chips": "soil", "Coconut shell": "craft", "Coconut seedling": "plant", "Coconut milk powder": "packed_food"} {
		if got := KindOf(Product{Name: name, Category: "produce"}); got != want {
			t.Errorf("%s is %s, want %s", name, got, want)
		}
	}
	if a := answers(Product{Name: "Coconut", Category: "produce"}); a["amazon"] != No || a["facebook"] != Yes || a["indiamart"] != Yes {
		t.Error(a)
	}
	if a := answers(Product{Name: "Coconut oil", Category: "produce", Made: true, Days: 365}); a["amazon"] != Yes {
		t.Error(a)
	}
}

func TestBansHold(t *testing.T) {
	for _, p := range []Product{{Name: "Goat kid", Category: "livestock"}, {Name: "Country chicken", Category: "poultry"}, {Name: "Puppy", Category: "puppies"}, {Name: "Eggs", Category: "eggs"}, {Name: "Milk", Category: "dairy"}} {
		if a := answers(p); a["amazon"] != No || a["facebook"] != No {
			t.Error(p.Name, a)
		}
	}
	if a := answers(Product{Name: "Honey", Category: "honey", Days: 700}); a["facebook"] != No || a["amazon"] != Yes {
		t.Error(a)
	}
	if a := answers(Product{Name: "Lemon pickle", Category: "produce", Made: true, Days: 30}); a["amazon"] != No {
		t.Error(a)
	}
}

func TestTheAgentCanOnlyAddCaution(t *testing.T) {
	fixed := Judge("farm_animal", 0, "IN")
	agent := []Verdict{{Market: "amazon", Answer: Yes}, {Market: "facebook", Answer: Yes}, {Market: "indiamart", Answer: No, Why: "banned"}, {Market: "instagram", Answer: Yes}}
	got := Stricter(fixed, agent)
	if got[0].Answer != No || got[2].Answer != No || got[1].Answer != No || !got[1].Agent || got[1].Why != "banned" || got[3].Answer != Check {
		t.Error(got)
	}
}

func TestEveryKindHasARuleEverywhere(t *testing.T) {
	for _, m := range All {
		for _, k := range Kinds {
			if _, ok := rules[m.ID][k]; !ok && k != "unknown" {
				t.Errorf("%s has no rule for %s", m.ID, k)
			}
		}
	}
}

func TestHonestKeepsOnlyWhatTheFarmerSaid(t *testing.T) {
	title, body := Honest("Coconut oil, 1 litre", "Pressed from our own copra. 100% pure and organic! Call 98765 43210. Comes in a bottle.\nFresh off the farm #coconutoil #organicoil #farm", "Coconut oil pressed from copra")
	if title != "Coconut oil, 1 litre" || body != "Pressed from our own copra. Comes in a bottle.\nFresh off the farm #coconutoil #farm" {
		t.Errorf("%q %q", title, body)
	}
	if title, _ := Honest("Organic coconut oil", "", "coconut oil"); title != "" {
		t.Error(title)
	}
	if title, _ := Honest("Organic coconut oil", "", "organic coconut oil"); title == "" {
		t.Error("the farmer said organic")
	}
}

// Outside India nothing sends the farmer to an Indian site or asks for an Indian number.
func TestOtherCountriesGetTheirOwnMarkets(t *testing.T) {
	for country, want := range map[string]int{"IN": 4, "": 4, "GB": 3, "US": 3, "KE": 2} {
		if n := len(For(country)); n != want {
			t.Errorf("%q has %d markets, want %d", country, n, want)
		}
	}
	for _, country := range []string{"GB", "US", "AU", "KE"} {
		said := fmt.Sprint(For(country))
		for _, kind := range Kinds {
			said += fmt.Sprint(Judge(kind, 30, country))
		}
		for _, bad := range []string{"amazon.in", "IndiaMART", "indiamart", "GST", "FSSAI", "PAN", "India"} {
			if strings.Contains(said, bad) {
				t.Errorf("%s: a farm there is told about %q", country, bad)
			}
		}
	}
	if m := For("GB")[0]; !strings.Contains(m.Open, "sellercentral.amazon.co.uk") || m.Link != nil {
		t.Errorf("the UK's Amazon is %+v", m)
	}
	if len(All[0].Link) == 0 || len(All[2].Steps) != 3 {
		t.Error("India's own steps were changed")
	}
	if v := Judge("plant", 0, "GB")[0]; v.Answer != Check || !strings.Contains(v.Why, "plant passport") {
		t.Errorf("UK plants: %+v", v)
	}
}
