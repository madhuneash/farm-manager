package shop

import (
	"errors"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// The farmer chooses how many eggs to sell, never more than were logged; they leave the website when they expire,
// and come back when fresh ones are logged.
func TestSellNoMoreThanLoggedAndNothingExpired(t *testing.T) {
	r := newRig(t)
	f := r.s.Farms
	hen, err := f.CreateAnimal(r.ctx, "f1", "u1", "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "chicken", Sex: "female"}})
	r.must(err)
	lay := func(day string, n int) {
		_, err := f.RecordEvent(r.ctx, "f1", "u1", "INR", farm.Event{SubjectType: "animal", SubjectID: hen.ID, Type: "production", Date: day, Data: map[string]any{"product": "eggs", "qty": n}})
		r.must(err)
	}
	lay("2026-05-01", 50) // long past
	lay("2026-05-28", 20) // logged before publishing, still fresh
	lay("2026-06-01", 25)

	list, err := r.s.Candidates(r.ctx, r.sh)
	r.must(err)
	found := false
	for _, c := range list {
		if c.Source.Kind == "eggs" {
			found = true
			r.want("eggs offered in the form", c.OnFarm, 45)
			r.want("their usual days", int64(c.Usual.Days), 12)
		}
	}
	if !found {
		t.Fatal("eggs aren't offered")
	}

	price, n := int64(6000), int64(8)
	src := Source{Kind: "eggs", ID: "chicken", Qty: 6, Sell: &n}
	l := Listing{Title: "Country eggs", Category: "eggs", UnitLabel: "6 eggs", PriceMinor: &price}
	_, err = r.s.Create(r.ctx, r.sh, "u1", l, []Source{src}, 0)
	var much OverLogged
	if !errors.As(err, &much) || much.Most != 7 || !errors.Is(err, farm.ErrInvalid) {
		t.Fatal("8 boxes from 45 eggs:", err)
	}
	r.want("nothing was published", r.num(`SELECT COUNT(*) FROM shop_listings`), 0)
	n = 5
	e, err := r.s.Create(r.ctx, r.sh, "u1", l, []Source{src}, 0)
	r.must(err)
	r.want("five boxes chosen", e.Available, 5)
	r.want("could sell", e.OnFarm, 7)

	lay("2026-06-01", 30)
	r.want("more eggs don't raise what was chosen", r.free(e), 5)
	ten, all := int64(13), (*int64)(nil)
	if err := r.s.SetStock(r.ctx, "f1", "u1", e.ID, &ten, ""); !errors.As(err, &much) || much.Most != 12 {
		t.Fatal("13 boxes from 75 eggs:", err)
	}
	r.must(r.s.SetStock(r.ctx, "f1", "u1", e.ID, all, ""))
	r.want("all that is logged", r.free(e), 12)
	r.must(r.s.TakeOut(r.ctx, "f1", "u1", e.ID, 15, "used at home", false))
	r.want("less what was eaten", r.free(e), 10)
	if err := r.s.TakeOut(r.ctx, "f1", "u1", e.ID, 61, "", false); !errors.As(err, &much) {
		t.Fatal("took out more than there is:", err)
	}

	// The 20 of 28 May are good until 9 June (15 of them were eaten); the others until 13 June.
	r.pass(8 * 24 * time.Hour)
	got, err := r.s.Listing(r.ctx, r.sh, e.ID)
	r.must(err)
	if got.UseBy != "2026-06-09" || !got.OnShow {
		t.Fatal(got.UseBy, got.OnShow)
	}
	r.must(r.s.look(r.ctx, r.sh))
	r.want("warned before", r.num(`SELECT COUNT(*) FROM shop_alerts WHERE key LIKE 'soon-%' AND resolved_ms IS NULL`), 1)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, e.ID, 1))
	r.pass(5 * 24 * time.Hour)
	got, err = r.s.Listing(r.ctx, r.sh, e.ID)
	r.must(err)
	if !got.Expired || got.OnShow || got.Available != 0 {
		t.Fatal("expired eggs are still in the shop:", got.Expired, got.OnShow, got.Available)
	}
	if err := r.s.Add(r.ctx, r.sh, cart, e.ID, 1); err == nil {
		t.Fatal("expired eggs were put in a cart")
	}
	if c := r.view(cart); !c.Items[0].Gone {
		t.Fatal("the cart still offers them")
	}
	r.must(r.s.look(r.ctx, r.sh))
	r.want("told", r.num(`SELECT COUNT(*) FROM shop_alerts WHERE key LIKE 'expired-%' AND resolved_ms IS NULL`), 1)
	r.must(r.s.TakeOut(r.ctx, "f1", "u1", e.ID, 0, "thrown away", true))
	r.must(r.s.look(r.ctx, r.sh))
	r.want("cleared away, and the books still agree", r.num(`SELECT COUNT(*) FROM shop_alerts WHERE resolved_ms IS NULL`), 0)
	lay("2026-06-14", 12)
	got, err = r.s.Listing(r.ctx, r.sh, e.ID)
	r.must(err)
	if got.Available != 2 || !got.OnShow {
		t.Fatal("fresh eggs didn't bring it back:", got.Available, got.OnShow, got.Why)
	}

	// Kept in a fridge they last longer.
	r.must(r.s.SetShelf(r.ctx, "f1", "u1", e.ID, 21))
	if err := r.s.SetShelf(r.ctx, "f1", "u1", e.ID, 0); err == nil {
		t.Fatal("eggs can't keep for ever")
	}
}

// What is counted by hand expires from the day it was made.
func TestHandMadeExpires(t *testing.T) {
	r := newRig(t)
	price, three := int64(12000), int64(3)
	p, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Fresh paneer", Category: "dairy", UnitLabel: "200 g", PriceMinor: &price}, []Source{{Kind: "manual", Unit: "g", Qty: 200}}, 2)
	r.must(err)
	r.want("keeps a week", int64(p.Parts[0].Shelf), 7)
	if err := r.s.SetStock(r.ctx, "f1", "u1", p.ID, &three, "", "2026-05-20"); err == nil {
		t.Fatal("paneer made 12 days ago went on sale")
	}
	r.must(r.s.SetStock(r.ctx, "f1", "u1", p.ID, &three, "", "2026-05-30"))
	r.want("one more, made earlier", r.free(p), 3)
	r.pass(6 * 24 * time.Hour)
	r.want("the earlier one is too old", r.free(p), 2)
	r.pass(2 * 24 * time.Hour)
	r.want("all too old", r.free(p), 0)

	soap := r.item("Clay pot", 4)
	r.pass(900 * 24 * time.Hour)
	_ = soap
	ahead, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Tomato", Category: "produce", UnitLabel: "1 kg", PriceMinor: &price, PreorderOn: addDays(f1Today(r), 40)}, []Source{{Kind: "manual", Unit: "g", Qty: 1000}}, 9)
	r.must(err)
	r.pass(20 * 24 * time.Hour)
	r.want("a pre-order doesn't expire before it is picked", r.free(ahead), 9)
}

func f1Today(r *rig) string { return r.s.Farms.Today("") }
