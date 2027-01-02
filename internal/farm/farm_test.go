package farm

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/db"
)

// setup makes an in-memory farm with a user, a fixed clock and some species enabled.
func setup(t *testing.T) (*Store, string, string) {
	t.Helper()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	s := New(conn)
	s.Now = func() time.Time { return time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC) }
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO users(id,email,name,password_hash,created_at) VALUES ('u1','a@b.c','Ann','x','now')`)
	mustExec(t, s, `INSERT INTO farms(id,name,country,currency,created_at) VALUES ('f1','Test farm','IN','INR','now')`)
	mustExec(t, s, `INSERT INTO farm_members(farm_id,user_id,role) VALUES ('f1','u1','owner')`)
	for _, sp := range []string{"cow", "goat", "rabbit", "chicken", "nile_tilapia"} {
		if err := s.SetSpecies(ctx, "f1", "u1", sp, true, "", nil); err != nil {
			t.Fatal(err)
		}
	}
	return s, "f1", "u1"
}

func mustExec(t *testing.T, s *Store, q string) {
	t.Helper()
	if _, err := s.DB.Exec(q); err != nil {
		t.Fatal(err)
	}
}

func str(v string) *string { return &v }

func TestNumbering(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	a1, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female"}})
	if err != nil {
		t.Fatal(err)
	}
	a2, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "male"}})
	g1, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "goat", Sex: "female"}})
	old, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female"}, Date: "2025-03-01"})
	b1, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 50}})
	if err != nil {
		t.Fatal(err)
	}
	fish, _ := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "nile_tilapia", LiveCount: 1000}})
	loc, _ := s.CreateLocation(ctx, f, u, Location{Kind: "pond"})
	loc2, _ := s.CreateLocation(ctx, f, u, Location{Kind: "pond"})

	want := map[string]string{
		a1.Tag: "COW-26-0001", a2.Tag: "COW-26-0002", g1.Tag: "GOT-26-0001", old.Tag: "COW-25-0001",
		b1.Tag: "CHK-26-B001", fish.Tag: "FSE-26-B001", loc.Code: "PND-01", loc2.Code: "PND-02",
	}
	for got, w := range want {
		if got != w {
			t.Errorf("got %s, want %s", got, w)
		}
	}
	if b1.Stage != "incubating" && b1.Stage != "brooding" && b1.Stage == "" {
		t.Errorf("batch should start at the first stage, got %q", b1.Stage)
	}
}

func TestHeadCounts(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female"}})
	s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "male"}})
	s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 40, Stage: "laying"}})
	s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 100, Stage: "incubating"}})
	c, err := s.HeadCounts(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if c["cow"].Total != 2 || c["cow"].Females != 1 {
		t.Errorf("cows: %+v", c["cow"])
	}
	if c["chicken"].Total != 40 {
		t.Errorf("eggs in the incubator must not count as chickens: %+v", c["chicken"])
	}
}

func TestBreedingCycle(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	dam, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", Nickname: "Lakshmi"}})
	bull, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "male"}})

	res, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: dam.ID, Type: "service", Date: "2026-01-10",
		Data: map[string]any{"sire_id": bull.ID, "method": "natural"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Event.Data["expected_due"]; got != "2026-10-20" { // 283 days
		t.Errorf("expected due 2026-10-20, got %v", got)
	}
	if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: dam.ID, Type: "preg_check", Date: "2026-02-25",
		Data: map[string]any{"result": "positive"}}); err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetAnimal(ctx, f, dam.ID)
	if a.Status != "pregnant" {
		t.Fatalf("status %s, want pregnant", a.Status)
	}
	preg, _ := s.Pregnancies(ctx, f)
	if len(preg) != 1 || preg[0].ExpectedDue != "2026-10-20" || preg[0].DaysLeft != 141 {
		t.Errorf("pregnancies: %+v", preg)
	}

	res, err = s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: dam.ID, Type: "birth", Date: "2026-05-30",
		Data: map[string]any{"alive": 1.0, "dead": 0.0, "offspring": []any{map[string]any{"sex": "female", "nickname": "Gowri"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 1 || res.Created[0] != "COW-26-0003" {
		t.Fatalf("created %v", res.Created)
	}
	calves, _ := s.ListAnimals(ctx, f, AnimalFilter{Query: "Gowri"})
	if len(calves) != 1 || calves[0].DamTag != dam.Tag || calves[0].SireTag != bull.Tag || *calves[0].DOB != "2026-05-30" {
		t.Errorf("calf should know its mother, father (from the service) and birth date: %+v", calves)
	}
	a, _ = s.GetAnimal(ctx, f, dam.ID)
	if a.Status != "lactating" {
		t.Errorf("mother should be lactating after birth, got %s", a.Status)
	}
	// The calf is the bull's daughter: mating them must warn.
	res, err = s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: calves[0].ID, Type: "service", Date: "2026-06-01",
		Data: map[string]any{"sire_id": bull.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0], "parent and offspring") {
		t.Errorf("expected an inbreeding warning, got %v", res.Warnings)
	}
}

func TestRabbitLitterBecomesBatchAndPromotion(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	doe, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "rabbit", Sex: "female"}})
	res, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: doe.ID, Type: "birth", Data: map[string]any{"alive": 7.0, "dead": 1.0}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Created) != 1 || res.Created[0] != "RBT-26-B001" {
		t.Fatalf("kits should become one batch, got %v", res.Created)
	}
	litters, _ := s.ListBatches(ctx, f, "rabbit", "", "")
	if litters[0].LiveCount != 7 || litters[0].DamTag != doe.Tag {
		t.Errorf("litter: %+v", litters[0])
	}
	res, err = s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: litters[0].ID, Type: "promote", Data: map[string]any{"sex": "female"}})
	if err != nil {
		t.Fatal(err)
	}
	kept, _ := s.ListAnimals(ctx, f, AnimalFilter{SpeciesID: "rabbit", Sex: "female"})
	if len(kept) != 2 || res.Created[0] != "RBT-26-0002" {
		t.Errorf("promoted kit should get an individual ID: %v", res.Created)
	}
	b, _ := s.GetBatch(ctx, f, litters[0].ID)
	if b.LiveCount != 6 {
		t.Errorf("litter count after promotion %d, want 6", b.LiveCount)
	}
}

func TestBatchCountsSaleAndVoid(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	b, _ := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 100, Stage: "growing"}})
	death, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: "death", Data: map[string]any{"count": 5.0, "cause": "heat"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: "sale", Data: map[string]any{"count": 200.0}}); err == nil {
		t.Error("selling more birds than exist must fail")
	}
	sale, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: "sale", Data: map[string]any{"count": 45.0, "price_minor": 1350000.0}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetBatch(ctx, f, b.ID)
	if got.LiveCount != 50 {
		t.Fatalf("count %d, want 50", got.LiveCount)
	}
	income, _ := s.ListMoney(ctx, f, MoneyFilter{Kind: "income"})
	if len(income) != 1 || income[0].AmountMinor != 1350000 || income[0].Category != "bird_sale" {
		t.Fatalf("sale should create income: %+v", income)
	}
	// Void the sale: birds come back and the income is cancelled.
	if err := s.VoidEvent(ctx, f, u, sale.Event.ID, "typo"); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetBatch(ctx, f, b.ID)
	income, _ = s.ListMoney(ctx, f, MoneyFilter{Kind: "income"})
	if got.LiveCount != 95 || len(income) != 0 {
		t.Errorf("after void: count %d income %d", got.LiveCount, len(income))
	}
	if err := s.VoidEvent(ctx, f, u, death.Event.ID, "miscount"); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetBatch(ctx, f, b.ID)
	if got.LiveCount != 100 {
		t.Errorf("after voiding deaths: %d", got.LiveCount)
	}
	// Selling the rest closes the batch.
	if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: "sale", Data: map[string]any{"count": 100.0}}); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetBatch(ctx, f, b.ID)
	if got.Status != "closed" {
		t.Errorf("empty batch should close, got %s", got.Status)
	}
}

func TestIncubationHatch(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	b, _ := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 120, Stage: "incubating", StartDate: "2026-05-12"}})
	rem, _ := s.Reminders(ctx, f)
	found := false
	for _, r := range rem {
		if r.Kind == "hatch_due" && r.Date == "2026-06-02" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected hatch reminder for 2026-06-02 (21 days), got %+v", rem)
	}
	res, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: "hatch", Data: map[string]any{"count": 96.0}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetBatch(ctx, f, b.ID)
	if got.LiveCount != 96 || got.Stage != "brooding" || res.Event.Data["hatch_pct"] != 80.0 {
		t.Errorf("after hatch: %+v %v", got, res.Event.Data)
	}
}

func TestWithdrawalLock(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	cow, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female"}})
	p, err := s.AddHealthProduct(ctx, f, u, HealthProduct{Name: "Oxytetracycline", Kind: "medicine", WithdrawalMilkDays: 7, WithdrawalMeatDays: 28})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: cow.ID, Type: "treatment", Date: "2026-05-30",
		Data: map[string]any{"product_id": p.ID, "dose": "10 ml"}}); err != nil {
		t.Fatal(err)
	}
	w, _ := s.ActiveWithdrawals(ctx, f, "animal", cow.ID)
	if len(w) != 2 || w[0].Product != "meat" || w[0].Until != "2026-06-27" || w[1].Until != "2026-06-06" {
		t.Errorf("withdrawals: %+v", w)
	}
}

func TestAMedicineRemembersItsAnimal(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	if _, err := s.AddHealthProduct(ctx, f, u, HealthProduct{Name: "Amprolium", Kind: "medicine", SpeciesID: "chicken"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddHealthProduct(ctx, f, u, HealthProduct{Name: "Salt lick", Kind: "supplement"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddHealthProduct(ctx, f, u, HealthProduct{Name: "Odd", Kind: "medicine", SpeciesID: "dragon"}); err == nil {
		t.Error("an unknown kind of animal was accepted")
	}
	got, err := s.ListHealthProducts(ctx, f)
	if err != nil || len(got) != 2 || got[0].SpeciesID != "chicken" || got[1].SpeciesID != "" {
		t.Errorf("medicines: %+v %v", got, err)
	}
}

func TestSplitAddsUpExactly(t *testing.T) {
	parts := Split(1000, map[string]int{"cow": 1, "goat": 1, "chicken": 1})
	var sum int64
	for _, v := range parts {
		sum += v
	}
	if sum != 1000 {
		t.Errorf("parts must add up to the total, got %d (%v)", sum, parts)
	}
	parts = Split(1000, map[string]int{"cow": 3, "goat": 1})
	if parts["cow"] != 750 || parts["goat"] != 250 {
		t.Errorf("weighted split: %v", parts)
	}
}

func TestProfitSplitsSharedCostsByWhatTheyEat(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female"}})
	}
	s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 8, Stage: "laying"}})
	// Two cows eat far more than eight hens, so they carry most of the shared labour.
	if _, err := s.AddMoney(ctx, f, u, "INR", MoneyEntry{Kind: "running", Category: "labour", AmountMinor: 1000000, Date: "2026-05-01", LinkType: "farm"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMoney(ctx, f, u, "INR", MoneyEntry{Kind: "income", Category: "milk", AmountMinor: 500000, Date: "2026-05-02", LinkType: "species", LinkID: "cow"}); err != nil {
		t.Fatal(err)
	}
	life := 10
	if _, err := s.AddMoney(ctx, f, u, "INR", MoneyEntry{Kind: "setup", Category: "housing", AmountMinor: 12000000, Date: "2026-01-01", LinkType: "species", LinkID: "cow", UsefulLifeYears: &life}); err != nil {
		t.Fatal(err)
	}
	rep, err := s.Profit(ctx, f, "INR", "2026-01-01", "2026-05-31")
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]*SpeciesMoney{}
	for _, r := range rep.Species {
		by[r.SpeciesID] = r
	}
	if c, h := by["cow"].Running, by["chicken"].Running; c < 9*h/2 || c+h != 1000000 {
		t.Errorf("labour split: cow %d chicken %d", by["cow"].Running, by["chicken"].Running)
	}
	// Shed: 1.2 lakh over 10 years; Jan-May is ~151 days, about 4,960 rupees.
	if d := by["cow"].Depreciation; d < 490000 || d > 500000 {
		t.Errorf("depreciation %d", d)
	}
	if rep.Investment != 12000000 || rep.Totals.Income != 500000 {
		t.Errorf("investment %d income %d", rep.Investment, rep.Totals.Income)
	}
}

func TestRelation(t *testing.T) {
	p := Parents{
		"calf": {"cow", "bull"}, "calf2": {"cow", "bull2"}, "calf3": {"cow", "bull"},
		"grand": {"calf", "x"}, "cousinA": {"calf2", ""}, "cousinB": {"calf3", ""},
	}
	cases := []struct{ a, b, want string }{
		{"calf", "bull", "parent and offspring"},
		{"grand", "bull", "grandparent and grandchild"},
		{"calf", "calf3", "full siblings"},
		{"calf", "calf2", "half siblings"},
		{"grand", "calf3", "aunt/uncle and niece/nephew"},
		{"cousinA", "cousinB", "cousins"},
		{"calf", "x", ""},
	}
	for _, c := range cases {
		if got := Relation(p, c.a, c.b); got != c.want {
			t.Errorf("Relation(%s,%s)=%q want %q", c.a, c.b, got, c.want)
		}
	}
}

func TestWaterAlertsUseSpeciesRange(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	pond, _ := s.CreateLocation(ctx, f, u, Location{Kind: "pond"})
	s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "nile_tilapia", LiveCount: 500, LocationID: &pond.ID}})
	temp, do := 22.0, 3.2
	w, err := s.AddWaterLog(ctx, f, u, WaterLog{LocationID: pond.ID, TempC: &temp, DOmgL: &do})
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Alerts) != 2 {
		t.Errorf("tilapia needs 27-32 °C and >5 mg/L oxygen; alerts: %v", w.Alerts)
	}
}

func TestStockDaysLeft(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	it, err := s.AddStockItem(ctx, f, u, StockItem{Name: "Layer mash", Kind: "feed", Unit: "kg", SpeciesID: "chicken"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: it.ID, Direction: "in", Qty: 100, CostMinor: 300000, Date: "2026-05-20"}); err != nil {
		t.Fatal(err)
	}
	for d := 22; d <= 31; d++ {
		if _, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: it.ID, Direction: "out", Qty: 8, Date: "2026-05-" + itoa(d)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: it.ID, Direction: "out", Qty: 50}); err == nil {
		t.Error("using more than is in stock must fail")
	}
	st, _ := s.ListStock(ctx, f)
	if st[0].OnHand != 20 || st[0].DaysLeft == nil || !st[0].Low {
		t.Errorf("stock: %+v", st[0])
	}
	costs, _ := s.ListMoney(ctx, f, MoneyFilter{Kind: "running"})
	if len(costs) != 1 || costs[0].Category != "feed" || costs[0].LinkID != "chicken" {
		t.Errorf("feed purchase should be a running cost for chickens: %+v", costs)
	}
}

func itoa(i int) string {
	if i < 10 {
		return "0" + string(rune('0'+i))
	}
	return string(rune('0'+i/10)) + string(rune('0'+i%10))
}
