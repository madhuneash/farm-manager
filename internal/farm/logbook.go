package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
)

// The logbook is every kind of entry in one list, for an assistant: it can be read and corrected, and nothing here can
// remove an entry, a detail or its money.

// LogEntry is one entry, named by its kind of record and id, such as "event:01J...".
type LogEntry struct {
	ID          string         `json:"id"`
	Date        string         `json:"date"`
	Type        string         `json:"type"`
	On          string         `json:"on,omitempty"`
	Amount      float64        `json:"amount,omitempty"`
	Unit        string         `json:"unit,omitempty"`
	AmountMinor int64          `json:"money_minor,omitempty"`
	Product     string         `json:"product,omitempty"`
	Text        string         `json:"text,omitempty"`
	Details     map[string]any `json:"details,omitempty"`
	WholeFarm   bool           `json:"-"` // money that belongs to no one plot, animal or other thing

	createdAt, subject string
}

// LogFilter narrows Logbook.
type LogFilter struct {
	About, Type, From string
	Limit             int
}

var logSources = []struct{ kind, table, owner, subject string }{
	{"plot", "plot_logs", "plot_id", "plot"}, {"hive", "hive_logs", "hive_id", "hive"},
	{"houseplant", "houseplant_logs", "houseplant_id", "houseplant"}, {"store", "store_logs", "store_id", "store"},
}

// logAmount names the detail that holds an entry's amount, and its unit.
func logAmount(kind, typ string, data map[string]any) (key, unit string) {
	switch kind + "/" + typ {
	case "event/production":
		return "qty", dataStr(data, "unit")
	case "event/weigh":
		if _, ok := data["avg_weight_g"]; ok {
			return "avg_weight_g", "g each"
		}
		return "weight_kg", "kg"
	case "event/death", "event/cull", "event/sale", "event/harvest", "event/slaughter", "event/hatch":
		if _, ok := data["count"]; ok {
			return "count", ""
		}
	case "event/birth":
		return "alive", ""
	case "plot/watering":
		return "litres", "litres"
	case "plot/fertilizer", "plot/spray":
		return "kg", "kg"
	case "plot/harvest", "houseplant/harvest":
		return "qty", dataStr(data, "unit")
	case "hive/harvest":
		return "honey_kg", "kg"
	case "hive/feed":
		return "qty_kg", "kg"
	}
	return "", ""
}

func logMoney(kind, typ string) string {
	switch kind + "/" + typ {
	case "event/sale", "event/harvest", "event/slaughter", "plot/harvest", "houseplant/harvest":
		return "price_minor"
	case "plot/fertilizer", "plot/spray", "event/labour", "event/vet_visit", "event/treatment", "event/vaccination", "event/deworming":
		return "cost_minor"
	}
	return ""
}

func fillEntry(e *LogEntry, kind, typ string, data map[string]any) {
	key, unit := logAmount(kind, typ, data)
	if key != "" {
		if e.Amount = num(data, key); e.Amount != 0 {
			e.Unit = unit
		}
	}
	money := logMoney(kind, typ)
	if money != "" {
		e.AmountMinor = int64(num(data, money))
	}
	e.Product = firstOf(dataStr(data, "product_name"), dataStr(data, "product"))
	e.Text = firstOf(e.Text, dataStr(data, "notes"), dataStr(data, "note"))
	for k, v := range data { // the plain details only: no ids, lists or inner bookkeeping
		switch v.(type) {
		case string, float64, bool:
			if k != key && k != money && k != "product" && k != "product_name" && k != "notes" && k != "note" && k != "unit" && !strings.HasSuffix(k, "_id") && !strings.HasPrefix(k, "_") && k != "undo" {
				if e.Details == nil {
					e.Details = map[string]any{}
				}
				e.Details[k] = v
			}
		}
	}
}

// ownMoney keeps the money entries that stand by themselves; one made by a sale, a harvest, a purchase, an order or wages
// is corrected there.
const ownMoney = ` m.source_event_id IS NULL AND m.voided_at IS NULL
	AND NOT EXISTS (SELECT 1 FROM stock_moves x WHERE x.money_entry_id=m.id) AND NOT EXISTS (SELECT 1 FROM order_payments x WHERE x.money_entry_id=m.id)
	AND NOT EXISTS (SELECT 1 FROM worker_payments x WHERE x.money_entry_id=m.id)
	AND NOT EXISTS (SELECT 1 FROM events x WHERE x.farm_id=m.farm_id AND instr(x.data, m.id)>0)
	AND NOT EXISTS (SELECT 1 FROM plot_logs x WHERE x.farm_id=m.farm_id AND instr(x.data, m.id)>0)
	AND NOT EXISTS (SELECT 1 FROM hive_logs x WHERE x.farm_id=m.farm_id AND instr(x.data, m.id)>0)
	AND NOT EXISTS (SELECT 1 FROM houseplant_logs x WHERE x.farm_id=m.farm_id AND instr(x.data, m.id)>0)
	AND NOT EXISTS (SELECT 1 FROM store_logs x WHERE x.farm_id=m.farm_id AND instr(x.data, m.id)>0)`

// Logbook lists the farm's entries, newest first, leaving out deleted ones.
func (s *Store) Logbook(ctx context.Context, farmID string, f LogFilter) ([]LogEntry, error) {
	names := map[string]string{} // type|id -> COW-26-0001 (Lakshmi)
	for _, w := range writtenSubjects {
		if err := s.eachRow(ctx, `SELECT id, `+w.code+`, TRIM(`+w.names+`) FROM `+w.table+` WHERE farm_id=?`, []any{farmID}, func(sc interface{ Scan(...any) error }) error {
			var id, code, name string
			if err := sc.Scan(&id, &code, &name); err != nil {
				return err
			}
			names[w.typ+"|"+id] = called(name, code)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	out := []LogEntry{}
	add := func(kind, id, typ, subject, date, raw, text, at string) {
		e := LogEntry{ID: kind + ":" + id, Date: date, Type: typ, On: names[subject], Text: text, createdAt: at, subject: subject}
		data := map[string]any{}
		_ = json.Unmarshal([]byte(raw), &data)
		fillEntry(&e, kind, typ, data)
		out = append(out, e)
	}
	three := func(kind string) func(sc interface{ Scan(...any) error }) error {
		return func(sc interface{ Scan(...any) error }) error {
			var id, typ, subject, date, raw, text, at string
			if err := sc.Scan(&id, &typ, &subject, &date, &raw, &text, &at); err != nil {
				return err
			}
			add(kind, id, typ, subject, date, raw, text, at)
			return nil
		}
	}
	args := []any{farmID, f.From}
	if err := s.eachRow(ctx, `SELECT id, type, subject_type||'|'||subject_id, date, data, '', created_at FROM events WHERE farm_id=? AND date>=? AND voided_at IS NULL`, args, three("event")); err != nil {
		return nil, err
	}
	for _, l := range logSources {
		qty := `data`
		if l.kind == "store" {
			qty = `json_set(data,'$.kg_moved',qty_kg)`
		}
		if err := s.eachRow(ctx, `SELECT id, type, '`+l.subject+`|'||`+l.owner+`, date, `+qty+`, notes, created_at FROM `+l.table+` WHERE farm_id=? AND date>=? AND voided_at IS NULL`, args, three(l.kind)); err != nil {
			return nil, err
		}
	}
	if err := s.eachRow(ctx, `SELECT m.id, CASE m.direction WHEN 'in' THEN 'feed_bought' ELSE 'feed' END, m.link_type||'|'||m.link_id, m.date, m.qty, m.note, m.created_at, i.name, i.kind, i.unit, i.kg_per_unit, COALESCE(e.amount_minor,0)
		FROM stock_moves m JOIN stock_items i ON i.id=m.item_id LEFT JOIN money_entries e ON e.id=m.money_entry_id AND e.voided_at IS NULL WHERE m.farm_id=? AND m.date>=?`, args, func(sc interface{ Scan(...any) error }) error {
		var e LogEntry
		var id, kind, unit string
		var qty, per float64
		if err := sc.Scan(&id, &e.Type, &e.subject, &e.Date, &qty, &e.Text, &e.createdAt, &e.Product, &kind, &unit, &per, &e.AmountMinor); err != nil {
			return err
		}
		if kind != "feed" {
			e.Type = map[string]string{"feed": "stock_used", "feed_bought": "stock_bought"}[e.Type]
		}
		e.ID, e.On, e.Amount, e.Unit = "stock:"+id, names[e.subject], qty, unit
		if per > 0 {
			e.Amount, e.Unit = math.Round(qty*per*1000)/1000, "kg"
		}
		out = append(out, e)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := s.eachRow(ctx, `SELECT m.id, CASE m.kind WHEN 'income' THEN 'income' WHEN 'setup' THEN 'setup_cost' ELSE 'expense' END, m.link_type||'|'||m.link_id, m.date, m.description, m.created_at, m.amount_minor, m.category
		FROM money_entries m WHERE m.farm_id=? AND m.date>=? AND`+ownMoney, args, func(sc interface{ Scan(...any) error }) error {
		var e LogEntry
		var id, cat string
		if err := sc.Scan(&id, &e.Type, &e.subject, &e.Date, &e.Text, &e.createdAt, &e.AmountMinor, &cat); err != nil {
			return err
		}
		e.ID, e.On, e.Details = "money:"+id, names[e.subject], map[string]any{"category": cat}
		e.WholeFarm = strings.HasPrefix(e.subject, "farm|")
		out = append(out, e)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := s.eachRow(ctx, `SELECT id, subject_type||'|'||subject_id, substr(created_at,1,10), text, created_at FROM written_notes WHERE farm_id=? AND substr(created_at,1,10)>=? AND deleted_at IS NULL`, args, func(sc interface{ Scan(...any) error }) error {
		e := LogEntry{Type: "note"}
		var id string
		if err := sc.Scan(&id, &e.subject, &e.Date, &e.Text, &e.createdAt); err != nil {
			return err
		}
		e.ID, e.On = "note:"+id, names[e.subject]
		out = append(out, e)
		return nil
	}); err != nil {
		return nil, err
	}
	kept := out[:0]
	want := strings.ToLower(strings.TrimSpace(f.About))
	for _, e := range out {
		if f.Type != "" && !strings.EqualFold(e.Type, f.Type) || want != "" && !strings.Contains(strings.ToLower(e.On+" "+e.Product), want) {
			continue
		}
		kept = append(kept, e)
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if kept[i].Date != kept[j].Date {
			return kept[i].Date > kept[j].Date
		}
		return kept[i].createdAt > kept[j].createdAt
	})
	return kept, nil
}

func (s *Store) eachRow(ctx context.Context, q string, args []any, each func(sc interface{ Scan(...any) error }) error) error {
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := each(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// LogChange is what to correct in an entry. There is no way to empty or remove anything: a missing field stays as it is.
type LogChange struct {
	Date        string
	Amount      float64
	AmountMinor int64
	Product     string
	Text        string
	About       string // money only: what it was for, or "farm" for the whole farm
}

// CorrectLog checks a correction against the entry as it is now, and makes it when save is set. It returns the entry before
// and after.
func (s *Store) CorrectLog(ctx context.Context, farmID, userID, currency, ref string, ch LogChange, save bool) (before, after LogEntry, err error) {
	kind, id, ok := strings.Cut(ref, ":")
	if !ok || id == "" {
		return before, after, Invalid("give the entry's id as logs or reminders gives it")
	}
	ch.Product, ch.Text, ch.About = strings.TrimSpace(ch.Product), strings.TrimSpace(ch.Text), strings.TrimSpace(ch.About)
	if ch.Amount < 0 || ch.AmountMinor < 0 || math.IsNaN(ch.Amount) || math.IsInf(ch.Amount, 0) {
		return before, after, Invalid("an amount can't be negative")
	}
	if ch == (LogChange{}) {
		return before, after, Invalid("say what to change")
	}
	if ch.About != "" && kind != "money" {
		return before, after, Invalid("what this entry is about can't be changed; only a cost or income can be moved to another plot, animal or flock")
	}
	if ch.Date != "" {
		if _, err := ParseDate(ch.Date); err != nil {
			return before, after, err
		}
		if kind != "reminder" && ch.Date > s.today(farmID) {
			return before, after, Invalid("the date can't be in the future")
		}
	}
	if kind == "reminder" {
		n, err := s.GetNote(ctx, farmID, id)
		if err != nil {
			return before, after, err
		}
		if n.Status != "open" {
			return before, after, Invalid("this reminder is already %s", n.Status)
		}
		if ch.Amount > 0 || ch.AmountMinor > 0 || ch.Product != "" {
			return before, after, Invalid("only the words and the day of a reminder can be changed")
		}
		before = LogEntry{ID: ref, Date: n.DueOn, Type: "reminder", On: n.SubjectLabel, Text: n.Title}
		after = before
		if ch.Text != "" {
			n.Title, after.Text = ch.Text, ch.Text
		}
		if ch.Date != "" {
			n.DueOn, after.Date = ch.Date, ch.Date
		}
		if save {
			_, err = s.UpdateNote(ctx, farmID, userID, id, n)
		}
		return before, after, err
	}
	all, err := s.Logbook(ctx, farmID, LogFilter{})
	if err != nil {
		return before, after, err
	}
	found := false
	for _, e := range all {
		if e.ID == ref {
			before, found = e, true
		}
	}
	if !found {
		return before, after, Invalid("no entry has that id: look it up with logs")
	}
	after = before
	if ch.Date != "" {
		after.Date = ch.Date
	}
	if ch.Text != "" {
		after.Text = ch.Text
	}
	date := func() *string {
		if ch.Date == "" {
			return nil
		}
		return &ch.Date
	}
	text := func() *string {
		if ch.Text == "" {
			return nil
		}
		return &ch.Text
	}
	switch kind {
	case "note":
		if ch.Date != "" || ch.Amount > 0 || ch.AmountMinor > 0 || ch.Product != "" {
			return before, after, Invalid("only the words of a note can be changed")
		}
		if save {
			_, err = s.UpdateWrittenNote(ctx, farmID, userID, id, ch.Text)
		}
	case "money":
		if ch.Amount > 0 || ch.Product != "" {
			return before, after, Invalid("only the money, the words and the day of this entry can be changed")
		}
		if ch.AmountMinor > 0 {
			after.AmountMinor = ch.AmountMinor
		}
		if ch.About != "" {
			if err := s.moveMoney(ctx, farmID, &after, ch.About); err != nil {
				return before, after, err
			}
		}
		if save {
			err = s.correctMoney(ctx, farmID, userID, id, after)
		}
	case "stock":
		if ch.Product != "" {
			return before, after, Invalid("which feed it was can't be changed here; the owner can correct that in the app")
		}
		if ch.AmountMinor > 0 && !strings.HasSuffix(before.Type, "bought") {
			return before, after, Invalid("this entry has no money")
		}
		ed := MoveEdit{Date: date(), Note: text()}
		if ch.Amount > 0 {
			after.Amount = ch.Amount
			if before.Unit == "kg" {
				ed.Kg = &ch.Amount
			} else {
				ed.Qty = &ch.Amount
			}
		}
		if ch.AmountMinor > 0 {
			after.AmountMinor = ch.AmountMinor
			ed.CostMinor = &ch.AmountMinor
		}
		if save {
			err = s.EditStockMove(ctx, farmID, userID, currency, id, ed, false)
		}
	default:
		data, err := s.logData(ctx, farmID, kind, id)
		if err != nil {
			return before, after, err
		}
		ed := Edit{Date: date(), Notes: text(), Data: map[string]any{}}
		if ch.Amount > 0 {
			key, _ := logAmount(kind, before.Type, data)
			switch {
			case kind == "store" && num(before.Details, "kg_moved") > 0:
				ed.QtyKg, after.Details = &ch.Amount, map[string]any{"kg_moved": ch.Amount}
			case key == "" || kind == "event" && fixedEventKeys[key] || kind != "event" && fixedLogKeys[key]:
				return before, after, Invalid("the amount of this entry can't be changed here; the owner can correct it in the app")
			case key == "count" && ch.Amount != math.Trunc(ch.Amount):
				return before, after, Invalid("the amount must be a whole number")
			default:
				ed.Data[key], after.Amount = ch.Amount, ch.Amount
			}
		}
		if ch.AmountMinor > 0 {
			key := logMoney(kind, before.Type)
			if key == "" {
				return before, after, Invalid("this entry has no money; add an expense or income for it")
			}
			ed.Data[key], after.AmountMinor = float64(ch.AmountMinor), ch.AmountMinor
		}
		if ch.Product != "" {
			key := "product"
			if kind == "event" {
				key = "product_name"
			}
			if data[key] == nil || kind == "event" && fixedEventKeys[key] || kind != "event" && fixedLogKeys[key] {
				return before, after, Invalid("the product of this entry can't be changed once saved; put what is right in text")
			}
			ed.Data[key], after.Product = ch.Product, ch.Product
		}
		if save {
			if kind == "event" {
				_, err = s.EditEvent(ctx, farmID, userID, currency, id, ed)
			} else {
				err = s.EditLog(ctx, farmID, userID, currency, kind, id, ed)
			}
		}
		return before, after, err
	}
	return before, after, err
}

func (s *Store) logData(ctx context.Context, farmID, kind, id string) (map[string]any, error) {
	table := "events"
	for _, l := range logSources {
		if l.kind == kind {
			table = l.table
		}
	}
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT data FROM `+table+` WHERE id=? AND farm_id=? AND voided_at IS NULL`, id, farmID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	data := map[string]any{}
	_ = json.Unmarshal([]byte(raw), &data)
	return data, err
}

// moveMoney puts a cost or income on the thing it was for.
func (s *Store) moveMoney(ctx context.Context, farmID string, e *LogEntry, about string) error {
	low := strings.ToLower(about)
	if low == "farm" || low == "the farm" || low == "the whole farm" {
		e.subject, e.On, e.WholeFarm = "farm|", "", true
		return nil
	}
	all, err := s.SaidSubjects(ctx, farmID)
	if err != nil {
		return err
	}
	fit, named := aboutSubjects(all, "expense", low)
	switch len(named) {
	case 0:
		return Invalid("nothing that can have this entry is called %q. It can be: %s", about, subjectList(fit))
	case 1:
		e.subject, e.On, e.WholeFarm = named[0].Type+"|"+named[0].ID, named[0].Name, false
		return nil
	}
	return Invalid("%q fits several: %s. Ask the owner which one", about, subjectList(named))
}

// correctMoney changes the amount, words, day and subject of a money entry that stands by itself.
func (s *Store) correctMoney(ctx context.Context, farmID, userID, id string, e LogEntry) error {
	linkType, linkID, _ := strings.Cut(e.subject, "|")
	return s.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE money_entries AS m SET amount_minor=?, description=?, date=?, link_type=?, link_id=? WHERE m.id=? AND m.farm_id=? AND`+ownMoney,
			e.AmountMinor, clipRunes(e.Text, 200), e.Date, linkType, linkID, id, farmID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return Invalid("this money belongs to another entry; correct that one")
		}
		return s.Audit(ctx, tx, farmID, userID, "money.update", "money", id, e.Text)
	})
}
