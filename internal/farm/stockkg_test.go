package farm

import (
	"context"
	"math"
	"strings"
	"testing"
)

// Feed kept in bags is logged in kg: each day's kg comes off the bags, for one flock if named, and for the
// days that were missed too.
func TestFeedUsedInKg(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01
	ctx := context.Background()
	b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", Name: "Hill flock", LiveCount: 20, Purpose: "layer", Stage: "laying"}})
	if err != nil {
		t.Fatal(err)
	}
	pellet, _ := s.AddStockItem(ctx, f, u, StockItem{Name: "Pellet", Kind: "feed", Unit: "bag", SpeciesID: "chicken", KgPerUnit: 50})
	move := func(mv StockMove) error {
		mv.ItemID = pellet.ID
		_, err := s.MoveStock(ctx, f, u, "INR", mv)
		return err
	}
	track := func() FeedTrack {
		t.Helper()
		tr, err := s.FeedTracks(ctx, f, true)
		if err != nil || len(tr) != 1 {
			t.Fatalf("%v %v", tr, err)
		}
		return tr[0]
	}
	near := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.011 {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	if err := move(StockMove{Direction: "in", Qty: 2, Date: "2026-05-28"}); err != nil {
		t.Fatal(err)
	}
	// 2 kg of a 50 kg bag is seen in the stock, not rounded away.
	if err := move(StockMove{Direction: "out", Kg: 2, LinkType: "batch", LinkID: b.ID}); err != nil {
		t.Fatal(err)
	}
	x := track()
	near("left kg", x.LeftKg, 98)
	near("left bags", x.OnHand, 1.96)
	if m := x.RecentMoves[0]; m.Kg != 2 || m.Who != "Hill flock" || m.Direction != "out" {
		t.Errorf("entry: %+v", m)
	}
	// One day logged so far: the rest of the week counts at the usual 2.3 kg, so it isn't thought to last a year.
	near("daily kg", x.DailyUseKg, (2+6*2.3)/7)

	// The missed days, all at once.
	if err := move(StockMove{Direction: "out", Kg: 2.5, From: "2026-05-29", Date: "2026-05-31"}); err != nil {
		t.Fatal(err)
	}
	x = track()
	near("left after the missed days", x.LeftKg, 90.5)
	if len(x.RecentMoves) != 5 || x.RecentMoves[1].Date != "2026-05-31" || x.RecentMoves[3].Date != "2026-05-29" {
		t.Errorf("missed days: %+v", x.RecentMoves)
	}
	// A correction in kg.
	kg := 3.0
	if err := s.EditStockMove(ctx, f, u, "INR", x.RecentMoves[0].ID, MoveEdit{Kg: &kg}, false); err != nil {
		t.Fatal(err)
	}
	near("left after a correction", track().LeftKg, 89.5)

	// Too much, in words the farmer uses; and nothing is saved.
	if err := move(StockMove{Direction: "out", Kg: 30, From: "2026-05-29", Date: "2026-06-01"}); err == nil || !strings.Contains(err.Error(), "89.5 kg") {
		t.Errorf("too much: %v", err)
	}
	for _, bad := range []StockMove{{Direction: "out", Kg: -1}, {Direction: "out"}, {Direction: "out", Kg: math.NaN()}, {Direction: "out", Kg: 1, From: "2026-06-02", Date: "2026-06-01"},
		{Direction: "out", Kg: 0.1, From: "2026-01-01"}, {Direction: "in", Kg: 1, From: "2026-05-30"}} {
		if move(bad) == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	near("left after refusals", track().LeftKg, 89.5)
	// All of what is shown can be used up.
	if err := move(StockMove{Direction: "out", Kg: 89.501}); err != nil {
		t.Fatal(err)
	}
	if x = track(); x.OnHand != 0 || !x.Low {
		t.Errorf("used up: %+v", x.StockItem)
	}

	// A bag whose weight isn't known: kg needs it, and it is remembered.
	bran, _ := s.AddStockItem(ctx, f, u, StockItem{Name: "Bran", Kind: "feed", Unit: "bag"})
	if _, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: bran.ID, Direction: "in", Kg: 80}); err == nil {
		t.Error("kg accepted without a bag weight")
	}
	if mv, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: bran.ID, Direction: "in", Kg: 80, BagKg: 40}); err != nil || mv.Qty != 2 {
		t.Errorf("bag weight: %+v %v", mv, err)
	}
	if mv, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: bran.ID, Direction: "out", Kg: 10, BagKg: 99}); err != nil || mv.Qty != 0.25 {
		t.Errorf("a known weight must stay: %+v %v", mv, err)
	}
}
