package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// ApiaryKey is the profit-report row for all beehives and the apiary's shared equipment.
const ApiaryKey = "apiary:all"

// HiveStatuses are a colony's states; only the first three are still kept bees.
var HiveStatuses = []string{"active", "queenless", "weak", "dead", "absconded", "merged", "sold", "gone"}

// HiveLogTypes are what can be done to or seen in a hive.
var HiveLogTypes = []string{"inspection", "harvest", "feed", "treatment", "queen", "split", "swarm", "move", "loss", "note"}

// Hive is one bee colony in one box, with figures worked out from its log.
type Hive struct {
	ID              string  `json:"id"`
	Code            string  `json:"code"`
	Name            string  `json:"name"`
	Bee             string  `json:"bee"`
	BoxType         string  `json:"box_type"`
	Site            string  `json:"site"`
	Supers          int     `json:"supers"`
	Frames          int     `json:"frames"`
	ColonyStartedOn *string `json:"colony_started_on"`
	ColonySource    string  `json:"colony_source"`
	ParentID        *string `json:"parent_id"`
	QueenBornOn     *string `json:"queen_born_on"`
	QueenSource     string  `json:"queen_source"`
	QueenMark       string  `json:"queen_mark"`
	Status          string  `json:"status"`
	Notes           string  `json:"notes"`
	CreatedAt       string  `json:"created_at"`

	// Worked out, not stored.
	BeeName         string             `json:"bee_name"`
	BeeIcon         string             `json:"bee_icon"`
	ParentCode      string             `json:"parent_code,omitempty"`
	ColonyAgeDays   *int               `json:"colony_age_days"`
	QueenAgeDays    *int               `json:"queen_age_days"`
	RequeenDue      string             `json:"requeen_due,omitempty"` // when the queen is due to be replaced
	LastInspection  string             `json:"last_inspection,omitempty"`
	NextInspection  string             `json:"next_inspection,omitempty"`
	Strength        string             `json:"strength,omitempty"` // from the last inspection
	SwarmRisk       bool               `json:"swarm_risk"`         // queen cells seen at the last inspection
	HarvestLockTill string             `json:"harvest_lock_till,omitempty"`
	HoneyKgByYear   map[string]float64 `json:"honey_kg_by_year"`
	HoneyKgTotal    float64            `json:"honey_kg_total"`
	WaxKgTotal      float64            `json:"wax_kg_total"`
	Kept            bool               `json:"kept"` // still a living colony on the farm
}

const hiveCols = `h.id, h.code, h.name, h.bee, h.box_type, h.site, h.supers, h.frames, h.colony_started_on, h.colony_source, h.parent_id,
	h.queen_born_on, h.queen_source, h.queen_mark, h.status, h.notes, h.created_at, COALESCE(p.code,'')`

const hiveFrom = ` FROM hives h LEFT JOIN hives p ON p.id=h.parent_id `

func scanHive(sc interface{ Scan(...any) error }) (Hive, error) {
	var h Hive
	err := sc.Scan(&h.ID, &h.Code, &h.Name, &h.Bee, &h.BoxType, &h.Site, &h.Supers, &h.Frames, &h.ColonyStartedOn, &h.ColonySource, &h.ParentID,
		&h.QueenBornOn, &h.QueenSource, &h.QueenMark, &h.Status, &h.Notes, &h.CreatedAt, &h.ParentCode)
	return h, err
}

func validHiveStatus(v string) bool {
	for _, s := range HiveStatuses {
		if s == v {
			return true
		}
	}
	return false
}

func keptHive(status string) bool {
	return status == "active" || status == "queenless" || status == "weak"
}

func optDate(v *string, what, today string) (*string, error) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return nil, nil
	}
	d := strings.TrimSpace(*v)
	if _, err := ParseDate(d); err != nil {
		return nil, Invalid("%s: use a date like 2026-03-01", what)
	}
	if d > today {
		return nil, Invalid("%s can't be in the future", what)
	}
	return &d, nil
}

func (s *Store) validateHive(farmID string, h *Hive) error {
	h.Name, h.Site, h.Notes = strings.TrimSpace(h.Name), strings.TrimSpace(h.Site), strings.TrimSpace(h.Notes)
	h.QueenMark, h.ColonySource, h.QueenSource = strings.TrimSpace(h.QueenMark), strings.TrimSpace(h.ColonySource), strings.TrimSpace(h.QueenSource)
	if h.Bee == "" {
		h.Bee = "apis_cerana"
	}
	if _, ok := catalog.GetBee(h.Bee); !ok {
		return Invalid("unknown kind of bee %q", h.Bee)
	}
	if h.BoxType != "" {
		if _, ok := catalog.Bees().Boxes[h.BoxType]; !ok {
			return Invalid("unknown box type %q", h.BoxType)
		}
	}
	if h.Status == "" {
		h.Status = "active"
	}
	if !validHiveStatus(h.Status) {
		return Invalid("unknown hive status %q", h.Status)
	}
	if h.Supers < 0 || h.Supers > 10 || h.Frames < 0 || h.Frames > 40 {
		return Invalid("supers must be 0–10 and frames 0–40")
	}
	if len(h.Name) > 60 || len(h.Site) > 80 || len(h.Notes) > 1000 || len(h.QueenMark) > 30 || len(h.ColonySource) > 40 || len(h.QueenSource) > 40 {
		return Invalid("a field is too long")
	}
	today := s.today(farmID)
	var err error
	if h.ColonyStartedOn, err = optDate(h.ColonyStartedOn, "colony start", today); err != nil {
		return err
	}
	if h.QueenBornOn, err = optDate(h.QueenBornOn, "queen's date", today); err != nil {
		return err
	}
	return nil
}

// CreateHive adds a beehive, numbered HIV-01, HIV-02 ...
func (s *Store) CreateHive(ctx context.Context, farmID, userID string, h Hive) (Hive, error) {
	if err := s.validateHive(farmID, &h); err != nil {
		return h, err
	}
	if h.ParentID != nil && *h.ParentID != "" {
		if _, err := s.GetHive(ctx, farmID, *h.ParentID); err != nil {
			return h, Invalid("the parent hive isn't on this farm")
		}
	} else {
		h.ParentID = nil
	}
	h.ID = NewID()
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		return s.insertHive(ctx, tx, farmID, userID, &h)
	})
	if err != nil {
		return h, err
	}
	return s.GetHive(ctx, farmID, h.ID)
}

func (s *Store) insertHive(ctx context.Context, tx *sql.Tx, farmID, userID string, h *Hive) error {
	_, code, err := freeNumber(ctx, tx, farmID, "hive", 0, "hives", "code", func(n int) string { return LocationCode("HIV", n) })
	if err != nil {
		return err
	}
	h.Code = code
	if _, err := tx.ExecContext(ctx, `INSERT INTO hives(id,farm_id,code,name,bee,box_type,site,supers,frames,colony_started_on,colony_source,parent_id,
		queen_born_on,queen_source,queen_mark,status,notes,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		h.ID, farmID, h.Code, h.Name, h.Bee, h.BoxType, h.Site, h.Supers, h.Frames, h.ColonyStartedOn, h.ColonySource, h.ParentID,
		h.QueenBornOn, h.QueenSource, h.QueenMark, h.Status, h.Notes, s.stamp()); err != nil {
		return err
	}
	return s.Audit(ctx, tx, farmID, userID, "hive.create", "hive", h.ID, h.Code)
}

// UpdateHive changes a hive's details (not its code).
func (s *Store) UpdateHive(ctx context.Context, farmID, userID, id string, h Hive) (Hive, error) {
	cur, err := s.GetHive(ctx, farmID, id)
	if err != nil {
		return h, err
	}
	if err := s.validateHive(farmID, &h); err != nil {
		return h, err
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE hives SET name=?, bee=?, box_type=?, site=?, supers=?, frames=?, colony_started_on=?, colony_source=?,
			queen_born_on=?, queen_source=?, queen_mark=?, status=?, notes=? WHERE id=? AND farm_id=?`,
			h.Name, h.Bee, h.BoxType, h.Site, h.Supers, h.Frames, h.ColonyStartedOn, h.ColonySource,
			h.QueenBornOn, h.QueenSource, h.QueenMark, h.Status, h.Notes, id, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "hive.update", "hive", id, cur.Code)
	})
	if err != nil {
		return h, err
	}
	return s.GetHive(ctx, farmID, id)
}

// GetHive returns one hive with its figures.
func (s *Store) GetHive(ctx context.Context, farmID, id string) (Hive, error) {
	h, err := scanHive(s.DB.QueryRowContext(ctx, `SELECT `+hiveCols+hiveFrom+`WHERE h.id=? AND h.farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNotFound
	}
	if err != nil {
		return h, err
	}
	hs := []*Hive{&h}
	return h, s.fillHives(ctx, farmID, hs)
}

// ListHives returns every hive, kept colonies first.
func (s *Store) ListHives(ctx context.Context, farmID string) ([]Hive, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+hiveCols+hiveFrom+`WHERE h.farm_id=? ORDER BY h.code`, farmID)
	if err != nil {
		return nil, err
	}
	out := []Hive{}
	for rows.Next() {
		h, err := scanHive(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ptrs := make([]*Hive, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}
	if err := s.fillHives(ctx, farmID, ptrs); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kept && !out[j].Kept })
	return out, nil
}

// fillHives works out ages, the inspection plan, harvest totals and any harvest lock from the logs.
func (s *Store) fillHives(ctx context.Context, farmID string, hs []*Hive) error {
	if len(hs) == 0 {
		return nil
	}
	byID := map[string]*Hive{}
	for _, h := range hs {
		byID[h.ID] = h
		h.HoneyKgByYear = map[string]float64{}
		h.Kept = keptHive(h.Status)
		if b, ok := catalog.GetBee(h.Bee); ok {
			h.BeeName, h.BeeIcon = b.Name, b.Icon
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT hive_id, type, date, data FROM hive_logs WHERE farm_id=? AND voided_at IS NULL ORDER BY date, created_at`, farmID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var hid, typ, date, raw string
		if err := rows.Scan(&hid, &typ, &date, &raw); err != nil {
			return err
		}
		h := byID[hid]
		if h == nil {
			continue
		}
		d := map[string]any{}
		_ = json.Unmarshal([]byte(raw), &d)
		switch typ {
		case "inspection":
			h.LastInspection = date
			h.Strength, _ = d["strength"].(string)
			h.SwarmRisk = num(d, "queen_cells") > 0
		case "harvest":
			kg := num(d, "honey_kg")
			h.HoneyKgByYear[date[:4]] += kg
			h.HoneyKgTotal += kg
			h.WaxKgTotal += num(d, "wax_kg")
		case "treatment":
			if w := int(num(d, "withdrawal_days")); w > 0 {
				if till := addDays(date, w); till > h.HarvestLockTill {
					h.HarvestLockTill = till
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	today := s.today(farmID)
	for _, h := range hs {
		h.HoneyKgTotal = round1(h.HoneyKgTotal)
		h.WaxKgTotal = round1(h.WaxKgTotal)
		for y, v := range h.HoneyKgByYear {
			h.HoneyKgByYear[y] = round1(v)
		}
		if h.HarvestLockTill != "" && h.HarvestLockTill < today {
			h.HarvestLockTill = ""
		}
		if h.ColonyStartedOn != nil {
			d := daysBetween(*h.ColonyStartedOn, today)
			h.ColonyAgeDays = &d
		}
		b, _ := catalog.GetBee(h.Bee)
		if h.QueenBornOn != nil {
			d := daysBetween(*h.QueenBornOn, today)
			h.QueenAgeDays = &d
			if b.RequeenMonths > 0 {
				t, _ := ParseDate(*h.QueenBornOn)
				h.RequeenDue = t.AddDate(0, b.RequeenMonths, 0).Format(dateLayout)
			}
		}
		if h.Kept && b.InspectDays[1] > 0 {
			from := h.LastInspection
			if from == "" {
				from = h.CreatedAt[:10]
			}
			h.NextInspection = addDays(from, b.InspectDays[1])
		}
	}
	return nil
}

// HiveLog is one entry in a hive's record.
type HiveLog struct {
	ID            string         `json:"id"`
	HiveID        string         `json:"hive_id"`
	Type          string         `json:"type"`
	Date          string         `json:"date"`
	Data          map[string]any `json:"data"`
	Notes         string         `json:"notes"`
	CreatedBy     string         `json:"created_by"`
	CreatedByName string         `json:"created_by_name"`
	CreatedAt     string         `json:"created_at"`
	VoidedAt      *string        `json:"voided_at"`
	VoidReason    string         `json:"void_reason"`
}

const hiveLogCols = `l.id, l.hive_id, l.type, l.date, l.data, l.notes, l.created_by, COALESCE(u.name,''), l.created_at, l.voided_at, l.void_reason`

func scanHiveLog(sc interface{ Scan(...any) error }) (HiveLog, error) {
	var l HiveLog
	var raw string
	err := sc.Scan(&l.ID, &l.HiveID, &l.Type, &l.Date, &raw, &l.Notes, &l.CreatedBy, &l.CreatedByName, &l.CreatedAt, &l.VoidedAt, &l.VoidReason)
	l.Data = map[string]any{}
	_ = json.Unmarshal([]byte(raw), &l.Data)
	return l, err
}

// textField reads a short text value from a log's details.
func textField(d map[string]any, k string) string {
	v, _ := d[k].(string)
	return strings.TrimSpace(v)
}

// AddHiveLog records an inspection, harvest, feeding, treatment, new queen, swarm, move, loss or note.
// Some change the hive too: a new queen, a move to another site, or a lost colony. Money given with
// a harvest sale, feed or treatment is recorded against the hive.
func (s *Store) AddHiveLog(ctx context.Context, farmID, userID, currency string, l HiveLog) (HiveLog, error) {
	if len(l.ID) > 64 {
		return l, Invalid("id too long")
	}
	if l.ID != "" {
		if got, err := s.getHiveLog(ctx, farmID, l.ID); err == nil {
			return got, nil // offline retry: already saved
		}
	} else {
		l.ID = NewID()
	}
	valid := false
	for _, t := range HiveLogTypes {
		valid = valid || t == l.Type
	}
	if !valid || l.Type == "split" {
		return l, Invalid("unknown hive entry %q", l.Type) // splits go through SplitHive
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
	h, err := s.GetHive(ctx, farmID, l.HiveID)
	if err != nil {
		return l, err
	}
	if l.Data == nil {
		l.Data = map[string]any{}
	}
	for _, k := range []string{"honey_kg", "wax_kg", "pollen_kg", "propolis_g", "qty_kg", "brood_frames", "honey_frames", "queen_cells", "withdrawal_days", "price_minor", "cost_minor", "varroa"} {
		if num(l.Data, k) < 0 {
			return l, Invalid("%s can't be negative", strings.ReplaceAll(k, "_", " "))
		}
	}
	if num(l.Data, "honey_kg") > 500 || num(l.Data, "withdrawal_days") > 365 || num(l.Data, "brood_frames") > 40 || num(l.Data, "honey_frames") > 40 {
		return l, Invalid("a number is too large")
	}
	update := ""
	var args []any
	switch l.Type {
	case "harvest":
		if num(l.Data, "honey_kg")+num(l.Data, "wax_kg")+num(l.Data, "pollen_kg")+num(l.Data, "propolis_g") == 0 {
			return l, Invalid("give how much honey, wax, pollen or propolis was taken")
		}
		if h.HarvestLockTill != "" && l.Date <= h.HarvestLockTill && num(l.Data, "honey_kg") > 0 {
			return l, Invalid("%s was treated: its honey can't be eaten or sold until after %s", h.Code, h.HarvestLockTill)
		}
	case "treatment":
		if textField(l.Data, "product") == "" {
			return l, Invalid("name the treatment")
		}
	case "queen":
		// A new queen: introduced, reared or the colony made its own. Her date starts her age.
		update = `UPDATE hives SET queen_born_on=?, queen_source=?, queen_mark=?, status=CASE WHEN status='queenless' THEN 'active' ELSE status END WHERE id=?`
		born := textField(l.Data, "born_on")
		if born == "" {
			born = l.Date
		}
		if _, err := ParseDate(born); err != nil || born > s.today(farmID) {
			return l, Invalid("the queen's date must be a past date")
		}
		args = []any{born, textField(l.Data, "source"), textField(l.Data, "mark"), h.ID}
	case "move":
		site := textField(l.Data, "site")
		if site == "" || len(site) > 80 {
			return l, Invalid("give the new site")
		}
		update, args = `UPDATE hives SET site=? WHERE id=?`, []any{site, h.ID}
	case "loss":
		st := textField(l.Data, "status")
		if st == "" {
			st = "dead"
		}
		if st != "dead" && st != "absconded" && st != "merged" && st != "sold" && st != "gone" {
			return l, Invalid("a lost colony is dead, absconded, merged, sold or gone")
		}
		update, args = `UPDATE hives SET status=? WHERE id=?`, []any{st, h.ID}
	case "inspection":
		if q, ok := l.Data["queen_seen"].(bool); ok && !q {
			if e, ok := l.Data["eggs_seen"].(bool); ok && !e {
				// No queen and no eggs: the colony is probably queenless.
				update, args = `UPDATE hives SET status='queenless' WHERE id=? AND status='active'`, []any{h.ID}
			}
		}
		if st := textField(l.Data, "strength"); st == "weak" {
			update, args = `UPDATE hives SET status='weak' WHERE id=? AND status='active'`, []any{h.ID}
		} else if st == "strong" || st == "medium" {
			if q, _ := l.Data["queen_seen"].(bool); q {
				update, args = `UPDATE hives SET status='active' WHERE id=? AND status IN ('weak','queenless')`, []any{h.ID}
			}
		}
	}
	raw, err := json.Marshal(l.Data)
	if err != nil || len(raw) > 4<<10 {
		return l, Invalid("details are too large")
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO hive_logs(id,farm_id,hive_id,type,date,data,notes,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
			l.ID, farmID, h.ID, l.Type, l.Date, string(raw), strings.TrimSpace(l.Notes), userID, s.stamp()); err != nil {
			return err
		}
		if update != "" {
			if _, err := tx.ExecContext(ctx, update, args...); err != nil {
				return err
			}
		}
		src := l.ID
		if p := int64(num(l.Data, "price_minor")); p > 0 && (l.Type == "harvest" || l.Type == "loss") {
			cat, what := "honey", "Honey"
			if l.Type == "loss" {
				cat, what = "bee_colony_sale", "Colony sold"
			} else if num(l.Data, "honey_kg") == 0 {
				cat, what = "bee_products", "Bee products"
			}
			if _, err := s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{ID: NewID(), Kind: "income", Category: cat, AmountMinor: p, Currency: currency,
				Date: l.Date, Description: fmt.Sprintf("%s from %s", what, h.Code), LinkType: "hive", LinkID: h.ID, SourceEventID: &src}); err != nil {
				return err
			}
		}
		if c := int64(num(l.Data, "cost_minor")); c > 0 && (l.Type == "feed" || l.Type == "treatment" || l.Type == "queen") {
			cat := map[string]string{"feed": "bee_feed", "treatment": "medicine", "queen": "bee_colonies"}[l.Type]
			if _, err := s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{ID: NewID(), Kind: "running", Category: cat, AmountMinor: c, Currency: currency,
				Date: l.Date, Description: fmt.Sprintf("%s%s for %s", strings.ToUpper(l.Type[:1]), l.Type[1:], h.Code), LinkType: "hive", LinkID: h.ID, SourceEventID: &src}); err != nil {
				return err
			}
		}
		return s.Audit(ctx, tx, farmID, userID, "hive.log", "hive", h.ID, l.Type)
	})
	if err != nil {
		return l, err
	}
	return s.getHiveLog(ctx, farmID, l.ID)
}

// SplitHive makes a new colony from frames of an existing one, and notes the split on both.
func (s *Store) SplitHive(ctx context.Context, farmID, userID, parentID string, child Hive, date string) (Hive, error) {
	parent, err := s.GetHive(ctx, farmID, parentID)
	if err != nil {
		return child, err
	}
	if !parent.Kept {
		return child, Invalid("%s isn't a living colony", parent.Code)
	}
	if date == "" {
		date = s.today(farmID)
	}
	if _, err := ParseDate(date); err != nil || date > s.today(farmID) {
		return child, Invalid("the split date must be a past date")
	}
	if child.Bee == "" {
		child.Bee = parent.Bee
	}
	if child.BoxType == "" {
		child.BoxType = parent.BoxType
	}
	if child.Site == "" {
		child.Site = parent.Site
	}
	if child.ColonyStartedOn == nil {
		child.ColonyStartedOn = &date
	}
	child.ColonySource, child.ParentID, child.Status = "split", &parent.ID, "active"
	if child.QueenBornOn == nil && child.QueenSource == "" {
		child.Status = "queenless" // no queen yet: the bees raise one from eggs, or one is given
	}
	if err := s.validateHive(farmID, &child); err != nil {
		return child, err
	}
	child.ID = NewID()
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if err := s.insertHive(ctx, tx, farmID, userID, &child); err != nil {
			return err
		}
		for _, e := range []struct{ hive, other, code string }{{parent.ID, child.ID, child.Code}, {child.ID, parent.ID, parent.Code}} {
			raw, _ := json.Marshal(map[string]any{"other_hive_id": e.other, "other_hive_code": e.code})
			if _, err := tx.ExecContext(ctx, `INSERT INTO hive_logs(id,farm_id,hive_id,type,date,data,notes,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
				NewID(), farmID, e.hive, "split", date, string(raw), "", userID, s.stamp()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return child, err
	}
	return s.GetHive(ctx, farmID, child.ID)
}

func (s *Store) getHiveLog(ctx context.Context, farmID, id string) (HiveLog, error) {
	l, err := scanHiveLog(s.DB.QueryRowContext(ctx, `SELECT `+hiveLogCols+` FROM hive_logs l LEFT JOIN users u ON u.id=l.created_by WHERE l.id=? AND l.farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

// ListHiveLogs returns a hive's record, newest first.
func (s *Store) ListHiveLogs(ctx context.Context, farmID, hiveID string) ([]HiveLog, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+hiveLogCols+` FROM hive_logs l LEFT JOIN users u ON u.id=l.created_by
		WHERE l.farm_id=? AND l.hive_id=? ORDER BY l.date DESC, l.created_at DESC LIMIT 300`, farmID, hiveID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HiveLog{}
	for rows.Next() {
		l, err := scanHiveLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// VoidHiveLog marks a wrong entry void, with any money it made. Changes it made to the hive
// (a new queen, a move, a loss) are left: correct those by editing the hive.
func (s *Store) VoidHiveLog(ctx context.Context, farmID, userID, id, reason string) error {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Invalid("give a reason")
	}
	l, err := s.getHiveLog(ctx, farmID, id)
	if err != nil {
		return err
	}
	if l.VoidedAt != nil {
		return Invalid("already void")
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		now := s.stamp()
		if _, err := tx.ExecContext(ctx, `UPDATE hive_logs SET voided_at=?, void_reason=? WHERE id=?`, now, reason, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason=? WHERE farm_id=? AND source_event_id=? AND voided_at IS NULL`, now, reason, farmID, id); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "hive.void", "hive", l.HiveID, reason)
	})
}

// ApiaryYear is one year of the apiary: honey taken, boxes kept, and honey per box.
type ApiaryYear struct {
	Year        string  `json:"year"`
	HoneyKg     float64 `json:"honey_kg"`
	Boxes       int     `json:"boxes"` // hives that gave honey that year
	KgPerBox    float64 `json:"kg_per_box"`
	IncomeMinor int64   `json:"income_minor"`
}

// ApiarySummary is the whole apiary at a glance, with its money.
type ApiarySummary struct {
	Hives        []Hive              `json:"hives"`
	Kept         int                 `json:"kept"`
	Queenless    int                 `json:"queenless"`
	Weak         int                 `json:"weak"`
	Lost         int                 `json:"lost"`
	Years        []ApiaryYear        `json:"years"`
	HoneyKgTotal float64             `json:"honey_kg_total"`
	SetupMinor   int64               `json:"setup_minor"` // boxes, colonies, equipment: the investment
	RunningMinor int64               `json:"running_minor"`
	IncomeMinor  int64               `json:"income_minor"`
	ProfitMinor  int64               `json:"profit_minor"` // income less running costs and setup
	Bees         []catalog.Bee       `json:"bees"`
	Boxes        map[string]string   `json:"boxes"`
	Note         string              `json:"note"`
	Sources      []catalog.BeeSource `json:"sources"`
}

// Apiary returns every hive with the apiary's yearly honey and money.
func (s *Store) Apiary(ctx context.Context, farmID string) (ApiarySummary, error) {
	hs, err := s.ListHives(ctx, farmID)
	if err != nil {
		return ApiarySummary{}, err
	}
	book := catalog.Bees()
	out := ApiarySummary{Hives: hs, Years: []ApiaryYear{}, Bees: book.Bees, Boxes: book.Boxes, Note: book.Note, Sources: book.Sources}
	years := map[string]*ApiaryYear{}
	year := func(y string) *ApiaryYear {
		if years[y] == nil {
			years[y] = &ApiaryYear{Year: y}
		}
		return years[y]
	}
	for _, h := range hs {
		switch {
		case h.Status == "queenless":
			out.Queenless++
		case h.Status == "weak":
			out.Weak++
		case !h.Kept:
			out.Lost++
		}
		if h.Kept {
			out.Kept++
		}
		out.HoneyKgTotal += h.HoneyKgTotal
		for y, kg := range h.HoneyKgByYear {
			ay := year(y)
			ay.HoneyKg += kg
			if kg > 0 {
				ay.Boxes++
			}
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT kind, substr(date,1,4), SUM(amount_minor) FROM money_entries
		WHERE farm_id=? AND link_type IN ('hive','apiary') AND voided_at IS NULL GROUP BY kind, substr(date,1,4)`, farmID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var kind, y string
		var sum int64
		if err := rows.Scan(&kind, &y, &sum); err != nil {
			return out, err
		}
		switch kind {
		case "setup":
			out.SetupMinor += sum
		case "running":
			out.RunningMinor += sum
		case "income":
			out.IncomeMinor += sum
			year(y).IncomeMinor += sum
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	out.ProfitMinor = out.IncomeMinor - out.RunningMinor - out.SetupMinor
	out.HoneyKgTotal = round1(out.HoneyKgTotal)
	for _, ay := range years {
		ay.HoneyKg = round1(ay.HoneyKg)
		if ay.Boxes > 0 {
			ay.KgPerBox = round1(ay.HoneyKg / float64(ay.Boxes))
		}
		out.Years = append(out.Years, *ay)
	}
	sort.Slice(out.Years, func(i, j int) bool { return out.Years[i].Year > out.Years[j].Year })
	return out, nil
}

// apiaryReminders adds inspections due, queenless or weak colonies, swarm risk, queens due to be
// replaced and honey that can't be taken yet after a treatment.
func (s *Store) apiaryReminders(ctx context.Context, farmID string, add func(Reminder)) error {
	hs, err := s.ListHives(ctx, farmID)
	if err != nil {
		return err
	}
	today := s.today(farmID)
	for _, h := range hs {
		if !h.Kept {
			continue
		}
		name := h.Code
		if h.Name != "" {
			name = h.Code + " " + h.Name
		}
		r := func(kind, level, date, title string) {
			add(Reminder{Kind: kind, Level: level, Date: date, Title: title, SubjectType: "hive", SubjectID: h.ID, SubjectTag: h.Code})
		}
		if h.Status == "queenless" {
			r("hive_queenless", "alert", today, name+" has no queen: give it a queen or a frame with eggs, or join it to another hive")
		}
		if h.SwarmRisk {
			r("hive_swarm", "warn", today, name+": queen cells seen, so it may swarm. Give it more room or split it")
		}
		if h.Status == "weak" {
			r("hive_weak", "warn", today, name+" is weak: check for disease and pests, and feed it if there are few flowers")
		}
		if h.NextInspection != "" && h.NextInspection <= addDays(today, 1) {
			r("hive_inspect", "info", notBefore(h.NextInspection, today), "Inspect "+name)
		}
		if h.RequeenDue != "" && h.RequeenDue <= addDays(today, 14) {
			r("hive_requeen", "info", notBefore(h.RequeenDue, today), "Think about a new queen for "+name+": the queen is getting old")
		}
		if h.HarvestLockTill != "" {
			r("withdrawal", "warn", h.HarvestLockTill, "Don't take honey from "+name+" until after "+h.HarvestLockTill+" (treatment)")
		}
	}
	return nil
}
