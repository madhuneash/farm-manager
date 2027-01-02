package farm

import (
	"context"
	"database/sql"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// What a sale outside the website took from the farm's own stock of milk, eggs, harvest or honey.

// StockLeft is one kind of farm produce, and about how much of it is left.
type StockLeft struct {
	Key   string  `json:"key"`
	Label string  `json:"label"`
	Unit  string  `json:"unit"` // egg, litre, kg
	Left  float64 `json:"left"`
}

// keepsFor is how many days back produce still counts as in stock here. The website has its own, exact days.
var keepsFor = map[string]int{"eggs": 21, "milk": 3, "crop": 60, "honey": 730}

const noStock = "none"

func stockKind(key string) string { k, _, _ := strings.Cut(key, ":"); return k }

// StockLeft lists what the farm logged and hasn't sold, used or spoiled. except leaves one order or money entry out.
func (s *Store) StockLeft(ctx context.Context, q queryer, farmID, except string) ([]StockLeft, error) {
	today := s.today(farmID)
	in, names, order := map[string]float64{}, map[string]string{}, []string{}
	add := func(key, name string, n float64) {
		if _, ok := in[key]; !ok {
			order = append(order, key)
		}
		in[key], names[key] = in[key]+n, name
	}
	read := func(query string, args []any, f func(*sql.Rows) error) error {
		rows, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := f(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	for _, kind := range []string{"eggs", "milk"} {
		err := read(`SELECT COALESCE(a.species_id,b.species_id,''), SUM(COALESCE(json_extract(e.data,'$.qty'),0)) FROM events e
			LEFT JOIN animals a ON e.subject_type='animal' AND a.id=e.subject_id LEFT JOIN batches b ON e.subject_type='batch' AND b.id=e.subject_id
			WHERE e.farm_id=? AND e.type='production' AND e.voided_at IS NULL AND e.date>=? AND json_extract(e.data,'$.product')=? GROUP BY 1 ORDER BY 1`,
			[]any{farmID, addDays(today, -keepsFor[kind]), kind}, func(r *sql.Rows) error {
				var sp string
				var n float64
				if err := r.Scan(&sp, &n); err != nil {
					return err
				}
				name := map[string]string{"eggs": "Eggs", "milk": "Milk"}[kind]
				if x, ok := catalog.Get(sp); ok {
					name = x.Name + " " + strings.ToLower(name)
				}
				add(kind+":"+sp, name, n)
				return nil
			})
		if err != nil {
			return nil, err
		}
	}
	err := read(`SELECT l.plot_id, COALESCE(json_extract(l.data,'$.plot_crop_id'),''), COALESCE(c.crop_name,p.crop_name), COALESCE(NULLIF(p.name,''),p.code), SUM(COALESCE(json_extract(l.data,'$.qty_kg'),0))
		FROM plot_logs l JOIN plots p ON p.id=l.plot_id LEFT JOIN plot_crops c ON c.id=json_extract(l.data,'$.plot_crop_id')
		WHERE l.farm_id=? AND l.type='harvest' AND l.voided_at IS NULL AND l.date>=? AND COALESCE(json_extract(l.data,'$.price_minor'),0)=0 GROUP BY 1,2 HAVING SUM(COALESCE(json_extract(l.data,'$.qty_kg'),0))>0 ORDER BY 3`,
		[]any{farmID, addDays(today, -keepsFor["crop"])}, func(r *sql.Rows) error {
			var plot, extra, crop, where string
			var n float64
			if err := r.Scan(&plot, &extra, &crop, &where, &n); err != nil {
				return err
			}
			add("crop:"+plot+":"+extra, crop+" ("+where+")", n)
			return nil
		})
	if err != nil {
		return nil, err
	}
	err = read(`SELECT COALESCE(SUM(COALESCE(json_extract(data,'$.honey_kg'),0)),0) FROM hive_logs WHERE farm_id=? AND type='harvest' AND voided_at IS NULL AND date>=? AND COALESCE(json_extract(data,'$.price_minor'),0)=0`,
		[]any{farmID, addDays(today, -keepsFor["honey"])}, func(r *sql.Rows) error {
			var n float64
			err := r.Scan(&n)
			if n > 0 {
				add("honey:", "Honey", n)
			}
			return err
		})
	if err != nil {
		return nil, err
	}
	less := func(r *sql.Rows) error {
		var key, day string
		var n float64
		if err := r.Scan(&key, &day, &n); err != nil {
			return err
		}
		if _, ok := in[key]; ok && day >= addDays(today, -keepsFor[stockKind(key)]) {
			in[key] -= n
		}
		return nil
	}
	if err := read(stockOut, []any{farmID, except}, less); err != nil {
		return nil, err
	}
	// Sold on the website, and what was marked used or broken there. A phone has no shop, so there it is nothing.
	if err := read(`SELECT p.kind||':'||p.source_id||CASE p.kind WHEN 'crop' THEN ':'||p.product ELSE '' END, m.date, m.n/CASE p.unit WHEN 'piece' THEN 1.0 ELSE 1000.0 END FROM shop_pools p JOIN (
			SELECT pool_id,date,qty_base AS n FROM shop_sales WHERE returned=0 UNION ALL SELECT pool_id,date,-qty_base FROM shop_stock_moves) m ON m.pool_id=p.id
			WHERE p.farm_id=? AND p.kind IN ('eggs','milk','crop','honey')`, []any{farmID}, less); err != nil {
		return nil, err
	}
	out := []StockLeft{}
	for _, k := range order {
		out = append(out, StockLeft{Key: k, Label: names[k], Unit: stockUnit(k), Left: round1(max(0, in[k]))})
	}
	return out, nil
}

// stockOut is every sale outside the website that took from stock: what, when and how much. ?2 leaves one out.
const stockOut = `SELECT stock_key, CASE delivered_on WHEN '' THEN due_on ELSE delivered_on END, qty FROM orders WHERE farm_id=?1 AND status='delivered' AND stock_key NOT IN ('','none') AND id<>?2
	UNION ALL SELECT stock_key, date, stock_qty FROM money_entries WHERE farm_id=?1 AND voided_at IS NULL AND stock_key NOT IN ('','none') AND stock_qty>0 AND id<>?2`

func stockUnit(key string) string {
	switch stockKind(key) {
	case "eggs":
		return "egg"
	case "milk":
		return "litre"
	}
	return "kg"
}

// FarmStockOut is what those sales took from one kind of stock since a day, for the website's own count.
func FarmStockOut(ctx context.Context, q queryer, farmID, key, since string, f func(day string, qty float64)) error {
	rows, err := q.QueryContext(ctx, `SELECT * FROM (`+stockOut+`) WHERE 1=1`, farmID, "")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k, day string
		var n float64
		if err := rows.Scan(&k, &day, &n); err != nil {
			return err
		}
		if k == key && day >= since {
			f(day, n)
		}
	}
	return rows.Err()
}

// inStockUnits turns an amount into eggs, litres or kilos. ok is false for a unit that isn't one of them, such as bunches.
func inStockUnits(key string, qty float64, unit string) (float64, bool) {
	u := strings.ToLower(strings.Trim(strings.TrimSpace(unit), ". "))
	switch stockKind(key) {
	case "eggs":
		switch u {
		case "", "egg", "eggs", "piece", "pieces", "pcs", "nos", "each", "no":
			return qty, true
		case "dozen", "dozens":
			return qty * 12, true
		case "tray", "trays":
			return qty * 30, true
		}
	case "milk":
		switch u {
		case "", "litre", "litres", "liter", "liters", "l", "ltr", "kg":
			return qty, true
		case "ml":
			return qty / 1000, true
		}
	default:
		switch u {
		case "", "kg", "kgs", "kilo", "kilos", "kilogram":
			return qty, true
		case "g", "gram", "grams":
			return qty / 1000, true
		case "quintal", "quintals":
			return qty * 100, true
		case "tonne", "tonnes", "ton", "tons":
			return qty * 1000, true
		}
	}
	return 0, false
}

// guessStock finds what a sale was taken from: the only kind the farm has, or the one the words name.
func guessStock(list []StockLeft, category, words, linkType, linkID string) string {
	kind := map[string]string{"eggs": "eggs", "milk": "milk", "crop_sale": "crop", "honey": "honey"}[category]
	if kind == "" {
		return ""
	}
	words = " " + strings.ToLower(words) + " "
	var all, named []string
	for _, x := range list {
		if stockKind(x.Key) != kind {
			continue
		}
		if linkType == "species" && x.Key == kind+":"+linkID {
			return x.Key
		}
		if linkType == "plot" && !strings.HasPrefix(x.Key, "crop:"+linkID+":") {
			continue
		}
		all = append(all, x.Key)
		name := strings.ToLower(x.Label)
		if kind == "crop" {
			name, _, _ = strings.Cut(name, " (")
		} else {
			name = strings.TrimSuffix(name, " "+kind)
			if name == "chicken" && strings.Contains(words, " hen") {
				named = append(named, x.Key)
				continue
			}
		}
		if strings.Contains(words, strings.TrimSuffix(name, "s")) {
			named = append(named, x.Key)
		}
	}
	if len(named) == 1 {
		return named[0]
	}
	if len(all) == 1 && kind != "crop" {
		return all[0]
	}
	return ""
}

// enough asks before more is sold than the farm has logged.
func (s *Store) enough(ctx context.Context, list []StockLeft, key string, qty float64) error {
	for _, x := range list {
		if x.Key == key && qty > x.Left+0.05 {
			unit := map[string]string{"egg": "", "litre": " litres", "kg": " kg"}[x.Unit]
			return ask(ctx, "Your records have only %s%s of %s left, not %s%s. Save it anyway?", amountText(x.Left), unit, strings.ToLower(x.Label), amountText(qty), unit)
		}
	}
	return nil
}

func validStockKey(key string, list []StockLeft) bool {
	if key == "" || key == noStock {
		return true
	}
	for _, x := range list {
		if x.Key == key {
			return true
		}
	}
	return false
}
