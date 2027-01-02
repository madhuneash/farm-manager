package shop

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/farm"
)

func TestDeliverAndTrack(t *testing.T) {
	r := newRig(t)
	r.must(r.s.SaveDelivery(r.ctx, r.sh, "u1", []Zone{{Prefixes: "600", Fee: 4000}}, nil))
	l := r.item("Carrots", 50)
	c, cart := r.shopper(), r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 2))
	d := goodDetails
	d.Mode = "delivery"
	d.Address.Name, d.Address.Phone = "Ravi Sample", "91234 56780"
	d.Billing = &Address{Line1: "9 Office Road", City: "Exampleville", Postcode: "12"}
	if _, _, err := r.s.Checkout(r.ctx, r.sh, c, cart, d); err == nil || !strings.Contains(err.Error(), "billing address") {
		t.Fatal("a wrong billing PIN code must be named:", err)
	}
	d.Billing.Postcode = "700001" // nothing is delivered there, and nothing needs to be
	o, _, err := r.s.Checkout(r.ctx, r.sh, c, cart, d)
	r.must(err)
	o = r.pay(o)
	if o.Address.Name != "Ravi Sample" || o.Billing == nil || o.Billing.Line1 != "9 Office Road" {
		t.Fatalf("both addresses stay on the order: %+v %+v", o.Address, o.Billing)
	}
	c, err = r.s.Login(r.ctx, "f1", c.Email, "test-password-1")
	r.must(err)
	if c.Address.Name != "Ravi Sample" || c.Billing == nil || c.Billing.Postcode != "700001" {
		t.Fatalf("both are kept for next time: %+v", c)
	}

	// The farm's own order book says where to find the address, not the address itself: phones copy it. It leads to the website order.
	var note, farmID string
	r.must(r.s.DB.QueryRow(`SELECT notes FROM orders WHERE farm_id='f1' LIMIT 1`).Scan(&note))
	if !strings.Contains(note, "To be delivered") || strings.Contains(note, "Ravi") || strings.Contains(note, "Test Street") {
		t.Fatal(note)
	}
	r.must(r.s.DB.QueryRow(`SELECT farm_order_id FROM shop_order_items WHERE order_id=?`, o.ID).Scan(&farmID))
	same, err := r.s.FarmOrder(r.ctx, "f1", farmID)
	r.must(err)
	if same.ID != o.ID {
		t.Fatal("a line of the order book is the website order it came from")
	}
	if _, err := r.s.FarmOrder(r.ctx, "f2", farmID); err != farm.ErrNotFound {
		t.Fatal("another farm's order:", err)
	}

	page, err := r.s.InvoiceHTML(r.ctx, r.sh, o, "")
	r.must(err)
	for _, v := range []string{"9 Office Road", "Ravi Sample", "1 Test Street"} {
		if !strings.Contains(string(page), v) {
			t.Error("the invoice should show", v)
		}
	}

	// The parcel's label: where it goes and where it comes back to, in any script, and never as markup.
	r.sh.Settings.Address = "5 Farm Lane"
	d2 := *o
	d2.Address.Line2 = "பெரிய தெரு <b>"
	for _, size := range []string{"a4", "4x6"} {
		w := httptest.NewRecorder()
		r.must(r.s.WriteLabel(w, httptest.NewRequest("GET", "/?size="+size, nil), r.sh, &d2))
		page := w.Body.String()
		for _, v := range []string{"Ravi Sample", "1 Test Street", "பெரிய தெரு &lt;b&gt;", "PIN 600001", "5 Farm Lane", o.Number, "PERISHABLE"} {
			if !strings.Contains(page, v) {
				t.Errorf("%s label should show %q", size, v)
			}
		}
		if strings.Contains(page, "9 Office Road") {
			t.Error("the billing address doesn't belong on a parcel")
		}
	}
	d2.Mode = "pickup"
	if r.s.WriteLabel(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil), r.sh, &d2) == nil {
		t.Error("nothing to label when it is collected")
	}

	// Straight from paid to delivered, with how it was sent.
	mails := r.emails(c.Email)
	o, err = r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, Step{Status: "delivered", Courier: "Delhivery", Tracking: "AB 12/3", BillNo: "B-7", Note: "Left with your neighbour"})
	r.must(err)
	if o.Status != "delivered" || o.TrackURL != "https://www.delhivery.com/track-v2/package/AB%2012%2F3" || o.BillNo != "B-7" {
		t.Fatalf("%+v", o)
	}
	r.want("farm order delivered", r.num(`SELECT COUNT(*) FROM orders WHERE farm_id='f1' AND status='open'`), 0)
	r.want("one email for it", r.emails(c.Email), mails+1)
	r.want("with the note and the link", r.mailsSaying("Left with your neighbour", "track-v2/package"), 1)

	// Corrected afterwards; the same again says nothing.
	fix := Shipment{Courier: "Ravi's van", Tracking: "77"}
	for range 2 {
		o, err = r.s.SetShipment(r.ctx, r.sh, "u1", "Asha", o.ID, fix)
		r.must(err)
	}
	if o.TrackURL != "" || o.BillNo != "" || o.Courier != "Ravi's van" {
		t.Fatalf("%+v", o)
	}
	r.want("told once", r.emails(c.Email), mails+2)
	mine, err := r.s.MyOrder(r.ctx, c, o.ID)
	r.must(err)
	if mine.Tracking != "77" {
		t.Fatal("the customer sees the number")
	}
	if _, err := r.s.InvoicePDF(r.ctx, r.sh, o, ""); err != nil {
		t.Fatal(err)
	}
}

func TestStraightToHandoverStillChecks(t *testing.T) {
	r := newRig(t)
	id := r.flock(20)
	hen := int64(50000)
	l, err := r.birds(id, Listing{Title: "Hens", Category: "livestock", PriceMinor: &hen})
	r.must(err)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 1))
	o := r.pay(r.buy(r.shopper(), cart))
	if _, err := r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, Step{Status: "delivered"}); err == nil || !strings.Contains(err.Error(), "health check") {
		t.Fatal("live birds need their check even when steps are skipped:", err)
	}
	if _, err := r.s.SetShipment(r.ctx, r.sh, "u1", "Asha", o.ID, Shipment{Courier: "DTDC"}); err == nil {
		t.Fatal("nothing is sent when it is collected")
	}
	o, err = r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, Step{Status: "delivered", Healthy: true})
	r.must(err)
	if o.CheckedBy != "Asha" || o.Status != "delivered" {
		t.Fatalf("%+v", o)
	}
}
