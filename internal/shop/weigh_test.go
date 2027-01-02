package shop

import (
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

func (r *rig) flock(n int) string {
	r.Helper()
	b, err := r.s.Farms.CreateBatch(r.ctx, "f1", "u1", "INR", farm.NewBatch{Batch: farm.Batch{SpeciesID: "chicken", Purpose: "dual", Stage: "market", StartDate: "2025-11-01", LiveCount: n}})
	r.must(err)
	return b.ID
}

func (r *rig) birds(id string, l Listing) (*Listing, error) {
	return r.s.Create(r.ctx, r.sh, "u1", l, []Source{{Kind: "batch", ID: id, Qty: 1}}, 0)
}

func (r *rig) farmDue() int64 {
	return r.num(`SELECT COALESCE(SUM(amount_minor),0) FROM orders WHERE farm_id='f1'`)
}

func TestSoldByLiveWeight(t *testing.T) {
	r := newRig(t)
	flock, rate := r.flock(50), int64(45000)
	if _, err := r.birds(flock, Listing{Title: "Country chicken", Category: "poultry", PriceMinor: &rate, PerKg: true}); err == nil {
		t.Fatal("a price for a kg needs about what one weighs")
	}
	l, err := r.birds(flock, Listing{Title: "Country chicken", Category: "poultry", PriceMinor: &rate, PerKg: true, UnitG: 1500, Purpose: "meat", Stage: "adult"})
	r.must(err)
	if l.StageName != "Adults" {
		t.Fatal(l.StageName)
	}
	r.want("about, for one", l.Price, 67500)
	r.want("for a kg", l.Rate, 45000)
	breed, set := int64(90000), int64(45000)
	b, err := r.birds(flock, Listing{Title: "Country chicken for breeding", Category: "poultry", PriceMinor: &breed, Purpose: "breeding", DepositMinor: set})
	r.must(err)

	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 3))
	r.want("both share the flock", r.free(b), 47)
	c := r.shopper()
	o := r.pay(r.buy(c, cart))
	r.want("paid about", o.Paid, 202500)
	if !o.ToWeigh || !o.Live {
		t.Fatal("live birds sold by weight are checked and weighed")
	}
	step := func(st Step) error { _, err := r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, st); return err }
	weigh := func(g int64) *Order {
		t.Helper()
		x, err := r.s.Weigh(r.ctx, r.sh, "u1", "Asha", o.ID, []Scale{{o.Items[0].ID, g}})
		r.must(err)
		return x
	}
	r.must(step(Step{Status: "preparing"}))
	r.must(step(Step{Status: "packed", Healthy: true}))
	if err := step(Step{Status: "delivered"}); err == nil || !strings.Contains(err.Error(), "weigh") {
		t.Fatal("it is weighed before it leaves:", err)
	}
	// Heavier: the rest is owed.
	o = weigh(5000)
	r.want("the real price", o.Total, 225000)
	r.want("the rest", o.Owed, 22500)
	r.want("the farm's book agrees", r.farmDue(), 225000)
	// Corrected: it was lighter, so some goes back.
	o = weigh(4000)
	r.want("nothing owed", o.Owed, 0)
	r.want("too much was paid", o.Over, 22500)
	if err := step(Step{Status: "delivered"}); err == nil || !strings.Contains(err.Error(), "refund") {
		t.Fatal("the difference goes back first:", err)
	}
	o, err = r.s.Refund(r.ctx, r.sh, "u1", "Asha", o.ID, 22500, false, "Weighed less")
	r.must(err)
	r.want("even", o.Over+o.Owed, 0)
	r.want("income is what it cost", r.farmIncome(), 180000)
	// Weighed again after the refund: what was given back is owed again.
	o = weigh(4500)
	r.want("owed after the refund", o.Owed, 22500)
	o, err = r.s.TakeBalance(r.ctx, r.sh, "u1", "Asha", o.ID, "Cash")
	r.must(err)
	r.want("settled", o.Owed+o.Over, 0)
	r.want("income", r.farmIncome(), 202500)
	r.must(step(Step{Status: "delivered"}))
	r.want("the flock is smaller", r.num(`SELECT live_count FROM batches WHERE id=?`, flock), 47)
	if _, err := r.s.Weigh(r.ctx, r.sh, "u1", "Asha", o.ID, []Scale{{o.Items[0].ID, 1}}); err == nil {
		t.Fatal("it already left")
	}
	html, err := r.s.InvoiceHTML(r.ctx, r.sh, o, "")
	r.must(err)
	if !strings.Contains(string(html), "4.5 kg weighed") {
		t.Fatal("the invoice shows the weight")
	}
	sales, err := r.s.Sales(r.ctx, "f1", 30)
	r.must(err)
	r.want("sales by the real weight", sales.Top[0].Minor, 202500)
	r.want("the customer was told", r.num(`SELECT COUNT(*) FROM shop_emails WHERE subject LIKE '%weighed'`), 3)
}

func TestTwoWeightsEvenOut(t *testing.T) {
	r := newRig(t)
	rate := int64(40000)
	one, err := r.birds(r.flock(10), Listing{Title: "Hens", Category: "poultry", PriceMinor: &rate, PerKg: true, UnitG: 1000})
	r.must(err)
	two, err := r.birds(r.flock(10), Listing{Title: "Cocks", Category: "poultry", PriceMinor: &rate, PerKg: true, UnitG: 1000})
	r.must(err)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, one.ID, 1))
	r.must(r.s.Add(r.ctx, r.sh, cart, two.ID, 1))
	o := r.pay(r.buy(r.shopper(), cart))
	o, err = r.s.Weigh(r.ctx, r.sh, "u1", "Asha", o.ID, []Scale{{o.Items[0].ID, 800}, {o.Items[1].ID, 1300}})
	r.must(err)
	r.want("owed", o.Owed, 4000)
	o, err = r.s.TakeBalance(r.ctx, r.sh, "u1", "Asha", o.ID, "Cash")
	r.must(err)
	r.want("income is exactly the price", r.farmIncome(), 84000)
	r.want("each line is paid in the farm's book", r.num(`SELECT COUNT(*) FROM orders o WHERE amount_minor<>(SELECT SUM(amount_minor) FROM order_payments p WHERE p.order_id=o.id AND p.voided_at IS NULL)`), 0)
}

func TestWeightRules(t *testing.T) {
	r := newRig(t)
	rate := int64(30000)
	if _, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Beans", Category: "produce", PriceMinor: &rate, PerKg: true, UnitG: 500}, []Source{{Kind: "manual", Unit: "g", Qty: 500}}, 5); err == nil {
		t.Fatal("vegetables already go by their exact weight")
	}
	if _, err := r.birds(r.flock(5), Listing{Title: "Chicks", Category: "poultry", PriceMinor: &rate, Purpose: "meat", Stage: "baby"}); err == nil {
		t.Fatal("chicks are to grow out, not for meat")
	}
	hen, _ := catalog.Get("chicken")
	if a, b, c := stageAt(hen, "broiler", 42), stageAt(hen, "dual", 42), stageAt(hen, "dual", 10); a != "adult" || b != "young" || c != "baby" {
		t.Fatal(a, b, c)
	}
	dog, err := r.s.Farms.CreateAnimal(r.ctx, "f1", "u1", "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "dog", Sex: "male"}})
	r.must(err)
	if _, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Dog", Category: "livestock", PriceMinor: &rate, Purpose: "meat"}, []Source{{Kind: "animal", ID: dog.ID, Qty: 1}}, 0); err == nil {
		t.Fatal("never dogs for meat")
	}
	// Without a price of its own, meat follows the farm's price for a kg; breeding stock doesn't.
	r.exec(`INSERT INTO market_prices(id,farm_id,item,unit,price_minor,currency,price_on,source,created_at) VALUES ('m1','f1','live:chicken','kg',40000,'INR','2026-05-30','own','now')`)
	flock := r.flock(5)
	l, err := r.birds(flock, Listing{Title: "Meat", Category: "poultry", PerKg: true, UnitG: 2000, Purpose: "meat"})
	r.must(err)
	r.want("the farm's price", l.Price, 80000)
	b, err := r.birds(flock, Listing{Title: "Breeders", Category: "poultry", PerKg: true, UnitG: 2000, Purpose: "breeding"})
	r.must(err)
	r.want("no price yet", b.Price, 0)
	list, err := r.s.Candidates(r.ctx, r.sh)
	r.must(err)
	for _, c := range list {
		if c.Source.ID == flock && (c.Stage != "adult" || len(c.Stages) != 3 || len(c.Ways) < 4 || c.Price == nil) {
			t.Fatalf("a flock is first sold by weight: %+v", c)
		}
	}
}

func TestWays(t *testing.T) {
	for _, id := range []string{"chicken", "duck", "quail", "cow", "buffalo", "goat", "sheep", "pig", "rabbit", "horse", "dog", "rohu", "guppy"} {
		sp, _ := catalog.Get(id)
		for _, kind := range []string{"animal", "batch"} {
			meat, breed, baby, young := false, false, false, false
			for _, w := range ways(kind, sp, 400) {
				meat, breed, baby = meat || w.Purpose == "meat", breed || w.Purpose == "breeding", baby || w.Stage == "baby"
				young = young || w.Stage == "young"
				if w.Purpose != "" && w.Stage != "adult" {
					t.Errorf("%s %s: young ones are only to grow out: %+v", id, kind, w)
				}
				if w.Qty < 1 || w.UnitLabel == "" || w.Name == "" || kind == "animal" && w.Qty != 1 {
					t.Errorf("%s %s: %+v", id, kind, w)
				}
			}
			if !breed || (!baby || !young) && !(id == "rohu" && kind == "animal") || meat == (noMeat[id] || id == "guppy") {
				t.Errorf("%s %s: meat %v, breeding %v", id, kind, meat, breed)
			}
		}
	}
	rohu, _ := catalog.Get("rohu")
	if w := ways("batch", rohu, 480)[4]; w.Qty != 2 || !w.PerKg {
		t.Errorf("two fish of 480 g make about a kg: %+v", w)
	}
}

// Breeders are first offered for breeding, and a crop shows the picture it has on the farm's own pages.
func TestCandidatePurposeAndPicture(t *testing.T) {
	r := newRig(t)
	b, err := r.s.Farms.CreateBatch(r.ctx, "f1", "u1", "INR", farm.NewBatch{Batch: farm.Batch{SpeciesID: "chicken", Purpose: "breeder", Stage: "laying", StartDate: "2025-11-01", LiveCount: 6}})
	r.must(err)
	flock := r.flock(5)
	p, err := r.s.Farms.CreatePlot(r.ctx, "f1", "u1", farm.Plot{Name: "East", AreaM2: 100, CropID: "custom", CropName: "Coconut", CropInfo: &catalog.CropInfo{Name: "Coconut", Icon: "🌴", Category: "tree"}})
	r.must(err)
	list, err := r.s.Candidates(r.ctx, r.sh)
	r.must(err)
	seen := 0
	for _, c := range list {
		switch c.Source.ID {
		case b.ID:
			seen++
			if c.Purpose != "breeding" {
				t.Errorf("breeders are for breeding: %q", c.Purpose)
			}
		case flock:
			seen++
			if c.Purpose != "" {
				t.Errorf("others aren't: %q", c.Purpose)
			}
		case p.ID:
			seen++
			if c.Icon != "🌴" {
				t.Errorf("the crop's picture: %q", c.Icon)
			}
		}
	}
	if seen != 3 {
		t.Fatalf("found %d of 3", seen)
	}
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Coconuts", Category: "produce", UnitLabel: "1 kg"}, []Source{{Kind: "crop", ID: p.ID, Qty: 1000}}, 0)
	r.must(err)
	if l.Icon != "🌴" {
		t.Errorf("the product's picture: %q", l.Icon)
	}
}
