package shop

import (
	"context"
	"database/sql"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// What must be true before something leaves the farm: it is alive and well, no medicine is waiting to leave it, and
// it will still be good on the day the customer gets it.

// firstDay is the first day anything bought now can be handed over.
func (s *Service) firstDay(ctx context.Context, q queryer, farmID string) (string, error) {
	today, err := time.Parse("2006-01-02", s.Farms.Today(farmID))
	if err != nil {
		return "", err
	}
	days := map[int]bool{}
	if err := each(ctx, q, func(scan func(...any) error) error {
		var d int
		err := scan(&d)
		days[d] = true
		return err
	}, `SELECT DISTINCT weekday FROM shop_slots WHERE farm_id=?`, farmID); err != nil {
		return "", err
	}
	day := today.AddDate(0, 0, 1)
	for n := 0; n < 7 && len(days) > 0 && !days[int(day.Weekday())]; n++ {
		day = day.AddDate(0, 0, 1)
	}
	return day.Format("2006-01-02"), nil
}

// forMeat says whether a listing is sold to be eaten.
func forMeat(purpose, category string) bool {
	return purpose == "meat" || category == "meat" || category == "fish"
}

// meatWait is the last day of a medicine's waiting time for what these parts come from, or "".
func (s *Service) meatWait(ctx context.Context, q queryer, farmID string, parts []Part) (string, error) {
	until := ""
	for _, p := range parts {
		if p.Kind != "animal" && p.Kind != "batch" {
			continue
		}
		d, err := farm.WaitUntil(ctx, q, farmID, p.Kind, p.Source, "meat", s.Farms.Today(farmID))
		if err != nil {
			return "", err
		}
		until = max(until, d)
	}
	return until, nil
}

// mayLeave refuses an order whose animals or plants are no longer fit to hand over.
func (s *Service) mayLeave(ctx context.Context, q queryer, o *Order) error {
	today := s.Farms.Today(o.FarmID)
	for _, i := range o.Items {
		l, err := s.anyListing(ctx, q, i.ListingID)
		if err != nil {
			return err
		}
		day, err := s.minHandover(ctx, q, o.FarmID, l)
		if err != nil {
			return err
		}
		if day > today {
			return farm.Invalid("%s is under 8 weeks old: it can leave from %s", i.Title, niceDate(day))
		}
		if forMeat(i.Purpose, i.Category) {
			until, err := s.meatWait(ctx, q, o.FarmID, l.Parts)
			if err != nil {
				return err
			}
			if until != "" {
				return farm.Invalid("%s had medicine and must not be eaten until after %s: agree on a later day with the customer, or refund the order", i.Title, niceDate(until))
			}
		}
		if why, err := s.gone(ctx, q, o.FarmID, i, l.Parts); err != nil {
			return err
		} else if why != "" {
			return farm.Invalid("%s can't be handed over: %s. Put the farm's record right, or refund the order", i.Title, why)
		}
	}
	return nil
}

// gone says why the farm no longer has what an order line sold, or "".
func (s *Service) gone(ctx context.Context, q queryer, farmID string, i OrderItem, parts []Part) (string, error) {
	for _, p := range parts {
		pool := Pool{Kind: p.Kind, SourceID: p.Source}
		if !pool.counted() {
			continue
		}
		var due int64 // what of it hasn't left the farm's records yet
		if err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(qty_base),0) FROM shop_sales WHERE order_item_id=? AND pool_id=? AND applied=0 AND returned=0`, i.ID, p.PoolID).Scan(&due); err != nil {
			return "", err
		}
		n, why, err := s.onFarm(ctx, q, farmID, &pool)
		if err != nil {
			return "", err
		}
		if due == 0 || n >= due || why == statusWhy["sold"] { // the sale may have been recorded by hand
			continue
		}
		if why == "" {
			why = "only " + amountLeft(n, p.Unit) + " in the farm's records"
		}
		return "the farm's record says: " + lowerFirst(why), nil
	}
	return "", nil
}

func amountLeft(n int64, unit string) string {
	if unit == "piece" {
		return itoa(n) + " left"
	}
	return amount(n, unit) + " left"
}

func upperFirst(v string) string {
	if v == "" || v[0] < 'a' || v[0] > 'z' {
		return v
	}
	return string(v[0]-32) + v[1:]
}

func lowerFirst(v string) string {
	if v == "" || v[0] < 'A' || v[0] > 'Z' {
		return v
	}
	return string(v[0]+32) + v[1:]
}

// freshFor refuses a day by which something in the cart would be past its time. Other carts' holds are counted
// against the fresh stock too, so that two customers are never promised the same litre.
func (s *Service) freshFor(ctx context.Context, q queryer, farmID, cartID string, items []CartItem, day string) error {
	want, title := map[string]int64{}, map[string]string{}
	ids := []string{}
	for _, i := range items {
		if i.Listing.PreorderOn > s.Farms.Today(farmID) {
			continue
		}
		for _, p := range i.Listing.Parts {
			if p.Shelf > 0 {
				if want[p.PoolID] == 0 {
					ids = append(ids, p.PoolID)
				}
				want[p.PoolID] += p.Qty * i.Qty
				title[p.PoolID] = i.Listing.Title
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	ps, err := s.pools(ctx, q, farmID, ids...)
	if err != nil {
		return err
	}
	for id, n := range want {
		p := ps[id]
		if p == nil {
			continue
		}
		var mine int64
		if err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(h.qty_base),0) FROM shop_holds h JOIN shop_cart_items i ON i.id=h.cart_item_id WHERE i.cart_id=? AND h.pool_id=? AND h.expires_ms>?`, cartID, id, s.ms()).Scan(&mine); err != nil && err != sql.ErrNoRows {
			return err
		}
		fresh, last := int64(0), ""
		for _, l := range p.lots {
			if end := addDays(l.date, p.ShelfDays); end >= day {
				fresh += l.qty
			} else if l.qty > 0 {
				last = max(last, end)
			}
		}
		if fresh-max(0, p.Held-mine) < n {
			if last != "" {
				return farm.Invalid("%s is best before %s: choose an earlier day, or take it out of the cart", title[id], niceDate(last))
			}
			return farm.Invalid("there isn't enough %s left that will still be fresh on %s", title[id], niceDate(day))
		}
	}
	return nil
}
