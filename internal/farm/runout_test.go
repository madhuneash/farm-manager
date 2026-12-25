package farm

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"
)

func TestFeedRunningOut(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01
	ctx := context.Background()
	s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", DOB: str("2022-01-01")}})
	mash, err := s.AddStockItem(ctx, f, u, StockItem{Name: "Cattle feed", Kind: "feed", Unit: "kg", SpeciesID: "cow"})
	if err != nil {
		t.Fatal(err)
	}
	plenty, _ := s.AddStockItem(ctx, f, u, StockItem{Name: "Mineral mix", Kind: "feed", Unit: "kg", SpeciesID: "cow"})
	unused, _ := s.AddStockItem(ctx, f, u, StockItem{Name: "Spare bran", Kind: "feed", Unit: "kg"})
	move := func(id, date, dir string, qty float64) {
		t.Helper()
		if _, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: id, Date: date, Direction: dir, Qty: qty}); err != nil {
			t.Fatal(err)
		}
	}
	move(mash.ID, "2026-05-01", "in", 100)
	move(plenty.ID, "2026-05-01", "in", 100)
	move(unused.ID, "2026-05-01", "in", 1)
	for _, d := range []string{"2026-05-26", "2026-05-27", "2026-05-28", "2026-05-29", "2026-05-30", "2026-05-31", "2026-06-01"} {
		move(mash.ID, d, "out", 12) // 12 kg a day: 16 kg left lasts a day and a bit
		move(plenty.ID, d, "out", 1)
	}
	low, err := s.FeedRunningOut(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(low) != 1 || low[0].ItemID != mash.ID || low[0].DaysLeft != 1.3 || low[0].RunsOutOn != "2026-06-02" || low[0].Suggestion != nil {
		t.Fatalf("only the cattle feed runs out within 3 days, without logged use nothing is guessed: %+v", low)
	}
	if got := low[0].Headline(); got != "Cattle feed runs out tomorrow (by 2 Jun): buy more" {
		t.Errorf("headline %q", got)
	}
	// It is the alert on the dashboard (red), in place of the 7-day "running low" warning.
	rem, _ := s.Reminders(ctx, f)
	var alert *Reminder
	for i, r := range rem {
		if r.Kind == "low_stock" && strings.Contains(r.Title, "Cattle feed") {
			t.Errorf("both warnings for one feed: %+v", r)
		}
		if r.Kind == "feed_running_out" {
			alert = &rem[i]
		}
	}
	if alert == nil || alert.Level != "alert" || alert.Detail != "" {
		t.Fatalf("alert: %+v", alert)
	}
	// A price check is due at once; after one started it waits a few days.
	if ids, _ := s.FarmsToCheckForRunOut(ctx, "2026-05-29T00:00:00Z"); len(ids) != 1 {
		t.Errorf("check due: %v", ids)
	}
	run, _ := s.StartFeedRun(ctx, f, "")
	src := []AlertSource{{Title: "Dealer", URL: "https://example.com/feed"}}
	s.FinishFeedRun(ctx, f, run.ID, "INR", "found", []FeedFinding{
		{Species: []string{"cow"}, Brand: "Cheap", Product: "Dairy Mix", PackKg: 50, Price: 1300, Seller: "Shop A", Sources: src},
		{Species: []string{"cow"}, Brand: "Good", Product: "Cattle Feed", PackKg: 50, Price: 1500, PriceSeen: true, Seller: "Milk society",
			Place: "Thanjavur", Rating: 4.5, Pick: true, Sources: src},
	}, "")
	if ids, _ := s.FarmsToCheckForRunOut(ctx, "2026-05-29T00:00:00Z"); len(ids) != 0 {
		t.Errorf("checked recently: %v", ids)
	}
	// The agent's pick is suggested, until the farmer chooses another.
	low, _ = s.FeedRunningOut(ctx, f)
	if got := low[0].SuggestionLine(); got != "Suggested: Good Cattle Feed, ₹30/kg · at Milk society, Thanjavur · ⭐ 4.5" {
		t.Errorf("suggestion %q", got)
	}
	offers, _ := s.FeedOffers(ctx, f, false)
	for _, o := range offers {
		if o.Brand == "Cheap" {
			s.ChooseFeed(ctx, f, u, o.Key, true)
		}
	}
	low, _ = s.FeedRunningOut(ctx, f)
	if got := low[0].SuggestionLine(); got != "Suggested: Cheap Dairy Mix, ₹26/kg (price not confirmed) · at Shop A" {
		t.Errorf("chosen suggestion %q", got)
	}
	rem, _ = s.Reminders(ctx, f)
	for _, r := range rem {
		if r.Kind == "feed_running_out" && !strings.HasPrefix(r.Detail, "Suggested: Cheap Dairy Mix") {
			t.Errorf("alert detail %q", r.Detail)
		}
	}
	// Bought more: no alert.
	move(mash.ID, "2026-06-01", "in", 100)
	if low, _ := s.FeedRunningOut(ctx, f); len(low) != 0 {
		t.Errorf("restocked: %+v", low)
	}
}

func TestFormatMoney(t *testing.T) {
	for _, c := range []struct {
		minor int64
		cur   string
		want  string
	}{
		{175000, "INR", "₹1,750"}, {10000000, "INR", "₹1,00,000"}, {350, "GBP", "£3.50"}, {123456789, "USD", "$1,234,567.89"}, {5000, "XOF", "XOF 5,000"},
	} {
		if got := FormatMoney(c.minor, c.cur); got != c.want {
			t.Errorf("FormatMoney(%d, %s) = %q, want %q", c.minor, c.cur, got, c.want)
		}
	}
}

func TestFeedUseEstimate(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01
	ctx := context.Background()
	if _, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 20, Purpose: "layer", Stage: "laying"}}); err != nil {
		t.Fatal(err)
	}
	mash, _ := s.AddStockItem(ctx, f, u, StockItem{Name: "Layer mash", Kind: "feed", Unit: "kg", SpeciesID: "chicken"})
	if _, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: mash.ID, Date: "2026-05-27", Direction: "in", Qty: 100}); err != nil {
		t.Fatal(err)
	}
	get := func() StockItem {
		t.Helper()
		list, err := s.ListStock(ctx, f)
		if err != nil || len(list) != 1 {
			t.Fatalf("%v %v", list, err)
		}
		return list[0]
	}
	// Nothing logged as used: 20 hens eat about 0.115 kg (laying) a day each, from the day after the delivery.
	it := get()
	if it.UseBasis != "estimate" || it.AvgDailyUse != 2.3 || it.TypicalDailyUse != 2.3 || it.Head != 20 || it.EstimatedOnHand == nil ||
		*it.EstimatedOnHand != 90.8 || it.NotLoggedSince != "2026-05-27" || it.OnHand != 100 {
		t.Fatalf("estimate: %+v", it)
	}
	// Use logged every day: the logs count, and nothing is estimated once today's is in.
	for _, d := range []string{"2026-05-28", "2026-05-29", "2026-05-30", "2026-05-31", "2026-06-01"} {
		s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: mash.ID, Date: d, Direction: "out", Qty: 3})
	}
	it = get()
	if it.UseBasis != "logs" || it.EstimatedOnHand != nil || it.OnHand != 85 {
		t.Fatalf("logged: %+v", it)
	}
	// Then nothing logged for days: what's left is the logs less the usual use since.
	s.Now = func() time.Time { return time.Date(2026, 6, 5, 9, 0, 0, 0, time.UTC) }
	it = get()
	if it.UseBasis != "logs" || it.EstimatedOnHand == nil || it.NotLoggedSince != "2026-06-01" || math.Abs(*it.EstimatedOnHand-(85-3*it.AvgDailyUse)) > 0.01 {
		t.Fatalf("gap: %+v", it)
	}
}

func TestFeedTracks(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01
	ctx := context.Background()
	s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 20, Purpose: "layer", Stage: "laying"}})
	mash, _ := s.AddStockItem(ctx, f, u, StockItem{Name: "Layer mash", Kind: "feed", Unit: "kg", SpeciesID: "chicken"})
	s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: mash.ID, Date: "2026-05-20", Direction: "in", Qty: 50, CostMinor: 175000})
	for _, d := range []string{"2026-05-25", "2026-05-26", "2026-05-27", "2026-05-28"} {
		s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: mash.ID, Date: d, Direction: "out", Qty: 2.8})
	}
	tr, err := s.FeedTracks(ctx, f, true)
	if err != nil || len(tr) != 1 {
		t.Fatalf("%v %v", tr, err)
	}
	x := tr[0]
	// 30 days of history ending today, then the forecast.
	if x.Days[0].Date != "2026-05-03" || x.Days[29].Date != "2026-06-01" || x.Days[17].Level != 50 || x.Days[17].In != 50 {
		t.Errorf("history: %+v", x.Days[:30])
	}
	// Use logged up to 28 May, so the 3 days since are estimated (today not counted yet: 29, 30, 31 May).
	if x.Days[25].Kind != "logged" || x.Days[26].Kind != "estimated" || x.Days[29].Kind != "estimated" || x.EstimatedOnHand == nil {
		t.Errorf("estimated days: %+v", x.Days[24:30])
	}
	if len(x.Days) <= 30 || x.Days[30].Kind != "forecast" || x.RunsOutOn == "" {
		t.Errorf("forecast: %+v %s", x.Days[30:], x.RunsOutOn)
	}
	// ₹1,750 for 50 kg is ₹35 a kg.
	if x.PricePerUnit != 3500 || x.Currency != "INR" || x.MonthlyCost != int64(math.Round(3500*x.MonthlyUse)) || x.BoughtLast30 != 50 || x.UsedLast30 != 11.2 {
		t.Errorf("money: %+v", x)
	}
	if x.Head != 20 || x.TypicalPerHead != 0.115 || x.PerHead <= 0 {
		t.Errorf("per head: %+v", x)
	}
	// Workers don't see the money.
	if tr, _ := s.FeedTracks(ctx, f, false); tr[0].PricePerUnit != 0 || tr[0].MonthlyCost != 0 {
		t.Errorf("worker sees money: %+v", tr[0])
	}
}
