package shop

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
)

type fakeMail struct {
	sent []Message
	fail bool
}

func (f *fakeMail) Send(_ context.Context, m Message) error {
	if f.fail {
		return errors.New("mail server is down")
	}
	f.sent = append(f.sent, m)
	return nil
}

func TestAgentFollowsAnOrder(t *testing.T) {
	r := newRig(t)
	mail := &fakeMail{}
	r.s.Mail = mail
	tick := func() { t.Helper(); r.must(r.s.Tick(r.ctx)) }
	alerts := func() int64 { a, err := r.s.Alerts(r.ctx, "f1"); r.must(err); return int64(len(a)) }

	l := r.item("Carrots", 5)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 2))
	o := r.pay(r.buy(r.shopper(), cart))
	tick()
	if len(mail.sent) != 1 || !bytes.HasPrefix(mail.sent[0].File, []byte("%PDF")) || mail.sent[0].FileName != "INV-2026-0001.pdf" {
		t.Fatalf("the invoice should be attached: %d emails", len(mail.sent))
	}
	tick()
	r.want("sent once", int64(len(mail.sent)), 1)
	r.want("nothing wrong yet", alerts(), 0)
	r.pass(25 * time.Hour)
	tick()
	r.want("stuck", alerts(), 1)
	rem, err := r.s.Farms.Reminders(r.ctx, "f1")
	r.must(err)
	found := false
	for _, x := range rem {
		found = found || x.Kind == "shop" && x.SubjectID == o.ID
	}
	if !found {
		t.Fatal("the alert should be among the farm's reminders")
	}
	for _, st := range []string{"preparing", "packed", "delivered"} {
		_, err := r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, Step{Status: st})
		r.must(err)
	}
	tick()
	r.want("put right", alerts(), 0)
	n := len(mail.sent)
	r.pass(49 * time.Hour)
	tick()
	tick()
	r.want("one follow-up", int64(len(mail.sent)-n), 1)
}

func TestMailRetries(t *testing.T) {
	r := newRig(t)
	mail := &fakeMail{fail: true}
	r.s.Mail = mail
	r.shopper()
	r.must(r.s.AskReset(r.ctx, r.sh, "meena@example.com"))
	r.must(r.s.Tick(r.ctx))
	r.must(r.s.Tick(r.ctx))
	r.want("waits before trying again", r.num(`SELECT tries FROM shop_emails`), 1)
	mail.fail = false
	r.pass(2 * time.Minute)
	r.must(r.s.Tick(r.ctx))
	r.want("then sent", int64(len(mail.sent)), 1)
	_, mails, err := r.s.AgentLog(r.ctx, "f1")
	r.must(err)
	if strings.Contains(mails[0].Body, "/reset?t=") {
		t.Fatal("staff must not see a customer's password link")
	}
}

func TestStockThatDoesNotAddUp(t *testing.T) {
	r := newRig(t)
	cow, err := r.s.Farms.CreateAnimal(r.ctx, "f1", "u1", "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female"}})
	r.must(err)
	price := int64(100)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Cow", Category: "livestock", PriceMinor: &price}, []Source{{Kind: "animal", ID: cow.ID, Qty: 1}}, 0)
	r.must(err)
	r.must(r.s.Add(r.ctx, r.sh, r.cart(), l.ID, 1))
	_, err = r.s.Farms.RecordEvent(r.ctx, "f1", "u1", "INR", farm.Event{SubjectType: "animal", SubjectID: cow.ID, Type: "sale", Data: map[string]any{}})
	r.must(err)
	r.must(r.s.Tick(r.ctx))
	a, err := r.s.Alerts(r.ctx, "f1")
	r.must(err)
	if len(a) != 1 || !strings.Contains(a[0].Title, "carts") {
		t.Fatalf("%+v", a)
	}
}

func TestInvoice(t *testing.T) {
	r := newRig(t)
	r.sh.Settings.TaxNumber = "33ABCDE1234F1Z5"
	price := int64(11800)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Tomatoes 🍅", Category: "produce", PriceMinor: &price, TaxBP: 1800, HSN: "0702"}, []Source{{Kind: "manual", Unit: "piece", Qty: 1}}, 5)
	r.must(err)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 1))
	o := r.pay(r.buy(r.shopper(), cart))
	html, err := r.s.InvoiceHTML(r.ctx, r.sh, o, "")
	r.must(err)
	for _, want := range []string{"INV-2026-0001", "Meena Test", "600001", "CGST 9%", "SGST 9%", farm.FormatMoney(900, "INR"), "/trace/" + o.TraceCode, "HSN 0702"} {
		if !strings.Contains(string(html), want) {
			t.Error("missing", want)
		}
	}
	pdf, err := r.s.InvoicePDF(r.ctx, r.sh, o, "")
	r.must(err)
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatal("not a PDF")
	}
	if dir := os.Getenv("SHOP_TEST_OUT"); dir != "" {
		r.must(os.WriteFile(dir+"/invoice.pdf", pdf, 0o600))
	}
}
