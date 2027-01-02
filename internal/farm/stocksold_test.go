package farm

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestTypedMedicineHasAWait(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	a, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "goat", Sex: "male", Breed: "Boer"}})
	if err != nil {
		t.Fatal(err)
	}
	give := func(data map[string]any) EventResult {
		t.Helper()
		r, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: a.ID, Type: "treatment", Date: "2026-06-01", Data: data})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	until := func(what string) string {
		t.Helper()
		d, err := WaitUntil(ctx, s.DB, f, "animal", a.ID, what, "2026-06-01")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	give(map[string]any{"product_name": "Vitamin B complex"})
	if d := until("meat"); d != "" {
		t.Fatal("a vitamin leaves nothing behind:", d)
	}
	give(map[string]any{"product_name": "Vitamin with oxytetracycline", "wait_meat": 3.0})
	if d := until("meat"); d != "2026-06-04" {
		t.Fatal("the label's own days count:", d)
	}
	r := give(map[string]any{"product_name": "Oxytetracycline injection"})
	if d := until("meat"); d != "2026-06-29" {
		t.Fatal("the legal minimum is 28 days:", d)
	}
	if d := until("milk"); d != "2026-06-08" {
		t.Fatal("and 7 for milk:", d)
	}
	if len(r.Warnings) == 0 || !strings.Contains(r.Warnings[0], "label") {
		t.Fatal("the farmer is told it is a minimum:", r.Warnings)
	}
}

func TestSalesComeOutOfStock(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", Purpose: "layer", Stage: "laying", StartDate: "2025-11-01", LiveCount: 60}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "batch", SubjectID: b.ID, Type: "production", Date: "2026-06-01", Data: map[string]any{"product": "eggs", "qty": 50.0, "unit": "eggs"}}); err != nil {
		t.Fatal(err)
	}
	left := func() float64 {
		t.Helper()
		l, err := s.StockLeft(ctx, s.DB, f, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(l) != 1 || l[0].Key != "eggs:chicken" {
			t.Fatalf("%+v", l)
		}
		return l[0].Left
	}
	asked := WithQuestions(ctx, nil)
	var unsure *Unsure
	// The order book: a tray is 30, and there isn't a second one.
	o, err := s.SaveOrder(asked, f, u, Order{Customer: "Tea shop", Item: "Eggs", Category: "eggs", Qty: 1, Unit: "tray", DueOn: "2026-06-02"})
	if err != nil || o.StockKey != "eggs:chicken" || o.Qty != 30 {
		t.Fatalf("%+v %v", o, err)
	}
	if left() != 50 {
		t.Fatal("it is still here until it is delivered")
	}
	if _, err := s.SetOrderStatus(asked, f, u, o.ID, "delivered", "2026-06-01"); err != nil {
		t.Fatal(err)
	}
	if left() != 20 {
		t.Fatal(left())
	}
	two, err := s.SaveOrder(asked, f, u, Order{Customer: "Hotel", Item: "Eggs", Category: "eggs", Qty: 1, Unit: "tray", DueOn: "2026-06-02"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetOrderStatus(asked, f, u, two.ID, "delivered", ""); !errors.As(err, &unsure) {
		t.Fatal("more than there is must be asked about:", err)
	}
	// Money received for eggs.
	sale := MoneyEntry{Kind: "income", Category: "eggs", AmountMinor: 9000, Date: "2026-06-01", LinkType: "farm"}
	if _, err := s.AddMoney(asked, f, u, "INR", sale); !errors.As(err, &unsure) {
		t.Fatal("no amount is asked about:", err)
	}
	sale.StockQty = 12
	m, err := s.AddMoney(asked, f, u, "INR", sale)
	if err != nil {
		t.Fatal(err)
	}
	if left() != 8 {
		t.Fatal(left())
	}
	sale.StockQty = 9
	if _, err := s.AddMoney(asked, f, u, "INR", sale); !errors.As(err, &unsure) {
		t.Fatal(err)
	}
	if err := s.VoidMoney(ctx, f, u, m.ID, "mistake"); err != nil {
		t.Fatal(err)
	}
	if left() != 20 {
		t.Fatal("taking the sale back puts them back:", left())
	}
	if _, err := s.SetOrderStatus(asked, f, u, o.ID, "open", ""); err != nil {
		t.Fatal(err)
	}
	if left() != 50 {
		t.Fatal(left())
	}
}
