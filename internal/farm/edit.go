package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"strings"
)

// Correcting entries already saved: a wrong date, number, price or note. The entry stays where it is and
// everything it caused (head count, income, withdrawal dates) is worked out again.

// Edit is a correction. Data holds only what changes; a null value removes that detail.
type Edit struct {
	Date  *string        `json:"date"`
	Notes *string        `json:"notes"`
	QtyKg *float64       `json:"qty_kg"` // fodder and compost entries
	Data  map[string]any `json:"data"`
}

func (ed Edit) date(cur, today string) (string, error) {
	if ed.Date == nil || *ed.Date == "" {
		return cur, nil
	}
	if _, err := ParseDate(*ed.Date); err != nil {
		return cur, err
	}
	if *ed.Date > today {
		return cur, Invalid("the date can't be in the future")
	}
	return *ed.Date, nil
}

// merge applies the changed details, refusing the ones an entry can't change once saved.
func (ed Edit) merge(data map[string]any, fixed map[string]bool) error {
	for k, v := range ed.Data {
		if reflect.DeepEqual(data[k], v) {
			continue
		}
		if fixed[k] {
			return Invalid("%s can't be changed here; delete this entry and record it again", strings.ReplaceAll(k, "_", " "))
		}
		switch x := v.(type) {
		case nil:
			delete(data, k)
			continue
		case float64:
			if x < 0 || math.IsNaN(x) || math.IsInf(x, 0) {
				return Invalid("%s can't be negative", strings.ReplaceAll(k, "_", " "))
			}
		}
		data[k] = v
	}
	return nil
}

var fixedEventKeys = map[string]bool{"_undo": true, "created": true, "opening": true, "count_after": true, "product_id": true, "product_name": true,
	"withdrawal_until": true, "hatch_pct": true, "fertile_pct": true, "est_biomass_kg": true, "stage": true, "location_id": true, "status": true,
	"result": true, "inbreeding": true, "expected_due": true, "vaccine_id": true, "vaccine_name": true, "disease": true, "offspring": true,
	"sire_id": true, "sire_tag": true, "alive": true, "sex": true, "product": true}

// EditEvent corrects an entry in an animal's or flock's history.
func (s *Store) EditEvent(ctx context.Context, farmID, userID, currency, id string, ed Edit) (Event, error) {
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		e, err := s.getEvent(ctx, tx, farmID, id)
		if err != nil {
			return err
		}
		if e.VoidedAt != nil {
			return Invalid("this entry was deleted")
		}
		oldDate, oldCount, oldPrice, oldCost := e.Date, num(e.Data, "count"), num(e.Data, "price_minor"), num(e.Data, "cost_minor")
		oldAvg := num(e.Data, "avg_weight_g")
		if e.Date, err = ed.date(e.Date, s.today(farmID)); err != nil {
			return err
		}
		if err := ed.merge(e.Data, fixedEventKeys); err != nil {
			return err
		}
		if ed.Notes != nil {
			if n := clipRunes(strings.TrimSpace(*ed.Notes), 500); n != "" {
				e.Data["notes"] = n
			} else {
				delete(e.Data, "notes")
			}
		}
		if e.Type == "sale" || e.Type == "harvest" || e.Type == "slaughter" {
			if err := cleanBuyer(e.Data); err != nil {
				return err
			}
		}
		res := EventResult{}
		a := applier{s: s, ctx: ctx, tx: tx, farmID: farmID, userID: userID, currency: currency, e: &e, res: &res}
		created, _ := e.Data["created"].([]any)
		opening, _ := e.Data["opening"].(bool)
		if oldCount != num(e.Data, "count") {
			if len(created) > 0 {
				return Invalid("this entry created new records, so its count can't be changed")
			}
			if err := a.recount(oldCount, opening); err != nil {
				return err
			}
		}
		switch e.Type {
		case "weigh":
			if num(e.Data, "weight_kg") <= 0 && num(e.Data, "avg_weight_g") <= 0 {
				return Invalid("enter the weight")
			}
		case "production":
			if num(e.Data, "qty") <= 0 && e.SubjectType == "animal" {
				return Invalid("enter the quantity")
			}
		case "candling":
			set, fertile := num(e.Data, "eggs_set"), num(e.Data, "fertile")
			if fertile > set {
				return Invalid("fertile eggs cannot be more than eggs set")
			}
			if set > 0 {
				e.Data["fertile_pct"] = round1(fertile * 100 / set)
			}
		case "sample":
			n, w := num(e.Data, "sample_count"), num(e.Data, "sample_weight_g")
			if n < 1 || w <= 0 {
				return Invalid("enter the number of fish sampled and their total weight in grams")
			}
			e.Data["avg_weight_g"] = round1(w / n)
		}
		if bio, avg := num(e.Data, "est_biomass_kg"), num(e.Data, "avg_weight_g"); bio > 0 && oldAvg > 0 && avg != oldAvg {
			e.Data["est_biomass_kg"] = round1(bio / oldAvg * avg)
		}

		if err := a.moveDate(oldDate, created, opening); err != nil {
			return err
		}

		// The income it recorded: a changed price cancels the old amount and records the new one.
		undo, _ := e.Data["_undo"].(map[string]any)
		moneyID, _ := undo["money_id"].(string)
		if newPrice := num(e.Data, "price_minor"); newPrice != oldPrice {
			cat, desc, err := a.saleCategory()
			if err != nil {
				return err
			}
			if moneyID != "" {
				if _, err := tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason='entry corrected' WHERE id=? AND farm_id=? AND voided_at IS NULL`, s.stamp(), moneyID, farmID); err != nil {
					return err
				}
				delete(undo, "money_id")
			}
			if err := a.income(cat, e.SubjectType, e.SubjectID, desc); err != nil {
				return err
			}
		} else if num(e.Data, "cost_minor") != oldCost {
			if moneyID != "" {
				if _, err := tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason='entry corrected' WHERE id=? AND farm_id=? AND voided_at IS NULL`, s.stamp(), moneyID, farmID); err != nil {
					return err
				}
				delete(undo, "money_id")
			}
			if err := a.work(); err != nil {
				return err
			}
		} else if moneyID != "" && e.Date != oldDate {
			if _, err := tx.ExecContext(ctx, `UPDATE money_entries SET date=? WHERE id=? AND farm_id=?`, e.Date, moneyID, farmID); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(e.Data)
		if err != nil || len(raw) > 16<<10 {
			return Invalid("details are too large")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE events SET date=?, data=? WHERE id=? AND farm_id=?`, e.Date, string(raw), id, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "event.edit", e.SubjectType, e.SubjectID, id+" "+e.Type)
	})
	if err != nil {
		return Event{}, err
	}
	return s.getEvent(ctx, s.DB, farmID, id)
}

// saleCategory is the income category and description of an entry that sells something.
func (a *applier) saleCategory() (string, string, error) {
	e := a.e
	switch {
	case e.SubjectType == "animal" && e.Type == "sale":
		return "animal_sale", "Sale of " + e.SubjectTag, nil
	case e.SubjectType == "animal" && e.Type == "slaughter":
		return "meat_sale", "Meat from " + e.SubjectTag, nil
	case e.SubjectType == "batch" && (e.Type == "sale" || e.Type == "harvest"):
		b, err := a.s.getBatchTx(a.ctx, a.tx, a.farmID, e.SubjectID)
		if err != nil {
			return "", "", err
		}
		sp, err := a.s.SpeciesFor(a.ctx, a.tx, a.farmID, b.SpeciesID)
		if err != nil {
			return "", "", err
		}
		cat := "animal_sale"
		if strings.HasPrefix(sp.Category, "fish") {
			cat = "fish_sale"
		} else if sp.Category == "poultry" {
			cat = "bird_sale"
		}
		verb := map[string]string{"sale": "Sale", "harvest": "Harvest"}[e.Type]
		return cat, fmt.Sprintf("%s of %d from %s", verb, int(num(e.Data, "count")), b.Tag), nil
	}
	return "", "", Invalid("only a sale has a price")
}

// recount corrects a flock's head count after an entry's number changed.
func (a *applier) recount(old float64, opening bool) error {
	e := a.e
	n, err := a.count("count")
	if err != nil {
		return err
	}
	if e.SubjectType != "batch" {
		return nil
	}
	diff := n - int(old) // birds or fish added
	removal := e.Type == "death" || e.Type == "cull" || e.Type == "sale" || e.Type == "harvest"
	switch {
	case removal:
		diff = -diff
	case e.Type != "stock" && e.Type != "hatch":
		return nil
	}
	if n == 0 && (e.Type == "death" || e.Type == "cull" || e.Type == "stock") {
		return Invalid("enter how many, or delete the entry instead")
	}
	b, err := a.s.getBatchTx(a.ctx, a.tx, a.farmID, e.SubjectID)
	if err != nil {
		return err
	}
	live := b.LiveCount + diff
	if live < 0 {
		return Invalid("%s only has %d left", b.Tag, b.LiveCount)
	}
	if _, err := a.tx.ExecContext(a.ctx, `UPDATE batches SET live_count=? WHERE id=? AND farm_id=?`, live, b.ID, a.farmID); err != nil {
		return err
	}
	undo, _ := e.Data["_undo"].(map[string]any)
	if !opening { // the opening count has no undo: the count itself is the start
		delta := num(undo, "count_delta")
		if set := old - delta; e.Type == "hatch" && num(e.Data, "hatch_pct") > 0 && set > 0 {
			e.Data["hatch_pct"] = round1(float64(n) * 100 / set)
		}
		a.undo("count_delta", delta+float64(diff))
		e.Data["count_after"] = num(e.Data, "count_after") + float64(diff)
	}
	if removal && live == 0 && b.Status == "active" {
		return a.setStatus("batches", b.ID, b.Status, "closed")
	}
	if was, ok := undo["status"].(string); ok && removal && live > 0 && b.Status == "closed" {
		// It had emptied the flock; with fewer lost or sold the flock is still running.
		if _, err := a.tx.ExecContext(a.ctx, `UPDATE batches SET status=? WHERE id=? AND farm_id=?`, was, b.ID, a.farmID); err != nil {
			return err
		}
		delete(undo, "status")
	}
	return nil
}

// moveDate shifts everything that was worked out from the entry's old date.
func (a *applier) moveDate(old string, created []any, opening bool) error {
	e := a.e
	if e.Date == old {
		return nil
	}
	shift := daysBetween(old, e.Date)
	if w, ok := e.Data["withdrawal_until"].(map[string]any); ok {
		for k, v := range w {
			if d, ok := v.(string); ok {
				w[k] = addDays(d, shift)
			}
		}
	}
	exec := func(q string, args ...any) error {
		_, err := a.tx.ExecContext(a.ctx, q, args...)
		return err
	}
	switch e.Type {
	case "service":
		due, _ := e.Data["expected_due"].(string)
		if due == "" {
			return nil
		}
		next := addDays(due, shift)
		e.Data["expected_due"] = next
		// A pregnancy check worked its due date out from this service.
		return exec(`UPDATE events SET data=json_set(data,'$.expected_due',?) WHERE farm_id=? AND subject_type='animal' AND subject_id=? AND type='preg_check'
			AND voided_at IS NULL AND json_extract(data,'$.expected_due')=?`, next, a.farmID, e.SubjectID, due)
	case "birth":
		for _, c := range created {
			tag, _ := c.(string)
			if err := exec(`UPDATE animals SET dob=? WHERE farm_id=? AND tag=? AND dam_id=? AND dob=?`, e.Date, a.farmID, tag, e.SubjectID, old); err != nil {
				return err
			}
			if err := exec(`UPDATE batches SET start_date=? WHERE farm_id=? AND tag=? AND dam_id=? AND start_date=?`, e.Date, a.farmID, tag, e.SubjectID, old); err != nil {
				return err
			}
		}
	case "stock":
		if opening {
			return exec(`UPDATE batches SET start_date=?, born_on=CASE WHEN born_on>? THEN ? ELSE born_on END WHERE id=? AND farm_id=?`, e.Date, e.Date, e.Date, e.SubjectID, a.farmID)
		}
	}
	return nil
}

// ---------- Work on plots, hives, stores and house plants ----------

// logKind says where one kind of work is kept and what money it makes.
type logKind struct{ table, owner, audit string }

var logKinds = map[string]logKind{
	"plot":       {"plot_logs", "plot_id", "plot"},
	"hive":       {"hive_logs", "hive_id", "hive"},
	"store":      {"store_logs", "store_id", "store"},
	"houseplant": {"houseplant_logs", "houseplant_id", "houseplant"},
}

var fixedLogKeys = map[string]bool{"site": true, "status": true, "queen_seen": true, "eggs_seen": true, "strength": true, "end_season": true,
	"plot_crop_id": true, "child_id": true, "dose": true, "unit": true,
	"change": true, "crop_name": true, "tree_key": true, "replanted_with": true, "replanted_name": true, "replanted_key": true}

// EditLog corrects a saved entry of work: kind is plot, hive, store or houseplant.
func (s *Store) EditLog(ctx context.Context, farmID, userID, currency, kind, id string, ed Edit) error {
	k, ok := logKinds[kind]
	if !ok {
		return ErrNotFound
	}
	var stored FarmStore
	if kind == "store" { // read before the transaction: what is left limits the change
		l, err := s.getStoreLog(ctx, farmID, id)
		if err != nil {
			return err
		}
		if stored, err = s.GetStore(ctx, farmID, l.StoreID); err != nil {
			return err
		}
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var owner, typ, date, raw, notes string
		var voided *string
		err := tx.QueryRowContext(ctx, `SELECT `+k.owner+`, type, date, data, notes, voided_at FROM `+k.table+` WHERE id=? AND farm_id=?`, id, farmID).
			Scan(&owner, &typ, &date, &raw, &notes, &voided)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if voided != nil {
			return Invalid("this entry was deleted")
		}
		if typ == "split" {
			return Invalid("a split created a new hive; change that hive instead")
		}
		data := map[string]any{}
		_ = json.Unmarshal([]byte(raw), &data)
		oldDate := date
		if date, err = ed.date(date, s.today(farmID)); err != nil {
			return err
		}
		before := maps.Clone(data)
		if err := ed.merge(data, fixedLogKeys); err != nil {
			return err
		}
		if kind == "plot" && typ == "harvest" && len(ed.Data) > 0 {
			if err := recheckHarvest(before, data); err != nil {
				return err
			}
		}
		if ed.Notes != nil {
			notes = clipRunes(strings.TrimSpace(*ed.Notes), 2000)
		}
		if kind == "hive" && typ == "harvest" && num(data, "honey_kg")+num(data, "wax_kg")+num(data, "pollen_kg")+num(data, "propolis_g") == 0 {
			return Invalid("give how much honey, wax, pollen or propolis was taken")
		}
		if typ == treeLog {
			if err := checkTreeNumbers(data); err != nil {
				return err
			}
			if num(data, "replanted") > 0 && dataStr(data, "replanted_with") == "" { // replaced after all
				data["replanted_with"], data["replanted_name"], data["replanted_key"] = "same", data["crop_name"], data["tree_key"]
			}
		}
		if num(data, "honey_kg") > 500 || num(data, "withdrawal_days") > 365 {
			return Invalid("a number is too large")
		}
		if ed.QtyKg != nil && kind == "store" {
			if err := s.editStoreQty(ctx, tx, id, typ, stored, *ed.QtyKg); err != nil {
				return err
			}
		}
		out, err := json.Marshal(data)
		if err != nil || len(out) > 8<<10 {
			return Invalid("details are too large")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE `+k.table+` SET date=?, data=?, notes=? WHERE id=?`, date, string(out), notes, id); err != nil {
			return err
		}
		if typ == treeLog && len(ed.Data) > 0 {
			if err := s.treesStillAdd(ctx, tx, farmID, owner, data); err != nil {
				return err
			}
		}
		if kind == "hive" && typ == "queen" && date != oldDate && textField(data, "born_on") == "" {
			// Her age is counted from this entry, unless a newer queen has replaced her.
			if _, err := tx.ExecContext(ctx, `UPDATE hives SET queen_born_on=? WHERE id=? AND queen_born_on=?`, date, owner, oldDate); err != nil {
				return err
			}
		}
		if err := s.editLogMoney(ctx, tx, farmID, userID, currency, kind, typ, id, owner, date, data, stored); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, k.audit+".edit", k.audit, owner, id+" "+typ)
	})
}

func (s *Store) editStoreQty(ctx context.Context, tx *sql.Tx, id, typ string, st FarmStore, qty float64) error {
	var old float64
	if err := tx.QueryRowContext(ctx, `SELECT qty_kg FROM store_logs WHERE id=?`, id).Scan(&old); err != nil {
		return err
	}
	if qty == old {
		return nil
	}
	if old == 0 || qty <= 0 || qty > 1e7 {
		return Invalid("give how many kg")
	}
	taken := qty - old // more leaves the store
	switch {
	case typ == "harvest", typ == "add" && st.Group != "compost":
		taken = old - qty
	case typ == "add":
		taken = 0 // raw material going into a compost heap isn't what is left of it
	}
	if taken > st.LeftKg+0.05 {
		return Invalid("%s has only %s kg left", st.Code, fmtKg(st.LeftKg))
	}
	_, err := tx.ExecContext(ctx, `UPDATE store_logs SET qty_kg=? WHERE id=?`, qty, id)
	return err
}

// editLogMoney keeps the cost or income an entry recorded in step with it.
func (s *Store) editLogMoney(ctx context.Context, tx *sql.Tx, farmID, userID, currency, kind, typ, id, owner, date string, data map[string]any, st FarmStore) error {
	m := MoneyEntry{Kind: "running", Currency: currency, Date: date, LinkType: kind, LinkID: owner, SourceEventID: &id, AmountMinor: int64(num(data, "cost_minor"))}
	code := ""
	switch kind + " " + typ {
	case "plot harvest":
		m.Kind, m.Category, m.AmountMinor = "income", "crop_sale", int64(num(data, "price_minor"))
	case "plot fertilizer":
		m.Category = "fertilizer"
	case "plot spray":
		m.Category = "crop_protection"
	case "plot labour", "plot ploughing":
		m.Category = "labour"
	case "plot sowing":
		m.Category = "seeds"
	case "hive harvest":
		m.Kind, m.Category, m.AmountMinor = "income", "honey", int64(num(data, "price_minor"))
		if num(data, "honey_kg") == 0 {
			m.Category = "bee_products"
		}
	case "hive loss":
		m.Kind, m.Category, m.AmountMinor = "income", "bee_colony_sale", int64(num(data, "price_minor"))
	case "hive feed":
		m.Category = "bee_feed"
	case "hive treatment":
		m.Category = "medicine"
	case "hive queen":
		m.Category = "bee_colonies"
	case "store sell":
		m.Kind, m.AmountMinor = "income", int64(num(data, "price_minor"))
		m.Category = map[string]string{"vermicompost": "vermicompost", "compost": "compost"}[st.Kind]
		if m.Category == "" {
			m.Category = "fodder_sale"
		}
	case "store add":
		m.Category = "fodder"
		if st.Group == "compost" {
			m.Category = "compost_material"
		}
	default:
		if kind != "houseplant" {
			return nil
		}
		if m.Category = plantCost(typ); m.Category == "" {
			m.Category = "pots_soil"
		}
		if typ == "harvest" {
			m.Kind, m.Category, m.AmountMinor = "income", "plant_sale", int64(num(data, "price_minor"))
		}
	}
	if kind == "store" {
		m.LinkType, m.LinkID, code = "farm", "", st.Code
	}
	var moneyID string
	err := tx.QueryRowContext(ctx, `SELECT id FROM money_entries WHERE farm_id=? AND source_event_id=? AND voided_at IS NULL LIMIT 1`, farmID, id).Scan(&moneyID)
	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return err
	case moneyID != "" && m.AmountMinor <= 0:
		_, err = tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason='entry corrected' WHERE id=?`, s.stamp(), moneyID)
		return err
	case moneyID != "":
		_, err = tx.ExecContext(ctx, `UPDATE money_entries SET amount_minor=?, date=? WHERE id=?`, m.AmountMinor, date, moneyID)
		return err
	case m.AmountMinor <= 0:
		return nil
	}
	if code == "" {
		table := map[string]string{"plot": "plots", "hive": "hives", "houseplant": "houseplants"}[kind]
		if err := tx.QueryRowContext(ctx, `SELECT code FROM `+table+` WHERE id=?`, owner).Scan(&code); err != nil {
			return err
		}
	}
	m.Description = fmt.Sprintf("%s%s, %s", strings.ToUpper(typ[:1]), typ[1:], code)
	_, err = s.insertMoney(ctx, tx, farmID, userID, m)
	return err
}

// ---------- Stock ----------

// UpdateStockItem changes a stock item: its name, unit, which animals it is for and what a bag weighs.
func (s *Store) UpdateStockItem(ctx context.Context, farmID, userID, id string, it StockItem) error {
	it.Name, it.Unit = strings.TrimSpace(it.Name), strings.TrimSpace(it.Unit)
	if it.Name == "" || it.Unit == "" {
		return Invalid("enter a name and a unit (kg, bag, litre...)")
	}
	if it.KgPerUnit < 0 || it.KgPerUnit > 10000 {
		return Invalid("the weight of one %s must be between 0 and 10,000 kg", it.Unit)
	}
	if it.LowDaysThreshold <= 0 || it.LowDaysThreshold > 365 {
		it.LowDaysThreshold = 7
	}
	if it.SpeciesID != "" {
		if _, err := s.SpeciesFor(ctx, s.DB, farmID, it.SpeciesID); err != nil {
			return err
		}
	}
	if err := s.checkAlsoFor(ctx, farmID, &it); err != nil {
		return err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE stock_items SET name=?, unit=?, species_id=?, kg_per_unit=?, low_days_threshold=?, also_for=? WHERE id=? AND farm_id=?`,
		it.Name, it.Unit, it.SpeciesID, it.KgPerUnit, it.LowDaysThreshold, it.AlsoFor, id, farmID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return s.Audit(ctx, s.DB, farmID, userID, "stock.edit_item", "stock_item", id, it.Name)
}

// MoveEdit corrects stock that came in or went out.
type MoveEdit struct {
	Date      *string  `json:"date"`
	Qty       *float64 `json:"qty"`
	Kg        *float64 `json:"kg"` // instead of qty, for something counted in bags
	CostMinor *int64   `json:"cost_minor"`
	Note      *string  `json:"note"`
}

// EditStockMove corrects one movement of stock; with remove it is taken out, along with its cost.
func (s *Store) EditStockMove(ctx context.Context, farmID, userID, currency, id string, ed MoveEdit, remove bool) error {
	return s.withTx(ctx, func(tx *sql.Tx) error {
		var mv StockMove
		var moneyID sql.NullString
		var name, kind string
		var it StockItem
		err := tx.QueryRowContext(ctx, `SELECT m.item_id, m.date, m.direction, m.qty, m.money_entry_id, m.link_type, m.link_id, m.note, i.name, i.kind, i.unit, i.kg_per_unit
			FROM stock_moves m JOIN stock_items i ON i.id=m.item_id WHERE m.id=? AND m.farm_id=?`, id, farmID).
			Scan(&mv.ItemID, &mv.Date, &mv.Direction, &mv.Qty, &moneyID, &mv.LinkType, &mv.LinkID, &mv.Note, &name, &kind, &it.Unit, &it.KgPerUnit)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if mv.Date, err = (Edit{Date: ed.Date}).date(mv.Date, s.today(farmID)); err != nil {
			return err
		}
		if ed.Qty != nil {
			mv.Qty = *ed.Qty
		}
		if ed.Kg != nil {
			if mv.Qty, err = kgToUnits(it, *ed.Kg); err != nil {
				return err
			}
		}
		if !(mv.Qty > 0) || mv.Qty > 1e9 {
			return Invalid("quantity must be more than zero")
		}
		if ed.Note != nil {
			mv.Note = clipRunes(strings.TrimSpace(*ed.Note), 500)
		}
		if remove {
			_, err = tx.ExecContext(ctx, `DELETE FROM stock_moves WHERE id=?`, id)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE stock_moves SET date=?, qty=?, note=? WHERE id=?`, mv.Date, mv.Qty, mv.Note, id)
		}
		if err != nil {
			return err
		}
		var left float64
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE direction WHEN 'in' THEN qty ELSE -qty END),0) FROM stock_moves WHERE item_id=?`, mv.ItemID).Scan(&left); err != nil {
			return err
		}
		if left < -1e-6 {
			return Invalid("more %s has been used than that would leave; correct the entries of use first", name)
		}
		switch {
		case remove && moneyID.Valid, moneyID.Valid && ed.CostMinor != nil && *ed.CostMinor <= 0:
			_, err = tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason='entry corrected' WHERE id=? AND voided_at IS NULL`, s.stamp(), moneyID.String)
			if err == nil && !remove {
				_, err = tx.ExecContext(ctx, `UPDATE stock_moves SET money_entry_id=NULL WHERE id=?`, id)
			}
		case moneyID.Valid:
			_, err = tx.ExecContext(ctx, `UPDATE money_entries SET date=?, amount_minor=COALESCE(?,amount_minor), description=? WHERE id=?`,
				mv.Date, ed.CostMinor, fmt.Sprintf("%g × %s", roundStock(it, mv.Qty), name), moneyID.String)
		case !remove && mv.Direction == "in" && ed.CostMinor != nil && *ed.CostMinor > 0:
			cat := map[string]string{"feed": "feed", "medicine": "medicine", "bedding": "bedding"}[kind]
			if cat == "" {
				cat = "other"
			}
			var m MoneyEntry
			m, err = s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{Kind: "running", Category: cat, AmountMinor: *ed.CostMinor, Currency: currency,
				Date: mv.Date, Description: fmt.Sprintf("%g × %s", roundStock(it, mv.Qty), name), LinkType: mv.LinkType, LinkID: mv.LinkID})
			if err == nil {
				_, err = tx.ExecContext(ctx, `UPDATE stock_moves SET money_entry_id=? WHERE id=?`, m.ID, id)
			}
		}
		if err != nil {
			return err
		}
		what := "stock.edit_move"
		if remove {
			what = "stock.delete_move"
		}
		return s.Audit(ctx, tx, farmID, userID, what, "stock_item", mv.ItemID, fmt.Sprintf("%s %g", mv.Direction, mv.Qty))
	})
}
