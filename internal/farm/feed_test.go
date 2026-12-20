package farm

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestFeedOffersStore(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", DOB: str("2022-01-01")}})
	}
	run, err := s.StartFeedRun(ctx, f, u)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartFeedRun(ctx, f, u); err == nil {
		t.Error("only one check at a time")
	}
	src := []AlertSource{{Title: "Dealer", URL: "https://example.com/feed"}}
	found := []FeedFinding{
		{Species: []string{"cow", "unicorn"}, Brand: "Aavin", Product: "Cattle Feed", Kind: "concentrate", Pack: "50 kg bag", PackKg: 50,
			Price: 1450, PriceSeen: true, Seller: "Coop store", SellerType: "cooperative", Place: "Thanjavur", Rating: 4.3, Reviews: 120,
			Why: "Made for cows in milk", Pick: true, Sources: src, Contact: "+91 98765 43210",
			Ingredients: "maize, de-oiled rice bran, cottonseed cake, salt, mineral mixture", Nutrition: "crude protein 22%, crude fat 3%"},
		{Species: []string{"cow"}, Brand: "BrandX", Product: "Dairy Pellets", Kind: "made_up", Pack: "70 kg", PackKg: 70, Price: 1820,
			Seller: "Agro shop", SellerType: "nonsense", Rating: 9, Sources: src},
		{Species: []string{"cow"}, Product: "No source feed", Price: 100},
	}
	if err := s.FinishFeedRun(ctx, f, run.ID, "INR", "Found two", found, ""); err != nil {
		t.Fatal(err)
	}
	offers, err := s.FeedOffers(ctx, f, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(offers) != 2 {
		t.Fatalf("the unsourced offer is left out: %+v", offers)
	}
	a, b := offers[0], offers[1]
	// The agent's pick comes first; then cheapest per kg.
	if a.Brand != "Aavin" || !a.Pick || a.PriceMinor != 145000 || a.PerKgMinor != 2900 || !a.PriceSeen || len(a.Species) != 1 ||
		a.Contact != "+91 98765 43210" || !strings.HasPrefix(a.Ingredients, "maize, de-oiled rice bran") || a.Nutrition != "crude protein 22%, crude fat 3%" {
		t.Errorf("pick: %+v", a)
	}
	if b.Kind != "other" || b.SellerType != "" || b.Rating != 0 || b.PriceSeen || b.PerKgMinor != 2600 {
		t.Errorf("cleaned: %+v", b)
	}
	if last, _ := s.LastFeedRun(ctx, f); last.Status != "done" || last.Summary != "Found two" {
		t.Errorf("run: %+v", last)
	}
	// Chosen goes first; a new price keeps the old one to show the change and brings back a dismissed offer.
	if err := s.ChooseFeed(ctx, f, u, b.Key, true); err != nil {
		t.Fatal(err)
	}
	if offers, _ := s.FeedOffers(ctx, f, false); offers[0].Key != b.Key || offers[0].ChosenAt == nil {
		t.Errorf("chosen first: %+v", offers[0])
	}
	if err := s.DismissFeed(ctx, f, a.Key); err != nil {
		t.Fatal(err)
	}
	if offers, _ := s.FeedOffers(ctx, f, false); len(offers) != 1 {
		t.Errorf("dismissed: %+v", offers)
	}
	run2, _ := s.StartFeedRun(ctx, f, u)
	found[0].Price = 1500
	if err := s.FinishFeedRun(ctx, f, run2.ID, "INR", "again", found[:1], ""); err != nil {
		t.Fatal(err)
	}
	offers, _ = s.FeedOffers(ctx, f, false)
	var again *FeedOffer
	for i := range offers {
		if offers[i].Key == a.Key {
			again = &offers[i]
		}
	}
	if again == nil || again.PriceMinor != 150000 || again.PrevPriceMinor != 145000 {
		t.Errorf("new price brings it back with the old one: %+v", offers)
	}
	// The new check replaces the last one: what it didn't find again is gone unless chosen, and chosen ones are no longer the pick.
	all, _ := s.FeedOffers(ctx, f, true)
	for _, o := range all {
		if o.Key != a.Key && (o.ChosenAt == nil || o.Pick) {
			t.Errorf("left over from the last check: %+v", o)
		}
	}
	// A failure is kept on the run.
	run3, _ := s.StartFeedRun(ctx, f, u)
	s.FinishFeedRun(ctx, f, run3.ID, "INR", "", nil, "agent down")
	if last, _ := s.LastFeedRun(ctx, f); last.Status != "failed" || last.Error != "agent down" {
		t.Errorf("failure: %+v", last)
	}
	// Needs: two cows at a typical 3 kg a day.
	needs, err := s.FeedNeeds(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(needs) != 1 || needs[0].SpeciesID != "cow" || needs[0].Head != 2 || needs[0].KgPerDay != 6 || needs[0].Logged {
		t.Errorf("needs: %+v", needs)
	}
}

func TestFarmsDueForFeedCheck(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	if ids, _ := s.FarmsDueForFeedCheck(ctx, s.Now()); len(ids) != 0 {
		t.Errorf("no animals, no check: %v", ids)
	}
	s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "goat", Sex: "female", DOB: str("2025-01-01")}})
	if ids, _ := s.FarmsDueForFeedCheck(ctx, s.Now()); len(ids) != 1 {
		t.Errorf("never checked: %v", ids)
	}
	s.StartFeedRun(ctx, f, u)
	if ids, _ := s.FarmsDueForFeedCheck(ctx, s.Now().Add(-time.Hour)); len(ids) != 0 {
		t.Errorf("checked this week: %v", ids)
	}
	if ids, _ := s.FarmsDueForFeedCheck(ctx, s.Now().Add(time.Hour)); len(ids) != 1 {
		t.Errorf("checked before the cut-off: %v", ids)
	}
}

func TestFeedKeyKeepsPackSizes(t *testing.T) {
	a := feedKey(FeedFinding{Brand: "B", Product: "Layer Mash", PackKg: 50, Seller: "S"})
	b := feedKey(FeedFinding{Brand: "B", Product: "Layer Mash", PackKg: 5, Seller: "S"})
	c := feedKey(FeedFinding{Brand: "B", Product: "Layer Mash", PackKg: 2.5, Seller: "S"})
	if a == b || a == c || !strings.Contains(a, "|50kg|") || !strings.Contains(c, "|2.5kg|") {
		t.Errorf("keys %q %q %q", a, b, c)
	}
}

func TestGroupText(t *testing.T) {
	if got := groupText(19, "breeder", "growing", "2026-04-01", "2026-06-01"); got != "19 breeders (kept to breed from, not broilers or layers), growing, 8 weeks old" {
		t.Errorf("%q", got)
	}
	if got := groupText(5, "", "", "", "2026-06-01"); got != "" {
		t.Errorf("nothing known: %q", got)
	}
}
