package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// Refunding is what to give back: whole items, or an amount of money.
type Refunding struct {
	Lines   []Return `json:"lines"`        // what comes off the order, item by item
	Fee     bool     `json:"fee"`          // the delivery charge too
	Amount  int64    `json:"amount_minor"` // with no lines: this much
	Restock bool     `json:"restock"`      // with no lines and the whole amount: everything goes back in stock
	Reason  string   `json:"reason"`
}

// Return is some of one line. A broken jar is refunded and not put back in stock.
type Return struct {
	ID      string `json:"id"`
	Qty     int64  `json:"qty"`
	Restock bool   `json:"restock"`
}

// Refund gives an amount back. Refunding everything ends the order; restock puts what it had back on sale.
func (s *Service) Refund(ctx context.Context, sh Shop, userID, userName, id string, amount int64, restock bool, reason string) (*Order, error) {
	return s.Return(ctx, sh, userID, userName, id, Refunding{Amount: amount, Restock: restock, Reason: reason})
}

// Return takes items or money off a paid order, sends the money back and writes a credit note.
func (s *Service) Return(ctx context.Context, sh Shop, userID, userName, id string, in Refunding) (*Order, error) {
	if in.Reason = clip(in.Reason, 200); in.Reason == "" {
		return nil, farm.Invalid("say why it is refunded")
	}
	err := s.changed(ctx, sh.FarmID, func(tx *sql.Tx) error {
		o, err := s.order(ctx, tx, id)
		if err != nil {
			return err
		}
		if o.FarmID != sh.FarmID {
			return farm.ErrNotFound
		}
		return s.refund(ctx, tx, sh, o, userID, userName, in)
	})
	if err != nil {
		return nil, err
	}
	if err := s.SendRefunds(ctx, sh.FarmID); err != nil {
		s.Log.Error("refund", "err", err) // the agent tries again
	}
	return s.order(ctx, s.DB, id)
}

// Cancel is a customer calling off their own order, which they can until the farm starts on it.
func (s *Service) Cancel(ctx context.Context, sh Shop, c Customer, id string) (*Order, error) {
	err := s.changed(ctx, sh.FarmID, func(tx *sql.Tx) error {
		o, err := s.order(ctx, tx, id)
		if err != nil {
			return err
		}
		if o.CustomerID != c.ID || o.FarmID != sh.FarmID {
			return farm.ErrNotFound
		}
		switch o.Status {
		case "awaiting_payment":
			return s.setStatus(ctx, tx, o, "customer", "cancelled", "Cancelled by the customer")
		case "paid":
			if left := o.Paid - o.Refunded; left > 0 {
				return s.refund(ctx, tx, sh, o, farm.ActorShop, "customer", Refunding{Amount: left, Restock: true, Reason: "Cancelled by the customer"})
			}
		case "cancelled", "refunded":
			return nil
		}
		return farm.Invalid("the farm has already started on this order. Please call them to change it")
	})
	if err != nil {
		return nil, err
	}
	if err := s.SendRefunds(ctx, sh.FarmID); err != nil {
		s.Log.Error("refund", "err", err)
	}
	return s.MyOrder(ctx, c, id)
}

// worth is what so many of a line come to, so that returning it bit by bit adds up to the whole.
func (i OrderItem) worth(from, n int64) int64 {
	part := func(k int64) int64 { return round(float64(i.line()) * float64(k) / float64(i.Qty)) }
	return part(from+n) - part(from)
}

func (s *Service) refund(ctx context.Context, tx *sql.Tx, sh Shop, o *Order, userID, userName string, in Refunding) error {
	left := o.Paid - o.Refunded
	if o.Status == "refunded" || o.Status == "cancelled" || o.Status == "awaiting_payment" || left <= 0 {
		return farm.Invalid("nothing is left to refund on this order")
	}
	var lines []CreditLine
	back := map[string]int64{} // items that go back in stock, and how many
	all, amount := false, in.Amount
	if len(in.Lines) > 0 || in.Fee {
		items := map[string]*OrderItem{}
		for n := range o.Items {
			items[o.Items[n].ID] = &o.Items[n]
		}
		var value int64
		for _, r := range in.Lines {
			i := items[r.ID]
			if i == nil || r.Qty < 0 || r.Qty > i.Qty-i.Returned {
				return farm.Invalid("that is more than was ordered")
			}
			if r.Qty == 0 {
				continue
			}
			if i.Rate > 0 && i.Weighed == 0 {
				return farm.Invalid("weigh %s first: the price is by weight", i.Title)
			}
			n := min(i.worth(i.Returned, r.Qty), i.line()-i.Credit)
			i.Returned += r.Qty
			i.Credit += n
			value += n
			lines = append(lines, CreditLine{i.ID, i.Title, r.Qty, n})
			if r.Restock {
				back[i.ID] += r.Qty
			}
			if _, err := tx.ExecContext(ctx, `UPDATE shop_order_items SET returned_qty=?, credit_minor=? WHERE id=?`, i.Returned, i.Credit, i.ID); err != nil {
				return err
			}
			if err := s.Farms.LessenShopLine(ctx, tx, sh.FarmID, i.FarmOrderID, n); err != nil {
				return err
			}
		}
		if in.Fee && o.Fee > 0 {
			for _, c := range o.Credits {
				for _, l := range c.Lines {
					if l.Title == "Delivery" && l.ItemID == "" {
						return farm.Invalid("the delivery charge was already refunded")
					}
				}
			}
			value += o.Fee
			lines = append(lines, CreditLine{"", "Delivery", 0, o.Fee})
			if err := s.Farms.LessenShopLine(ctx, tx, sh.FarmID, o.FeeOrderID, o.Fee); err != nil {
				return err
			}
		}
		if len(lines) == 0 {
			return farm.Invalid("choose what is refunded")
		}
		amount = max(0, min(left, value-o.Owed)) // what wasn't paid yet is only taken off
		o.Credit += value
		all = true
		for _, i := range o.Items {
			all = all && i.Returned == i.Qty
		}
		// The farm's book: move what one line was paid too much to the others, and take the rest out.
		if err := s.evenOut(ctx, tx, sh, o); err != nil {
			return err
		}
		if err := s.takeOver(ctx, tx, sh, o, amount); err != nil {
			return err
		}
	} else {
		if amount <= 0 || amount > left {
			return farm.Invalid("enter an amount up to %s", farm.FormatMoney(left, o.Currency))
		}
		all = amount == left
		if in.Restock && !all {
			return farm.Invalid("stock goes back only when the whole order is refunded")
		}
		over := int64(0)
		if !all {
			over = min(amount, o.Over)
		}
		if over > 0 {
			if err := s.takeOver(ctx, tx, sh, o, over); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET over_refunded_minor=over_refunded_minor+? WHERE id=?`, over, o.ID); err != nil {
				return err
			}
			lines = append(lines, CreditLine{"", "Weighed less than paid for", 0, over})
		}
		todo := amount - over
		for _, fid := range o.farmOrders() {
			if todo <= 0 {
				break
			}
			took, err := s.Farms.RefundShopLine(ctx, tx, sh.FarmID, sh.OwnerID, sh.Currency, fid, todo)
			if err != nil {
				return err
			}
			if !all {
				if err := s.Farms.LessenShopLine(ctx, tx, sh.FarmID, fid, took); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE shop_order_items SET credit_minor=credit_minor+? WHERE farm_order_id=? AND order_id=?`, took, fid, o.ID); err != nil {
				return err
			}
			todo -= took
		}
		if all {
			for _, i := range o.Items {
				if n := i.line() - i.Credit; n > 0 && i.Returned < i.Qty {
					lines = append(lines, CreditLine{i.ID, i.Title, i.Qty - i.Returned, n})
				}
				if in.Restock {
					back[i.ID] = i.Qty - i.Returned
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE shop_order_items SET returned_qty=qty WHERE order_id=?`, o.ID); err != nil {
				return err
			}
			if o.Fee > 0 {
				lines = append(lines, CreditLine{"", "Delivery", 0, o.Fee})
			}
			o.Credit = o.Total
		} else {
			o.Credit += amount - over
			if amount > over {
				lines = append(lines, CreditLine{"", "Taken off the price", 0, amount - over})
			}
		}
	}
	if err := s.payBack(ctx, tx, o, amount, in.Reason); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET refunded_minor=refunded_minor+?, credit_minor=? WHERE id=?`, amount, o.Credit, o.ID); err != nil {
		return err
	}
	number, err := s.creditNote(ctx, tx, sh, o, lines, in.Reason)
	if err != nil {
		return err
	}
	if err := s.event(ctx, tx, o.ID, userName, "refund", "", farm.FormatMoney(amount, o.Currency)+" refunded: "+in.Reason+" ("+number+")"); err != nil {
		return err
	}
	if len(back) > 0 {
		if err := s.giveBack(ctx, tx, sh.FarmID, o, back); err != nil {
			return err
		}
	}
	if all {
		for _, fid := range o.farmOrders() {
			if fid == o.FeeOrderID && amount < left { // the delivery was kept
				continue
			}
			if err := s.Farms.SetShopLineStatus(ctx, tx, sh.FarmID, fid, "cancelled"); err != nil {
				return err
			}
		}
		if err := s.setStatus(ctx, tx, o, userName, "refunded", in.Reason); err != nil {
			return err
		}
	} else {
		body := "Hello " + o.Name + ",\n\n"
		for _, l := range lines {
			if l.Qty > 0 {
				body += itoa(l.Qty) + " × "
			}
			body += l.Title + ": " + farm.FormatMoney(l.Amount, o.Currency) + "\n"
		}
		body += "\nReason: " + in.Reason + ".\n"
		if amount > 0 {
			body += "We've refunded " + farm.FormatMoney(amount, o.Currency) + " of order " + o.Number + ". Banks usually take 5 to 7 working days.\n"
		} else {
			body += "You hadn't paid for it yet, so it is taken off what is still to pay.\n"
		}
		body += "\nCredit note " + number + ": " + s.BaseURL + "/order/" + o.ID + "\n\n" + sh.Name
		if err := s.email(ctx, tx, sh.FarmID, o.CustomerID, o.ID, o.Email, "A refund for order "+o.Number, body, false); err != nil {
			return err
		}
	}
	return s.Farms.Audit(ctx, tx, sh.FarmID, userID, "shop.refund", "shop_order", o.ID, o.Number+": "+farm.FormatMoney(amount, o.Currency)+", "+in.Reason)
}

// takeOver takes an amount out of the farm's book from the lines that were paid too much.
func (s *Service) takeOver(ctx context.Context, tx *sql.Tx, sh Shop, o *Order, todo int64) error {
	for _, fid := range o.farmOrders() {
		owed, err := farm.ShopOwed(ctx, tx, fid)
		if err != nil {
			return err
		}
		if n := min(todo, -owed); n > 0 {
			took, err := s.Farms.RefundShopLine(ctx, tx, sh.FarmID, sh.OwnerID, sh.Currency, fid, n)
			if err != nil {
				return err
			}
			todo -= took
		}
	}
	return nil
}

// payBack notes what each payment gives back, the newest first.
func (s *Service) payBack(ctx context.Context, tx *sql.Tx, o *Order, todo int64, reason string) error {
	type pay struct {
		id   string
		left int64
	}
	var pays []pay
	if err := each(ctx, tx, func(scan func(...any) error) error {
		var p pay
		err := scan(&p.id, &p.left)
		pays = append(pays, p)
		return err
	}, `SELECT p.id, p.amount_minor-COALESCE((SELECT SUM(r.amount_minor) FROM shop_refunds r WHERE r.payment_id=p.id),0) FROM shop_payments p WHERE p.order_id=? AND p.status='paid' ORDER BY p.created_ms DESC`, o.ID); err != nil {
		return err
	}
	for _, p := range pays {
		if n := min(todo, p.left); n > 0 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO shop_refunds(id,payment_id,order_id,amount_minor,reason,created_ms) VALUES (?,?,?,?,?,?)`, farm.NewID(), p.id, o.ID, n, reason, s.ms()); err != nil {
				return err
			}
			todo -= n
		}
	}
	if todo > 0 {
		return farm.Invalid("the payments on this order don't cover that")
	}
	return nil
}

func (s *Service) creditNote(ctx context.Context, tx *sql.Tx, sh Shop, o *Order, lines []CreditLine, reason string) (string, error) {
	var no, total int64
	if err := tx.QueryRowContext(ctx, `UPDATE shop_settings SET credit_no=credit_no+1 WHERE farm_id=? RETURNING credit_no`, sh.FarmID).Scan(&no); err != nil {
		return "", err
	}
	for _, l := range lines {
		total += l.Amount
	}
	day := s.Farms.Today(sh.FarmID)
	raw, err := json.Marshal(lines)
	if err != nil {
		return "", err
	}
	number := fmt.Sprintf("CN-%s-%04d", day[:4], no)
	_, err = tx.ExecContext(ctx, `INSERT INTO shop_credit_notes(id,order_id,farm_id,number,issued_on,amount_minor,reason,lines) VALUES (?,?,?,?,?,?,?,?)`, farm.NewID(), o.ID, sh.FarmID, number, day, total, reason, string(raw))
	return number, err
}

// giveBack puts some of an order's stock back on sale, and back into the farm's records if it had left them.
func (s *Service) giveBack(ctx context.Context, tx *sql.Tx, farmID string, o *Order, back map[string]int64) error {
	type sale struct {
		id, item, pool, kind, source string
		qty                          int64
		applied                      bool
	}
	var sales []sale
	if err := each(ctx, tx, func(scan func(...any) error) error {
		var x sale
		err := scan(&x.id, &x.item, &x.pool, &x.kind, &x.source, &x.qty, &x.applied)
		sales = append(sales, x)
		return err
	}, `SELECT x.id,i.id,x.pool_id,p.kind,p.source_id,x.qty_base,x.applied FROM shop_sales x JOIN shop_order_items i ON i.id=x.order_item_id JOIN shop_pools p ON p.id=x.pool_id WHERE i.order_id=? AND x.returned=0`, o.ID); err != nil {
		return err
	}
	for _, i := range o.Items {
		n := back[i.ID]
		if n == 0 {
			continue
		}
		for _, x := range sales {
			if x.item != i.ID {
				continue
			}
			var per int64 // how much of the pool one unit took
			if err := tx.QueryRowContext(ctx, `SELECT SUM(qty_base)/? FROM shop_sales WHERE order_item_id=? AND pool_id=?`, i.Qty, i.ID, x.pool).Scan(&per); err != nil {
				return err
			}
			qty := min(x.qty, per*n)
			if x.applied && (x.kind == "animal" || x.kind == "batch") {
				return farm.Invalid("the animals have already left: undo the sale on their own page, then refund without putting stock back")
			}
			if x.applied {
				if err := s.Farms.UnsellForShop(ctx, tx, farmID, x.kind, x.source, "shop-"+x.id, qty); err != nil {
					return err
				}
			}
			if qty == x.qty {
				if _, err := tx.ExecContext(ctx, `UPDATE shop_sales SET returned=1 WHERE id=?`, x.id); err != nil {
					return err
				}
			} else if _, err := tx.ExecContext(ctx, `UPDATE shop_sales SET qty_base=qty_base-? WHERE id=?`, qty, x.id); err != nil {
				return err
			} else if _, err := tx.ExecContext(ctx, `INSERT INTO shop_sales(id,order_item_id,pool_id,qty_base,date,applied,returned) SELECT ?,order_item_id,pool_id,?,date,applied,1 FROM shop_sales WHERE id=?`, farm.NewID(), qty, x.id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE shop_pools SET limit_base=limit_base+? WHERE id=? AND limit_base IS NOT NULL`, qty, x.pool); err != nil {
				return err
			}
		}
	}
	return s.event(ctx, tx, o.ID, "agent", "stock", "", "Stock put back on sale")
}
