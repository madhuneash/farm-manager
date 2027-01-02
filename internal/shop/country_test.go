package shop

import (
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// A British farm's papers carry no Indian codes, its amounts line up, and its eggs keep for the 28 days its rules give.
func TestPapersAndEggsFollowTheCountry(t *testing.T) {
	if d := UsualShelfIn("GB", "eggs", "", "Eggs", "eggs").Days; d != 28 {
		t.Fatal("British eggs keep", d)
	}
	if d := UsualShelfIn("IN", "eggs", "", "Eggs", "eggs").Days; d != 12 {
		t.Fatal("Indian eggs keep", d)
	}
	for n, want := range map[int64]string{9500: "£95.00", 250: "£2.50", 0: "£0.00", 120000: "£1,200.00"} {
		if got := paperMoney(n, "GBP"); got != want {
			t.Fatal(n, got)
		}
	}
	gb, in := Shop{Country: "GB"}, Shop{Country: "IN"}
	if codeFor(gb, "0407") != "" || codeFor(in, "0407") != "0407" {
		t.Fatal("tax codes")
	}
	if (invoice{Shop: gb}).TaxName() != "VAT number" || !strings.Contains((invoice{Shop: in}).TaxName(), "GSTIN") {
		t.Fatal("tax name")
	}
}

// What would be past its best before the next delivery day is left out, and the farmer is told how much.
func TestTellsWhatIsLeftOutBeforeDelivery(t *testing.T) {
	r := newRig(t) // Monday 1 June
	hen, err := r.s.Farms.CreateAnimal(r.ctx, "f1", "u1", "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "chicken", Sex: "female"}})
	r.must(err)
	for day, n := range map[string]int{"2026-05-22": 12, "2026-06-01": 24} {
		_, err := r.s.Farms.RecordEvent(r.ctx, "f1", "u1", "INR", farm.Event{SubjectType: "animal", SubjectID: hen.ID, Type: "production", Date: day, Data: map[string]any{"product": "eggs", "qty": n}})
		r.must(err)
	}
	price := int64(6000)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Eggs", Category: "eggs", UnitLabel: "6 eggs", PriceMinor: &price}, []Source{{Kind: "eggs", ID: "chicken", Qty: 6}}, 0)
	r.must(err)
	if l.Stock != 6 || l.Late != 0 {
		t.Fatal("before any delivery day:", l.Stock, l.Late)
	}
	r.exec(`INSERT INTO shop_slots(id,farm_id,mode,weekday,from_t,to_t,capacity) VALUES ('s1','f1','delivery',5,'07:00','09:00',20)`)
	l, err = r.s.Listing(r.ctx, r.sh, l.ID)
	r.must(err)
	if l.Stock != 4 || l.Late != 2 {
		t.Fatal("with Friday deliveries:", l.Stock, l.Late)
	}
}
