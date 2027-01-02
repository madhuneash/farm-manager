package shop

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
)

func (r *rig) goat() string {
	r.Helper()
	dob := "2025-04-01"
	a, err := r.s.Farms.CreateAnimal(r.ctx, "f1", "u1", "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "goat", Sex: "male", Breed: "Boer", DOB: &dob}})
	r.must(err)
	return a.ID
}

func (r *rig) happens(kind, id, typ string, data map[string]any) {
	r.Helper()
	_, err := r.s.Farms.RecordEvent(r.ctx, "f1", "u1", "INR", farm.Event{SubjectType: kind, SubjectID: id, Type: typ, Date: r.s.Farms.Today("f1"), Data: data})
	r.must(err)
}

func (r *rig) sellGoat(id, purpose string) *Listing {
	r.Helper()
	price := int64(1200000)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Goat", Category: "livestock", PriceMinor: &price, Purpose: purpose, Stage: "adult"}, []Source{{Kind: "animal", ID: id, Qty: 1}}, 0)
	r.must(err)
	return l
}

func TestNoMeatWhileMedicineIsInIt(t *testing.T) {
	r := newRig(t)
	id := r.goat()
	meat := r.sellGoat(id, "meat")
	r.want("for sale", r.free(meat), 1)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, meat.ID, 1))
	o := r.pay(r.buy(r.shopper(), cart))
	r.happens("animal", id, "treatment", map[string]any{"product_name": "Oxytetracycline"})
	got, err := r.s.Listing(r.ctx, r.sh, meat.ID)
	r.must(err)
	if got.Available != 0 || !strings.Contains(got.Why, "29 Jun 2026") {
		t.Fatalf("%d %q", got.Available, got.Why)
	}
	deliver := func() error {
		_, err := r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, Step{Status: "delivered", Healthy: true})
		return err
	}
	if err := deliver(); err == nil || !strings.Contains(err.Error(), "must not be eaten") {
		t.Fatal("sold, but not fit to eat yet:", err)
	}
	r.must(r.s.Tick(r.ctx))
	alerts, err := r.s.Alerts(r.ctx, "f1")
	r.must(err)
	if len(alerts) != 1 || !strings.Contains(alerts[0].Title, "can't be handed over") {
		t.Fatalf("%+v", alerts)
	}
	r.pass(29 * 24 * time.Hour)
	r.must(deliver())
}

func TestPaidAnimalThatDied(t *testing.T) {
	r := newRig(t)
	id := r.goat()
	l := r.sellGoat(id, "")
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 1))
	o := r.pay(r.buy(r.shopper(), cart))
	r.happens("animal", id, "death", map[string]any{"cause": "bloat"})
	if _, err := r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, Step{Status: "delivered", Healthy: true}); err == nil || !strings.Contains(err.Error(), "refund the order") {
		t.Fatal(err)
	}
	r.must(r.s.Tick(r.ctx))
	alerts, err := r.s.Alerts(r.ctx, "f1")
	r.must(err)
	found := false
	for _, a := range alerts {
		found = found || a.OrderID == o.ID && a.Level == "alert"
	}
	if !found {
		t.Fatalf("the farmer is told at once: %+v", alerts)
	}
	if _, err := r.s.Refund(r.ctx, r.sh, "u1", "Asha", o.ID, o.Paid, true, "It died"); err != nil {
		t.Fatal(err)
	}
	r.must(r.s.Tick(r.ctx))
	alerts, err = r.s.Alerts(r.ctx, "f1")
	r.must(err)
	for _, a := range alerts {
		if strings.HasPrefix(a.Key, "unfit-") {
			t.Fatal("settled:", a)
		}
	}
}

func TestMilkIsFreshOnTheDay(t *testing.T) {
	r := newRig(t)
	dob := "2022-01-01"
	cow, err := r.s.Farms.CreateAnimal(r.ctx, "f1", "u1", "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female", Breed: "Gir", DOB: &dob}})
	r.must(err)
	r.happens("animal", cow.ID, "production", map[string]any{"product": "milk", "qty": 10.0, "unit": "litre"})
	price := int64(6000)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Cow milk", Category: "dairy", PriceMinor: &price, UnitLabel: "1 litre"}, []Source{{Kind: "milk", ID: "cow", Qty: 1000}}, 0)
	r.must(err)
	r.want("fresh tomorrow", r.free(l), 10)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 2))
	c, err := r.s.Cart(r.ctx, r.sh, cart)
	r.must(err)
	r.must(r.s.freshFor(r.ctx, r.s.DB, "f1", cart, c.Items, "2026-06-03"))
	if err := r.s.freshFor(r.ctx, r.s.DB, "f1", cart, c.Items, "2026-06-04"); err == nil || !strings.Contains(err.Error(), "best before 3 Jun 2026") {
		t.Fatal(err)
	}
	// Sold to the dairy: no longer on the website.
	_, err = r.s.Farms.AddMoney(r.ctx, "f1", "u1", "INR", farm.MoneyEntry{Kind: "income", Category: "milk", AmountMinor: 30000, Date: "2026-06-01", LinkType: "species", LinkID: "cow", StockQty: 7})
	r.must(err)
	r.want("the dairy has seven, a cart two", r.free(l), 1)
}

func TestImpossibleWeight(t *testing.T) {
	r := newRig(t)
	rate := int64(45000)
	l, err := r.birds(r.flock(50), Listing{Title: "Country chicken", Category: "poultry", PriceMinor: &rate, PerKg: true, UnitG: 1500, Purpose: "meat", Stage: "adult"})
	r.must(err)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 1))
	o := r.pay(r.buy(r.shopper(), cart))
	weigh := func(g int64, sure ...string) error {
		_, err := r.s.Weigh(farm.WithQuestions(r.ctx, sure), r.sh, "u1", "Asha", o.ID, []Scale{{o.Items[0].ID, g}})
		return err
	}
	if err := weigh(2000000); err == nil || !errors.Is(err, farm.ErrInvalid) {
		t.Fatal("2,000 kg isn't a chicken:", err)
	}
	var u *farm.Unsure
	if err := weigh(3000); !errors.As(err, &u) {
		t.Fatal("twice the weight is asked about:", err)
	}
	r.must(weigh(3000, "*"))
	r.must(weigh(1700))
}

// A hundred nuts that weigh 550 g each are a hundred nuts on the shelf, though the listing takes 600 g for one.
func TestPiecesPickedArePiecesForSale(t *testing.T) {
	r := newRig(t)
	p, err := r.s.Farms.CreatePlot(r.ctx, "f1", "u1", farm.Plot{Name: "Palms", AreaM2: 400, CropName: "Coconut", CropID: "custom", Status: "growing"})
	r.must(err)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Coconuts", Category: "produce", UnitLabel: "nut"}, []Source{{Kind: "crop", ID: p.ID, Qty: 600}}, 0)
	r.must(err)
	_, err = r.s.Farms.AddPlotLog(r.ctx, "f1", "u1", "INR", farm.PlotLog{PlotID: p.ID, Type: "harvest", Date: r.s.Farms.Today("f1"), Data: map[string]any{"qty": 100.0, "unit": "nuts", "unit_g": 550.0}})
	r.must(err)
	got, err := r.s.Listing(r.ctx, r.sh, l.ID)
	r.must(err)
	if got.Available != 100 {
		t.Errorf("%d for sale, want 100", got.Available)
	}
}
