package farm

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/weather"
)

// improveFarm has a laying flock (Hill flock, 20 hens), a second one and two cows. Today is 2026-06-01, a Monday.
func improveFarm(t *testing.T) (s *Store, f, u, hill, river, cow string) {
	s, f, u = setup(t)
	ctx := context.Background()
	flock := func(name string) string {
		b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", Name: name, LiveCount: 20, Purpose: "layer", Stage: "laying", StartDate: "2025-10-01"}})
		if err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	hill, river = flock("Hill flock"), flock("River flock")
	a, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Nickname: "Lakshmi", Sex: "female", DOB: str("2022-01-01"), Status: "lactating"}})
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `UPDATE animals SET status='lactating', created_at='2026-01-01T00:00:00Z'`)
	return s, f, u, hill, river, a.ID
}

func give(t *testing.T, s *Store, f, u, typ, id, what, product, day string, data map[string]any) {
	t.Helper()
	if product != "" {
		data["product"] = product
	}
	if _, err := s.RecordEvent(context.Background(), f, u, "INR", Event{SubjectType: typ, SubjectID: id, Type: what, Date: day, Data: data}); err != nil {
		t.Fatal(err)
	}
}

func TestEarlyWarnings(t *testing.T) {
	s, f, u, hill, river, cow := improveFarm(t)
	ctx := context.Background()
	for i := 1; i <= 14; i++ {
		day := addDays("2026-06-01", -i)
		eggs, milk := 10.0, 8.0
		if i <= 3 {
			eggs, milk = 7, 7.5 // eggs fall 30%, milk only 6%
		}
		give(t, s, f, u, "batch", hill, "production", "eggs", day, map[string]any{"qty": eggs})
		give(t, s, f, u, "batch", river, "production", "eggs", day, map[string]any{"qty": 10.0})
		give(t, s, f, u, "animal", cow, "production", "milk", day, map[string]any{"qty": milk})
	}
	drops, watched, err := s.EarlyWarnings(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if len(drops) != 1 || drops[0].SubjectID != hill || drops[0].Level != "alert" || !strings.Contains(drops[0].Title, "30% fewer eggs") {
		t.Fatalf("drops: %+v", drops)
	}
	if len(watched) != 3 {
		t.Errorf("watched: %+v", watched)
	}
	// Half the birds sold: half the eggs is not a drop.
	give(t, s, f, u, "batch", river, "sale", "", addDays("2026-06-01", -4), map[string]any{"count": 10.0})
	mustExec(t, s, `UPDATE events SET data=json_set(data,'$.qty',5) WHERE type='production' AND subject_id='`+river+`' AND date>='2026-05-29'`)
	if drops, _, _ = s.EarlyWarnings(ctx, f); len(drops) != 1 {
		t.Errorf("fewer birds counted as a drop: %+v", drops)
	}
	// It is on Today.
	rem, err := s.Reminders(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rem {
		found = found || r.Kind == "drop" && r.SubjectID == hill
	}
	if !found {
		t.Error("the warning isn't on Today")
	}
}

func TestEarners(t *testing.T) {
	s, f, u, hill, river, cow := improveFarm(t)
	ctx := context.Background()
	for i := 0; i < 60; i++ {
		day := addDays("2026-06-01", -i)
		give(t, s, f, u, "batch", hill, "production", "eggs", day, map[string]any{"qty": 15.0})
		give(t, s, f, u, "batch", river, "production", "eggs", day, map[string]any{"qty": 5.0})
	}
	add := func(kind, cat string, amount int64, typ, id string) {
		if _, err := s.AddMoney(ctx, f, u, "INR", MoneyEntry{Kind: kind, Category: cat, AmountMinor: amount, Date: "2026-05-15", LinkType: typ, LinkID: id}); err != nil {
			t.Fatal(err)
		}
	}
	add("income", "eggs", 600000, "farm", "") // shared 3 to 1 by the eggs each gave
	add("running", "feed", 400000, "species", "chicken")
	rep, err := s.Earners(ctx, f, "INR", 90)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Earner{}
	for _, e := range rep.Items {
		by[e.SubjectID] = e
	}
	if e := by[hill]; e.Income != 450000 || e.Costs != 200000 || e.Verdict != "breed" {
		t.Errorf("hill: %+v", e)
	}
	if e := by[river]; e.Income != 150000 || e.Verdict != "sell" {
		t.Errorf("river: %+v", e)
	}
	if e := by[cow]; e.Verdict != "early" {
		t.Errorf("cow with no records: %+v", e)
	}
	if rep.Items[0].SubjectID != hill {
		t.Error("the best isn't first")
	}

	// Added to the app today, with 40 days of older milk typed in: there is enough to judge her by.
	mustExec(t, s, `UPDATE animals SET created_at='2026-06-01T00:00:00Z'`)
	for i := 0; i < 40; i++ {
		give(t, s, f, u, "animal", cow, "production", "milk", addDays("2026-06-01", -i), map[string]any{"qty": 9.0})
	}
	add("income", "milk", 900000, "species", "cow")
	if rep, err = s.Earners(ctx, f, "INR", 90); err != nil {
		t.Fatal(err)
	}
	for _, e := range rep.Items {
		if e.SubjectID == cow && e.Verdict == "early" {
			t.Errorf("cow with 40 days of milk: %+v", e)
		}
	}
}

func TestTimeToSell(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", Name: "Growers", LiveCount: 10, Purpose: "broiler", Stage: "growing", StartDate: "2026-04-10"}})
	if err != nil {
		t.Fatal(err)
	}
	get := func() SellTime {
		t.Helper()
		l, err := s.TimeToSell(ctx, f, "INR")
		if err != nil || len(l) != 1 {
			t.Fatalf("%v %v", l, err)
		}
		return l[0]
	}
	if x := get(); x.Verdict != "need" || len(x.Needs) != 3 {
		t.Errorf("nothing known yet: %+v", x)
	}
	it, _ := s.AddStockItem(ctx, f, u, StockItem{Name: "Finisher", Kind: "feed", Unit: "kg", SpeciesID: "chicken"})
	if _, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: it.ID, Direction: "in", Qty: 100, CostMinor: 400000, Date: "2026-05-01"}); err != nil { // 40 a kg
		t.Fatal(err)
	}
	if _, err := s.SetOwnPrice(ctx, f, u, "INR", MarketPrice{Item: "live:chicken", PriceMinor: 12000}); err != nil { // 120 a kg
		t.Fatal(err)
	}
	weigh := func(day string, g float64) {
		give(t, s, f, u, "batch", b.ID, "weigh", "", day, map[string]any{"avg_weight_g": g})
	}
	weigh("2026-05-12", 1000)
	weigh("2026-05-22", 1700) // 70 g a day, worth 8.40
	if x := get(); x.Verdict != "keep" || x.SellBy != "" || x.Price != 12000 || x.FeedPrice != 4000 {
		t.Errorf("growing well: %+v", x)
	}
	weigh("2026-06-01", 1900) // 20 g a day, worth 2.40
	if x := get(); x.Verdict != "sell" || x.Worth != 228000 {
		t.Errorf("slowed down: %+v", x)
	}
}

func TestDeathPatterns(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", Name: "Chicks", LiveCount: 50, Stage: "brooding", StartDate: "2026-05-15"}})
	if err != nil {
		t.Fatal(err)
	}
	give(t, s, f, u, "batch", b.ID, "death", "", "2026-05-18", map[string]any{"count": 2.0, "cause": "cold"})
	give(t, s, f, u, "batch", b.ID, "death", "", "2026-05-30", map[string]any{"count": 3.0})
	r, err := s.Deaths(ctx, f, "", 365)
	if err != nil {
		t.Fatal(err)
	}
	if r.Total != 5 || r.Kept != 50 || r.Pct != 10 || r.Ages[0].Name != "First 3 weeks" || r.Flocks[0].Last7 != 3 {
		t.Errorf("%+v", r)
	}
	if !strings.Contains(fmt.Sprint(r.Patterns), "lost 3 in the last 7 days") {
		t.Errorf("patterns: %+v", r.Patterns)
	}
}

func TestWeeklyReport(t *testing.T) {
	s, f, u, hill, _, _ := improveFarm(t)
	ctx := context.Background()
	for i := 1; i <= 14; i++ { // last week 12 a day, 10 the week before
		n := 10.0
		if i <= 7 {
			n = 12
		}
		give(t, s, f, u, "batch", hill, "production", "eggs", addDays("2026-06-01", -i), map[string]any{"qty": n})
	}
	r, err := s.WeeklyReport(ctx, f, "INR", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if r.From != "2026-05-25" || r.To != "2026-05-31" || r.Running || r.Numbers[0].Value != 84 || r.Numbers[0].Before != 70 || !strings.Contains(fmt.Sprint(r.Good), "Eggs went up 20%") {
		t.Errorf("%+v", r)
	}
	if r, _ = s.WeeklyReport(ctx, f, "INR", "2026-06-01", true); !r.Running {
		t.Error("this week is still running")
	}
}

func TestAnimalWeather(t *testing.T) {
	day := func(d string, max, min, rh, rain float64) weather.Day {
		return weather.Day{Date: d, TMaxC: max, TMinC: min, RHMin: rh, RainMM: rain, RainPct: 80}
	}
	sum := &weather.Summary{Past: []weather.Day{day("2026-05-31", 34, 24, 45, 0)},
		Forecast: []weather.Day{day("2026-06-01", 33, 24, 40, 0), day("2026-06-02", 39, 26, 40, 0), day("2026-06-03", 30, 23, 70, 60)}}
	days, warns := judgeWeather(sum, map[string]string{"chicken": "poultry", "cow": "livestock"}, false)
	if days[1].Heat != "danger" || days[2].Rain != "heavy" || len(warns) != 2 || warns[0].Kind != "heat" || warns[0].Level != "alert" || !warns[0].Remind {
		t.Errorf("%+v\n%+v", days, warns)
	}
	if _, w := judgeWeather(sum, map[string]string{}, false); len(w) != 0 {
		t.Error("no animals, no warnings")
	}
}

func TestWages(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	w, err := s.SaveWorker(ctx, f, u, Worker{Name: "Test Worker", RateMinor: 50000, StartedOn: "2026-05-01"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MarkWork(ctx, f, u, []WorkDay{{WorkerID: w.ID, Date: "2026-05-30", Part: 1}, {WorkerID: w.ID, Date: "2026-06-01", Part: 0.5, ExtraMinor: 5000}, {WorkerID: w.ID, Date: "2026-06-01", Part: 1}}); err != nil {
		t.Fatal(err)
	}
	p, err := s.PayWorker(ctx, f, u, "INR", WorkerPayment{WorkerID: w.ID, AmountMinor: 60000})
	if err != nil {
		t.Fatal(err)
	}
	l, _ := s.Workers(ctx, f, "")
	if l[0].MonthDays != 1 || l[0].MonthEarned != 50000 || l[0].Owed != 40000 {
		t.Errorf("%+v", l[0])
	}
	m, _ := s.ListMoney(ctx, f, MoneyFilter{})
	if len(m) != 1 || m[0].Category != "labour" || m[0].AmountMinor != 60000 {
		t.Errorf("the pay isn't a labour cost: %+v", m)
	}
	if err := s.VoidWorkerPayment(ctx, f, u, p.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ = s.Workers(ctx, f, ""); l[0].Owed != 100000 {
		t.Errorf("owed after taking the payment back: %d", l[0].Owed)
	}
	if err := s.MarkWork(ctx, f, u, []WorkDay{{WorkerID: w.ID, Date: "2026-04-01", Part: 1}}); err == nil {
		t.Error("a day before the start was taken")
	}
}

func TestOrdersAndDues(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	o, err := s.SaveOrder(ctx, f, u, Order{Customer: "Test Hotel", Item: "Eggs", Category: "eggs", Qty: 100, AmountMinor: 100000, DueOn: "2026-05-10"})
	if err != nil {
		t.Fatal(err)
	}
	if o, err = s.PayOrder(ctx, f, u, "INR", OrderPayment{OrderID: o.ID, AmountMinor: 40000}); err != nil || o.Owed != 60000 {
		t.Fatalf("%+v %v", o, err)
	}
	if _, err = s.PayOrder(ctx, f, u, "INR", OrderPayment{OrderID: o.ID, AmountMinor: 70000}); err == nil {
		t.Error("more than is owed was taken")
	}
	if _, err = s.SetOrderStatus(ctx, f, u, o.ID, "cancelled", ""); err == nil {
		t.Error("a paid order was cancelled")
	}
	if b, _ := s.Orders(ctx, f); b.TotalOwed != 0 {
		t.Error("owed before it was delivered")
	}
	if _, err = s.SetOrderStatus(ctx, f, u, o.ID, "delivered", "2026-05-10"); err != nil {
		t.Fatal(err)
	}
	b, _ := s.Orders(ctx, f)
	if b.TotalOwed != 60000 || len(b.Dues) != 1 || b.Dues[0].Since != "2026-05-10" {
		t.Errorf("%+v", b)
	}
	rem, _ := s.Reminders(ctx, f)
	if !strings.Contains(fmt.Sprint(rem), "Test Hotel still owes you") {
		t.Error("old dues aren't on Today")
	}
}

func TestRotation(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	if _, err := s.SetLand(ctx, f, u, Land{TotalAreaM2: 4000, AreaUnit: "acre"}); err != nil {
		t.Fatal(err)
	}
	p, err := s.CreatePlot(ctx, f, u, Plot{Name: "East", AreaM2: 1000, CropID: "tomato", Status: "growing", PlantedOn: str("2026-01-10"), Method: "organic", Irrigation: "drip"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Rotations(ctx, f, p.ID)
	if err != nil || len(r) != 1 {
		t.Fatal(err)
	}
	names := func(l []NextCrop) (out string) {
		for _, x := range l {
			out += x.CropID + " "
		}
		return out
	}
	if a := names(r[0].Avoid); !strings.Contains(a, "tomato") || !strings.Contains(a, "brinjal") {
		t.Errorf("avoid: %s", a)
	}
	if g, ok := r[0].Good[0], true; !ok || g.Family != "Fabaceae" {
		t.Errorf("a pulse should follow tomato: %s", names(r[0].Good))
	}
	// Changing the crop keeps the old one in the plot's history.
	p.CropID, p.CropName, p.PlantedOn = "custom", "Green gram", str("2026-05-20")
	if _, err := s.UpdatePlot(ctx, f, u, p.ID, p); err != nil {
		t.Fatal(err)
	}
	r, _ = s.Rotations(ctx, f, p.ID)
	if len(r[0].Past) != 2 || r[0].Past[1].CropID != "tomato" || r[0].Past[1].EndedOn != "2026-06-01" {
		t.Errorf("past: %+v", r[0].Past)
	}
}

func TestMarketPrices(t *testing.T) {
	s, f, u, _, _, _ := improveFarm(t)
	ctx := context.Background()
	if _, err := s.SetOwnPrice(ctx, f, u, "INR", MarketPrice{Item: "eggs:chicken", PriceMinor: 500}); err != nil {
		t.Fatal(err)
	}
	run, err := s.StartMarketRun(ctx, f, u)
	if err != nil {
		t.Fatal(err)
	}
	found := []MarketFound{
		{Item: "eggs:chicken", Market: "Test town", PriceOn: "2026-05-31", URL: "https://example.org/a", Price: 6.5, Low: 6, High: 7},
		{Item: "eggs:chicken", Market: "Elsewhere", PriceOn: "2026-05-31", URL: "https://example.org/b", Price: 650}, // for 100, taken as one
		{Item: "eggs:chicken", Market: "Old", PriceOn: "2025-05-31", URL: "https://example.org/c", Price: 6},
		{Item: "eggs:duck", Market: "Not kept", PriceOn: "2026-05-31", URL: "https://example.org/d", Price: 9},
	}
	if err := s.FinishMarketRun(ctx, f, run.ID, "INR", "ok", found, ""); err != nil {
		t.Fatal(err)
	}
	items, err := s.Market(ctx, f, "INR")
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Item == "live:chicken" && it.Name != "Country chicken, live weight" {
			t.Errorf("layers aren't broilers: %s", it.Name)
		}
		if it.Item == "eggs:chicken" && (len(it.Web) != 1 || it.Web[0].PriceMinor != 650 || it.Own.PriceMinor != 500 || !strings.Contains(it.Advice, "less than")) {
			t.Errorf("%+v", it)
		}
	}
	if p, _ := s.SellingPrices(ctx, f, "INR"); p["eggs:chicken"].PriceMinor != 500 {
		t.Error("the farmer's own price counts first")
	}
}

func TestUnderstand(t *testing.T) {
	s, f, u, hill, _, cow := improveFarm(t)
	ctx := context.Background()
	it, _ := s.AddStockItem(ctx, f, u, StockItem{Name: "Layer mash", Kind: "feed", Unit: "bag", KgPerUnit: 50, SpeciesID: "chicken"})
	if _, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: it.ID, Direction: "in", Qty: 2, Date: "2026-05-01"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		text, kind, subject string
		qty                 float64
		date                string
		money               int64
	}{
		{"Hill flock ate 5 kg today", "feed", hill, 5, "2026-06-01", 0},
		{"ஹில் கோழிகள் இன்று ஐந்து கிலோ தீவனம் சாப்பிட்டது", "feed", hill, 5, "2026-06-01", 0},
		{"ஹில் நேற்று 12 முட்டை", "eggs", hill, 12, "2026-05-31", 0},
		{"हिल फ्लॉक ने कल बीस अंडे दिए", "eggs", hill, 20, "2026-05-31", 0},
		{"லட்சுமி இரண்டரை லிட்டர் பால் கொடுத்தது", "milk", cow, 2.5, "2026-06-01", 0},
		{"Lakshmi gave 8.5 litres of milk yesterday", "milk", cow, 8.5, "2026-05-31", 0},
		{"तीन लीटर दूध", "milk", cow, 3, "2026-06-01", 0},
		{"2 hens died in Hill flock", "death", hill, 2, "2026-06-01", 0},
		{"மருந்து வாங்கினேன் 350 ரூபாய்", "expense", "", 0, "2026-06-01", 35000},
		{"Sold eggs for ₹1,200", "income", "", 0, "2026-06-01", 120000},
		{"खाद खरीदी दो हजार पांच सौ रुपये", "expense", "", 0, "2026-06-01", 250000},
		{"நாளை Lakshmi தடுப்பூசி நினைவூட்டு", "reminder", cow, 0, "2026-06-02", 0},
		{"remind me to clean the shed tomorrow", "reminder", "", 0, "2026-06-02", 0},
	} {
		d, err := s.Understand(ctx, f, c.text)
		if err != nil {
			t.Fatal(err)
		}
		if d.Kind != c.kind || d.SubjectID != c.subject || d.Qty != c.qty || d.Date != c.date || d.AmountMinor != c.money || len(d.Needs) > 0 {
			t.Errorf("%q: %+v", c.text, d)
		}
	}
	d, _ := s.Understand(ctx, f, "12 eggs") // two flocks: ask which
	if fmt.Sprint(d.Needs) != "[subject]" || len(d.Subjects) != 2 {
		t.Errorf("which flock: %+v", d)
	}
	d, _ = s.Understand(ctx, f, "Hill flock ate 5 kg today")
	if err := s.SaveSaid(ctx, f, u, "INR", d); err != nil {
		t.Fatal(err)
	}
	tr, _ := s.FeedTracks(ctx, f, false)
	if tr[0].LeftKg != 95 || tr[0].RecentMoves[0].Who != "Hill flock" {
		t.Errorf("not taken off the feed: %+v", tr[0])
	}
}

// The weather says where it is for, and another place can be looked at without moving the farm.
func TestWeatherPlace(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Query().Get("latitude"))
		http.Error(w, "off", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	s.Weather = weather.New()
	s.Weather.BaseURL = srv.URL
	if r, err := s.AnimalWeather(ctx, f, nil, true); err != nil || r.Place || r.FarmPlace != "" {
		t.Errorf("no place set: %+v %v", r, err)
	}
	if r, err := s.AnimalWeather(ctx, f, &Spot{Name: "Hillview", Latitude: 11.414, Longitude: 76.7}, true); err != nil || !r.Place || !r.Elsewhere || r.PlaceName != "Hillview" {
		t.Errorf("another place, before the farm has one: %+v %v", r, err)
	}
	lat, lon := 10.5049, 78.1
	if _, err := s.SetLand(ctx, f, u, Land{TotalAreaM2: 1000, AreaUnit: "acre", District: "Sampletown", Latitude: &lat, Longitude: &lon}); err != nil {
		t.Fatal(err)
	}
	r, err := s.AnimalWeather(ctx, f, nil, true)
	if err != nil || r.PlaceName != "Sampletown" || r.Elsewhere || *r.Latitude != 10.5 {
		t.Errorf("the farm: %+v %v", r, err)
	}
	r, err = s.AnimalWeather(ctx, f, &Spot{Latitude: 11.41, Longitude: 76.7}, true)
	if err != nil || r.PlaceName != "11.41, 76.70" || r.FarmPlace != "Sampletown" {
		t.Errorf("a point without a name: %+v %v", r, err)
	}
	if l, _ := s.GetLand(ctx, f); l.District != "Sampletown" || *l.Latitude != lat {
		t.Errorf("looking moved the farm: %+v", l)
	}
	if _, err := s.AnimalWeather(ctx, f, &Spot{Latitude: 91}, true); err == nil {
		t.Error("91 degrees north was taken")
	}
	if len(asked) != 3 || asked[0] == asked[1] {
		t.Errorf("asked for %v", asked)
	}
}
