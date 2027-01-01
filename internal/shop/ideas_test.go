package shop

import (
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/markets"
)

func TestIdeasFromAnimalsAndHousePlants(t *testing.T) {
	r := newRig(t)
	cow, err := r.s.Farms.CreateAnimal(r.ctx, "f1", "u1", "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female"}})
	r.must(err)
	hp, err := r.s.Farms.CreateHousePlant(r.ctx, "f1", "u1", farm.HousePlant{PlantID: "aloe_vera"})
	r.must(err)
	view, err := r.s.Markets(r.ctx, r.sh)
	r.must(err)
	by := map[string]MarketProduct{}
	kinds := map[string]string{}
	for _, g := range view.Ideas {
		kinds[g.Crop] = g.Kind
		for _, i := range g.Items {
			by[i.Name] = i
		}
	}
	if kinds["Cow"] != "animal" || kinds["Aloe vera"] != "houseplant" {
		t.Fatalf("groups: %v", kinds)
	}
	if i := by["Live cow"]; i.From != "live" || len(i.Stock) != 1 || i.Stock[0] != cow.ID || i.Offer != nil {
		t.Errorf("a live cow is picked from the records: %+v", i)
	}
	if i := by["Cow ghee"]; i.Offer == nil || i.Offer.Source != (Source{Kind: "manual", Unit: "g", Qty: 500}) || i.Offer.UnitLabel != "500 g" || i.Offer.Usual == nil {
		t.Errorf("ghee is counted by the farmer: %+v", i)
	}
	if i := by["Cow milk"]; i.Offer == nil || i.Offer.Source.Unit != "ml" {
		t.Errorf("milk that isn't logged yet is counted by the farmer: %+v", i)
	}
	if i := by["Aloe vera"]; i.From != "houseplant" || i.Stock[0] != hp.ID {
		t.Errorf("the plant itself: %+v", i)
	}
	if by["Aloe vera gel"].Offer == nil {
		t.Error("gel is missing")
	}
}

// Every good of every animal has a category and a unit the shop knows, and a market rule.
func TestEveryGoodCanBeListed(t *testing.T) {
	check := func(g catalog.Good) {
		if _, ok := category(g.Category); !ok {
			t.Errorf("%s: no category %q", g.Name, g.Category)
		}
		if g.From == "" && (g.Qty < 1 || g.Label == "" || g.Unit != "piece" && g.Unit != "g" && g.Unit != "ml") {
			t.Errorf("%s: unit %+v", g.Name, g)
		}
		if k := markets.KindOf(markets.Product{Name: g.Name, Category: g.Category, Made: g.Made}); k == "unknown" {
			t.Errorf("%s: no market rule", g.Name)
		}
	}
	for _, sp := range catalog.All() {
		seen := map[string]bool{}
		for _, g := range catalog.AnimalGoods(sp) {
			check(g)
			if seen[g.Name] {
				t.Errorf("%s twice", g.Name)
			}
			seen[g.Name] = true
		}
		t.Log(sp.ID, sp.Category, len(seen))
	}
	for _, g := range catalog.HiveGoods() {
		check(g)
	}
	for _, p := range catalog.HousePlants().Plants {
		for _, g := range catalog.HousePlantGoods(p.Name, &p) {
			check(g)
		}
	}
}
