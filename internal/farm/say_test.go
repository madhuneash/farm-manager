package farm

import (
	"context"
	"strings"
	"testing"
)

func sayFarm(t *testing.T) (*Store, string, string, map[string]string) {
	t.Helper()
	s, f, u, hill, _, cow := improveFarm(t)
	ctx := context.Background()
	id := map[string]string{"hill": hill, "cow": cow}
	plot := func(key, name, crop, cropName string) {
		p, err := s.CreatePlot(ctx, f, u, Plot{Name: name, AreaM2: 100, CropID: crop, CropName: cropName})
		if err != nil {
			t.Fatal(err)
		}
		id[key] = p.ID
	}
	plot("coconut", "East field", "custom", "Coconut")
	plot("tomato", "Tunnel", "tomato", "Tomato")
	h, err := s.CreateHive(ctx, f, u, Hive{Name: "Box one", Bee: "apis_cerana"})
	if err != nil {
		t.Fatal(err)
	}
	id["hive"] = h.ID
	it, err := s.AddStockItem(ctx, f, u, StockItem{Name: "Layer mash", Kind: "feed", Unit: "bag", KgPerUnit: 50, SpeciesID: "chicken"})
	if err != nil {
		t.Fatal(err)
	}
	id["mash"] = it.ID
	return s, f, u, id
}

func TestUnderstandMore(t *testing.T) {
	s, f, _, id := sayFarm(t)
	for _, c := range []struct {
		text, kind, subject string
		qty                 float64
		unit, product       string
		money               int64
	}{
		{"Harvested 100 coconuts today", "harvest", "coconut", 100, "nuts", "", 0},
		{"100 coconuts", "harvest", "coconut", 100, "nuts", "", 0},
		{"Picked 25 kg tomatoes yesterday", "harvest", "tomato", 25, "kg", "", 0},
		{"இன்று 25 கிலோ தக்காளி பறிச்சேன்", "harvest", "tomato", 25, "kg", "", 0},
		{"நூறு தேங்காய் அறுவடை", "harvest", "coconut", 100, "nuts", "", 0},
		{"आज 25 किलो टमाटर तोड़े", "harvest", "tomato", 25, "kg", "", 0},
		{"Watered the tomatoes 200 litres", "watering", "tomato", 200, "litre", "", 0},
		{"தக்காளிக்கு தண்ணீர் விட்டேன்", "watering", "tomato", 0, "", "", 0},
		{"Gave 5 kg urea to the coconut trees", "fertilizer", "coconut", 5, "kg", "Urea", 0},
		{"टमाटर में खाद डाली", "fertilizer", "tomato", 0, "", "", 0},
		{"Sprayed neem oil on tomato", "spray", "tomato", 0, "", "Neem oil", 0},
		{"Weeded the east field", "weeding", "coconut", 0, "", "", 0},
		{"Pruned the east field", "pruning", "coconut", 0, "", "", 0},
		{"Ploughed the east field", "ploughing", "coconut", 0, "", "", 0},
		{"Took 4 kg honey", "honey", "hive", 4, "kg", "", 0},
		{"தேன் 3 கிலோ எடுத்தேன்", "honey", "hive", 3, "kg", "", 0},
		{"Inspected box one", "inspection", "hive", 0, "", "", 0},
		{"Sold 5 hens from Hill flock for 2000 rupees", "sale", "hill", 5, "", "", 200000},
		{"Sold 5 birds from Hill flock for 2000", "sale", "hill", 5, "", "", 200000},
		{"Sold Lakshmi for 40000", "sale", "cow", 1, "", "", 4000000},
		{"Lakshmi is sick", "sick", "cow", 0, "", "", 0},
		{"லட்சுமி நோய்", "sick", "cow", 0, "", "", 0},
		{"Lakshmi gave birth to 1 calf", "birth", "cow", 1, "", "", 0},
		{"Bought 2 bags of layer mash for 2400 rupees", "feed_bought", "", 2, "bag", "", 240000},
		{"Note Lakshmi limps on the left leg", "note", "cow", 0, "", "", 0},
		{"Sold tomatoes for 500 rupees", "income", "tomato", 0, "", "", 50000},
	} {
		d, err := s.Understand(context.Background(), f, c.text)
		if err != nil {
			t.Fatal(err)
		}
		if d.Kind != c.kind || d.SubjectID != id[c.subject] || d.Qty != c.qty || d.Unit != c.unit || d.Product != c.product || d.AmountMinor != c.money || len(d.Needs) > 0 {
			t.Errorf("%q:\n %+v", c.text, d)
		}
	}
	d, _ := s.Understand(context.Background(), f, "Gave medicine to Lakshmi")
	if d.Kind != "treatment" || strings.Join(d.Needs, ",") != "product" {
		t.Errorf("the medicine's name must be asked for: %+v", d)
	}
}

func TestSaveEveryKind(t *testing.T) {
	s, f, u, id := sayFarm(t)
	ctx := context.Background()
	st, err := s.CreateStore(ctx, f, u, FarmStore{Kind: "vermicompost", Name: "Worm bed", InputKg: 100})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddHealthProduct(ctx, f, u, HealthProduct{Name: "Oxy", Kind: "medicine", WithdrawalMilkDays: 5}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []LogParts{
		{Kind: "feed_bought", Product: "layer mash", Qty: 2, Unit: "bags", AmountMinor: 240000},
		{Kind: "feed", Product: "Layer mash", About: "Hill flock", Qty: 5},
		{Kind: "eggs", About: "Hill flock", Qty: 12},
		{Kind: "milk", Qty: 8.5, About: "Lakshmi"},
		{Kind: "weight", About: "Lakshmi", Qty: 320, Unit: "kg"},
		{Kind: "treatment", About: "Lakshmi", Product: "oxy"},
		{Kind: "treatment", About: "Box one", Product: "Formic acid"},
		{Kind: "deworming", About: "Lakshmi", Product: "Albendazole"},
		{Kind: "sick", About: "Lakshmi"},
		{Kind: "heat", About: "Lakshmi"},
		{Kind: "mating", About: "Lakshmi"},
		{Kind: "birth", About: "Lakshmi", Qty: 1},
		{Kind: "death", About: "Hill flock", Qty: 1},
		{Kind: "sale", About: "Hill flock", Qty: 2, AmountMinor: 80000},
		{Kind: "harvest", About: "coconut", Qty: 100},
		{Kind: "harvest", About: "tomato", Qty: 2, Unit: "crates"},
		{Kind: "watering", About: "tomato", Qty: 100, Unit: "litres"},
		{Kind: "watering", About: "Worm bed"},
		{Kind: "fertilizer", About: "tomato", Product: "Urea", Qty: 500, Unit: "g"},
		{Kind: "spray", About: "tomato", Product: "Neem oil"},
		{Kind: "weeding", About: "tomato"},
		{Kind: "sowing", About: "tomato"},
		{Kind: "turning"},
		{Kind: "compost", Qty: 20},
		{Kind: "inspection"},
		{Kind: "expense", Text: "Diesel", AmountMinor: 30000},
		{Kind: "income", Text: "Hay", AmountMinor: 30000, About: "tomato"},
		{Kind: "note", About: "tomato", Text: "Leaves curl"},
		{Kind: "reminder", Text: "Clean the shed", Date: "2026-06-05"},
	} {
		d, err := s.DraftLog(ctx, f, p)
		if err != nil {
			t.Errorf("%s: %v", p.Kind, err)
			continue
		}
		if err := s.SaveSaid(ctx, f, u, "INR", d); err != nil {
			t.Errorf("saving %s: %v", p.Kind, err)
		}
	}
	logs, _ := s.ListPlotLogs(ctx, f, id["coconut"], 5)
	if len(logs) != 1 || num(logs[0].Data, "qty_kg") != 60 || dataStr(logs[0].Data, "unit") != "nuts" {
		t.Errorf("coconuts: %+v", logs)
	}
	logs, _ = s.ListPlotLogs(ctx, f, id["tomato"], 50)
	for _, l := range logs {
		if l.Type == "fertilizer" && num(l.Data, "kg") != 0.5 {
			t.Errorf("500 g is half a kilo: %+v", l)
		}
	}
	ev, _ := s.ListEvents(ctx, f, EventFilter{SubjectType: "animal", SubjectID: id["cow"]})
	locked := false
	for _, e := range ev {
		if e.Type == "treatment" {
			w, _ := e.Data["withdrawal_until"].(map[string]any)
			locked = w["milk"] == "2026-06-06"
		}
	}
	if !locked {
		t.Error("a listed medicine must bring its days without milk")
	}
	b, _ := s.GetBatch(ctx, f, id["hill"])
	if b.LiveCount != 17 {
		t.Errorf("20 less one dead and two sold is 17, got %d", b.LiveCount)
	}
	if _, err := s.GetStore(ctx, f, st.ID); err != nil {
		t.Fatal(err)
	}

	for _, p := range []LogParts{
		{Kind: "eggs", Qty: 5}, // two flocks
		{Kind: "eggs", Qty: 5, About: "Ghost"},
		{Kind: "milk", Qty: 5, About: "Hill flock"},
		{Kind: "harvest", About: "tomato"},
		{Kind: "treatment", About: "Lakshmi"},
		{Kind: "death", About: "Hill flock", Qty: 1.5},
		{Kind: "milk", About: "Lakshmi", Qty: 5, Date: "2026-06-02"},
		{Kind: "milk", About: "Lakshmi", Qty: 5, Unit: "kg"},
		{Kind: "delete", About: "Lakshmi"},
	} {
		if _, err := s.DraftLog(ctx, f, p); err == nil {
			t.Errorf("should be refused: %+v", p)
		}
	}
}

func TestVaccineSaidCountsInSchedule(t *testing.T) {
	s, f, u, id := sayFarm(t)
	ctx := context.Background()
	_, list, err := s.FarmVaccines(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list {
		if !v.ForSpecies("cow") {
			continue
		}
		d, err := s.DraftLog(ctx, f, LogParts{Kind: "vaccination", About: "Lakshmi", Product: v.Name})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SaveSaid(ctx, f, u, "INR", d); err != nil {
			t.Fatal(err)
		}
		ev, _ := s.ListEvents(ctx, f, EventFilter{SubjectType: "animal", SubjectID: id["cow"]})
		if ev[0].Data["vaccine_id"] != v.ID {
			t.Errorf("%+v", ev[0])
		}
		return
	}
	t.Skip("no cow vaccine in the schedule")
}

func TestSeveralThingsInOneSentence(t *testing.T) {
	s, f, _, id := sayFarm(t)
	type want struct {
		kind, subject string
		qty           float64
		date          string
	}
	for _, c := range []struct {
		text string
		want []want
		left string
	}{
		{"Lakshmi gave 7 litres milk and harvested 200 coconuts", []want{{"milk", "cow", 7, "2026-06-01"}, {"harvest", "coconut", 200, "2026-06-01"}}, ""},
		{"Lakshmi gave 7 litres milk, harvested 1,200 coconuts yesterday", []want{{"milk", "cow", 7, "2026-05-31"}, {"harvest", "coconut", 1200, "2026-05-31"}}, ""},
		{"Hill flock ate 5 kg, then 2 died", []want{{"feed", "hill", 5, "2026-06-01"}, {"death", "hill", 2, "2026-06-01"}}, ""},
		{"Watered the tomatoes and harvested 200 coconuts", []want{{"watering", "tomato", 0, "2026-06-01"}, {"harvest", "coconut", 200, "2026-06-01"}}, ""},
		{"லட்சுமி 7 லிட்டர் பால் கொடுத்தது மற்றும் 200 தேங்காய் அறுவடை", []want{{"milk", "cow", 7, "2026-06-01"}, {"harvest", "coconut", 200, "2026-06-01"}}, ""},
		{"लक्ष्मी ने 7 लीटर दूध दिया और 25 किलो टमाटर तोड़े", []want{{"milk", "cow", 7, "2026-06-01"}, {"harvest", "tomato", 25, "2026-06-01"}}, ""},
		{"Lakshmi gave 7 litres milk and 3 zebras", []want{{"milk", "cow", 7, "2026-06-01"}}, "3 zebras"},
		{"Bought medicine and tonic for 500 rupees", []want{{"expense", "", 0, "2026-06-01"}}, ""},
		{"Remind me to buy 2 bags feed and call the vet at 5", []want{{"reminder", "", 0, "2026-06-01"}}, ""},
	} {
		d, err := s.Understand(context.Background(), f, c.text)
		if err != nil {
			t.Fatal(err)
		}
		all := append([]Said{d}, d.More...)
		if len(all) != len(c.want) || d.Left != c.left {
			t.Errorf("%q: %d entries, left %q: %+v", c.text, len(all), d.Left, all)
			continue
		}
		for i, w := range c.want {
			if g := all[i]; g.Kind != w.kind || g.SubjectID != id[w.subject] || g.Qty != w.qty || g.Date != w.date {
				t.Errorf("%q, %d: want %+v, got %s %s %v %s", c.text, i+1, w, g.Kind, g.SubjectName, g.Qty, g.Date)
			}
		}
	}
}
