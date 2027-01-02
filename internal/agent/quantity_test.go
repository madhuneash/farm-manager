package agent

import (
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

func TestAPriceIsForTheKilosThePageSays(t *testing.T) {
	for _, c := range []struct {
		crop, quantity, market string
		per, want              float64 // want 0: left out
	}{
		{"Maize (corn)", "bushel", "", 1, 25.4}, {"Maize (corn)", "", "Iowa cash bids per bushel", 1, 25.4}, {"Wheat", "$/bu", "", 1, 27.216},
		{"Wheat", "tonne", "", 1000, 1000}, {"Wheat", "£/t", "", 1, 1000}, {"Tomato", "quintal", "", 1, 100}, {"Tomato", "100 kg", "", 1, 100},
		{"Tomato", "kg", "", 1, 1}, {"Tomato", "kg", "", 100, 100}, {"Tomato", "", "", 100, 100}, {"Beef", "cwt", "", 1, 45.359}, {"Apple", "box", "", 1, 0}, {"Apple", "bushel", "", 1, 0},
	} {
		got := cleanMarket(MarketResult{Prices: []MarketPrice{{Item: "x", Price: 4, Per: c.per, Unit: c.quantity, Market: c.market, PriceOn: "2026-12-31", Sources: []Source{{URL: "https://a.example/p"}}}}}, MarketRequest{Items: []MarketThing{{ID: "x", Name: c.crop, Unit: "kg"}}}).Prices
		if c.want == 0 && len(got) != 0 || c.want > 0 && (len(got) != 1 || got[0].Per != c.want) {
			t.Errorf("%+v gave %+v", c, got)
		}
	}
}

func TestAlcoholIsNotSuggested(t *testing.T) {
	for name, want := range map[string]bool{"Bramley apple cider": true, "Coconut toddy (neera)": true, "Apple cider vinegar": false, "Bramley apples for cider": false, "Apple and cider chutney": false, "Ginger": false, "Wine grapes": false} {
		if alcohol(name) != want {
			t.Errorf("%s: %v", name, !want)
		}
	}
	out := cleanProduce(ProduceResult{Found: true, Items: []catalog.Produce{{Name: "Honey mead", Category: "other"}}})
	if out.Found {
		t.Error("only a drink was found, and it was kept")
	}
}
