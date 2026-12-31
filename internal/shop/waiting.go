package shop

import "context"

// Waiting is what was sold on the website from one of the farm's records and hasn't been handed over: it is
// still on the farm, and still in the record's own count.
type Waiting struct {
	Kind   string   `json:"kind"` // animal, batch, propagation, houseplant or store
	ID     string   `json:"id"`
	Qty    int64    `json:"qty"`    // head or plants; grams from a store
	Orders []string `json:"orders"` // their numbers, oldest first
}

// Waiting lists them. It names no customers, so every worker may see it.
func (s *Service) Waiting(ctx context.Context, farmID string) ([]Waiting, error) {
	list, at := []Waiting{}, map[string]int{}
	err := each(ctx, s.DB, func(scan func(...any) error) error {
		var w Waiting
		var number string
		if err := scan(&w.Kind, &w.ID, &w.Qty, &number); err != nil {
			return err
		}
		key := w.Kind + "|" + w.ID
		i, known := at[key]
		if !known {
			i, at[key] = len(list), len(list)
			list = append(list, Waiting{Kind: w.Kind, ID: w.ID})
		}
		list[i].Qty += w.Qty
		list[i].Orders = append(list[i].Orders, number)
		return nil
	}, `SELECT p.kind,p.source_id,SUM(x.qty_base),o.number
		FROM shop_sales x JOIN shop_order_items i ON i.id=x.order_item_id JOIN shop_orders o ON o.id=i.order_id JOIN shop_pools p ON p.id=x.pool_id
		WHERE o.farm_id=? AND x.applied=0 AND x.returned=0 AND o.status IN ('paid','preparing','packed','out_for_delivery')
			AND p.kind IN ('animal','batch','propagation','houseplant','store')
		GROUP BY p.id,o.id ORDER BY o.created_ms,o.id`, farmID)
	return list, err
}
