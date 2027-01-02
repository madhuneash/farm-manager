package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"sort"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// Pool is one thing in stock, in pieces, grams or millilitres.
type Pool struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	SourceID  string `json:"source_id"`
	Product   string `json:"product"`
	Unit      string `json:"unit"`
	ShelfDays int    `json:"shelf_days"`
	Since     string `json:"since"`
	Limit     *int64 `json:"limit"`
	OnHand    int64  `json:"on_hand"` // before holds
	Held      int64  `json:"held"`    // in carts now
	OnFarm    int64  `json:"on_farm"` // what the farm's records say, before the limit
	Why       string `json:"why,omitempty"`
	UseBy     string `json:"use_by,omitempty"`  // the oldest stock's last good day
	Late      int64  `json:"late,omitempty"`    // good today, but not by the next delivery or pickup day
	Soon      int64  `json:"soon,omitempty"`    // how much of it is near its end
	Expired   bool   `json:"expired,omitempty"` // the newest stock went past its time, and nothing fresh is left
	gone      []lot  // what expired unsold
	lots      []lot  // what is left, oldest first
}

// Free is what can still be put in a cart.
func (p Pool) Free() int64 { return max(0, p.OnHand-p.Held) }

// counted pools are counted on the farm: selling one takes it off the farm's own record.
// The others add up what was logged since a day, less what was sold.
func (p Pool) counted() bool {
	switch p.Kind {
	case "animal", "batch", "propagation", "houseplant", "store":
		return true
	}
	return false
}

const poolCols = `id,kind,source_id,product,unit,shelf_days,since,limit_base`

func scanPool(scan func(...any) error) (Pool, error) {
	var p Pool
	err := scan(&p.ID, &p.Kind, &p.SourceID, &p.Product, &p.Unit, &p.ShelfDays, &p.Since, &p.Limit)
	return p, err
}

// pools returns a farm's pools with their stock right now. Holds that have run out are ignored here,
// whether or not the clean-up has seen them, so a count is never a moment out of date.
func (s *Service) pools(ctx context.Context, q queryer, farmID string, ids ...string) (map[string]*Pool, error) {
	out := map[string]*Pool{}
	var list []*Pool
	query, args := `SELECT `+poolCols+` FROM shop_pools WHERE farm_id=?`, []any{farmID}
	if len(ids) > 0 {
		raw, _ := json.Marshal(ids)
		query, args = query+` AND id IN (SELECT value FROM json_each(?))`, append(args, string(raw))
	}
	err := each(ctx, q, func(scan func(...any) error) error {
		p, err := scanPool(scan)
		out[p.ID] = &p
		list = append(list, &p)
		return err
	}, query, args...)
	if err != nil {
		return nil, err
	}
	for _, p := range list {
		if err := s.count(ctx, q, farmID, p); err != nil {
			return nil, err
		}
	}
	err = each(ctx, q, func(scan func(...any) error) error {
		var id string
		var n int64
		if err := scan(&id, &n); err != nil {
			return err
		}
		if p := out[id]; p != nil {
			p.Held = n
		}
		return nil
	}, `SELECT h.pool_id, SUM(h.qty_base) FROM shop_holds h JOIN shop_pools p ON p.id=h.pool_id WHERE p.farm_id=? AND h.expires_ms>? GROUP BY h.pool_id`, farmID, s.ms())
	return out, err
}

// count works out what one pool has.
func (s *Service) count(ctx context.Context, q queryer, farmID string, p *Pool) error {
	if err := s.countAll(ctx, q, farmID, p); err != nil {
		return err
	}
	if p.Limit != nil { // the farmer chose to sell only some
		p.OnHand = min(p.OnHand, *p.Limit)
	}
	return nil
}

func (s *Service) countAll(ctx context.Context, q queryer, farmID string, p *Pool) error {
	if !p.counted() {
		return s.countLots(ctx, q, farmID, p)
	}
	n, why, err := s.onFarm(ctx, q, farmID, p)
	if err != nil {
		return err
	}
	p.OnFarm, p.Why = n, why
	var waiting int64 // sold here, and not yet taken off the farm's record
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(qty_base),0) FROM shop_sales WHERE pool_id=? AND returned=0 AND applied=0`, p.ID).Scan(&waiting); err != nil {
		return err
	}
	p.OnHand = max(0, n-waiting)
	if waiting > n && why == "" {
		p.Why = "More were sold on the website than the farm's records still have"
	}
	return nil
}

var statusWhy = map[string]string{"sick": "Sick", "quarantine": "In quarantine", "sold": "Sold", "died": "Died", "slaughtered": "Slaughtered", "given_away": "Given away", "removed": "Taken off the farm's list"}

// onFarm reads the farm's own count, and why it is none.
func (s *Service) onFarm(ctx context.Context, q queryer, farmID string, p *Pool) (n int64, why string, err error) {
	var status string
	switch p.Kind {
	case "animal":
		err = q.QueryRowContext(ctx, `SELECT status FROM animals WHERE id=? AND farm_id=?`, p.SourceID, farmID).Scan(&status)
		if err == nil {
			if why = statusWhy[status]; why == "" {
				n = 1
			}
		}
	case "batch":
		var stage string
		err = q.QueryRowContext(ctx, `SELECT status,stage,live_count FROM batches WHERE id=? AND farm_id=?`, p.SourceID, farmID).Scan(&status, &stage, &n)
		if err == nil && status != "active" {
			n, why = 0, "The flock or batch is closed"
		} else if err == nil && stage == "incubating" {
			n, why = 0, "Still eggs in the incubator"
		}
	case "propagation":
		err = q.QueryRowContext(ctx, `SELECT stage, MAX(0, MIN(started-sold-lost-kept, rooted-sold-kept)) FROM propagations WHERE id=? AND farm_id=?`, p.SourceID, farmID).Scan(&status, &n)
		if err == nil && (status == "rooting" || status == "closed") {
			n, why = 0, map[string]string{"rooting": "Still rooting", "closed": "The batch is closed"}[status]
		}
	case "houseplant":
		err = q.QueryRowContext(ctx, `SELECT status FROM houseplants WHERE id=? AND farm_id=?`, p.SourceID, farmID).Scan(&status)
		if err == nil && status == "active" {
			n = 1
		} else {
			why = "No longer on the farm"
		}
	case "store":
		var kg float64
		err = q.QueryRowContext(ctx, `SELECT s.status, COALESCE((SELECT SUM(CASE l.type WHEN 'harvest' THEN l.qty_kg WHEN 'use' THEN -l.qty_kg WHEN 'sell' THEN -l.qty_kg WHEN 'spoil' THEN -l.qty_kg ELSE 0 END)
			FROM store_logs l WHERE l.store_id=s.id AND l.voided_at IS NULL),0) FROM stores s WHERE s.id=? AND s.farm_id=?`, p.SourceID, farmID).Scan(&status, &kg)
		if n = max(0, round(kg*1000)); n == 0 {
			why = "None harvested and left"
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "No longer in the farm's records", nil
	}
	return n, why, err
}

// farmStockKey names a pool as the farm's order book and money do.
func farmStockKey(p *Pool) string {
	switch p.Kind {
	case "eggs", "milk":
		return p.Kind + ":" + p.SourceID
	case "crop":
		return "crop:" + p.SourceID + ":" + p.Product
	case "honey":
		return "honey:"
	}
	return ""
}

type lot struct {
	date string
	qty  int64
}

// countLots adds up what was logged since the pool began. Older lots are sold first, and what is past its
// shelf life no longer counts.
func (s *Service) countLots(ctx context.Context, q queryer, farmID string, p *Pool) error {
	in, err := s.logged(ctx, q, farmID, p)
	if err != nil {
		return err
	}
	var out []lot
	err = each(ctx, q, func(scan func(...any) error) error {
		var l lot
		if err := scan(&l.date, &l.qty); err != nil {
			return err
		}
		if l.qty >= 0 {
			in = append(in, l)
		} else {
			out = append(out, lot{l.date, -l.qty})
		}
		return nil
	}, `SELECT date, qty_base FROM shop_stock_moves WHERE pool_id=?1
		UNION ALL SELECT date, -qty_base FROM shop_sales WHERE pool_id=?1 AND returned=0`, p.ID)
	if err != nil {
		return err
	}
	today := s.Farms.Today(farmID)
	if key := farmStockKey(p); key != "" { // sold at the gate, to the dairy, through the order book
		per := 1000.0
		if p.Unit == "piece" {
			per = 1
		}
		if err := farm.FarmStockOut(ctx, q, farmID, key, p.Since, func(day string, n float64) { out = append(out, lot{day, round(n * per)}) }); err != nil {
			return err
		}
	}
	first := today
	if p.ShelfDays > 0 {
		if first, err = s.firstDay(ctx, q, farmID); err != nil {
			return err
		}
	}
	sum, over, rest := left(in, out, p.ShelfDays, today)
	p.OnHand, p.lots = sum, rest
	for i, l := range rest {
		end := addDays(l.date, p.ShelfDays)
		switch {
		case p.ShelfDays == 0 || l.qty == 0:
		case end < today:
			p.gone = append(p.gone, l)
			p.Expired = i == len(rest)-1 && sum == 0
		default:
			if p.UseBy == "" {
				p.UseBy = end
			}
			if end <= addDays(today, soonDays(p.ShelfDays)) {
				p.Soon += l.qty
			}
		}
	}
	if p.ShelfDays > 0 && !p.Expired { // what would be past its time before anyone can have it isn't sold
		var late int64
		for _, l := range rest {
			if end := addDays(l.date, p.ShelfDays); end >= today && end < first {
				late += l.qty
			}
		}
		p.Late = late
		if p.OnHand -= late; late > 0 && p.OnHand == 0 {
			p.Why = "What is left is best before the next delivery or pickup day"
		}
	}
	if p.Expired {
		p.Why = "Past its " + itoa(int64(p.ShelfDays)) + " days, so it is off the website until you log fresh"
	}
	if over > 0 {
		p.Why = "More was sold on the website than the farm has logged"
	}
	p.OnFarm = p.OnHand
	return nil
}

// left is what remains fresh, how much of what went out was never logged as coming in, and what is left of each lot, oldest first.
func left(in, out []lot, shelf int, today string) (sum, over int64, rest []lot) {
	sort.SliceStable(in, func(i, j int) bool { return in[i].date < in[j].date })
	sort.SliceStable(out, func(i, j int) bool { return out[i].date < out[j].date })
	fresh := func(l lot, on string) bool { return shelf == 0 || on <= addDays(l.date, shelf) }
	for _, o := range out {
		for i := range in {
			if o.qty == 0 {
				break
			}
			if in[i].date > o.date || !fresh(in[i], o.date) {
				continue
			}
			n := min(in[i].qty, o.qty)
			in[i].qty -= n
			o.qty -= n
		}
		for i := range in { // sold before it was logged: it comes off the next lot
			if o.qty == 0 {
				break
			}
			if in[i].date > o.date {
				n := min(in[i].qty, o.qty)
				in[i].qty -= n
				o.qty -= n
			}
		}
		over += o.qty
	}
	for _, l := range in {
		if fresh(l, today) {
			sum += l.qty
		}
	}
	return sum, over, in
}

// logged is what the farm recorded for a pool: eggs, milk, harvests, honey. Milk and eggs from animals under
// medicine are left out, and so is a harvest that was logged with its price, because it was sold there and then.
func (s *Service) logged(ctx context.Context, q queryer, farmID string, p *Pool) ([]lot, error) {
	var in []lot
	add := func(scan func(...any) error, per float64) error {
		var l lot
		var qty float64
		if err := scan(&l.date, &qty); err != nil {
			return err
		}
		if l.qty = round(qty * per); l.qty > 0 {
			in = append(in, l)
		}
		return nil
	}
	switch p.Kind {
	case "eggs", "milk":
		per := 1.0
		if p.Kind == "milk" {
			per = 1000
		}
		err := each(ctx, q, func(scan func(...any) error) error { return add(scan, per) }, `SELECT e.date, COALESCE(json_extract(e.data,'$.qty'),0) FROM events e
			LEFT JOIN animals a ON e.subject_type='animal' AND a.id=e.subject_id
			LEFT JOIN batches b ON e.subject_type='batch' AND b.id=e.subject_id
			WHERE e.farm_id=?1 AND e.type='production' AND e.voided_at IS NULL AND e.date>=?2 AND json_extract(e.data,'$.product')=?3
			AND COALESCE(a.species_id,b.species_id)=?4
			AND NOT EXISTS (SELECT 1 FROM events t WHERE t.farm_id=e.farm_id AND t.subject_type=e.subject_type AND t.subject_id=e.subject_id AND t.voided_at IS NULL
				AND t.type IN ('treatment','vaccination','deworming') AND t.date<=e.date AND json_extract(t.data,'$.withdrawal_until.'||?3)>=e.date)`,
			farmID, p.Since, p.Kind, p.SourceID)
		return in, err
	case "crop":
		pieces, err := pieceGrams(ctx, q, p.ID)
		if err != nil {
			return in, err
		}
		err = each(ctx, q, func(scan func(...any) error) error {
			var l lot
			var kg, n, one float64
			if err := scan(&l.date, &kg, &n, &one); err != nil {
				return err
			}
			l.qty = round(kg * 1000)
			for _, g := range pieces { // a hundred nuts picked are a hundred nuts for sale, whatever they weigh
				if one > 0 && n > 0 && math.Abs(one-float64(g)) <= 0.35*float64(g) {
					l.qty = round(n * float64(g))
					break
				}
			}
			if l.qty > 0 {
				in = append(in, l)
			}
			return nil
		}, `SELECT l.date, COALESCE(json_extract(l.data,'$.qty_kg'),0), COALESCE(json_extract(l.data,'$.qty'),0), COALESCE(json_extract(l.data,'$.unit_g'),0) FROM plot_logs l
			WHERE l.farm_id=? AND l.plot_id=? AND l.type='harvest' AND l.voided_at IS NULL AND l.date>=? AND COALESCE(json_extract(l.data,'$.plot_crop_id'),'')=?
			AND COALESCE(json_extract(l.data,'$.price_minor'),0)=0`, farmID, p.SourceID, p.Since, p.Product)
		return in, err
	case "honey":
		err := each(ctx, q, func(scan func(...any) error) error { return add(scan, 1000) }, `SELECT date, COALESCE(json_extract(data,'$.honey_kg'),0) FROM hive_logs
			WHERE farm_id=? AND type='harvest' AND voided_at IS NULL AND date>=? AND COALESCE(json_extract(data,'$.price_minor'),0)=0`, farmID, p.Since)
		return in, err
	}
	return in, nil // entered by hand
}

// pieceGrams is what one piece is taken to weigh in the listings of a pool that are sold by the piece.
func pieceGrams(ctx context.Context, q queryer, pool string) ([]int64, error) {
	var out []int64
	err := each(ctx, q, func(scan func(...any) error) error {
		var label string
		var g int64
		if err := scan(&label, &g); err != nil {
			return err
		}
		if catalog.LabelGrams(label) == 0 && g > 1 {
			out = append(out, g)
		}
		return nil
	}, `SELECT l.unit_label, p.qty_base FROM shop_listing_parts p JOIN shop_listings l ON l.id=p.listing_id WHERE p.pool_id=? ORDER BY p.qty_base`, pool)
	return out, err
}

// SetStock makes a listing's stock the given number of its units, or with units nil lets the farm's own count decide.
// What is counted by hand (made is then the day it was made, today if empty) can be raised; the rest never goes above the
// farm's records.
func (s *Service) SetStock(ctx context.Context, farmID, userID, listingID string, units *int64, note string, made ...string) error {
	if units != nil && (*units < 0 || *units > 1e7) {
		return farm.Invalid("enter how many are for sale")
	}
	note = clip(note, 200)
	return s.changed(ctx, farmID, func(tx *sql.Tx) error {
		l, p, err := s.onePool(ctx, tx, farmID, listingID)
		if err != nil {
			return err
		}
		part := l.Parts[0]
		before := p.OnHand / part.Qty
		detail := l.Title + ": back to the farm's own count"
		if p.Kind != "manual" {
			var limit any
			if units != nil {
				limit = *units * part.Qty
				if *units*part.Qty > p.OnFarm {
					return over(p, part.Qty)
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE shop_pools SET limit_base=? WHERE id=?`, limit, p.ID); err != nil {
				return err
			}
		} else {
			if units == nil {
				return farm.Invalid("enter how many are for sale")
			}
			day := s.Farms.Today(farmID)
			if len(made) > 0 && made[0] != "" {
				if _, err := farm.ParseDate(made[0]); err != nil {
					return err
				}
				if day = made[0]; day > s.Farms.Today(farmID) {
					return farm.Invalid("the day it was made can't be in the future")
				}
				if p.ShelfDays > 0 && addDays(day, p.ShelfDays) < s.Farms.Today(farmID) {
					return farm.Invalid("made then, it is already past its %d days", p.ShelfDays)
				}
			}
			if d := *units*part.Qty - p.OnHand; d != 0 {
				if d < 0 {
					day = s.Farms.Today(farmID)
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO shop_stock_moves(id,farm_id,pool_id,qty_base,date,note,user_id,at_ms) VALUES (?,?,?,?,?,?,?,?)`,
					farm.NewID(), farmID, p.ID, d, day, note, userID, s.ms()); err != nil {
					return err
				}
			}
		}
		if units != nil {
			detail = l.Title + ": " + itoa(before) + " → " + itoa(*units)
		}
		if note != "" {
			detail += " (" + note + ")"
		}
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.stock", "listing", l.ID, detail)
	})
}

// changed runs a change that can bring stock back, then tells the people waiting for it, in the same transaction.
func (s *Service) changed(ctx context.Context, farmID string, fn func(tx *sql.Tx) error) error {
	return s.tx(ctx, farmID, func(tx *sql.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		return s.tellWaiting(ctx, tx, farmID)
	})
}
