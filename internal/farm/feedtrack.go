package farm

import (
	"context"
	"database/sql"
	"math"
)

// The feed tracker: for each feed, the stock level over the last weeks, how fast it is used (from what was
// logged, or from the animals' typical amounts when nothing was), when it runs out, and what it costs.

// FeedDay is one day of a feed's stock: what came in and went out, and the level at the end of the day.
type FeedDay struct {
	Date  string  `json:"date"`
	In    float64 `json:"in,omitempty"`
	Out   float64 `json:"out,omitempty"`
	Level float64 `json:"level"`
	Kind  string  `json:"kind"` // logged | estimated (use not logged, typical use taken off) | forecast
}

// FeedTrack is one feed with its history and forecast.
type FeedTrack struct {
	StockItem
	Days           []FeedDay   `json:"days"`
	RunsOutOn      string      `json:"runs_out_on,omitempty"`
	PricePerUnit   int64       `json:"price_per_unit_minor,omitempty"` // from the last purchase with a price
	Currency       string      `json:"currency,omitempty"`
	MonthlyUse     float64     `json:"monthly_use,omitempty"`
	MonthlyCost    int64       `json:"monthly_cost_minor,omitempty"`
	PerHead        float64     `json:"per_head_per_day,omitempty"` // kg a day for each animal it feeds
	TypicalPerHead float64     `json:"typical_per_head_per_day,omitempty"`
	BoughtLast30   float64     `json:"bought_last_30_days"`
	UsedLast30     float64     `json:"used_last_30_days"`
	RecentMoves    []StockMove `json:"recent_moves"`
}

const trackDays = 30

// FeedTracks returns every feed with its last 30 days, a forecast to when it runs out (up to 30 days ahead),
// and its cost. Money is left out when withMoney is false (workers).
func (s *Store) FeedTracks(ctx context.Context, farmID string, withMoney bool) ([]FeedTrack, error) {
	stock, err := s.ListStock(ctx, farmID)
	if err != nil {
		return nil, err
	}
	today := s.today(farmID)
	from := addDays(today, -(trackDays - 1))
	out := []FeedTrack{}
	for _, it := range stock {
		if it.Kind != "feed" {
			continue
		}
		t := FeedTrack{StockItem: it, Days: []FeedDay{}, RecentMoves: []StockMove{}}
		// Level before the window, then each day's moves.
		var before float64
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE direction WHEN 'in' THEN qty ELSE -qty END),0) FROM stock_moves WHERE item_id=? AND farm_id=? AND date<?`,
			it.ID, farmID, from).Scan(&before); err != nil {
			return nil, err
		}
		in, outs := map[string]float64{}, map[string]float64{}
		rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.date, m.direction, m.qty, m.link_type, m.link_id, m.note, m.created_at, COALESCE(e.amount_minor,0),
				CASE m.link_type WHEN 'batch' THEN (SELECT COALESCE(NULLIF(b.name,''),b.tag) FROM batches b WHERE b.id=m.link_id)
					WHEN 'animal' THEN (SELECT COALESCE(NULLIF(a.nickname,''),a.tag) FROM animals a WHERE a.id=m.link_id) END
			FROM stock_moves m LEFT JOIN money_entries e ON e.id=m.money_entry_id AND e.voided_at IS NULL WHERE m.item_id=? AND m.farm_id=? ORDER BY m.date DESC, m.created_at DESC`, it.ID, farmID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var m StockMove
			var who sql.NullString
			if err := rows.Scan(&m.ID, &m.Date, &m.Direction, &m.Qty, &m.LinkType, &m.LinkID, &m.Note, &m.CreatedAt, &m.CostMinor, &who); err != nil {
				rows.Close()
				return nil, err
			}
			m.ItemID, m.Who, m.Kg = it.ID, who.String, moveKg(it, m.Qty)
			if m.Date >= from && m.Date <= today {
				if m.Direction == "in" {
					in[m.Date] += m.Qty
				} else {
					outs[m.Date] += m.Qty
				}
			}
			if len(t.RecentMoves) < 60 {
				t.RecentMoves = append(t.RecentMoves, m)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		// The days use wasn't logged, as ListStock worked them out: from NotLoggedSince, today not counted.
		gap := 0
		if it.EstimatedOnHand != nil && it.AvgDailyUse > 0 {
			gap = int(math.Round((it.OnHand - *it.EstimatedOnHand) / it.AvgDailyUse))
		}
		level := before
		for i := 0; i < trackDays; i++ {
			d := addDays(from, i)
			level += in[d] - outs[d]
			day := FeedDay{Date: d, In: roundStock(it, in[d]), Out: roundStock(it, outs[d]), Level: roundStock(it, level), Kind: "logged"}
			if gap > 0 && d > it.NotLoggedSince {
				k := daysBetween(it.NotLoggedSince, d)
				if k > gap {
					k = gap
				}
				day.Level, day.Kind = roundStock(it, math.Max(0, level-it.AvgDailyUse*float64(k))), "estimated"
			}
			t.BoughtLast30 += in[d]
			t.UsedLast30 += outs[d]
			t.Days = append(t.Days, day)
		}
		t.BoughtLast30, t.UsedLast30 = roundStock(it, t.BoughtLast30), roundStock(it, t.UsedLast30)
		// Forecast at the current rate until it runs out, at most 30 days ahead.
		if it.AvgDailyUse > 0 {
			left := it.Left()
			if left > 0 {
				days := left / it.AvgDailyUse
				t.RunsOutOn = addDays(today, int(math.Floor(days)))
				for i := 1; i <= trackDays; i++ {
					l := left - it.AvgDailyUse*float64(i)
					t.Days = append(t.Days, FeedDay{Date: addDays(today, i), Level: roundStock(it, math.Max(0, l)), Kind: "forecast"})
					if l <= 0 {
						break
					}
				}
			} else {
				t.RunsOutOn = today
			}
			t.MonthlyUse = roundStock(it, it.AvgDailyUse*30)
			if perUnit := max(kgPer(it), 0); it.Head > 0 && perUnit > 0 {
				t.PerHead = math.Round(it.AvgDailyUse*perUnit/float64(it.Head)*1000) / 1000
				if it.TypicalDailyUse > 0 { // by each animal's age when known
					t.TypicalPerHead = math.Round(it.TypicalDailyUse*perUnit/float64(it.Head)*1000) / 1000
				}
			}
		}
		if withMoney {
			var qty float64
			var amount int64
			var cur string
			err := s.DB.QueryRowContext(ctx, `SELECT m.qty, e.amount_minor, e.currency FROM stock_moves m JOIN money_entries e ON e.id=m.money_entry_id
				WHERE m.item_id=? AND m.farm_id=? AND m.direction='in' AND e.amount_minor>0 ORDER BY m.date DESC, m.created_at DESC LIMIT 1`, it.ID, farmID).Scan(&qty, &amount, &cur)
			if err == nil && qty > 0 {
				t.PricePerUnit, t.Currency = int64(math.Round(float64(amount)/qty)), cur
				if t.MonthlyUse > 0 {
					t.MonthlyCost = int64(math.Round(float64(t.PricePerUnit) * t.MonthlyUse))
				}
			}
		}
		out = append(out, t)
	}
	return out, nil
}
