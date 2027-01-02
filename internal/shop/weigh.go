package shop

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// Scale is what one line of an order weighed, all of it together.
type Scale struct {
	Item  string `json:"item"`
	Grams int64  `json:"grams"`
}

// text is an order line for an email.
func (o *Order) text(i OrderItem) string {
	unit := i.UnitLabel
	if i.Rate > 0 {
		unit = i.sizedWeight(", ") + ", " + farm.FormatMoney(i.Rate, o.Currency) + " a kg"
	}
	return fmt.Sprintf("%d × %s (%s): %s", i.Qty, i.Title, unit, farm.FormatMoney(i.line(), o.Currency))
}

// Weigh settles the price of what is sold by weight. The order, the farm's order book and the invoice follow; what the
// customer still owes, or paid too much, shows on the order. It can be corrected until the order leaves.
func (s *Service) Weigh(ctx context.Context, sh Shop, userID, userName, id string, list []Scale) (*Order, error) {
	err := s.tx(ctx, sh.FarmID, func(tx *sql.Tx) error {
		o, err := s.order(ctx, tx, id)
		if err != nil {
			return err
		}
		if o.FarmID != sh.FarmID {
			return farm.ErrNotFound
		}
		if o.Status != "paid" && o.Status != "preparing" && o.Status != "packed" {
			return farm.Invalid("this order can't be weighed now")
		}
		if len(list) == 0 {
			return farm.Invalid("enter the weight")
		}
		goods := o.Goods
		for _, w := range list {
			var i *OrderItem
			for n := range o.Items {
				if o.Items[n].ID == w.Item && o.Items[n].Rate > 0 {
					i = &o.Items[n]
				}
			}
			if i == nil {
				return farm.Invalid("that isn't sold by weight on this order")
			}
			if w.Grams < 1 || w.Grams > 5e7 {
				return farm.Invalid("enter the weight of %s", i.Title)
			}
			if about := i.UnitG * i.Qty; about > 0 {
				if w.Grams > about*5 || w.Grams*5 < about {
					return farm.Invalid("%s was expected to weigh about %s, and %s is far from that: check the scale and the unit", i.Title, kgText(about), kgText(w.Grams))
				}
				if w.Grams > about*3/2 || w.Grams*3 < about*2 {
					if err := farm.Ask(ctx, "%s was expected to weigh about %s, not %s. Is that right?", i.Title, kgText(about), kgText(w.Grams)); err != nil {
						return err
					}
				}
			}
			was := i.line()
			i.Weighed = w.Grams
			goods += i.line() - was
			if _, err := tx.ExecContext(ctx, `UPDATE shop_order_items SET weighed_g=? WHERE id=?`, w.Grams, i.ID); err != nil {
				return err
			}
			if err := s.Farms.SetShopLineAmount(ctx, tx, sh.FarmID, i.FarmOrderID, max(0, i.line()-i.Credit), "Website order "+o.Number+", "+kgText(w.Grams)+" weighed"); err != nil {
				return err
			}
			if err := s.event(ctx, tx, id, userName, "weigh", "", i.Title+": "+kgText(w.Grams)+" weighed, "+farm.FormatMoney(i.line(), o.Currency)); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET goods_minor=?, total_minor=? WHERE id=?`, goods, goods+o.Fee, id); err != nil {
			return err
		}
		if err := s.evenOut(ctx, tx, sh, o); err != nil {
			return err
		}
		if o, err = s.order(ctx, tx, id); err != nil {
			return err
		}
		body := "Hello " + o.Name + ",\n\nWe've weighed your order.\n\n"
		for _, i := range o.Items {
			body += o.text(i) + "\n"
		}
		body += "Total: " + farm.FormatMoney(o.Total, o.Currency) + "\n"
		if o.Owed > 0 {
			body += "Still to pay when you collect: " + farm.FormatMoney(o.Owed, o.Currency) + "\n"
		}
		if o.Over > 0 {
			body += "It weighed less than expected, so we'll refund " + farm.FormatMoney(o.Over, o.Currency) + ".\n"
		}
		body += "\nFollow your order: " + s.BaseURL + "/order/" + o.ID + "\n\n" + sh.Name
		if err := s.email(ctx, tx, sh.FarmID, o.CustomerID, id, o.Email, "Order "+o.Number+": weighed", body, true); err != nil {
			return err
		}
		return s.Farms.Audit(ctx, tx, sh.FarmID, userID, "shop.weigh", "shop_order", id, o.Number+": "+farm.FormatMoney(o.Total, o.Currency))
	})
	if err != nil {
		return nil, err
	}
	return s.order(ctx, s.DB, id)
}

// evenOut moves what one line was paid too much to the lines still owing, so the farm's book agrees with the order.
func (s *Service) evenOut(ctx context.Context, tx *sql.Tx, sh Shop, o *Order) error {
	owed, need := map[string]int64{}, int64(0)
	for _, fid := range o.farmOrders() {
		n, err := farm.ShopOwed(ctx, tx, fid)
		if err != nil {
			return err
		}
		if owed[fid] = n; n > 0 {
			need += n
		}
	}
	var spare int64
	for _, fid := range o.farmOrders() {
		if n := min(-owed[fid], need-spare); n > 0 {
			took, err := s.Farms.RefundShopLine(ctx, tx, sh.FarmID, sh.OwnerID, sh.Currency, fid, n)
			if err != nil {
				return err
			}
			spare += took
		}
	}
	for _, i := range o.Items {
		if n := min(owed[i.FarmOrderID], spare); n > 0 {
			link, linkID, err := s.lineLink(ctx, tx, i)
			if err != nil {
				return err
			}
			if err := s.Farms.PayShopLine(ctx, tx, sh.FarmID, sh.OwnerID, sh.Currency, i.FarmOrderID, link, linkID, n, o.Test); err != nil {
				return err
			}
			spare -= n
		}
	}
	return nil
}
