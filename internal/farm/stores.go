package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// StoreLogTypes are what can be done to a compost heap or fodder store.
var StoreLogTypes = []string{"water", "turn", "add", "harvest", "use", "sell", "spoil", "note"}

// FarmStore is one vermicompost bed, compost heap or fodder store, with figures worked out from its log.
type FarmStore struct {
	ID        string  `json:"id"`
	Code      string  `json:"code"`
	Kind      string  `json:"kind"`
	Name      string  `json:"name"`
	Site      string  `json:"site"`
	Crop      string  `json:"crop"`
	StartedOn string  `json:"started_on"`
	ReadyOn   *string `json:"ready_on"`
	InputKg   float64 `json:"input_kg"`
	WormsKg   float64 `json:"worms_kg"`
	Status    string  `json:"status"`
	Notes     string  `json:"notes"`
	CreatedAt string  `json:"created_at"`

	// Worked out, not stored.
	Group       string  `json:"group"`            // compost | fodder
	Fodder      string  `json:"fodder,omitempty"` // green | dry
	KindName    string  `json:"kind_name"`
	Icon        string  `json:"icon"`
	Stage       string  `json:"stage"` // making, ready, in_use, empty, closed
	AgeDays     int     `json:"age_days"`
	MadeKg      float64 `json:"made_kg"` // compost harvested, or fodder made, bought or added
	UsedKg      float64 `json:"used_kg"`
	SoldKg      float64 `json:"sold_kg"`
	SpoiltKg    float64 `json:"spoilt_kg"`
	LeftKg      float64 `json:"left_kg"`
	UsePerDayKg float64 `json:"use_per_day_kg"` // over the last 14 days
	LastWater   string  `json:"last_water,omitempty"`
	LastTurn    string  `json:"last_turn,omitempty"`
	NextWater   string  `json:"next_water,omitempty"`
	NextTurn    string  `json:"next_turn,omitempty"`
}

// StoreLog is one entry against a heap or store.
type StoreLog struct {
	ID            string         `json:"id"`
	StoreID       string         `json:"store_id"`
	Type          string         `json:"type"`
	Date          string         `json:"date"`
	QtyKg         float64        `json:"qty_kg"`
	Data          map[string]any `json:"data"`
	Notes         string         `json:"notes"`
	CreatedBy     string         `json:"created_by"`
	CreatedByName string         `json:"created_by_name"`
	CreatedAt     string         `json:"created_at"`
	VoidedAt      *string        `json:"voided_at"`
	VoidReason    string         `json:"void_reason"`
}

const storeCols = `id, code, kind, name, site, crop, started_on, ready_on, input_kg, worms_kg, status, notes, created_at`

func scanStore(sc interface{ Scan(...any) error }) (FarmStore, error) {
	var st FarmStore
	err := sc.Scan(&st.ID, &st.Code, &st.Kind, &st.Name, &st.Site, &st.Crop, &st.StartedOn, &st.ReadyOn, &st.InputKg, &st.WormsKg, &st.Status, &st.Notes, &st.CreatedAt)
	return st, err
}

func (s *Store) validateStore(farmID string, st *FarmStore, creating bool) error {
	st.Name, st.Site, st.Crop, st.Notes = strings.TrimSpace(st.Name), strings.TrimSpace(st.Site), strings.TrimSpace(st.Crop), strings.TrimSpace(st.Notes)
	k, ok := catalog.GetStoreKind(st.Kind)
	if !ok {
		return Invalid("unknown kind %q: use vermicompost, compost, silage, hay, straw or green_fodder", st.Kind)
	}
	if len(st.Name) > 60 || len(st.Site) > 80 || len(st.Crop) > 80 || len(st.Notes) > 1000 {
		return Invalid("a field is too long")
	}
	if st.InputKg < 0 || st.WormsKg < 0 || st.InputKg > 1e7 || st.WormsKg > 1e4 {
		return Invalid("amounts must be between 0 and 10,000 tonnes")
	}
	today := s.today(farmID)
	if st.StartedOn == "" {
		st.StartedOn = today
	}
	if _, err := ParseDate(st.StartedOn); err != nil {
		return Invalid("start date: use a date like 2026-03-01")
	}
	if st.StartedOn > today {
		return Invalid("the start date can't be in the future")
	}
	if st.ReadyOn != nil && strings.TrimSpace(*st.ReadyOn) == "" {
		st.ReadyOn = nil
	}
	if st.ReadyOn != nil {
		if _, err := ParseDate(*st.ReadyOn); err != nil {
			return Invalid("ready date: use a date like 2026-03-01")
		}
	} else if creating && k.ReadyDays > 0 {
		r := addDays(st.StartedOn, k.ReadyDays)
		st.ReadyOn = &r
	}
	if st.Status == "" {
		st.Status = "active"
	}
	if st.Status != "active" && st.Status != "closed" {
		return Invalid("status is active or closed")
	}
	return nil
}

// CreateStore adds a compost heap (CMP-01 ...) or fodder store (FOD-01 ...). Its ready date comes from
// the kind unless one is given.
func (s *Store) CreateStore(ctx context.Context, farmID, userID string, st FarmStore) (FarmStore, error) {
	if err := s.validateStore(farmID, &st, true); err != nil {
		return st, err
	}
	k, _ := catalog.GetStoreKind(st.Kind)
	prefix, key := "CMP", "store_compost"
	if k.Group == "fodder" {
		prefix, key = "FOD", "store_fodder"
	}
	st.ID = NewID()
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		_, code, err := freeNumber(ctx, tx, farmID, key, 0, "stores", "code", func(n int) string { return LocationCode(prefix, n) })
		if err != nil {
			return err
		}
		st.Code = code
		if _, err := tx.ExecContext(ctx, `INSERT INTO stores(id,farm_id,code,kind,name,site,crop,started_on,ready_on,input_kg,worms_kg,status,notes,created_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, st.ID, farmID, st.Code, st.Kind, st.Name, st.Site, st.Crop, st.StartedOn, st.ReadyOn,
			st.InputKg, st.WormsKg, st.Status, st.Notes, s.stamp()); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "store.create", "store", st.ID, st.Code)
	})
	if err != nil {
		return st, err
	}
	return s.GetStore(ctx, farmID, st.ID)
}

// UpdateStore changes a heap's or store's details (not its code or kind).
func (s *Store) UpdateStore(ctx context.Context, farmID, userID, id string, st FarmStore) (FarmStore, error) {
	cur, err := s.GetStore(ctx, farmID, id)
	if err != nil {
		return st, err
	}
	st.Kind = cur.Kind
	if err := s.validateStore(farmID, &st, false); err != nil {
		return st, err
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE stores SET name=?, site=?, crop=?, started_on=?, ready_on=?, input_kg=?, worms_kg=?, status=?, notes=?
			WHERE id=? AND farm_id=?`, st.Name, st.Site, st.Crop, st.StartedOn, st.ReadyOn, st.InputKg, st.WormsKg, st.Status, st.Notes, id, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "store.update", "store", id, cur.Code)
	})
	if err != nil {
		return st, err
	}
	return s.GetStore(ctx, farmID, id)
}

// GetStore returns one heap or store with its figures.
func (s *Store) GetStore(ctx context.Context, farmID, id string) (FarmStore, error) {
	st, err := scanStore(s.DB.QueryRowContext(ctx, `SELECT `+storeCols+` FROM stores WHERE id=? AND farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return st, ErrNotFound
	}
	if err != nil {
		return st, err
	}
	ps := []*FarmStore{&st}
	return st, s.fillStores(ctx, farmID, ps)
}

// ListStores returns every heap and store, the ones still in use first.
func (s *Store) ListStores(ctx context.Context, farmID string) ([]FarmStore, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+storeCols+` FROM stores WHERE farm_id=? ORDER BY code`, farmID)
	if err != nil {
		return nil, err
	}
	out := []FarmStore{}
	for rows.Next() {
		st, err := scanStore(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, st)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ps := make([]*FarmStore, len(out))
	for i := range out {
		ps[i] = &out[i]
	}
	if err := s.fillStores(ctx, farmID, ps); err != nil {
		return nil, err
	}
	rank := map[string]int{"ready": 0, "in_use": 1, "making": 2, "empty": 3, "closed": 4}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Stage] < rank[out[j].Stage] })
	return out, nil
}

// fillStores works out what is left, the stage, the daily use and when to water or turn.
func (s *Store) fillStores(ctx context.Context, farmID string, ps []*FarmStore) error {
	if len(ps) == 0 {
		return nil
	}
	today := s.today(farmID)
	byID := map[string]*FarmStore{}
	for _, st := range ps {
		byID[st.ID] = st
		k, _ := catalog.GetStoreKind(st.Kind)
		st.Group, st.Fodder, st.KindName, st.Icon = k.Group, k.Fodder, k.Name, k.Icon
		if st.Group == "fodder" {
			st.MadeKg = st.InputKg // fodder made or bought when the store was started
		}
		st.AgeDays = daysBetween(st.StartedOn, today)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT store_id, type, date, qty_kg FROM store_logs WHERE farm_id=? AND voided_at IS NULL ORDER BY date`, farmID)
	if err != nil {
		return err
	}
	defer rows.Close()
	harvested := map[string]bool{}
	recentUse := map[string]float64{}
	from := addDays(today, -13)
	for rows.Next() {
		var id, typ, date string
		var qty float64
		if err := rows.Scan(&id, &typ, &date, &qty); err != nil {
			return err
		}
		st := byID[id]
		if st == nil {
			continue
		}
		switch typ {
		case "water":
			st.LastWater = date
		case "turn":
			st.LastTurn = date
		case "add":
			if st.Group == "fodder" {
				st.MadeKg += qty
			}
		case "harvest":
			st.MadeKg += qty
			harvested[id] = true
		case "use":
			st.UsedKg += qty
			if date >= from {
				recentUse[id] += qty
			}
		case "sell":
			st.SoldKg += qty
		case "spoil":
			st.SpoiltKg += qty
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, st := range ps {
		k, _ := catalog.GetStoreKind(st.Kind)
		st.LeftKg = math.Max(0, round1(st.MadeKg-st.UsedKg-st.SoldKg-st.SpoiltKg))
		st.MadeKg, st.UsedKg, st.SoldKg, st.SpoiltKg = round1(st.MadeKg), round1(st.UsedKg), round1(st.SoldKg), round1(st.SpoiltKg)
		days := 14
		if st.AgeDays+1 < days {
			days = st.AgeDays + 1
		}
		st.UsePerDayKg = round1(recentUse[st.ID] / float64(days))
		ready := st.ReadyOn == nil || *st.ReadyOn <= today
		switch {
		case st.Status == "closed":
			st.Stage = "closed"
		case st.Group == "compost" && !harvested[st.ID]:
			st.Stage = map[bool]string{true: "ready", false: "making"}[ready]
		case st.Group == "fodder" && !ready:
			st.Stage = "making"
		case st.LeftKg <= 0:
			st.Stage = "empty"
		case st.UsedKg > 0 || st.SoldKg > 0 || st.Group == "compost":
			st.Stage = "in_use"
		default:
			st.Stage = "ready"
		}
		if st.Stage == "making" || (st.Group == "compost" && st.Stage == "ready") {
			base := st.StartedOn
			if k.WaterEveryDays > 0 {
				if st.LastWater > base {
					base = st.LastWater
				}
				st.NextWater = addDays(base, k.WaterEveryDays)
			}
			base = st.StartedOn
			if k.TurnEveryDays > 0 && st.Stage == "making" {
				if st.LastTurn > base {
					base = st.LastTurn
				}
				st.NextTurn = addDays(base, k.TurnEveryDays)
			}
		}
	}
	return nil
}

const storeLogCols = `l.id, l.store_id, l.type, l.date, l.qty_kg, l.data, l.notes, l.created_by, COALESCE(u.name,''), l.created_at, l.voided_at, l.void_reason`

func scanStoreLog(sc interface{ Scan(...any) error }) (StoreLog, error) {
	var l StoreLog
	var raw string
	err := sc.Scan(&l.ID, &l.StoreID, &l.Type, &l.Date, &l.QtyKg, &raw, &l.Notes, &l.CreatedBy, &l.CreatedByName, &l.CreatedAt, &l.VoidedAt, &l.VoidReason)
	l.Data = map[string]any{}
	_ = json.Unmarshal([]byte(raw), &l.Data)
	return l, err
}

// AddStoreLog records watering, turning, adding, harvesting, using, selling or losing material.
// A sale with a price adds income; a cost on adding (bought fodder, dung, worms) adds a running cost.
func (s *Store) AddStoreLog(ctx context.Context, farmID, userID, currency string, l StoreLog) (StoreLog, error) {
	if len(l.ID) > 64 {
		return l, Invalid("id too long")
	}
	if l.ID != "" {
		if got, err := s.getStoreLog(ctx, farmID, l.ID); err == nil {
			return got, nil // offline retry: already saved
		}
	} else {
		l.ID = NewID()
	}
	valid := false
	for _, t := range StoreLogTypes {
		valid = valid || t == l.Type
	}
	if !valid {
		return l, Invalid("unknown entry %q", l.Type)
	}
	if l.Date == "" {
		l.Date = s.today(farmID)
	}
	if _, err := ParseDate(l.Date); err != nil {
		return l, err
	}
	if l.Date > s.today(farmID) {
		return l, Invalid("the date can't be in the future")
	}
	st, err := s.GetStore(ctx, farmID, l.StoreID)
	if err != nil {
		return l, err
	}
	if l.Data == nil {
		l.Data = map[string]any{}
	}
	if l.QtyKg < 0 || l.QtyKg > 1e7 || num(l.Data, "price_minor") < 0 || num(l.Data, "cost_minor") < 0 {
		return l, Invalid("amounts can't be negative or that large")
	}
	switch l.Type {
	case "add", "harvest", "use", "sell", "spoil":
		if l.QtyKg <= 0 {
			return l, Invalid("give how many kg")
		}
	default:
		l.QtyKg = 0
	}
	if l.Type == "harvest" && st.Group != "compost" {
		return l, Invalid("fodder isn't harvested here: add it, or record the harvest on its plot")
	}
	if (l.Type == "water" || l.Type == "turn") && st.Group != "compost" {
		return l, Invalid("only compost is watered or turned")
	}
	if l.Type == "use" || l.Type == "sell" || l.Type == "spoil" {
		if st.Group == "compost" && st.MadeKg == 0 {
			return l, Invalid("%s hasn't been harvested yet", st.Code)
		}
		if l.QtyKg > st.LeftKg+0.05 {
			return l, Invalid("%s has only %s kg left", st.Code, fmtKg(st.LeftKg))
		}
	}
	raw, err := json.Marshal(l.Data)
	if err != nil || len(raw) > 4<<10 {
		return l, Invalid("details are too large")
	}
	k, _ := catalog.GetStoreKind(st.Kind)
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO store_logs(id,farm_id,store_id,type,date,qty_kg,data,notes,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			l.ID, farmID, st.ID, l.Type, l.Date, l.QtyKg, string(raw), strings.TrimSpace(l.Notes), userID, s.stamp()); err != nil {
			return err
		}
		src := l.ID
		if p := int64(num(l.Data, "price_minor")); p > 0 && l.Type == "sell" {
			cat := map[string]string{"vermicompost": "vermicompost", "compost": "compost"}[st.Kind]
			if cat == "" {
				cat = "fodder_sale"
			}
			if _, err := s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{ID: NewID(), Kind: "income", Category: cat, AmountMinor: p, Currency: currency,
				Date: l.Date, Description: fmt.Sprintf("%s kg %s from %s", fmtKg(l.QtyKg), strings.ToLower(k.Name), st.Code), LinkType: "farm", SourceEventID: &src}); err != nil {
				return err
			}
		}
		if c := int64(num(l.Data, "cost_minor")); c > 0 && l.Type == "add" {
			cat := "fodder"
			if st.Group == "compost" {
				cat = "compost_material"
			}
			if _, err := s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{ID: NewID(), Kind: "running", Category: cat, AmountMinor: c, Currency: currency,
				Date: l.Date, Description: fmt.Sprintf("%s kg for %s", fmtKg(l.QtyKg), st.Code), LinkType: "farm", SourceEventID: &src}); err != nil {
				return err
			}
		}
		return s.Audit(ctx, tx, farmID, userID, "store.log", "store", st.ID, l.Type)
	})
	if err != nil {
		return l, err
	}
	return s.getStoreLog(ctx, farmID, l.ID)
}

func fmtKg(v float64) string {
	v = round1(v)
	if v == math.Trunc(v) {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.1f", v)
}

func (s *Store) getStoreLog(ctx context.Context, farmID, id string) (StoreLog, error) {
	l, err := scanStoreLog(s.DB.QueryRowContext(ctx, `SELECT `+storeLogCols+` FROM store_logs l LEFT JOIN users u ON u.id=l.created_by WHERE l.id=? AND l.farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

// ListStoreLogs returns a heap's or store's record, newest first.
func (s *Store) ListStoreLogs(ctx context.Context, farmID, storeID string) ([]StoreLog, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+storeLogCols+` FROM store_logs l LEFT JOIN users u ON u.id=l.created_by
		WHERE l.farm_id=? AND l.store_id=? ORDER BY l.date DESC, l.created_at DESC LIMIT 300`, farmID, storeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StoreLog{}
	for rows.Next() {
		l, err := scanStoreLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// VoidStoreLog marks a wrong entry void, with any money it made.
func (s *Store) VoidStoreLog(ctx context.Context, farmID, userID, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Invalid("give a reason")
	}
	l, err := s.getStoreLog(ctx, farmID, id)
	if err != nil {
		return err
	}
	if l.VoidedAt != nil {
		return Invalid("already void")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		now := s.stamp()
		if _, err := tx.ExecContext(ctx, `UPDATE store_logs SET voided_at=?, void_reason=? WHERE id=?`, now, reason, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason=? WHERE farm_id=? AND source_event_id=? AND voided_at IS NULL`, now, reason, farmID, id); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "store.void", "store", l.StoreID, reason)
	})
}

// FodderNeedRow is one species' share of the daily fodder.
type FodderNeedRow struct {
	Species string  `json:"species"`
	Head    int     `json:"head"`
	GreenKg float64 `json:"green_kg"` // per day for all of them
	DryKg   float64 `json:"dry_kg"`
}

// FodderBudget compares the fodder in store with what the animals eat.
type FodderBudget struct {
	Needs        []FodderNeedRow `json:"needs"`
	GreenNeedKg  float64         `json:"green_need_kg"` // per day
	DryNeedKg    float64         `json:"dry_need_kg"`
	GreenLeftKg  float64         `json:"green_left_kg"` // silage and cut green fodder that can be fed now
	DryLeftKg    float64         `json:"dry_left_kg"`
	GreenComing  float64         `json:"green_coming_kg"` // silage still fermenting
	GreenDays    *int            `json:"green_days"`      // how long it lasts at the animals' needs
	DryDays      *int            `json:"dry_days"`
	Note         string          `json:"note"`
	Sources      []string        `json:"sources"`
	CompostLeft  float64         `json:"compost_left_kg"`
	CompostSoon  int             `json:"compost_making"`
	CompostReady int             `json:"compost_ready"` // heaps ready to harvest
}

// StoresSummary is every heap and store with the fodder budget.
type StoresSummary struct {
	Stores []FarmStore         `json:"stores"`
	Fodder FodderBudget        `json:"fodder"`
	Kinds  []catalog.StoreKind `json:"kinds"`
}

// Stores returns every heap and store, and how long the fodder lasts.
func (s *Store) Stores(ctx context.Context, farmID string) (StoresSummary, error) {
	sts, err := s.ListStores(ctx, farmID)
	if err != nil {
		return StoresSummary{}, err
	}
	book := catalog.Stores()
	out := StoresSummary{Stores: sts, Kinds: book.Kinds}
	b := &out.Fodder
	b.Needs, b.Note, b.Sources = []FodderNeedRow{}, book.NeedsNote, book.NeedsSources
	counts, err := s.HeadCounts(ctx, farmID)
	if err != nil {
		return out, err
	}
	for _, n := range book.Needs {
		c := counts[n.Species]
		if c == nil || c.Total == 0 {
			continue
		}
		r := FodderNeedRow{Species: n.Species, Head: c.Total, GreenKg: round1(n.GreenKg * float64(c.Total)), DryKg: round1(n.DryKg * float64(c.Total))}
		b.Needs = append(b.Needs, r)
		b.GreenNeedKg += r.GreenKg
		b.DryNeedKg += r.DryKg
	}
	for _, st := range sts {
		switch {
		case st.Status == "closed":
		case st.Group == "compost":
			b.CompostLeft += st.LeftKg
			if st.Stage == "making" {
				b.CompostSoon++
			} else if st.Stage == "ready" {
				b.CompostReady++
			}
		case st.Stage == "making" && st.Fodder == "green":
			b.GreenComing += st.LeftKg
		case st.Fodder == "green":
			b.GreenLeftKg += st.LeftKg
		case st.Fodder == "dry":
			b.DryLeftKg += st.LeftKg
		}
	}
	days := func(left, need float64) *int {
		if need <= 0 {
			return nil
		}
		d := int(left / need)
		return &d
	}
	b.GreenDays, b.DryDays = days(b.GreenLeftKg, b.GreenNeedKg), days(b.DryLeftKg, b.DryNeedKg)
	b.GreenNeedKg, b.DryNeedKg, b.GreenLeftKg, b.DryLeftKg, b.GreenComing, b.CompostLeft =
		round1(b.GreenNeedKg), round1(b.DryNeedKg), round1(b.GreenLeftKg), round1(b.DryLeftKg), round1(b.GreenComing), round1(b.CompostLeft)
	return out, nil
}

// storeReminders adds compost to water, turn or harvest, silage ready to open, and fodder running low.
func (s *Store) storeReminders(ctx context.Context, farmID string, add func(Reminder)) error {
	sum, err := s.Stores(ctx, farmID)
	if err != nil {
		return err
	}
	today := s.today(farmID)
	has := map[string]bool{} // kinds of fodder the farm keeps: only those can run low
	for _, st := range sum.Stores {
		if st.Status == "closed" {
			continue
		}
		name := st.Code
		if st.Name != "" {
			name = st.Code + " " + st.Name
		}
		r := func(kind, level, date, title string) {
			add(Reminder{Kind: kind, Level: level, Date: date, Title: title, SubjectType: "store", SubjectID: st.ID, SubjectTag: st.Code})
		}
		if st.Group == "fodder" {
			has[st.Fodder] = true
		}
		if st.NextWater != "" && st.NextWater <= today {
			r("store_water", "info", today, "Check that "+name+" is damp, and water it if it is dry")
		}
		if st.NextTurn != "" && st.NextTurn <= today {
			r("store_turn", "info", today, "Turn "+name)
		}
		if st.Group == "compost" && st.Stage == "ready" {
			r("store_ready", "info", notBefore(*st.ReadyOn, today), name+" should be ready: harvest the compost")
		}
		if st.Kind == "silage" && st.ReadyOn != nil && *st.ReadyOn == today {
			r("store_ready", "info", today, name+" can be opened for feeding today")
		}
	}
	b := sum.Fodder
	low := func(d *int, what string) {
		if d != nil && *d < 15 {
			level := "warn"
			if *d < 5 {
				level = "alert"
			}
			add(Reminder{Kind: "fodder_low", Level: level, Date: today, Title: fmt.Sprintf("%s fodder lasts about %d more days at your animals' needs", what, *d)})
		}
	}
	if has["green"] {
		low(b.GreenDays, "Green")
	}
	if has["dry"] {
		low(b.DryDays, "Dry")
	}
	return nil
}
