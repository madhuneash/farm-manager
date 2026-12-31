package shop

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func (r *rig) delivery() *Order {
	r.Helper()
	l := r.item("Carrots", 50)
	o := r.pay(r.buy(r.shopper(), func() string { c := r.cart(); r.must(r.s.Add(r.ctx, r.sh, c, l.ID, 2)); return c }()))
	r.exec(`UPDATE shop_orders SET mode='delivery' WHERE id=?`, o.ID)
	return o
}

func TestSendWithinFiveDays(t *testing.T) {
	r := newRig(t)
	r.s.Mail = &fakeMail{}
	o := r.delivery()
	at := func(what, key, level string) {
		t.Helper()
		r.must(r.s.Tick(r.ctx))
		a, err := r.s.Alerts(r.ctx, "f1")
		r.must(err)
		got := ""
		for _, x := range a { // the carrots go off meanwhile, which is another matter
			if x.OrderID == o.ID {
				got += strings.TrimSuffix(x.Key, o.ID) + x.Level
			}
		}
		if got != key+level {
			t.Fatalf("%s: %q, want %q", what, got, key+level)
		}
	}
	at("just ordered", "", "")
	r.pass(49 * time.Hour)
	at("the grace is over", "send-", "alert")
	list, err := r.s.ToSendOut(r.ctx, "f1")
	r.must(err)
	if len(list) != 1 || list[0].Priority != "high" || list[0].DaysLeft != 2 || list[0].Number != o.Number {
		t.Fatalf("%+v", list)
	}
	r.pass(48 * time.Hour)
	at("the last day", "sendlast-", "alert")
	r.pass(24 * time.Hour)
	at("late", "sendlate-", "alert")
	for _, st := range []string{"preparing", "packed", "out_for_delivery"} {
		_, err := r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, Step{Status: st})
		r.must(err)
	}
	at("on its way", "", "")
}

func TestSendByTheChosenDay(t *testing.T) {
	now := time.Now()
	o := &Order{Mode: "delivery", Status: "paid", CreatedMS: now.Add(-60 * time.Hour).UnixMilli(), SlotOn: now.AddDate(0, 0, 3).Format("2006-01-02")}
	if _, ok := sendAlert(o, now.UnixMilli()); ok {
		t.Fatal("the customer chose a later day")
	}
	o.SlotOn = now.Format("2006-01-02")
	if a, ok := sendAlert(o, now.UnixMilli()); !ok || !strings.HasPrefix(a.Key, "sendlast-") {
		t.Fatal("today is the day", a)
	}
	o.SlotOn, o.Items = "", []OrderItem{{PreorderOn: now.AddDate(0, 0, 9).Format("2006-01-02")}}
	if _, ok := sendAlert(o, now.UnixMilli()); ok {
		t.Fatal("it isn't ready yet")
	}
	o.Items, o.Mode = nil, "pickup"
	if _, ok := sendAlert(o, now.UnixMilli()); ok {
		t.Fatal("the customer collects it")
	}
}

func TestChoosePrinter(t *testing.T) {
	files := []printer{{Name: "Microsoft Print to PDF", PortName: "PORTPROMPT:", Default: true}, {Name: "OneNote (Desktop)", DriverName: "Send to Microsoft OneNote 16 Driver", PortName: "nul:"}, {Name: "Fax", PortName: "SHRFAX:"}, {Name: "Microsoft XPS Document Writer", PortName: "PORTPROMPT:"}}
	if _, err := choosePrinter(files); !errors.Is(err, ErrNoPrinter) {
		t.Fatal("those only make files:", err)
	}
	paper := printer{Name: "HP DeskJet", PortName: "USB001", Default: true}
	tag := printer{Name: "TSC TE244", PortName: "USB002"}
	if p, _ := choosePrinter(append(files, paper)); p.Name != paper.Name {
		t.Fatal(p)
	}
	if p, _ := choosePrinter([]printer{paper, tag}); p.Name != tag.Name {
		t.Fatal("the label printer comes first:", p)
	}
	tag.WorkOffline = true
	if p, _ := choosePrinter([]printer{paper, tag}); p.Name != paper.Name {
		t.Fatal(p)
	}
	if _, err := choosePrinter([]printer{tag}); err == nil || !strings.Contains(err.Error(), "switched off") {
		t.Fatal(err)
	}
}

func TestPrintLabels(t *testing.T) {
	r := newRig(t)
	o := r.delivery()
	have := ErrNoPrinter
	r.s.printer = func(context.Context) (printer, error) { return printer{Name: "TSC TE244"}, have }
	var pages []string
	r.s.print = func(_ context.Context, to, html, job string, small bool, _ string) error {
		if to != "TSC TE244" || !small {
			t.Fatal(to, small)
		}
		pages = append(pages, html)
		return nil
	}
	if _, err := r.s.PrintLabels(r.ctx, "f1", "all"); !errors.Is(err, ErrNoPrinter) || len(pages) != 0 {
		t.Fatal(err)
	}
	have = nil
	got, err := r.s.PrintLabels(r.ctx, "f1", strings.ToLower(o.Number))
	r.must(err)
	if len(got.Orders) != 1 || len(pages) != 1 || !strings.Contains(pages[0], "1 Test Street") {
		t.Fatal(got, len(pages))
	}
	if _, err := r.s.PrintLabels(r.ctx, "f1", "all"); err == nil || len(pages) != 1 {
		t.Fatal("asked twice, it prints once")
	}
	r.pass(3 * time.Minute)
	_, err = r.s.PrintLabels(r.ctx, "f1", "all")
	r.must(err)
	r.want("again later", int64(len(pages)), 2)
	r.want("on the order's record", r.num(`SELECT COUNT(*) FROM shop_order_events WHERE kind='label'`), 2)
	if _, err := r.s.PrintLabels(r.ctx, "f1", "W9999"); err == nil {
		t.Fatal("no such order")
	}
	r.exec(`UPDATE shop_orders SET mode='pickup' WHERE id=?`, o.ID)
	if _, err := r.s.PrintLabels(r.ctx, "f1", o.Number); err == nil {
		t.Fatal("collected orders have no label")
	}
}
