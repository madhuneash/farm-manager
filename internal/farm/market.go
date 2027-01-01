package farm

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/geo"
)

// MarketItem is something the farm sells, with its prices.
type MarketItem struct {
	Item   string        `json:"item"` // eggs:chicken, milk:cow, live:goat, crop:tomato
	Name   string        `json:"name"`
	Icon   string        `json:"icon"`
	Unit   string        `json:"unit"`  // egg | litre | kg
	Group  string        `json:"group"` // animals | crops
	Own    *MarketPrice  `json:"own"`   // what the farmer gets
	Web    []MarketPrice `json:"web"`   // the newest found at each market
	Sale   *MarketPrice  `json:"sale"`  // from the last sale with a weight
	Advice string        `json:"advice"`
}

// MarketPrice is one price with its date and where it is from.
type MarketPrice struct {
	ID         string `json:"id"`
	Item       string `json:"item"`
	Unit       string `json:"unit"`
	PriceMinor int64  `json:"price_minor"`
	LowMinor   int64  `json:"low_minor"`
	HighMinor  int64  `json:"high_minor"`
	Before     int64  `json:"before_minor"` // the price before, for the change
	Currency   string `json:"currency"`
	Market     string `json:"market"`
	PriceOn    string `json:"price_on"`
	Source     string `json:"source"` // own | web | sale
	URL        string `json:"url"`
}

// MarketRun is one look for prices.
type MarketRun struct {
	ID         string  `json:"id"`
	Status     string  `json:"status"`
	Summary    string  `json:"summary"`
	Error      string  `json:"error"`
	Found      int     `json:"found"`
	StartedAt  string  `json:"started_at"`
	FinishedAt *string `json:"finished_at"`
}

// MarketFound is a price the helper found, in whole money.
type MarketFound struct {
	Item, Market, PriceOn, URL string
	Price, Low, High           float64
}

const marketAge = 45 // days a price found on the web is shown

// marketItems lists what the farm can sell: products of its animals and the crops on its plots.
func (s *Store) marketItems(ctx context.Context, farmID string) ([]MarketItem, error) {
	counts, err := s.HeadCounts(ctx, farmID)
	if err != nil {
		return nil, err
	}
	out := []MarketItem{}
	ids := []string{}
	for id, c := range counts {
		if c.Total > 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		sp, ok := catalog.Get(id)
		if !ok || id == "dog" || id == "horse" || strings.Contains(sp.Category, "ornamental") {
			continue
		}
		has := func(p string) bool {
			for _, x := range sp.Products {
				if x == p {
					return true
				}
			}
			return false
		}
		if has("eggs") {
			out = append(out, MarketItem{Item: "eggs:" + id, Name: sp.Name + " eggs", Icon: "🥚", Unit: "egg", Group: "animals"})
		}
		if has("milk") && id != "sheep" {
			out = append(out, MarketItem{Item: "milk:" + id, Name: sp.Name + " milk", Icon: "🥛", Unit: "litre", Group: "animals"})
		}
		name := sp.Name + ", live weight"
		if strings.HasPrefix(sp.Category, "fish") {
			name = sp.Name
		}
		if id == "chicken" { // two birds with very different prices
			all, meat := 0, 0
			if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(purpose='broiler'),0) FROM batches WHERE farm_id=? AND species_id='chicken' AND status='active' AND live_count>0`, farmID).Scan(&all, &meat); err != nil {
				return nil, err
			}
			name = "Country chicken, live weight"
			if all > 0 && all == meat {
				name = "Broiler chicken, live weight"
			}
		}
		out = append(out, MarketItem{Item: "live:" + id, Name: name, Icon: sp.Icon, Unit: "kg", Group: "animals"})
	}
	plots, err := s.ListPlots(ctx, farmID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, p := range plots {
		for _, c := range append([]Plot{p}, cropsOf(p)...) {
			if c.CropID == "" || seen[CropKey(c.CropID, c.CropName)] {
				continue
			}
			i := infoFor(c.CropID, c.CropName, c.CropInfo)
			k := CropKey(c.CropID, i.Name)
			if seen[k] || i.Kind == "timber" {
				continue
			}
			seen[k], seen[CropKey(c.CropID, c.CropName)] = true, true
			if i.Icon == "" {
				i.Icon = "🌱"
			}
			out = append(out, MarketItem{Item: k, Name: i.Name, Icon: i.Icon, Unit: "kg", Group: "crops"})
		}
	}
	for i := range out {
		out[i].Web = []MarketPrice{}
	}
	return out, nil
}

func (s *Store) marketPrices(ctx context.Context, farmID, currency string) ([]MarketPrice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,item,unit,price_minor,low_minor,high_minor,currency,market,price_on,source,url FROM market_prices
		WHERE farm_id=? AND currency=? AND deleted_at IS NULL ORDER BY price_on DESC, created_at DESC`, farmID, currency)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MarketPrice{}
	for rows.Next() {
		var p MarketPrice
		if err := rows.Scan(&p.ID, &p.Item, &p.Unit, &p.PriceMinor, &p.LowMinor, &p.HighMinor, &p.Currency, &p.Market, &p.PriceOn, &p.Source, &p.URL); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// lastSales is the price of a kg at the last sale of each species that gave a weight and a price.
func (s *Store) lastSales(ctx context.Context, farmID, currency string) (map[string]MarketPrice, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(a.species_id,b.species_id,''), e.date, json_extract(e.data,'$.price_minor'), json_extract(e.data,'$.weight_kg')
		FROM events e LEFT JOIN animals a ON e.subject_type='animal' AND a.id=e.subject_id LEFT JOIN batches b ON e.subject_type='batch' AND b.id=e.subject_id
		WHERE e.farm_id=? AND e.type IN ('sale','harvest') AND e.voided_at IS NULL AND json_extract(e.data,'$.price_minor')>0 AND json_extract(e.data,'$.weight_kg')>0 ORDER BY e.date, e.created_at`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]MarketPrice{}
	for rows.Next() {
		var sp, day string
		var price, kg float64
		if err := rows.Scan(&sp, &day, &price, &kg); err != nil {
			return nil, err
		}
		if per := int64(math.Round(price / kg)); per > 0 {
			out["live:"+sp] = MarketPrice{Item: "live:" + sp, Unit: "kg", PriceMinor: per, Currency: currency, PriceOn: day, Source: "sale"}
		}
	}
	return out, rows.Err()
}

// Market is the price board: for each thing the farm sells, the farmer's own price and what was found nearby.
func (s *Store) Market(ctx context.Context, farmID, currency string) ([]MarketItem, error) {
	items, err := s.marketItems(ctx, farmID)
	if err != nil {
		return nil, err
	}
	prices, err := s.marketPrices(ctx, farmID, currency)
	if err != nil {
		return nil, err
	}
	sales, err := s.lastSales(ctx, farmID, currency)
	if err != nil {
		return nil, err
	}
	old := addDays(s.today(farmID), -marketAge)
	for i := range items {
		it := &items[i]
		if p, ok := sales[it.Item]; ok {
			it.Sale = &p
		}
		at := map[string]int{}
		for _, p := range prices {
			if p.Item != it.Item {
				continue
			}
			if p.Source == "own" {
				if it.Own == nil {
					own := p
					it.Own = &own
				} else if it.Own.Before == 0 {
					it.Own.Before = p.PriceMinor
				}
				continue
			}
			k := strings.ToLower(p.Market)
			if j, ok := at[k]; ok {
				if it.Web[j].Before == 0 {
					it.Web[j].Before = p.PriceMinor
				}
				continue
			}
			if p.PriceOn >= old {
				at[k] = len(it.Web)
				it.Web = append(it.Web, p)
			}
		}
		it.Advice = marketAdvice(*it, currency)
	}
	return items, nil
}

func marketAdvice(it MarketItem, currency string) string {
	mine := it.Own
	if mine == nil {
		mine = it.Sale
	}
	if mine == nil || len(it.Web) == 0 {
		return ""
	}
	var v []float64
	for _, p := range it.Web {
		v = append(v, float64(p.PriceMinor))
	}
	mid := median(v)
	switch {
	case float64(mine.PriceMinor) < mid*0.9:
		return "You get less than the prices found nearby. Ask another buyer, or ask yours for " + FormatMoney(int64(mid), currency) + "."
	case float64(mine.PriceMinor) > mid*1.1:
		return "You get more than the prices found nearby. Keep this buyer."
	}
	return "Your price is close to the prices found nearby."
}

// SellingPrices is the price to count with for each item: the farmer's own or the last sale, whichever is newer, else what was found.
func (s *Store) SellingPrices(ctx context.Context, farmID, currency string) (map[string]MarketPrice, error) {
	prices, err := s.marketPrices(ctx, farmID, currency)
	if err != nil {
		return nil, err
	}
	out, err := s.lastSales(ctx, farmID, currency)
	if err != nil {
		return nil, err
	}
	old := addDays(s.today(farmID), -marketAge)
	web := map[string][]MarketPrice{}
	for _, p := range prices {
		if p.Source == "own" {
			if cur, ok := out[p.Item]; !ok || cur.PriceOn <= p.PriceOn && cur.Source == "sale" {
				out[p.Item] = p
			}
		} else if p.PriceOn >= old {
			web[p.Item] = append(web[p.Item], p)
		}
	}
	for item, list := range web {
		if _, ok := out[item]; ok {
			continue
		}
		sort.Slice(list, func(i, j int) bool { return list[i].PriceMinor < list[j].PriceMinor })
		out[item] = list[len(list)/2]
	}
	return out, nil
}

// SetOwnPrice writes down what the farmer gets for one item.
func (s *Store) SetOwnPrice(ctx context.Context, farmID, userID, currency string, p MarketPrice) (MarketPrice, error) {
	kind, _, ok := strings.Cut(p.Item, ":")
	unit := map[string]string{"eggs": "egg", "milk": "litre", "live": "kg", "crop": "kg"}[kind]
	if !ok || unit == "" || len(p.Item) > 120 {
		return p, Invalid("choose what the price is for")
	}
	if p.PriceMinor <= 0 || p.PriceMinor > 1e12 {
		return p, Invalid("enter the price")
	}
	if p.PriceOn == "" {
		p.PriceOn = s.today(farmID)
	}
	if _, err := ParseDate(p.PriceOn); err != nil {
		return p, err
	}
	p.ID, p.Unit, p.Currency, p.Source, p.Market = NewID(), unit, currency, "own", clipRunes(strings.TrimSpace(p.Market), 80)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO market_prices(id,farm_id,item,unit,price_minor,currency,market,price_on,source,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		p.ID, farmID, p.Item, p.Unit, p.PriceMinor, currency, p.Market, p.PriceOn, "own", userID, s.stamp()); err != nil {
		return p, err
	}
	return p, s.Audit(ctx, s.DB, farmID, userID, "price.set", "price", p.ID, p.Item)
}

// StartMarketRun notes that a look for prices has begun. One runs at a time.
func (s *Store) StartMarketRun(ctx context.Context, farmID, userID string) (MarketRun, error) {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM market_runs WHERE farm_id=? AND status='running'`, farmID).Scan(&n); err != nil {
		return MarketRun{}, err
	}
	if n > 0 {
		return MarketRun{}, Invalid("a price check is already running; it takes a few minutes")
	}
	r := MarketRun{ID: NewID(), Status: "running", StartedAt: s.stamp()}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO market_runs(id,farm_id,status,created_by,created_at) VALUES (?,?,?,?,?)`, r.ID, farmID, r.Status, userID, r.StartedAt)
	return r, err
}

// FinishMarketRun saves what was found. Prices for things the farm doesn't sell, without a page or date, or far from the
// farmer's own price (a price for 100 kg taken as one for a kg) are left out.
func (s *Store) FinishMarketRun(ctx context.Context, farmID, runID, currency, summary string, found []MarketFound, failure string) error {
	if failure != "" {
		_, err := s.DB.ExecContext(ctx, `UPDATE market_runs SET status='failed', error=?, finished_at=? WHERE id=? AND farm_id=?`, clipRunes(failure, 500), s.stamp(), runID, farmID)
		return err
	}
	items, err := s.marketItems(ctx, farmID)
	if err != nil {
		return err
	}
	units := map[string]string{}
	for _, it := range items {
		units[it.Item] = it.Unit
	}
	known, err := s.SellingPrices(ctx, farmID, currency)
	if err != nil {
		return err
	}
	today := s.today(farmID)
	scale := math.Pow10(geo.MinorDigits(currency))
	saved := 0
	return s.withTx(ctx, func(tx *sql.Tx) error {
		for _, f := range found {
			minor := int64(math.Round(f.Price * scale))
			if units[f.Item] == "" || f.URL == "" || f.Price <= 0 || f.Price > 1e7 || f.PriceOn > addDays(today, 1) || f.PriceOn < addDays(today, -marketAge) {
				continue
			}
			if k := known[f.Item].PriceMinor; k > 0 && known[f.Item].Source != "web" && (minor > k*5 || minor*5 < k) {
				continue
			}
			low, high := int64(math.Round(f.Low*scale)), int64(math.Round(f.High*scale))
			if low <= 0 || high < low || low > minor || high < minor {
				low, high = 0, 0
			}
			market := clipRunes(strings.TrimSpace(f.Market), 80)
			// The same market and day again is a correction, not another price.
			if _, err := tx.ExecContext(ctx, `UPDATE market_prices SET deleted_at=? WHERE farm_id=? AND item=? AND market=? COLLATE NOCASE AND price_on=? AND source='web' AND deleted_at IS NULL`,
				s.stamp(), farmID, f.Item, market, f.PriceOn); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO market_prices(id,farm_id,item,unit,price_minor,low_minor,high_minor,currency,market,price_on,source,url,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				NewID(), farmID, f.Item, units[f.Item], minor, low, high, currency, market, f.PriceOn, "web", clipRunes(f.URL, 500), s.stamp()); err != nil {
				return err
			}
			saved++
		}
		_, err := tx.ExecContext(ctx, `UPDATE market_runs SET status='done', summary=?, found=?, finished_at=? WHERE id=? AND farm_id=?`, clipRunes(summary, 1000), saved, s.stamp(), runID, farmID)
		return err
	})
}

// LastMarketRun is the newest look for prices, or nil.
func (s *Store) LastMarketRun(ctx context.Context, farmID string) (*MarketRun, error) {
	var r MarketRun
	err := s.DB.QueryRowContext(ctx, `SELECT id,status,summary,error,found,created_at,finished_at FROM market_runs WHERE farm_id=? ORDER BY created_at DESC LIMIT 1`, farmID).
		Scan(&r.ID, &r.Status, &r.Summary, &r.Error, &r.Found, &r.StartedAt, &r.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &r, err
}

// FailStaleMarketRuns ends looks cut off by a restart.
func (s *Store) FailStaleMarketRuns(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE market_runs SET status='failed', error='the server restarted during the check', finished_at=? WHERE status='running'`, s.stamp())
	return err
}

// FarmsDueForMarketCheck lists farms with a country whose last look began before the given time, or that never had one.
func (s *Store) FarmsDueForMarketCheck(ctx context.Context, before time.Time) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id FROM farms f WHERE f.country<>'' AND NOT EXISTS (SELECT 1 FROM market_runs r WHERE r.farm_id=f.id AND r.created_at>=?)`, before.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
