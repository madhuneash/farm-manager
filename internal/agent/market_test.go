package agent

import "testing"

// A broiler price is never shown for a country bird; a broiler farm still gets it.
func TestCleanMarketKeepsBirdsApart(t *testing.T) {
	src := []Source{{Title: "Rates", URL: "https://example.org/rates"}}
	out := MarketResult{Prices: []MarketPrice{
		{Item: "live:chicken", Price: 137, Per: 1, Market: "Broiler market", PriceOn: "2026-12-24", Sources: src},
		{Item: "live:chicken", Price: 420, Per: 1, Market: "Country chicken, Thanjavur", PriceOn: "2026-12-24", Sources: src},
	}}
	ask := func(name string) int {
		return len(cleanMarket(out, MarketRequest{Items: []MarketThing{{ID: "live:chicken", Name: name, Unit: "kg"}}}).Prices)
	}
	if n := ask("Country chicken, live weight"); n != 1 {
		t.Errorf("country chicken: %d prices", n)
	}
	if n := ask("Broiler chicken, live weight"); n != 2 {
		t.Errorf("broiler: %d prices", n)
	}
}
