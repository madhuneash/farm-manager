package farm

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// ---------- Health products ----------

// HealthProduct is a medicine, vaccine or dewormer with its withdrawal periods.
type HealthProduct struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Kind               string `json:"kind"`
	WithdrawalMilkDays int    `json:"withdrawal_milk_days"`
	WithdrawalMeatDays int    `json:"withdrawal_meat_days"`
	WithdrawalEggsDays int    `json:"withdrawal_eggs_days"`
	Notes              string `json:"notes"`
	SpeciesID          string `json:"species_id"` // the kind of animal it is for, or empty for any
}

// AddHealthProduct saves a medicine or vaccine.
func (s *Store) AddHealthProduct(ctx context.Context, farmID, userID string, p HealthProduct) (HealthProduct, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, Invalid("enter a name")
	}
	switch p.Kind {
	case "medicine", "vaccine", "dewormer", "supplement":
	default:
		return p, Invalid("kind must be medicine, vaccine, dewormer or supplement")
	}
	if p.WithdrawalMilkDays < 0 || p.WithdrawalMeatDays < 0 || p.WithdrawalEggsDays < 0 {
		return p, Invalid("withdrawal days cannot be negative")
	}
	if p.SpeciesID != "" {
		if _, err := s.SpeciesFor(ctx, s.DB, farmID, p.SpeciesID); err != nil {
			return p, err
		}
	}
	p.ID = NewID()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO health_products(id,farm_id,name,kind,withdrawal_milk_days,withdrawal_meat_days,withdrawal_eggs_days,notes,species_id) VALUES (?,?,?,?,?,?,?,?,?)`,
		p.ID, farmID, p.Name, p.Kind, p.WithdrawalMilkDays, p.WithdrawalMeatDays, p.WithdrawalEggsDays, p.Notes, p.SpeciesID)
	if err != nil {
		return p, err
	}
	return p, s.Audit(ctx, s.DB, farmID, userID, "health_product.add", "health_product", p.ID, p.Name)
}

// ListHealthProducts returns all medicines and vaccines.
func (s *Store) ListHealthProducts(ctx context.Context, farmID string) ([]HealthProduct, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,name,kind,withdrawal_milk_days,withdrawal_meat_days,withdrawal_eggs_days,notes,species_id FROM health_products WHERE farm_id=? ORDER BY name`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HealthProduct{}
	for rows.Next() {
		var p HealthProduct
		if err := rows.Scan(&p.ID, &p.Name, &p.Kind, &p.WithdrawalMilkDays, &p.WithdrawalMeatDays, &p.WithdrawalEggsDays, &p.Notes, &p.SpeciesID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Withdrawal says until when products from an animal or batch may not be sold.
type Withdrawal struct {
	Product string `json:"product"` // milk | meat | eggs
	Until   string `json:"until"`
	Reason  string `json:"reason"`
}

// ActiveWithdrawals returns withdrawal locks still in force for a subject.
func (s *Store) ActiveWithdrawals(ctx context.Context, farmID, subjectType, subjectID string) ([]Withdrawal, error) {
	evs, err := s.ListEvents(ctx, farmID, EventFilter{SubjectType: subjectType, SubjectID: subjectID, Types: []string{"treatment", "vaccination", "deworming"}})
	if err != nil {
		return nil, err
	}
	return withdrawalsFrom(evs, s.today(farmID)), nil
}

func withdrawalsFrom(evs []Event, today string) []Withdrawal {
	latest := map[string]Withdrawal{}
	for _, e := range evs {
		if e.VoidedAt != nil {
			continue
		}
		w, _ := e.Data["withdrawal_until"].(map[string]any)
		name, _ := e.Data["product_name"].(string)
		for product, v := range w {
			until, _ := v.(string)
			if until > today && until > latest[product].Until {
				latest[product] = Withdrawal{Product: product, Until: until, Reason: name}
			}
		}
	}
	out := []Withdrawal{}
	for _, w := range latest {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Product < out[j].Product })
	return out
}

// ---------- Stock (feed, medicine) ----------

// StockItem is something the farm keeps in store, with its current level.
type StockItem struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Kind             string   `json:"kind"`
	Unit             string   `json:"unit"`
	SpeciesID        string   `json:"species_id"`
	AlsoFor          string   `json:"also_for"` // other kinds that eat it, separated by commas
	usedBy           string   // kinds it was logged for lately
	KgPerUnit        float64  `json:"kg_per_unit,omitempty"` // what one bag weighs, when the unit isn't kg
	LowDaysThreshold int      `json:"low_days_threshold"`
	ExpiryDate       *string  `json:"expiry_date"`
	OnHand           float64  `json:"on_hand"`
	AvgDailyUse      float64  `json:"avg_daily_use"` // last 30 days of logged use, or the animals' typical use when nothing is logged
	DaysLeft         *float64 `json:"days_left"`
	Low              bool     `json:"low"`
	// How the daily use was worked out: "logs" (from what was logged as used) or "estimate" (from the number
	// of animals and what they typically eat, because no use was logged in the last 30 days).
	UseBasis string `json:"use_basis,omitempty"`
	// EstimatedOnHand is what is probably left today when use hasn't been logged for a while: the logged
	// amount less the daily use for each day since NotLoggedSince. Days left count from it.
	EstimatedOnHand *float64 `json:"estimated_on_hand,omitempty"`
	NotLoggedSince  string   `json:"not_logged_since,omitempty"`
	TypicalDailyUse float64  `json:"typical_daily_use,omitempty"` // for the animals it is for, from typical amounts per head
	Head            int      `json:"head,omitempty"`              // animals of its kind on the farm
	// The same amounts in kg, when it is counted in bags whose weight is known.
	LeftKg     float64 `json:"left_kg,omitempty"`
	DailyUseKg float64 `json:"daily_use_kg,omitempty"`
}

// Left is what is (probably) in hand today: the estimate when there is one, else the logged amount.
func (it StockItem) Left() float64 {
	if it.EstimatedOnHand != nil {
		return *it.EstimatedOnHand
	}
	return it.OnHand
}

// StockMove is stock coming in (purchase) or going out (use).
type StockMove struct {
	ID        string  `json:"id"`
	ItemID    string  `json:"item_id"`
	Date      string  `json:"date"`
	Direction string  `json:"direction"`
	Qty       float64 `json:"qty"`
	CostMinor int64   `json:"cost_minor"` // for "in": price paid, recorded as a running cost
	LinkType  string  `json:"link_type"`  // who used it / who the cost is for
	LinkID    string  `json:"link_id"`
	Note      string  `json:"note"`
	CreatedAt string  `json:"created_at"`

	// Kg is the amount in kg for something counted in bags. Given instead of Qty, it is turned into bags; BagKg is
	// what one bag weighs, kept with the item when its weight wasn't known.
	Kg    float64 `json:"kg,omitempty"`
	BagKg float64 `json:"bag_kg,omitempty"`
	// From logs the same use for every day from it to Date, for days that were missed.
	From string `json:"from,omitempty"`
	Who  string `json:"who,omitempty"` // the animal or batch that ate it, by the name the farmer uses
}

// maxUseDays is how many missed days can be logged in one go.
const maxUseDays = 31

// AddStockItem creates a stock item.
func (s *Store) AddStockItem(ctx context.Context, farmID, userID string, it StockItem) (StockItem, error) {
	it.Name, it.Unit = strings.TrimSpace(it.Name), strings.TrimSpace(it.Unit)
	if it.Name == "" || it.Unit == "" {
		return it, Invalid("enter a name and a unit (kg, bag, litre...)")
	}
	switch it.Kind {
	case "feed", "medicine", "bedding", "other":
	default:
		return it, Invalid("kind must be feed, medicine, bedding or other")
	}
	if it.SpeciesID != "" {
		if _, err := s.SpeciesFor(ctx, s.DB, farmID, it.SpeciesID); err != nil {
			return it, err
		}
	}
	if it.LowDaysThreshold <= 0 {
		it.LowDaysThreshold = 7
	}
	if it.KgPerUnit < 0 || it.KgPerUnit > 10000 {
		return it, Invalid("the weight of one %s must be between 0 and 10,000 kg", it.Unit)
	}
	it.ExpiryDate = nilIfEmpty(it.ExpiryDate)
	if it.ExpiryDate != nil {
		if _, err := ParseDate(*it.ExpiryDate); err != nil {
			return it, err
		}
		if *it.ExpiryDate < s.today(farmID) {
			if err := ask(ctx, "%s is already past its expiry date. Save it anyway?", it.Name); err != nil {
				return it, err
			}
		}
	}
	if err := alreadyThere(ctx, s.DB, `SELECT COUNT(*) FROM stock_items WHERE farm_id=? AND kind=? AND lower(trim(name))=lower(?)`,
		"%s is already in the store. Add a second one with the same name?", it.Name, farmID, it.Kind, it.Name); err != nil {
		return it, err
	}
	if err := s.checkAlsoFor(ctx, farmID, &it); err != nil {
		return it, err
	}
	it.ID = NewID()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO stock_items(id,farm_id,name,kind,unit,species_id,low_days_threshold,expiry_date,created_at,kg_per_unit,also_for) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		it.ID, farmID, it.Name, it.Kind, it.Unit, it.SpeciesID, it.LowDaysThreshold, it.ExpiryDate, s.stamp(), it.KgPerUnit, it.AlsoFor)
	if err != nil {
		return it, err
	}
	return it, s.Audit(ctx, s.DB, farmID, userID, "stock.add_item", "stock_item", it.ID, it.Name)
}

// MoveStock records stock in or out. Stock bought with a price also becomes a running cost.
func (s *Store) MoveStock(ctx context.Context, farmID, userID, currency string, mv StockMove) (StockMove, error) {
	if mv.Direction != "in" && mv.Direction != "out" {
		return mv, Invalid("direction must be in or out")
	}
	if mv.Date == "" {
		mv.Date = s.today(farmID)
	}
	if _, err := ParseDate(mv.Date); err != nil {
		return mv, err
	}
	dates := []string{mv.Date}
	if mv.From != "" && mv.From != mv.Date {
		if _, err := ParseDate(mv.From); err != nil {
			return mv, err
		}
		n := daysBetween(mv.From, mv.Date)
		if mv.Direction != "out" || n < 0 || n >= maxUseDays {
			return mv, Invalid("the first day must be before the last, and at most %d days can be logged together", maxUseDays)
		}
		dates = dates[:0]
		for i := 0; i <= n; i++ {
			dates = append(dates, addDays(mv.From, i))
		}
	}
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var name, kind, sp string
		var it StockItem
		err := tx.QueryRowContext(ctx, `SELECT name, kind, species_id, unit, kg_per_unit FROM stock_items WHERE id=? AND farm_id=?`, mv.ItemID, farmID).Scan(&name, &kind, &sp, &it.Unit, &it.KgPerUnit)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if kgPer(it) == 0 && mv.BagKg != 0 {
			if !(mv.BagKg > 0) || mv.BagKg > 10000 {
				return Invalid("the weight of one %s must be between 0 and 10,000 kg", it.Unit)
			}
			it.KgPerUnit = mv.BagKg
			if _, err := tx.ExecContext(ctx, `UPDATE stock_items SET kg_per_unit=? WHERE id=?`, mv.BagKg, mv.ItemID); err != nil {
				return err
			}
		}
		if mv.Kg != 0 {
			if mv.Qty, err = kgToUnits(it, mv.Kg); err != nil {
				return err
			}
		}
		if !(mv.Qty > 0) || mv.Qty > 1e9 {
			return Invalid("quantity must be more than zero")
		}
		if mv.LinkType == "" {
			if sp != "" {
				mv.LinkType, mv.LinkID = "species", sp
			} else {
				mv.LinkType = "farm"
			}
		}
		if err := s.checkLink(ctx, tx, farmID, mv.LinkType, mv.LinkID); err != nil {
			return err
		}
		if mv.Direction == "out" {
			var onHand float64
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE direction WHEN 'in' THEN qty ELSE -qty END),0) FROM stock_moves WHERE item_id=?`, mv.ItemID).Scan(&onHand); err != nil {
				return err
			}
			// The amount shown is rounded, so using up all of what is shown must work.
			total, slack := mv.Qty*float64(len(dates)), 0.01
			if per := kgPer(it); per > 1 {
				slack /= per
			}
			if total > onHand+slack {
				return Invalid("only %s left in stock", stockText(it, onHand))
			}
			if total > onHand {
				mv.Qty = onHand / float64(len(dates))
			}
			if !(mv.Qty > 0) {
				return Invalid("only %s left in stock", stockText(it, 0))
			}
		}
		var moneyID any
		if mv.Direction == "in" && mv.CostMinor > 0 {
			cat := map[string]string{"feed": "feed", "medicine": "medicine", "bedding": "bedding"}[kind]
			if cat == "" {
				cat = "other"
			}
			m, err := s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{Kind: "running", Category: cat, AmountMinor: mv.CostMinor,
				Currency: currency, Date: mv.Date, Description: fmt.Sprintf("%g × %s", roundStock(it, mv.Qty), name), LinkType: mv.LinkType, LinkID: mv.LinkID})
			if err != nil {
				return err
			}
			moneyID = m.ID
		}
		for _, day := range dates {
			mv.ID = NewID()
			mv.CreatedAt = s.stamp()
			_, err = tx.ExecContext(ctx, `INSERT INTO stock_moves(id,farm_id,item_id,date,direction,qty,money_entry_id,link_type,link_id,note,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
				mv.ID, farmID, mv.ItemID, day, mv.Direction, mv.Qty, moneyID, mv.LinkType, mv.LinkID, mv.Note, userID, mv.CreatedAt)
			if err != nil {
				return err
			}
		}
		mv.Kg = moveKg(it, mv.Qty)
		return s.Audit(ctx, tx, farmID, userID, "stock.move_"+mv.Direction, "stock_item", mv.ItemID, fmt.Sprintf("%g", mv.Qty))
	})
	return mv, err
}

// ListStock returns stock items with on-hand quantity and days of stock left.
func (s *Store) ListStock(ctx context.Context, farmID string) ([]StockItem, error) {
	since := addDays(s.today(farmID), -30)
	rows, err := s.DB.QueryContext(ctx, `SELECT i.id, i.name, i.kind, i.unit, i.species_id, i.kg_per_unit, i.low_days_threshold, i.expiry_date,
		COALESCE((SELECT SUM(CASE direction WHEN 'in' THEN qty ELSE -qty END) FROM stock_moves m WHERE m.item_id=i.id),0),
		COALESCE((SELECT SUM(qty) FROM stock_moves m WHERE m.item_id=i.id AND m.direction='out' AND m.date>=?),0),
		COALESCE((SELECT MIN(date) FROM stock_moves m WHERE m.item_id=i.id AND m.direction='out' AND m.date>=?), ''),
		COALESCE((SELECT MAX(date) FROM stock_moves m WHERE m.item_id=i.id AND m.direction='out'), ''),
		COALESCE((SELECT MAX(date) FROM stock_moves m WHERE m.item_id=i.id), substr(i.created_at,1,10)), i.also_for,
		COALESCE((SELECT GROUP_CONCAT(DISTINCT COALESCE(a.species_id,b.species_id,CASE m.link_type WHEN 'species' THEN m.link_id END)) FROM stock_moves m
			LEFT JOIN animals a ON m.link_type='animal' AND a.id=m.link_id LEFT JOIN batches b ON m.link_type='batch' AND b.id=m.link_id WHERE m.item_id=i.id AND m.direction='out' AND m.date>=?),'')
		FROM stock_items i WHERE i.farm_id=? ORDER BY i.kind, i.name`, since, since, since, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StockItem{}
	today := s.today(farmID)
	lastOut, lastMove, logged := []string{}, []string{}, []logSpan{}
	for rows.Next() {
		var it StockItem
		var used float64
		var firstUse, lo, lm string
		var span logSpan
		if err := rows.Scan(&it.ID, &it.Name, &it.Kind, &it.Unit, &it.SpeciesID, &it.KgPerUnit, &it.LowDaysThreshold, &it.ExpiryDate, &it.OnHand, &used, &firstUse, &lo, &lm, &it.AlsoFor, &it.usedBy); err != nil {
			return nil, err
		}
		if used > 0 {
			days := daysBetween(firstUse, today) + 1
			span = logSpan{used, days}
			if days < 7 {
				days = 7 // avoid wild estimates from one day of data
			}
			it.AvgDailyUse = roundStock(it, used/float64(days))
			if it.AvgDailyUse > 0 {
				it.UseBasis = "logs"
			}
		}
		it.OnHand = roundStock(it, it.OnHand)
		out = append(out, it)
		lastOut, lastMove, logged = append(lastOut, lo), append(lastMove, lm), append(logged, span)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := s.estimateUse(ctx, farmID, today, out, lastOut, lastMove, logged); err != nil {
		return nil, err
	}
	for i := range out {
		it := &out[i]
		if it.AvgDailyUse > 0 {
			d := round1(it.Left() / it.AvgDailyUse)
			it.DaysLeft = &d
			it.Low = d <= float64(it.LowDaysThreshold)
		}
		if it.Left() <= 0 {
			it.Low = true
		}
		if per := kgPer(*it); per > 0 && per != 1 {
			it.LeftKg, it.DailyUseKg = round2(it.Left()*per), round2(it.AvgDailyUse*per)
		}
	}
	return out, nil
}

// estimateUse fills in what logs leave out, for feed in kg for a kind of animal with a typical daily amount:
// with no use logged in 30 days, the daily use is the animals' typical amount (shared between the feeds for
// that kind); and either way, the days since use was last logged are taken off what is in hand, so a farmer
// who forgets to log still sees roughly what is left. Today isn't counted until it is over.
func (s *Store) estimateUse(ctx context.Context, farmID, today string, items []StockItem, lastOut, lastMove []string, logged []logSpan) error {
	need := false
	for _, it := range items {
		if it.Kind == "feed" {
			need = true
		}
	}
	if !need {
		return nil
	}
	counts, err := s.HeadCounts(ctx, farmID)
	if err != nil {
		return err
	}
	typical, err := s.typicalFeedKg(ctx, farmID)
	if err != nil {
		return err
	}
	share := map[string]int{}
	for _, it := range items {
		if kgFeed(it) {
			for _, sp := range it.kinds() {
				share[sp]++
			}
		}
	}
	for i := range items {
		it := &items[i]
		if !kgFeed(*it) {
			continue
		}
		var kg float64
		if kinds := it.kinds(); len(kinds) > 0 {
			for _, sp := range kinds {
				if c := counts[sp]; c != nil {
					it.Head += c.Total
					kg += typical[sp] / float64(max(share[sp], 1))
				}
			}
		} else {
			// A feed for no one kind in particular: every kind of animal that has no feed of its own eats it.
			for sp, c := range counts {
				if share[sp] == 0 && typical[sp] > 0 {
					it.Head += c.Total
					kg += typical[sp]
				}
			}
		}
		if it.Head <= 0 {
			continue
		}
		if kg > 0 {
			it.TypicalDailyUse = roundStock(*it, kg/kgPer(*it))
		}
		// In the first week of logging, the days before it count at the animals' usual amount.
		if l := logged[i]; it.UseBasis == "logs" && l.days < 7 && it.TypicalDailyUse > 0 {
			it.AvgDailyUse = roundStock(*it, (l.used+it.TypicalDailyUse*float64(7-l.days))/7)
		}
		since, gap := "", 0
		switch {
		case it.UseBasis == "logs" && lastOut[i] != "":
			since, gap = lastOut[i], daysBetween(lastOut[i], today)-1 // logged up to and including that day
		case it.UseBasis == "" && it.TypicalDailyUse > 0 && it.OnHand > 0:
			it.AvgDailyUse, it.UseBasis = it.TypicalDailyUse, "estimate"
			since, gap = lastMove[i], daysBetween(lastMove[i], today) // the delivery day may already have been eaten from
			if gap > 0 {
				gap-- // but not counted twice: from the day after
			}
		}
		if gap >= 1 && it.AvgDailyUse > 0 && it.OnHand > 0 {
			left := roundStock(*it, math.Max(0, it.OnHand-it.AvgDailyUse*float64(gap)))
			it.EstimatedOnHand, it.NotLoggedSince = &left, since
		}
	}
	return nil
}

// kinds lists the kinds of animal a feed is for; none means any. What it was logged for lately counts too.
func (it StockItem) kinds() []string {
	out, seen := []string{}, map[string]bool{"": true}
	list := append([]string{it.SpeciesID}, strings.Split(it.AlsoFor, ",")...)
	if it.SpeciesID != "" {
		list = append(list, strings.Split(it.usedBy, ",")...)
	}
	for _, sp := range list {
		if sp = strings.TrimSpace(sp); !seen[sp] {
			seen[sp] = true
			out = append(out, sp)
		}
	}
	return out
}

// checkAlsoFor tidies the other kinds a feed is for.
func (s *Store) checkAlsoFor(ctx context.Context, farmID string, it *StockItem) error {
	out := []string{}
	for _, sp := range strings.Split(it.AlsoFor, ",") {
		if sp = strings.TrimSpace(sp); sp == "" || sp == it.SpeciesID {
			continue
		}
		if _, err := s.SpeciesFor(ctx, s.DB, farmID, sp); err != nil {
			return Invalid("unknown kind of animal %q", sp)
		}
		if it.SpeciesID == "" {
			it.SpeciesID = sp
			continue
		}
		out = append(out, sp)
	}
	it.AlsoFor = strings.Join(out, ",")
	return nil
}

func kgFeed(it StockItem) bool {
	return it.Kind == "feed" && kgPer(it) > 0
}

// kgPer is what one unit of the item weighs in kg, or 0 when that isn't known.
func kgPer(it StockItem) float64 {
	switch strings.ToLower(it.Unit) {
	case "kg", "kgs":
		return 1
	}
	return it.KgPerUnit
}

// logSpan is what was logged as used in the last 30 days, and over how many days.
type logSpan struct {
	used float64
	days int
}

// roundStock rounds an amount in the item's unit: a tenth of a 50 kg bag is 5 kg, so bags keep four decimals.
func roundStock(it StockItem, v float64) float64 {
	if kgPer(it) > 1 {
		return math.Round(v*10000) / 10000
	}
	return round2(v)
}

// kgToUnits turns kg into the item's own unit.
func kgToUnits(it StockItem, kg float64) (float64, error) {
	per := kgPer(it)
	if per <= 0 {
		return 0, Invalid("enter how many kg are in one %s", it.Unit)
	}
	return kg / per, nil
}

// moveKg is an amount in kg, for something counted in bags whose weight is known; otherwise 0.
func moveKg(it StockItem, qty float64) float64 {
	if per := kgPer(it); per > 0 && per != 1 {
		return round2(qty * per)
	}
	return 0
}

// stockText is an amount in words: "48 kg" when the weight is known, else "3 litre".
func stockText(it StockItem, qty float64) string {
	if per := kgPer(it); per > 0 {
		return strconvFloat(round2(qty*per)) + " kg"
	}
	return strconvFloat(round2(qty)) + " " + it.Unit
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// ---------- Water quality ----------

// WaterLog is one water test for a pond or tank.
type WaterLog struct {
	ID           string   `json:"id"`
	LocationID   string   `json:"location_id"`
	LocationCode string   `json:"location_code"`
	Date         string   `json:"date"`
	TempC        *float64 `json:"temp_c"`
	PH           *float64 `json:"ph"`
	DOmgL        *float64 `json:"do_mg_l"`
	Ammonia      *float64 `json:"ammonia"`
	Nitrite      *float64 `json:"nitrite"`
	Notes        string   `json:"notes"`
	Alerts       []string `json:"alerts"`
}

// AddWaterLog saves a water test and returns any readings outside the range of the fish kept there.
func (s *Store) AddWaterLog(ctx context.Context, farmID, userID string, w WaterLog) (WaterLog, error) {
	if w.Date == "" {
		w.Date = s.today(farmID)
	}
	if _, err := ParseDate(w.Date); err != nil {
		return w, err
	}
	if err := s.locationBelongs(ctx, s.DB, farmID, &w.LocationID); err != nil || w.LocationID == "" {
		return w, Invalid("choose a pond or tank")
	}
	if w.TempC == nil && w.PH == nil && w.DOmgL == nil && w.Ammonia == nil && w.Nitrite == nil {
		return w, Invalid("enter at least one reading")
	}
	w.ID = NewID()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO water_logs(id,farm_id,location_id,date,temp_c,ph,do_mg_l,ammonia,nitrite,notes,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		w.ID, farmID, w.LocationID, w.Date, w.TempC, w.PH, w.DOmgL, w.Ammonia, w.Nitrite, w.Notes, userID, s.stamp())
	if err != nil {
		return w, err
	}
	w.Alerts, err = s.waterAlerts(ctx, farmID, w)
	return w, err
}

// waterAlerts compares readings with the catalog ranges of every species stocked at the location.
func (s *Store) waterAlerts(ctx context.Context, farmID string, w WaterLog) ([]string, error) {
	batches, err := s.ListBatches(ctx, farmID, "", "", "")
	if err != nil {
		return nil, err
	}
	alerts := []string{}
	seen := map[string]bool{}
	for _, b := range batches {
		if b.LocationID == nil || *b.LocationID != w.LocationID || seen[b.SpeciesID] {
			continue
		}
		seen[b.SpeciesID] = true
		sp, err := s.SpeciesFor(ctx, s.DB, farmID, b.SpeciesID)
		if err != nil {
			continue
		}
		if t := sp.TemperatureC; t != nil && w.TempC != nil {
			if t.OptimalMin != nil && *w.TempC < *t.OptimalMin {
				alerts = append(alerts, fmt.Sprintf("%s: water %.1f °C is below the %.0f °C minimum", sp.Name, *w.TempC, *t.OptimalMin))
			}
			if t.OptimalMax != nil && *w.TempC > *t.OptimalMax {
				alerts = append(alerts, fmt.Sprintf("%s: water %.1f °C is above the %.0f °C maximum", sp.Name, *w.TempC, *t.OptimalMax))
			}
		}
		if r := sp.PH; r != nil && w.PH != nil {
			if (r.Min != nil && *w.PH < *r.Min) || (r.Max != nil && *w.PH > *r.Max) {
				alerts = append(alerts, fmt.Sprintf("%s: pH %.1f is outside %.1f–%.1f", sp.Name, *w.PH, val(r.Min), val(r.Max)))
			}
		}
		if r := sp.DissolvedOxygen; r != nil && w.DOmgL != nil && r.Min != nil && *w.DOmgL < *r.Min {
			alerts = append(alerts, fmt.Sprintf("%s: dissolved oxygen %.1f mg/L is below %.0f mg/L — aerate", sp.Name, *w.DOmgL, *r.Min))
		}
	}
	if w.Ammonia != nil && *w.Ammonia > 0.5 {
		alerts = append(alerts, fmt.Sprintf("Ammonia %.2f mg/L is high (keep below 0.5): change water / reduce feed", *w.Ammonia))
	}
	if w.Nitrite != nil && *w.Nitrite > 0.5 {
		alerts = append(alerts, fmt.Sprintf("Nitrite %.2f mg/L is high (keep below 0.5)", *w.Nitrite))
	}
	return alerts, nil
}

func val(p *float64) float64 {
	if p == nil {
		return 0
	}
	return *p
}

// ListWaterLogs returns water tests, newest first, optionally for one location.
func (s *Store) ListWaterLogs(ctx context.Context, farmID, locationID string, limit int) ([]WaterLog, error) {
	q := `SELECT w.id, w.location_id, l.code, w.date, w.temp_c, w.ph, w.do_mg_l, w.ammonia, w.nitrite, w.notes
		FROM water_logs w JOIN locations l ON l.id=w.location_id WHERE w.farm_id=?`
	args := []any{farmID}
	if locationID != "" {
		q += ` AND w.location_id=?`
		args = append(args, locationID)
	}
	if limit <= 0 {
		limit = 200
	}
	q += fmt.Sprintf(` ORDER BY w.date DESC, w.created_at DESC LIMIT %d`, limit)
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WaterLog{}
	for rows.Next() {
		var w WaterLog
		if err := rows.Scan(&w.ID, &w.LocationID, &w.LocationCode, &w.Date, &w.TempC, &w.PH, &w.DOmgL, &w.Ammonia, &w.Nitrite, &w.Notes); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Alerts, _ = s.waterAlerts(ctx, farmID, out[i])
	}
	return out, nil
}

// ---------- Reminders ----------

// Reminder is a task or alert for the dashboard.
type Reminder struct {
	Kind        string `json:"kind"`  // note (written by someone), birth_due, overdue, preg_check, heat, hatch_due, vaccine_due, low_stock, feed_running_out, water, drop, deaths, weather, order_due, dues, withdrawal, weaning
	Level       string `json:"level"` // info | warn | alert
	Date        string `json:"date"`
	DaysLeft    int    `json:"days_left"`
	Title       string `json:"title"`
	Detail      string `json:"detail,omitempty"` // a second line, e.g. the feed to buy and where
	SubjectType string `json:"subject_type,omitempty"`
	SubjectID   string `json:"subject_id,omitempty"`
	SubjectTag  string `json:"subject_tag,omitempty"`
	NoteID      string `json:"note_id,omitempty"`     // a reminder someone wrote: mark it done or snooze it
	Time        string `json:"time,omitempty"`        // HH:MM, when the reminder gave one
	AssignedTo  string `json:"assigned_to,omitempty"` // the team member it is for
	Group       string `json:"group"`                 // task | disease | vaccination | scheme | care
	Published   string `json:"published,omitempty"`   // when the news or scheme was published
	Key         string `json:"key,omitempty"`         // the stored finding
}

// Reminders works out today's tasks and alerts from the records and catalog rules.
func (s *Store) Reminders(ctx context.Context, farmID string) ([]Reminder, error) {
	today := s.today(farmID)
	out := []Reminder{}
	add := func(r Reminder) {
		r.DaysLeft = daysBetween(today, r.Date)
		if r.Group == "" {
			r.Group = groupOf(r.Kind)
		}
		out = append(out, r)
	}

	animals, err := s.ListAnimals(ctx, farmID, AnimalFilter{})
	if err != nil {
		return nil, err
	}
	for _, a := range animals {
		sp, err := s.SpeciesFor(ctx, s.DB, farmID, a.SpeciesID)
		if err != nil {
			continue
		}
		label := called(a.Nickname, a.Tag)
		base := Reminder{SubjectType: "animal", SubjectID: a.ID, SubjectTag: a.Tag}
		if a.Sex == "female" {
			if a.Status == "served" || a.Status == "pregnant" {
				svc, _ := s.lastEvent(ctx, s.DB, farmID, a.ID, "service", today)
				if svc != nil {
					if g := sp.GestationOrIncubation(); g > 0 {
						due := addDays(svc.Date, g)
						left := daysBetween(today, due)
						r := base
						r.Date = due
						switch {
						case left < 0:
							r.Kind, r.Level, r.Title = "overdue", "alert", fmt.Sprintf("%s is %d days past her due date", label, -left)
							add(r)
						case left <= 14:
							r.Kind, r.Level, r.Title = "birth_due", "warn", fmt.Sprintf("%s due to give birth", label)
							add(r)
						}
					}
					if a.Status == "served" && sp.PregCheckDays > 0 {
						check := addDays(svc.Date, sp.PregCheckDays)
						if daysBetween(today, check) <= 3 {
							r := base
							r.Date, r.Kind, r.Level, r.Title = check, "preg_check", "info", fmt.Sprintf("Pregnancy check for %s", label)
							add(r)
						}
					}
				}
			}
			if a.Status == "active" && sp.HeatCycleDays != nil {
				heat, _ := s.lastEvent(ctx, s.DB, farmID, a.ID, "heat", today)
				if heat != nil {
					next := addDays(heat.Date, *sp.HeatCycleDays)
					for next < addDays(today, -2) { // roll forward missed cycles
						next = addDays(next, *sp.HeatCycleDays)
					}
					if d := daysBetween(today, next); d <= 3 {
						r := base
						r.Date, r.Kind, r.Level, r.Title = next, "heat", "info", fmt.Sprintf("%s may come on heat", label)
						add(r)
					}
				}
			}
		}
		// Weaning of young born on the farm.
		if a.Source == "born" && a.DOB != nil && sp.WeaningDays > 0 {
			wean := addDays(*a.DOB, sp.WeaningDays)
			if d := daysBetween(today, wean); d >= 0 && d <= 7 {
				r := base
				r.Date, r.Kind, r.Level, r.Title = wean, "weaning", "info", fmt.Sprintf("Wean %s", label)
				add(r)
			}
		}
	}

	// Next doses set on treatments and vaccinations.
	evs, err := s.ListEvents(ctx, farmID, EventFilter{Types: []string{"treatment", "vaccination", "deworming"}, From: addDays(today, -400), Limit: 2000})
	if err != nil {
		return nil, err
	}
	doneLater := map[string]string{} // subject+product -> latest date given
	for _, e := range evs {
		if e.VoidedAt == nil {
			k := e.SubjectID + "|" + fmt.Sprint(e.Data["product_id"], e.Data["product_name"])
			if e.Date > doneLater[k] {
				doneLater[k] = e.Date
			}
		}
	}
	for _, e := range evs {
		if e.VoidedAt != nil {
			continue
		}
		if vid, _ := e.Data["vaccine_id"].(string); vid != "" && e.Type == "vaccination" {
			continue // the vaccination plan below works out the next dose
		}
		nd, _ := e.Data["next_due"].(string)
		k := e.SubjectID + "|" + fmt.Sprint(e.Data["product_id"], e.Data["product_name"])
		if nd == "" || doneLater[k] > e.Date || daysBetween(today, nd) > 7 {
			continue
		}
		name, _ := e.Data["product_name"].(string)
		if name == "" {
			name = e.Type
		}
		level := "info"
		if nd < today {
			level = "warn"
		}
		add(Reminder{Kind: "vaccine_due", Level: level, Date: nd, Title: fmt.Sprintf("%s due for %s", name, e.SubjectTag),
			SubjectType: e.SubjectType, SubjectID: e.SubjectID, SubjectTag: e.SubjectTag})
	}

	// Vaccination plan: doses due this week or overdue, grouped by vaccine.
	if plan, err := s.VaccinePlan(ctx, farmID); err == nil {
		for _, g := range plan.DueVaccines(7) {
			r := Reminder{Kind: "vaccine_due", Level: "info", Date: g.Due, Title: g.Title(today)}
			if g.Overdue {
				r.Level = "warn"
				// A dose missed long ago (often the first one, due months after birth) is simply due now:
				// "1838 days overdue" tells the farmer nothing more than the title's "overdue".
				if g.Due < addDays(today, -14) {
					r.Date = today
				}
			}
			if len(g.Subjects) == 1 {
				r.SubjectType, r.SubjectID, _ = strings.Cut(g.Subjects[0], "|")
				r.SubjectTag = strings.SplitN(g.Tags[0], " (", 2)[0]
			}
			add(r)
		}
	} else {
		return nil, err
	}

	// Disease: outbreaks reported near the farm and signs of spread on it.
	if alerts, err := s.DiseaseAlerts(ctx, farmID, false); err == nil {
		for _, a := range alerts {
			add(Reminder{Kind: "disease", Level: a.Level, Date: today, Title: a.Headline(), Published: a.ReportedOn, Key: a.Key})
		}
	} else {
		return nil, err
	}

	// Help on offer: every scheme and camp still open. Each is stored once, and listed with its published date.
	if items, err := s.Benefits(ctx, farmID, false); err == nil {
		for _, b := range items {
			date := today
			if b.StartsOn > today {
				date = b.StartsOn
			}
			add(Reminder{Kind: "benefit", Level: "info", Date: date, Title: b.Headline(today), Group: BenefitGroup(b.Kind), Published: b.ReportedOn, Key: b.Key})
		}
	} else {
		return nil, err
	}

	// Batches: incubation hatch dates.
	batches, err := s.ListBatches(ctx, farmID, "", "", "")
	if err != nil {
		return nil, err
	}
	for _, b := range batches {
		sp, err := s.SpeciesFor(ctx, s.DB, farmID, b.SpeciesID)
		if err != nil {
			continue
		}
		base := Reminder{SubjectType: "batch", SubjectID: b.ID, SubjectTag: b.Tag}
		if b.Stage == "incubating" && sp.IncubationDays > 0 {
			hatch := addDays(b.StartDate, sp.IncubationDays)
			if d := daysBetween(today, hatch); d <= 3 {
				r := base
				r.Date, r.Kind, r.Level, r.Title = hatch, "hatch_due", "warn", fmt.Sprintf("%s eggs in %s should hatch", sp.Name, called(b.Name, b.Tag))
				add(r)
			}
		}
	}

	// Eggs, milk or feed well below the usual amount, and flocks losing more birds than normal.
	drops, _, err := s.EarlyWarnings(ctx, farmID)
	if err != nil {
		return nil, err
	}
	for _, d := range drops {
		add(Reminder{Kind: "drop", Level: d.Level, Date: today, Title: d.Title, Detail: d.Detail + " " + d.Checks[0] + ".", SubjectType: d.SubjectType, SubjectID: d.SubjectID, SubjectTag: d.Tag})
	}
	lost, err := s.Deaths(ctx, farmID, "", 7)
	if err != nil {
		return nil, err
	}
	for _, f := range lost.Flocks {
		if deathsHigh(f.Last7, f.Of) {
			add(Reminder{Kind: "deaths", Level: "alert", Date: today, Title: fmt.Sprintf("%s lost %d in the last 7 days: more than normal", f.Label, f.Last7),
				Detail: "Keep them apart from the rest and ask a vet to examine a fresh body.", SubjectType: "batch", SubjectID: f.BatchID, SubjectTag: f.Label})
		}
	}

	// Heat, heavy rain, cold nights or wind in the forecast, for the animals.
	sky, err := s.AnimalWeather(ctx, farmID, nil, false)
	if err != nil {
		return nil, err
	}
	for _, w := range sky.Warnings {
		if w.Remind && daysBetween(today, w.Date) <= 3 {
			add(Reminder{Kind: "weather", Level: w.Level, Date: w.Date, Title: w.Title, Detail: strings.Join(w.Steps[:2], ". ") + "."})
		}
	}

	// Orders to deliver, and old dues.
	if err := s.orderReminders(ctx, farmID, add); err != nil {
		return nil, err
	}

	// What the website shop's order agent found stuck.
	if err := s.syncReminders(ctx, farmID, add); err != nil {
		return nil, err
	}
	if err := s.shopReminders(ctx, farmID, add); err != nil {
		return nil, err
	}

	// Feed and medicine running low or expiring.
	stock, err := s.ListStock(ctx, farmID)
	if err != nil {
		return nil, err
	}
	runOut, err := s.FeedRunningOut(ctx, farmID)
	if err != nil {
		return nil, err
	}
	soon := map[string]bool{}
	for _, r := range runOut {
		soon[r.ItemID] = true
		add(Reminder{Kind: "feed_running_out", Level: "alert", Date: today, Title: r.Headline(), Detail: r.SuggestionLine()})
	}
	for _, it := range stock {
		if it.Low && !soon[it.ID] {
			title, detail := fmt.Sprintf("%s is out of stock", it.Name), ""
			if it.OnHand < 0 {
				title, detail = fmt.Sprintf("Count %s again", it.Name), "More was used than was bought. Add what you bought, or what you have now."
			}
			if it.DaysLeft != nil && it.OnHand > 0 {
				title = fmt.Sprintf("%s lasts about %.0f more days", it.Name, *it.DaysLeft)
			}
			add(Reminder{Kind: "low_stock", Level: "warn", Date: today, Title: title, Detail: detail})
		}
		if it.ExpiryDate != nil && daysBetween(today, *it.ExpiryDate) <= 30 {
			add(Reminder{Kind: "expiry", Level: "warn", Date: *it.ExpiryDate, Title: fmt.Sprintf("%s expires", it.Name)})
		}
		if r, ok := excessReminder(it); ok {
			r.Date = today
			add(r)
		}
	}

	// Growth: get the next stage's feed ready a week before animals move on.
	if growth, err := s.FarmGrowth(ctx, farmID); err == nil {
		for _, g := range growth {
			if g.SwitchSoon() {
				add(switchReminder(g))
			}
		}
	}

	// More animals in a shed or pond than it has room for.
	places, err := s.ListLocations(ctx, farmID)
	if err != nil {
		return nil, err
	}
	for _, l := range places {
		if l.State == "over" {
			add(Reminder{Kind: "crowded", Level: "warn", Date: today, SubjectType: "location", SubjectID: l.ID, SubjectTag: l.Code,
				Title:  fmt.Sprintf("%s has %d animals and room for %d", called(l.Name, l.Code), l.Count, l.Limit),
				Detail: "Crowded animals fall ill more easily. Move some, sell some or make the place bigger. Young ones are counted as needing less room."})
		}
	}

	// Latest water test per location.
	logs, err := s.ListWaterLogs(ctx, farmID, "", 200)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, w := range logs {
		if seen[w.LocationID] {
			continue
		}
		seen[w.LocationID] = true
		if daysBetween(w.Date, today) > 7 {
			continue
		}
		for _, al := range w.Alerts {
			add(Reminder{Kind: "water", Level: "alert", Date: w.Date, Title: w.LocationCode + ": " + al, SubjectType: "location", SubjectID: w.LocationID, SubjectTag: w.LocationCode})
		}
	}

	// Reminders people wrote themselves.
	if err := s.noteReminders(ctx, farmID, add); err != nil {
		return nil, err
	}
	// Beehives, compost and fodder.
	if err := s.apiaryReminders(ctx, farmID, add); err != nil {
		return nil, err
	}
	if err := s.storeReminders(ctx, farmID, add); err != nil {
		return nil, err
	}
	// House plants: watering, feeding, repotting, and propagation batches that may be ready.
	if err := s.houseplantReminders(ctx, farmID, add); err != nil {
		return nil, err
	}

	// Crops: fertilizer due, watering due and harvest coming, from each growing plot's plan.
	plots, err := s.ListPlots(ctx, farmID)
	if err != nil {
		return nil, err
	}
	land, err := s.GetLand(ctx, farmID)
	if err != nil {
		return nil, err
	}
	var crops []Plot // each crop of each plot
	several := map[string]bool{}
	type watering struct {
		at     int // in out
		total  float64
		window string
		crops  []string
		litres []float64
	}
	fed := map[string]bool{}
	water := map[string]*watering{} // one reminder for a field, whatever grows in it
	for _, p := range plots {
		several[p.ID] = len(p.Crops) > 0
		crops = append(crops, p)
		for _, c := range p.Crops {
			crops = append(crops, p.asPlot(c))
		}
	}
	for _, p := range crops {
		if p.Status != "growing" || p.CropID == "" {
			continue
		}
		plan, err := s.planFor(ctx, farmID, p, land, "", false)
		if err != nil {
			return nil, err
		}
		name := called(plan.CropName, p.Code)
		if p.Name != "" && p.Name != p.Code {
			name = called(p.Name, p.Code)
		}
		field := name
		if several[p.ID] && name != called(plan.CropName, p.Code) {
			name += " (" + plan.CropName + ")"
		}
		for _, d := range plan.Fertilizer.Doses {
			title := "Feed " + name + ": " + d.Label
			if d.Status == "due" && !fed[title] { // once for the older and younger groups of a crop
				fed[title] = true
				add(Reminder{Kind: "fertilizer_due", Level: "warn", Date: d.Date, Title: title, SubjectType: "plot", SubjectID: p.ID, SubjectTag: p.Code})
			}
		}
		if w := plan.Water; plan.Planted && plan.Stage.Index < 4 {
			switch w.Status {
			case "water_today":
				x := water[p.ID]
				if x == nil {
					add(Reminder{Kind: "water_due", Level: "info", Date: today, SubjectType: "plot", SubjectID: p.ID, SubjectTag: p.Code})
					x = &watering{at: len(out) - 1, window: w.Window}
					water[p.ID] = x
				}
				x.total += w.PerWateringL
				i := 0
				for i < len(x.crops) && x.crops[i] != plan.CropName {
					i++
				}
				if i < len(x.crops) { // an older and a younger group of one crop
					x.litres[i] += w.PerWateringL
				} else {
					x.crops, x.litres = append(x.crops, plan.CropName), append(x.litres, w.PerWateringL)
				}
				r := &out[x.at]
				r.Title = fmt.Sprintf("Water %s today, %s: about %s litres", field, x.window, thousands(x.total))
				if len(x.crops) > 1 {
					each := make([]string, len(x.crops))
					for i, c := range x.crops {
						each[i] = c + " " + thousands(x.litres[i]) + " litres"
					}
					r.Detail = strings.Join(each, ", ") + "."
				}
			case "rain_skip":
				if water["skip"+p.ID] != nil {
					break
				}
				water["skip"+p.ID] = &watering{}
				add(Reminder{Kind: "water_skip", Level: "info", Date: today, Title: "Skip watering " + field + " today: rain is expected", SubjectType: "plot", SubjectID: p.ID, SubjectTag: p.Code})
			case "rainfed":
				if w.NextDate != "" && w.NextDate <= addDays(today, 2) {
					add(Reminder{Kind: "water_due", Level: "warn", Date: w.NextDate, Title: fmt.Sprintf("Dry spell: %s may need a life-saving watering (about %s litres)", name, thousands(w.PerWateringL)), SubjectType: "plot", SubjectID: p.ID, SubjectTag: p.Code})
				}
			}
		}
		if h := plan.Harvest; h != nil && h.DaysLeft <= 7 && h.DaysLeft >= -14 {
			add(Reminder{Kind: "harvest_due", Level: "info", Date: h.From, Title: h.Label + " of " + name + " from " + h.From, SubjectType: "plot", SubjectID: p.ID, SubjectTag: p.Code})
		}
	}

	rank := map[string]int{"alert": 0, "warn": 1, "info": 2}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].Level] != rank[out[j].Level] {
			return rank[out[i].Level] < rank[out[j].Level]
		}
		return out[i].Date < out[j].Date
	})
	return out, nil
}

// thousands rounds n and groups its digits: 19335.4 -> "19,335".
func thousands(n float64) string {
	s := strconv.FormatInt(int64(math.Round(math.Abs(n))), 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if n <= -0.5 {
		s = "-" + s
	}
	return s
}
