package farm

import (
	"context"
	"testing"
	"time"
)

func TestSayTheWayFarmersTalk(t *testing.T) {
	s, f, u, _ := sayFarm(t)
	ctx := context.Background()
	named := func(n string) string {
		a, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", Nickname: n}})
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	gauri, kaveri := named("Gauri"), named("Kaveri")
	w, err := s.SaveWorker(ctx, f, u, Worker{Name: "Murugan", RateMinor: 50000})
	if err != nil {
		t.Fatal(err)
	}
	teak, err := s.CreatePlot(ctx, f, u, Plot{Name: "Back lot", AreaM2: 900, CropID: "custom", CropName: "Teak", Status: "growing"})
	if err != nil {
		t.Fatal(err)
	}
	jade, err := s.CreatePropagation(ctx, f, u, Propagation{CustomName: "Jade plant", PlantID: "jade_plant", Method: "cutting", Started: 20, Rooted: 20, StartedOn: s.today(f)})
	if err != nil {
		t.Fatal(err)
	}
	say := func(text string) Said {
		t.Helper()
		d, err := s.Understand(ctx, f, text)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	save := func(d Said) {
		t.Helper()
		if len(d.Needs) > 0 {
			t.Fatalf("%q still needs %v (%+v)", d.Text, d.Needs, d)
		}
		if err := s.SaveSaid(ctx, f, u, "INR", d); err != nil {
			t.Fatalf("%q: %v", d.Text, err)
		}
	}
	if d := say("Gauri gave 8 litres"); d.Kind != "milk" || d.SubjectID != gauri || d.Qty != 8 {
		t.Errorf("%+v", d)
	} else {
		save(d)
	}
	if d := say("Gauri and Kaveri gave 12 litres"); d.Kind != "milk" || d.Qty != 6 || len(d.More) != 1 || d.More[0].Qty != 6 || d.SubjectID == d.More[0].SubjectID || d.More[0].SubjectID != kaveri && d.SubjectID != kaveri {
		t.Errorf("%+v", d)
	}
	d := say("Ramu took 2 litres of milk on credit for 120 rupees")
	if d.Kind != "credit" || d.Title != "Ramu" || d.Product != "Milk" || d.Qty != 2 || d.AmountMinor != 12000 {
		t.Fatalf("%+v", d)
	}
	save(d)
	if book, err := s.Orders(ctx, f); err != nil || book.TotalOwed != 12000 || len(book.Dues) != 1 || book.Dues[0].Customer != "Ramu" {
		t.Errorf("%+v %v", book, err)
	}
	if d := say("Ramu took 10 litres of milk on credit"); d.Kind != "credit" || d.Qty != 10 || len(d.Needs) != 1 || d.Needs[0] != "amount" {
		t.Errorf("%+v", d)
	}
	if err := s.MarkWork(ctx, f, u, []WorkDay{{WorkerID: w.ID, Date: s.today(f), Part: 1}}); err != nil {
		t.Fatal(err)
	}
	d = say("Paid Murugan 500")
	if d.Kind != "expense" || d.Category != "labour" || d.Title != "Wages: Murugan" {
		t.Fatalf("%+v", d)
	}
	save(d)
	if list, _ := s.Workers(ctx, f, ""); list[0].Owed != 0 {
		t.Errorf("still owed %d", list[0].Owed)
	}
	d = say("Sold 3 jade saplings for 150")
	if d.Kind != "sale" || d.SubjectID != jade.ID || d.Qty != 3 || d.AmountMinor != 15000 {
		t.Fatalf("%+v", d)
	}
	save(d)
	if p, _ := s.GetPropagation(ctx, f, jade.ID); p.Sold != 3 || p.Available != 17 {
		t.Errorf("%+v", p)
	}
	d = say("Planted 20 teak saplings")
	if d.Kind != "sowing" || d.SubjectID != teak.ID || d.Qty != 20 {
		t.Fatalf("%+v", d)
	}
	save(d)
	if p, _ := s.GetPlot(ctx, f, teak.ID); p.Trees == nil || *p.Trees != 20 {
		t.Errorf("trees %v", p.Trees)
	}
	for text, title := range map[string]string{"Remind me on Monday to buy feed": "Buy feed", "Remind me to buy feed on Monday": "Buy feed"} {
		d = say(text)
		day, _ := time.Parse(dateLayout, d.Date)
		if d.Kind != "reminder" || day.Weekday() != time.Monday || d.Date <= s.today(f) || d.Title != title {
			t.Errorf("%q: %s %q", text, d.Date, d.Title)
		}
	}
}
