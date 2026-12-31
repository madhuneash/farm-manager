package assistant

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
)

func rows(t *testing.T, s *Server, table string) int {
	t.Helper()
	n := 0
	if err := s.Farms.DB.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// add prepares and saves one entry, and returns its id.
func add(t *testing.T, s *Server, args map[string]any) string {
	t.Helper()
	ids := func() map[string]bool {
		out := map[string]bool{}
		l, _ := call(t, s, "logs", map[string]any{"limit": 100})
		for _, x := range l["entries"].([]any) {
			out[x.(map[string]any)["id"].(string)] = true
		}
		return out
	}
	before := ids()
	d, msg := call(t, s, "add_log", args)
	if d == nil {
		t.Fatalf("add_log %v: %s", args, msg)
	}
	if r, msg := call(t, s, "save_log", map[string]any{"draft_id": d["draft_id"]}); r == nil || r["saved"] != true {
		t.Fatalf("save_log %v: %s", args, msg)
	}
	for id := range ids() {
		if !before[id] {
			return id
		}
	}
	t.Fatalf("%v was not saved", args)
	return ""
}

func TestAddLogSavesOnlyAfterYes(t *testing.T) {
	s, _ := setup(t)
	d, msg := call(t, s, "add_log", map[string]any{"kind": "milk", "about": "Lakshmi", "amount": 8.5})
	if d == nil {
		t.Fatal(msg)
	}
	if d["saved"] != false || rows(t, s, "events WHERE type='production'") != 0 {
		t.Fatal("a draft must save nothing")
	}
	id := map[string]any{"draft_id": d["draft_id"]}
	if r, msg := call(t, s, "save_log", id); r == nil || r["saved"] != true {
		t.Fatal(msg)
	}
	if r, _ := call(t, s, "save_log", id); r["already_saved"] != true || rows(t, s, "events WHERE type='production'") != 1 {
		t.Fatal("a repeated call must not save twice")
	}
	if r, _ := call(t, s, "save_log", map[string]any{"draft_id": "0011223344556677"}); r != nil {
		t.Fatal("an unknown draft must be refused")
	}
	l, _ := call(t, s, "logs", map[string]any{"about": "Lakshmi", "type": "production"})
	e := l["entries"].([]any)[0].(map[string]any)
	if e["amount"] != 8.5 || !strings.Contains(e["on"].(string), "Lakshmi") {
		t.Fatalf("%v", e)
	}

	for _, bad := range []map[string]any{
		{"kind": "milk", "about": "Lakshmi"},
		{"kind": "milk", "about": "Nobody", "amount": 2.0},
		{"kind": "milk", "about": "Raja", "amount": 2.0},
		{"kind": "milk", "about": "Lakshmi", "amount": -2.0},
		{"kind": "milk", "about": "Lakshmi", "amount": 2.0, "day": "tomorrow"},
		{"kind": "treatment", "about": "Lakshmi"},
		{"kind": "reminder", "text": "x"},
		{"kind": "void", "about": "Lakshmi"},
	} {
		if d, _ := call(t, s, "add_log", bad); d != nil {
			t.Errorf("should be refused: %v", bad)
		}
	}

	d, _ = call(t, s, "add_log", map[string]any{"kind": "sick", "about": "Lakshmi"})
	s.Now = func() time.Time { return time.Now().Add(time.Hour) }
	if r, _ := call(t, s, "save_log", map[string]any{"draft_id": d["draft_id"]}); r != nil {
		t.Error("a draft must run out")
	}
}

func TestEditLog(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	if _, err := s.Farms.CreatePlot(ctx, "f1", "u1", farm.Plot{Name: "East field", AreaM2: 100, CropID: "custom", CropName: "Coconut"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Farms.AddStockItem(ctx, "f1", "u1", farm.StockItem{Name: "Cattle feed", Kind: "feed", Unit: "bag", KgPerUnit: 50}); err != nil {
		t.Fatal(err)
	}
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	for _, c := range []struct {
		add, edit, want map[string]any
	}{
		{map[string]any{"kind": "milk", "about": "Lakshmi", "amount": 8.0}, map[string]any{"amount": 9.5, "day": "yesterday"}, map[string]any{"amount": 9.5, "day": yesterday}},
		{map[string]any{"kind": "weight", "about": "Lakshmi", "amount": 300.0}, map[string]any{"amount": 320.0}, map[string]any{"amount": 320.0}},
		{map[string]any{"kind": "treatment", "about": "Lakshmi", "product": "Oxi"}, map[string]any{"text": "left leg"}, map[string]any{"product": "Oxi", "text": "left leg"}},
		{map[string]any{"kind": "harvest", "about": "coconut", "amount": 100.0, "money": 1500.0}, map[string]any{"amount": 120.0, "money": 1800.0}, map[string]any{"amount": 120.0, "money": 1800.0, "unit": "nuts"}},
		{map[string]any{"kind": "watering", "about": "coconut", "amount": 100.0}, map[string]any{"amount": 150.0}, map[string]any{"amount": 150.0}},
		{map[string]any{"kind": "fertilizer", "about": "coconut", "amount": 5.0, "product": "Urea"}, map[string]any{"product": "DAP"}, map[string]any{"product": "DAP", "amount": 5.0}},
		{map[string]any{"kind": "feed_bought", "product": "Cattle feed", "amount": 2.0, "unit": "bag", "money": 2400.0}, map[string]any{"amount": 150.0, "money": 3600.0}, map[string]any{"amount": 150.0, "money": 3600.0}},
		{map[string]any{"kind": "feed", "about": "Lakshmi", "amount": 5.0}, map[string]any{"amount": 6.0}, map[string]any{"amount": 6.0, "unit": "kg"}},
		{map[string]any{"kind": "expense", "text": "Diesel", "money": 300.0}, map[string]any{"money": 350.0, "text": "Diesel for the pump"}, map[string]any{"money": 350.0, "text": "Diesel for the pump"}},
		{map[string]any{"kind": "note", "about": "Lakshmi", "text": "Kicks"}, map[string]any{"text": "Kicks when milked"}, map[string]any{"text": "Kicks when milked"}},
	} {
		id := add(t, s, c.add)
		c.edit["id"] = id
		d, msg := call(t, s, "edit_log", c.edit)
		if d == nil {
			t.Errorf("edit %v: %s", c.edit, msg)
			continue
		}
		find := func() map[string]any {
			l, _ := call(t, s, "logs", map[string]any{"limit": 100})
			for _, x := range l["entries"].([]any) {
				if e := x.(map[string]any); e["id"] == id {
					return e
				}
			}
			t.Fatalf("%s is gone", id)
			return nil
		}
		same := true
		for k, v := range c.want {
			same = same && find()[k] == v
		}
		if same {
			t.Errorf("%v was changed before the owner said yes", c.add)
		}
		if r, msg := call(t, s, "save_log", map[string]any{"draft_id": d["draft_id"]}); r == nil {
			t.Errorf("saving %v: %s", c.edit, msg)
			continue
		}
		e := find()
		for k, v := range c.want {
			if e[k] != v {
				t.Errorf("%v: %s is %v, want %v", c.edit, k, e[k], v)
			}
		}
	}

	// A reminder's words and day.
	r, _ := call(t, s, "add_reminder", map[string]any{"title": "Buy salt", "day": "today"})
	d, msg := call(t, s, "edit_log", map[string]any{"id": "reminder:" + r["reminder"].(map[string]any)["id"].(string), "text": "Buy mineral salt", "day": "tomorrow"})
	if d == nil {
		t.Fatal(msg)
	}
	if x, msg := call(t, s, "save_log", map[string]any{"draft_id": d["draft_id"]}); x == nil {
		t.Fatal(msg)
	}
	l, _ := call(t, s, "reminders", nil)
	if n := l["reminders"].([]any)[0].(map[string]any); n["title"] != "Buy mineral salt" || n["days_left"] != 1.0 {
		t.Errorf("%v", n)
	}

	// Two corrections of one entry: the second was prepared from what is no longer there.
	id := add(t, s, map[string]any{"kind": "milk", "about": "Lakshmi", "amount": 7.0})
	a, _ := call(t, s, "edit_log", map[string]any{"id": id, "amount": 8.0})
	b, _ := call(t, s, "edit_log", map[string]any{"id": id, "amount": 9.0})
	call(t, s, "save_log", map[string]any{"draft_id": a["draft_id"]})
	if r, _ := call(t, s, "save_log", map[string]any{"draft_id": b["draft_id"]}); r != nil {
		t.Error("a correction of an entry changed meanwhile must be refused")
	}
}

// Nothing in these tools may delete, cancel, void or empty anything.
func TestAssistantCannotDelete(t *testing.T) {
	s, _ := setup(t)
	for name, tl := range tools {
		for _, word := range []string{"delete", "remove", "cancel", "void", "clear", "erase", "undo", "done"} {
			if strings.Contains(name, word) {
				t.Errorf("there must be no tool %s", name)
			}
			if tl.writes || tl.adds {
				for a, x := range tl.args {
					if strings.Contains(a, word) || strings.Contains(strings.Join(x.enum, " "), word) {
						t.Errorf("%s must not take %s", name, a)
					}
				}
			}
		}
	}
	id := add(t, s, map[string]any{"kind": "expense", "text": "Diesel", "money": 300.0})
	milk := add(t, s, map[string]any{"kind": "milk", "about": "Lakshmi", "amount": 8.0})
	for _, bad := range []map[string]any{
		{"id": id, "money": 0.0}, {"id": milk, "amount": 0.0}, {"id": id}, {"id": id, "text": "  "}, {"id": id, "voided_at": "now"},
		{"id": "plot:nope", "amount": 2.0}, {"id": "order:1", "amount": 2.0}, {"id": milk, "day": "tomorrow"}, {"id": milk, "product": "eggs"},
	} {
		if d, _ := call(t, s, "edit_log", bad); d != nil {
			t.Errorf("should be refused: %v", bad)
		}
	}
	// Money made by a sale is corrected in the sale.
	call(t, s, "add_log", map[string]any{"kind": "sale", "about": "Raja", "money": 5000.0})
	add(t, s, map[string]any{"kind": "sale", "about": "Raja", "money": 5000.0})
	l, _ := call(t, s, "logs", map[string]any{"type": "income"})
	for _, x := range l["entries"].([]any) {
		if x.(map[string]any)["money"] == 5000.0 {
			t.Error("the sale's money must not be listed twice")
		}
	}
	n := rows(t, s, "money_entries WHERE voided_at IS NOT NULL") + rows(t, s, "events WHERE voided_at IS NOT NULL")
	if n != 0 {
		t.Errorf("%d entries were voided", n)
	}
}

// A harvest's labour and transport belong to the plot, whether or not the assistant says so.
func TestCostsGoToTheirPlot(t *testing.T) {
	s, _ := setup(t)
	ctx := context.Background()
	p, err := s.Farms.CreatePlot(ctx, "f1", "u1", farm.Plot{Name: "East field", AreaM2: 100, CropID: "custom", CropName: "Coconut"})
	if err != nil {
		t.Fatal(err)
	}
	spent := func(typ, id string) (n int) {
		list, err := s.Farms.ListMoney(ctx, "f1", farm.MoneyFilter{LinkType: typ, LinkID: id})
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	whole := spent("farm", "")
	add(t, s, map[string]any{"kind": "expense", "about": "coconut", "text": "Harvest labour", "money": 900.0})
	add(t, s, map[string]any{"kind": "expense", "text": "Transport of the coconuts", "money": 200.0})
	if n := spent("plot", p.ID); n != 2 {
		t.Errorf("%d costs on the plot, want 2", n)
	}
	d, _ := call(t, s, "add_log", map[string]any{"kind": "expense", "text": "Diesel", "money": 300.0})
	if on, _ := d["entry"].(map[string]any)["on"].(string); !strings.Contains(on, "whole farm") {
		t.Errorf("the owner must hear that it is for the whole farm: %v", d)
	}
	id := add(t, s, map[string]any{"kind": "expense", "text": "Loading van", "money": 150.0})
	if spent("farm", "") != whole+1 {
		t.Error("a cost that names nothing is the whole farm's")
	}
	for _, about := range []string{"East field", "farm", "coconut"} {
		d, msg := call(t, s, "edit_log", map[string]any{"id": id, "about": about})
		if d == nil {
			t.Fatal(msg)
		}
		if r, msg := call(t, s, "save_log", map[string]any{"draft_id": d["draft_id"]}); r == nil {
			t.Fatal(msg)
		}
	}
	if spent("plot", p.ID) != 3 || spent("farm", "") != whole {
		t.Error("the cost was not moved to the plot")
	}
	if d, _ := call(t, s, "edit_log", map[string]any{"id": id, "about": "banana"}); d != nil {
		t.Error("there is no banana plot")
	}
	milk := add(t, s, map[string]any{"kind": "milk", "about": "Lakshmi", "amount": 8.0})
	if d, _ := call(t, s, "edit_log", map[string]any{"id": milk, "about": "coconut"}); d != nil {
		t.Error("milk can't move to a plot")
	}
}
