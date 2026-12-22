package farm

import (
	"context"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

func ptr[T any](v T) *T { return &v }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, s *Store, q string, args ...any) (n int64) {
	t.Helper()
	must(t, s.DB.QueryRow(q, args...).Scan(&n))
	return
}

func TestEditEvent(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 50, StartDate: "2026-05-01"}})
	must(t, err)
	rec := func(typ, date string, data map[string]any) Event {
		t.Helper()
		r, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: typ, Date: date, Data: data})
		must(t, err)
		return r.Event
	}
	live := func(want int) {
		t.Helper()
		got, err := s.GetBatch(ctx, f, b.ID)
		must(t, err)
		if got.LiveCount != want {
			t.Fatalf("%d alive, want %d", got.LiveCount, want)
		}
		must(t, RecountBatch(ctx, s.DB, f, b.ID)) // the count a sync works out must agree
		if got, _ = s.GetBatch(ctx, f, b.ID); got.LiveCount != want {
			t.Fatalf("recounted to %d, want %d", got.LiveCount, want)
		}
	}
	edit := func(id string, ed Edit) error { _, err := s.EditEvent(ctx, f, u, "INR", id, ed); return err }

	death := rec("death", "2026-05-20", map[string]any{"count": 5.0, "cause": "heat"})
	live(45)
	must(t, edit(death.ID, Edit{Date: str("2026-05-18"), Data: map[string]any{"count": 3.0, "cause": "fox"}}))
	live(47)
	if e, _ := s.getEvent(ctx, s.DB, f, death.ID); e.Date != "2026-05-18" || dataStr(e.Data, "cause") != "fox" {
		t.Errorf("%+v", e)
	}
	// A price added, changed and taken away again.
	sale := rec("sale", "2026-05-22", map[string]any{"count": 7.0})
	income := func() int64 {
		return count(t, s, `SELECT COALESCE(SUM(amount_minor),0) FROM money_entries WHERE voided_at IS NULL AND kind='income'`)
	}
	must(t, edit(sale.ID, Edit{Data: map[string]any{"price_minor": 9000.0}}))
	must(t, edit(sale.ID, Edit{Data: map[string]any{"price_minor": 8000.0}, Date: str("2026-05-23")}))
	if income() != 8000 || count(t, s, `SELECT COUNT(*) FROM money_entries WHERE voided_at IS NULL AND date='2026-05-23'`) != 1 {
		t.Error("the corrected price wasn't kept", income())
	}
	must(t, edit(sale.ID, Edit{Data: map[string]any{"price_minor": 0.0}}))
	if income() != 0 {
		t.Error("the price should be gone")
	}
	live(40)
	// Selling the rest closes the flock; correcting that opens it again.
	rest := rec("sale", "2026-05-25", map[string]any{"count": 40.0})
	if got, _ := s.GetBatch(ctx, f, b.ID); got.Status != "closed" {
		t.Fatal(got.Status)
	}
	must(t, edit(rest.ID, Edit{Data: map[string]any{"count": 30.0}}))
	if got, _ := s.GetBatch(ctx, f, b.ID); got.Status != "active" {
		t.Fatal(got.Status)
	}
	live(10)
	must(t, s.VoidEvent(ctx, f, u, rest.ID, "wrong"))
	live(40)

	// The opening count and start date.
	evs, _ := s.ListEvents(ctx, f, EventFilter{SubjectType: "batch", SubjectID: b.ID, Types: []string{"stock"}})
	must(t, edit(evs[0].ID, Edit{Date: str("2026-04-28"), Data: map[string]any{"count": 60.0}}))
	live(50)
	if got, _ := s.GetBatch(ctx, f, b.ID); got.StartDate != "2026-04-28" {
		t.Error(got.StartDate)
	}

	for what, bad := range map[string]Edit{"future": {Date: str("2026-06-02")}, "too many": {Data: map[string]any{"count": 99.0}},
		"negative": {Data: map[string]any{"count": -1.0}}, "fixed": {Data: map[string]any{"_undo": map[string]any{}}}} {
		if edit(death.ID, bad) == nil {
			t.Errorf("%s should be refused", what)
		}
	}
	live(50)
	if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: "death", Date: "2026-07-01", Data: map[string]any{"count": 1.0}}); err == nil {
		t.Error("a future death should be refused")
	}
}

func TestEditServiceMovesDueDate(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	cow, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female"}})
	must(t, err)
	r, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: cow.ID, Type: "service", Date: "2026-03-01"})
	must(t, err)
	chk, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: cow.ID, Type: "preg_check", Date: "2026-05-01", Data: map[string]any{"result": "positive"}})
	must(t, err)
	was := dataStr(chk.Event.Data, "expected_due")
	_, err = s.EditEvent(ctx, f, u, "INR", r.Event.ID, Edit{Date: str("2026-03-11")})
	must(t, err)
	if e, _ := s.getEvent(ctx, s.DB, f, chk.Event.ID); dataStr(e.Data, "expected_due") != addDays(was, 10) {
		t.Errorf("due %v, was %s", e.Data["expected_due"], was)
	}
}

func TestEditLogsAndStock(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	p, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 1000, CropID: "tomato", PlantedOn: str("2026-03-01")})
	must(t, err)
	l, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "harvest", Date: "2026-05-30", Data: map[string]any{"qty_kg": 20.0}})
	must(t, err)
	must(t, s.EditLog(ctx, f, u, "INR", "plot", l.ID, Edit{Date: str("2026-05-29"), Notes: str("first pick"), Data: map[string]any{"qty_kg": 25.0, "price_minor": 5000.0}}))
	if got, _ := s.getPlotLog(ctx, f, l.ID); got.Date != "2026-05-29" || got.Notes != "first pick" || num(got.Data, "qty_kg") != 25 {
		t.Errorf("%+v", got)
	}
	if n := count(t, s, `SELECT amount_minor FROM money_entries WHERE source_event_id=? AND voided_at IS NULL`, l.ID); n != 5000 {
		t.Error(n)
	}
	h, err := s.CreateHive(ctx, f, u, Hive{Bee: "cerana"})
	if err != nil {
		h, err = s.CreateHive(ctx, f, u, Hive{})
	}
	must(t, err)
	hl, err := s.AddHiveLog(ctx, f, u, "INR", HiveLog{HiveID: h.ID, Type: "feed", Data: map[string]any{"cost_minor": 100.0}})
	must(t, err)
	must(t, s.EditLog(ctx, f, u, "INR", "hive", hl.ID, Edit{Data: map[string]any{"cost_minor": 0.0}}))
	if count(t, s, `SELECT COUNT(*) FROM money_entries WHERE source_event_id=? AND voided_at IS NULL`, hl.ID) != 0 {
		t.Error("the cost should be gone")
	}

	it, err := s.AddStockItem(ctx, f, u, StockItem{Name: "Layer mash", Kind: "feed", Unit: "bag"})
	must(t, err)
	in, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: it.ID, Direction: "in", Qty: 10, CostMinor: 1000, Date: "2026-05-01"})
	must(t, err)
	out, err := s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: it.ID, Direction: "out", Qty: 4, Date: "2026-05-02"})
	must(t, err)
	if s.EditStockMove(ctx, f, u, "INR", in.ID, MoveEdit{Qty: ptr(3.0)}, false) == nil || s.EditStockMove(ctx, f, u, "INR", in.ID, MoveEdit{}, true) == nil {
		t.Error("more would have been used than came in")
	}
	must(t, s.EditStockMove(ctx, f, u, "INR", in.ID, MoveEdit{Qty: ptr(12.0), CostMinor: ptr(int64(1500))}, false))
	must(t, s.EditStockMove(ctx, f, u, "INR", out.ID, MoveEdit{}, true))
	stock, _ := s.ListStock(ctx, f)
	if stock[0].OnHand != 12 || count(t, s, `SELECT SUM(amount_minor) FROM money_entries WHERE category='feed' AND voided_at IS NULL`) != 1500 {
		t.Errorf("%+v", stock[0])
	}
}

func TestFeedEstimateWithoutLogs(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	_, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 100, Stage: "laying", StartDate: "2025-06-01"}})
	must(t, err)
	it, err := s.AddStockItem(ctx, f, u, StockItem{Name: "Mash", Kind: "feed", Unit: "bag"})
	must(t, err)
	_, err = s.MoveStock(ctx, f, u, "INR", StockMove{ItemID: it.ID, Direction: "in", Qty: 10, Date: "2026-05-22"})
	must(t, err)
	stock, _ := s.ListStock(ctx, f)
	if stock[0].EstimatedOnHand != nil || stock[0].AvgDailyUse != 0 {
		t.Errorf("bags of unknown weight can't be estimated: %+v", stock[0])
	}
	it.KgPerUnit = 50 // for no one kind of animal: everything without its own feed eats it
	must(t, s.UpdateStockItem(ctx, f, u, it.ID, it))
	stock, _ = s.ListStock(ctx, f)
	g := stock[0]
	if g.Head != 100 || g.UseBasis != "estimate" || g.AvgDailyUse <= 0 || g.AvgDailyUse > 1 || g.EstimatedOnHand == nil || *g.EstimatedOnHand >= 10 || g.DaysLeft == nil {
		t.Errorf("%+v", g)
	}
	// A feed of the hens' own takes over from the general one.
	own, err := s.AddStockItem(ctx, f, u, StockItem{Name: "Layer", Kind: "feed", Unit: "kg", SpeciesID: "chicken"})
	must(t, err)
	stock, _ = s.ListStock(ctx, f)
	for _, x := range stock {
		if (x.ID == own.ID) != (x.Head == 100) {
			t.Errorf("%s: %d head", x.Name, x.Head)
		}
	}
}

func TestFlockFamilies(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	bird := func(sex string) Animal {
		t.Helper()
		a, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "chicken", Sex: sex}})
		must(t, err)
		return a
	}
	flock := func(b Batch) Batch {
		t.Helper()
		b.SpeciesID, b.LiveCount, b.StartDate = "chicken", 20, "2026-02-01"
		out, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: b})
		must(t, err)
		return out
	}
	promote := func(b Batch, sex string) Animal {
		t.Helper()
		_, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: "promote", Data: map[string]any{"sex": sex}})
		must(t, err)
		l, _ := s.ListAnimals(ctx, f, AnimalFilter{SpeciesID: "chicken"})
		for _, a := range l {
			if a.OriginBatchID != nil && *a.OriginBatchID == b.ID && a.Sex == sex {
				return a
			}
		}
		t.Fatal("no breeder")
		return Animal{}
	}
	rel := func(a, b, want string) {
		t.Helper()
		got, err := s.CheckPairing(ctx, f, a, b)
		must(t, err)
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	rooster, other, hen1, hen2 := bird("male"), bird("male"), bird("female"), bird("female")
	one := flock(Batch{SireID: &rooster.ID, DamIDs: []string{hen1.ID, hen2.ID}})
	two := flock(Batch{SireID: &other.ID, DamIDs: []string{hen1.ID}})
	far := flock(Batch{})
	if one.SireTag != rooster.Tag || len(one.DamIDs) != 2 || one.DamTags == "" {
		t.Errorf("%+v", one)
	}
	cock, pullet := promote(one, "male"), promote(one, "female")
	rel(cock.ID, pullet.ID, "from the same flock")
	rel(rooster.ID, pullet.ID, "parent and offspring")
	rel(rooster.ID, one.ID, "parent and offspring")
	rel(cock.ID, two.ID, "half siblings")
	rel(cock.ID, far.ID, "")
	// A flock hatched from a whole breeding flock.
	next := flock(Batch{SireID: &other.ID, ParentBatchID: &one.ID})
	rel(rooster.ID, next.ID, "grandparent and grandchild")

	fam, err := s.FamilyOf(ctx, f, "batch", one.ID)
	must(t, err)
	if len(fam.Flocks) != 1 || fam.Flocks[0].ID != next.ID || len(fam.Breeders) != 2 {
		t.Errorf("%+v", fam)
	}
	fam, _ = s.FamilyOf(ctx, f, "animal", rooster.ID)
	if len(fam.Flocks) != 1 || len(fam.Mates) == 0 || fam.Mates[0].Relation != "" || fam.Mates[len(fam.Mates)-1].Relation == "" {
		t.Errorf("mates: unrelated first: %+v", fam)
	}
	for what, p := range map[string]BatchPatch{"a hen as father": {SireID: &hen1.ID}, "its own descendant": {ParentBatchID: &next.ID}, "itself": {ParentBatchID: &one.ID}} {
		if _, err := s.UpdateBatch(ctx, f, u, one.ID, p); err == nil {
			t.Errorf("%s should be refused", what)
		}
	}
	if got, err := s.UpdateBatch(ctx, f, u, far.ID, BatchPatch{SireID: &rooster.ID, DamIDs: &[]string{hen2.ID}}); err != nil || got.SireTag != rooster.Tag {
		t.Error(got, err)
	}
	if got, err := s.UpdateBatch(ctx, f, u, far.ID, BatchPatch{SireID: str("")}); err != nil || got.SireID != nil || len(got.DamIDs) != 1 {
		t.Error(got, err)
	}
}

func TestEditVaccines(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	_, list, err := s.FarmVaccines(ctx, f)
	must(t, err)
	get := func(id string) FarmVaccine {
		_, l, _ := s.FarmVaccines(ctx, f)
		for _, v := range l {
			if v.ID == id {
				return v
			}
		}
		t.Fatal("no vaccine", id)
		return FarmVaccine{}
	}
	first := list[0]
	v := first.Vaccine
	v.FirstAge, v.Name = first.FirstAge+3, "Our own timing"
	must(t, s.UpdateFarmVaccine(ctx, f, u, first.ID, v))
	if g := get(first.ID); !g.Edited || g.FirstAge != first.FirstAge+3 || g.Verified || g.Enabled != first.Enabled {
		t.Errorf("%+v", g)
	}
	must(t, s.SetFarmVaccine(ctx, f, u, first.ID, false))
	if g := get(first.ID); !g.Edited || g.Enabled {
		t.Errorf("switching it off lost the change: %+v", g)
	}
	must(t, s.RemoveFarmVaccine(ctx, f, u, first.ID))
	if g := get(first.ID); g.Edited || g.FirstAge != first.FirstAge || g.Name != first.Name {
		t.Errorf("not put back: %+v", g)
	}
	own, err := s.AddFarmVaccine(ctx, f, u, "custom", catalog.Vaccine{Name: "Duck plague", Disease: "Duck plague", Species: []string{"duck"}, FirstAge: 56})
	must(t, err)
	ov := own.Vaccine
	ov.FirstAge = 60
	must(t, s.UpdateFarmVaccine(ctx, f, u, own.ID, ov))
	if g := get(own.ID); g.FirstAge != 60 || !g.Custom {
		t.Errorf("%+v", g)
	}
	ov.Name = ""
	if s.UpdateFarmVaccine(ctx, f, u, own.ID, ov) == nil {
		t.Error("a vaccine needs a name")
	}
}

func TestMultiCrop(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	p, err := s.CreatePlot(ctx, f, u, Plot{AreaM2: 1000, CropID: "maize", PlantedOn: str("2026-05-01")})
	must(t, err)
	bg, _ := catalog.GetCropInfo("blackgram")
	mix, err := s.CheckCropFor(ctx, f, p.ID, "custom", "Black gram", &bg)
	if err != nil || len(mix) != 1 || mix[0].Level != "good" {
		t.Fatal(mix, err)
	}
	c, err := s.AddPlotCrop(ctx, f, u, p.ID, PlotCrop{CropID: "custom", CropName: "Black gram", CropInfo: &bg, PlantedOn: str("2026-05-05"), AreaM2: 400})
	must(t, err)
	p, _ = s.GetPlot(ctx, f, p.ID)
	if p.ShareM2 != 600 || len(p.Crops) != 1 || p.Crops[0].Status != "growing" || len(PlotMix(p)) != 1 {
		t.Fatalf("%+v", p)
	}
	plans, err := s.PlotCropPlans(ctx, f, p, "")
	if err != nil || plans[0].Plan.Harvest == nil || plans[0].Plan.Harvest.To != addDays("2026-05-05", 77) {
		t.Fatalf("%+v %v", plans, err)
	}
	if _, err := s.AddPlotCrop(ctx, f, u, p.ID, PlotCrop{CropID: "tomato", AreaM2: 700}); err == nil {
		t.Error("the crops can't cover more than the plot")
	}
	// A harvest of the second crop is its own income and ends only its own season.
	l, err := s.AddPlotLog(ctx, f, u, "INR", PlotLog{PlotID: p.ID, Type: "harvest", Data: map[string]any{"qty_kg": 30.0, "price_minor": 3000.0, "plot_crop_id": c.ID, "end_season": true}})
	must(t, err)
	p, _ = s.GetPlot(ctx, f, p.ID)
	if p.Status != "growing" || p.Crops[0].Status != "harvested" || p.ShareM2 != 1000 {
		t.Errorf("%+v", p)
	}
	rep, err := s.Profit(ctx, f, "INR", "2026-01-01", "2026-12-31")
	must(t, err)
	found := false
	for _, r := range rep.Species {
		if r.SpeciesID == "crop:custom:Black gram" && r.Income == 3000 && r.Production["kg"] == 30 {
			found = true
		}
	}
	if !found {
		t.Errorf("the profit report doesn't show the second crop: %+v", rep.Species)
	}
	if s.RemovePlotCrop(ctx, f, u, c.ID) == nil {
		t.Error("a crop with a harvest is kept")
	}
	must(t, s.VoidPlotLog(ctx, f, u, l.ID, "wrong"))
	must(t, s.RemovePlotCrop(ctx, f, u, c.ID))
	// An older app saving the plot without the details must not wipe them.
	teak, _ := catalog.GetCropInfo("teak")
	p.CropID, p.CropName, p.CropInfo = "custom", "Teak", &teak
	p, err = s.UpdatePlot(ctx, f, u, p.ID, p)
	must(t, err)
	p.CropInfo = nil
	if p, err = s.UpdatePlot(ctx, f, u, p.ID, p); err != nil || p.CropInfo == nil || p.CropInfo.Kind != "timber" {
		t.Errorf("%+v %v", p.CropInfo, err)
	}
	_, err = s.Reminders(ctx, f)
	must(t, err)
}
