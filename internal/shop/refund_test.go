package shop

import (
	"strings"
	"testing"
)

func (r *rig) took(l *Listing, qty int64) (*Order, Customer) {
	r.Helper()
	cart, c := r.cart(), r.shopper()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, qty))
	return r.pay(r.buy(c, cart)), c
}

// stillDue is what the farm's own book says customers owe.
func (r *rig) stillDue() int64 {
	return r.num(`SELECT COALESCE(SUM(MAX(0,o.amount_minor-COALESCE((SELECT SUM(amount_minor) FROM order_payments p WHERE p.order_id=o.id AND p.voided_at IS NULL),0))),0) FROM orders o WHERE status<>'cancelled'`)
}

func TestRefundByItem(t *testing.T) {
	r := newRig(t)
	l := r.item("Carrots", 10)
	o, _ := r.took(l, 4)
	id := o.Items[0].ID
	o, err := r.s.Return(r.ctx, r.sh, "u1", "Asha", o.ID, Refunding{Lines: []Return{{ID: id, Qty: 1}}, Reason: "one was broken"})
	r.must(err)
	r.want("one is refunded", o.Refunded, 5000)
	r.want("the broken one is not for sale again", r.free(l), 6)
	r.want("nobody owes for it", o.Owed, 0)
	r.want("nor in the farm's book", r.stillDue(), 0)
	r.want("income", r.farmIncome(), 15000)
	if len(o.Credits) != 1 || o.Credits[0].Number != "CN-2026-0001" || o.Credits[0].Amount != 5000 {
		t.Fatalf("%+v", o.Credits)
	}
	o, err = r.s.Return(r.ctx, r.sh, "u1", "Asha", o.ID, Refunding{Lines: []Return{{ID: id, Qty: 1, Restock: true}}, Reason: "not wanted"})
	r.must(err)
	r.want("a good one goes back", r.free(l), 7)
	if _, err := r.s.Return(r.ctx, r.sh, "u1", "Asha", o.ID, Refunding{Lines: []Return{{ID: id, Qty: 3}}, Reason: "too many"}); err == nil {
		t.Fatal("more came back than were sold")
	}
	if o.Status != "paid" {
		t.Fatal("the order goes on:", o.Status)
	}
	o, err = r.s.Return(r.ctx, r.sh, "u1", "Asha", o.ID, Refunding{Lines: []Return{{ID: id, Qty: 2, Restock: true}}, Reason: "the rest"})
	r.must(err)
	if o.Status != "refunded" || o.Refunded != o.Paid {
		t.Fatalf("%s %d of %d", o.Status, o.Refunded, o.Paid)
	}
	r.want("only the broken one is gone", r.free(l), 9)
	r.want("no income left", r.farmIncome(), 0)
}

func TestCustomerCancels(t *testing.T) {
	r := newRig(t)
	l := r.item("Carrots", 5)
	o, c := r.took(l, 2)
	if !o.CanCancel {
		t.Fatal("a new order can be cancelled")
	}
	other, err := r.s.Register(r.ctx, "f1", "ravi@example.com", "Ravi Test", "test-password-2")
	r.must(err)
	if _, err := r.s.Cancel(r.ctx, r.sh, other, o.ID); err == nil {
		t.Fatal("somebody else cancelled it")
	}
	o, err = r.s.Cancel(r.ctx, r.sh, c, o.ID)
	r.must(err)
	if o.Status != "refunded" || o.Refunded != 10000 {
		t.Fatalf("%+v", o)
	}
	r.want("stock is back", r.free(l), 5)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 1))
	o = r.pay(r.buy(c, cart))
	_, err = r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, Step{Status: "preparing"})
	r.must(err)
	if _, err := r.s.Cancel(r.ctx, r.sh, c, o.ID); err == nil {
		t.Fatal("the farm had started on it")
	}
}

func TestTestOrdersAreNotIncome(t *testing.T) {
	r := newRig(t)
	r.s.Pay = Sandbox{}
	o, _ := r.took(r.item("Carrots", 5), 2)
	r.want("no money came in", r.farmIncome(), 0)
	r.want("the order still shows as paid", r.stillDue(), 0)
	_, err := r.s.Refund(r.ctx, r.sh, "u1", "Asha", o.ID, 3000, false, "test")
	r.must(err)
	r.want("nor when part is refunded", r.farmIncome(), 0)
}

func TestTaxPapers(t *testing.T) {
	r := newRig(t)
	l := r.item("Ghee", 9)
	r.exec(`UPDATE shop_listings SET tax_bp=500, hsn='0405' WHERE id=?`, l.ID)
	o, _ := r.took(l, 2)
	page := func(o *Order, credit string) string {
		t.Helper()
		raw, err := r.s.InvoiceHTML(r.ctx, r.sh, o, credit)
		r.must(err)
		_, err = r.s.InvoicePDF(r.ctx, r.sh, o, credit)
		r.must(err)
		return string(raw)
	}
	has := func(what, text string, words ...string) {
		t.Helper()
		for _, w := range words {
			if !strings.Contains(text, w) {
				t.Errorf("%s lacks %q", what, w)
			}
		}
	}
	if p := page(o, ""); strings.Contains(p, "GST") && !strings.Contains(p, "GSTIN") || strings.Contains(p, "Tax invoice") {
		t.Error("a farm with no GST number can't charge it")
	}
	r.sh.Settings.TaxNumber = "33ABCDE1234F1Z5"
	has("the invoice", page(o, ""), "Tax invoice", "HSN 0405", "Taxable value", "CGST 2.5%", "SGST 2.5%", "Tamil Nadu (33)", "reverse charge")
	o.Mode, o.Address.Region = "delivery", "Kerala"
	has("the invoice to another state", page(o, ""), "IGST 5%", "Kerala (32)")
	o, err := r.s.Return(r.ctx, r.sh, "u1", "Asha", o.ID, Refunding{Lines: []Return{{ID: o.Items[0].ID, Qty: 1}}, Reason: "one was broken"})
	r.must(err)
	has("the credit note", page(o, o.Credits[0].Number), "Credit note", "CN-2026-0001", "For invoice INV-2026-0001", "CGST 2.5%", "one was broken")
	if got := usualHSN("produce", "Coconut oil", ""); got != "1513" {
		t.Error(got)
	}
}

func TestSoldAnimalIsNotOutOfStock(t *testing.T) {
	r := newRig(t)
	id := r.goat()
	l := r.sellGoat(id, "")
	r.took(l, 1)
	l, err := r.s.listing(r.ctx, r.s.DB, "f1", l.ID)
	r.must(err)
	if !l.Sold || l.Gone {
		t.Fatalf("waiting to be handed over: %+v", l)
	}
	r.exec(`UPDATE animals SET status='sold' WHERE id=?`, id)
	l, err = r.s.listing(r.ctx, r.s.DB, "f1", l.ID)
	r.must(err)
	if !l.Gone {
		t.Fatal("it left the farm")
	}
}
