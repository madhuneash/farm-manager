package farm

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// People the activity log names who aren't farm users.
const (
	ActorShop  = "shop"       // a customer on the website
	ActorAgent = "shop-agent" // the order agent
)

// Tx runs fn in one transaction. Inside it use only tx: the database has one connection, so s.DB would wait for ever.
func (s *Store) Tx(ctx context.Context, fn func(tx *sql.Tx) error) error { return s.withTx(ctx, fn) }

// CleanPhone checks a phone number.
func CleanPhone(v string) (string, error) { return cleanPhone(v) }

// ShopLine is one line of a website order, as the farm's order book and money keep it.
type ShopLine struct {
	OrderID, PaymentID           string // the ids to use, so a repeat is refused rather than counted twice
	Customer, Phone, Item, Notes string
	Category                     string // an income category
	Qty                          float64
	Unit                         string
	AmountMinor, PaidMinor       int64
	DueOn                        string
	Test                         bool   // a test payment: no money came in
	LinkType, LinkID             string // what the money belongs to: an animal, a plot ... or the farm
}

// BookShopLine writes a paid website order line into orders, payments and income, in the shop's own transaction.
func (s *Store) BookShopLine(ctx context.Context, tx *sql.Tx, farmID, ownerID, currency string, l ShopLine) error {
	if !validCategory("income", l.Category) {
		return Invalid("unknown kind of sale %q", l.Category)
	}
	item, customer := clipRunes(strings.TrimSpace(l.Item), 80), clipRunes(strings.Join(strings.Fields(l.Customer), " "), 80)
	if _, err := tx.ExecContext(ctx, `INSERT INTO orders(id,farm_id,customer,phone,item,category,qty,unit,amount_minor,due_on,notes,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		l.OrderID, farmID, customer, l.Phone, item, l.Category, l.Qty, clipRunes(l.Unit, 20), l.AmountMinor, l.DueOn, l.Notes, ownerID, s.stamp()); err != nil {
		return err
	}
	if l.PaidMinor <= 0 {
		return nil
	}
	return s.payShopLine(ctx, tx, farmID, ownerID, currency, l.PaymentID, l.OrderID, l.LinkType, l.LinkID, l.PaidMinor, l.Test)
}

// notMoney is why a test payment never counts as income. The order still shows as paid.
const notMoney = "test payment, no money came in"

func (s *Store) payShopLine(ctx context.Context, tx *sql.Tx, farmID, ownerID, currency, paymentID, orderID, linkType, linkID string, amount int64, test bool) error {
	var item, customer, category string
	if err := tx.QueryRowContext(ctx, `SELECT item,customer,category FROM orders WHERE id=? AND farm_id=?`, orderID, farmID).Scan(&item, &customer, &category); err != nil {
		return err
	}
	if linkType == "" {
		linkType = "farm"
	}
	m, err := s.insertMoney(ctx, tx, farmID, ownerID, MoneyEntry{Kind: "income", Category: category, AmountMinor: amount, Currency: currency, Date: s.today(farmID),
		Description: item + ": " + customer, LinkType: linkType, LinkID: linkID})
	if err != nil {
		return err
	}
	if test {
		if _, err := tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason=? WHERE id=?`, s.stamp(), notMoney, m.ID); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO order_payments(id,farm_id,order_id,date,amount_minor,money_entry_id,created_by,created_at) VALUES (?,?,?,?,?,?,?,?)`,
		paymentID, farmID, orderID, s.today(farmID), amount, m.ID, ownerID, s.stamp())
	return err
}

// SetShopLineAmount changes what a website order line costs, once it was weighed.
func (s *Store) SetShopLineAmount(ctx context.Context, tx *sql.Tx, farmID, orderID string, amount int64, notes string) error {
	_, err := tx.ExecContext(ctx, `UPDATE orders SET amount_minor=?, notes=? WHERE id=? AND farm_id=?`, amount, notes, orderID, farmID)
	return err
}

// LessenShopLine takes off a website order line what was returned or let go.
func (s *Store) LessenShopLine(ctx context.Context, tx *sql.Tx, farmID, orderID string, less int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE orders SET amount_minor=MAX(0,amount_minor-?) WHERE id=? AND farm_id=?`, less, orderID, farmID)
	return err
}

// ShopOwed is what is still to pay on a website order line.
func ShopOwed(ctx context.Context, tx *sql.Tx, orderID string) (owed int64, err error) {
	err = tx.QueryRowContext(ctx, `SELECT o.amount_minor - COALESCE((SELECT SUM(p.amount_minor) FROM order_payments p WHERE p.order_id=o.id AND p.voided_at IS NULL),0)
		FROM orders o WHERE o.id=?`, orderID).Scan(&owed)
	return owed, err
}

// PayShopLine adds a later payment on a website order line: the rest of the price when an animal is collected.
func (s *Store) PayShopLine(ctx context.Context, tx *sql.Tx, farmID, ownerID, currency, orderID, linkType, linkID string, amount int64, test bool) error {
	return s.payShopLine(ctx, tx, farmID, ownerID, currency, NewID(), orderID, linkType, linkID, amount, test)
}

// RefundShopLine takes up to amount back out of a line's payments and income, and returns how much it took.
func (s *Store) RefundShopLine(ctx context.Context, tx *sql.Tx, farmID, ownerID, currency, orderID string, amount int64) (int64, error) {
	type pay struct {
		id, money, linkType, linkID string
		amount                      int64
		test                        bool
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.money_entry_id,p.amount_minor,m.link_type,m.link_id,COALESCE(m.void_reason,'')='`+notMoney+`' FROM order_payments p JOIN money_entries m ON m.id=p.money_entry_id
		WHERE p.order_id=? AND p.farm_id=? AND p.voided_at IS NULL ORDER BY p.created_at DESC`, orderID, farmID)
	if err != nil {
		return 0, err
	}
	var pays []pay
	for rows.Next() {
		var p pay
		if err := rows.Scan(&p.id, &p.money, &p.amount, &p.linkType, &p.linkID, &p.test); err != nil {
			rows.Close()
			return 0, err
		}
		pays = append(pays, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var took int64
	for _, p := range pays {
		if took >= amount {
			break
		}
		n := min(p.amount, amount-took)
		if _, err := tx.ExecContext(ctx, `UPDATE order_payments SET voided_at=? WHERE id=?`, s.stamp(), p.id); err != nil {
			return took, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE money_entries SET voided_at=?, void_reason='website refund' WHERE id=? AND voided_at IS NULL`, s.stamp(), p.money); err != nil {
			return took, err
		}
		if rest := p.amount - n; rest > 0 { // part refunded: what was kept stays as income
			if err := s.payShopLine(ctx, tx, farmID, ownerID, currency, NewID(), orderID, p.linkType, p.linkID, rest, p.test); err != nil {
				return took, err
			}
		}
		took += n
	}
	return took, nil
}

// SetShopLineStatus moves the farm's order with the website's.
func (s *Store) SetShopLineStatus(ctx context.Context, tx *sql.Tx, farmID, orderID, status string) error {
	day := ""
	if status == "delivered" {
		day = s.today(farmID)
	}
	_, err := tx.ExecContext(ctx, `UPDATE orders SET status=?, delivered_on=? WHERE id=? AND farm_id=?`, status, day, orderID, farmID)
	return err
}

// ShopOrderPrefix starts the id of an order that came from the website, so a phone knows it too.
const ShopOrderPrefix = "web-"

// fromShop refuses a change to a website order from the ordinary order pages, which know nothing of its stock and payment.
func (s *Store) fromShop(ctx context.Context, orderID string) error {
	var number string
	err := s.DB.QueryRowContext(ctx, `SELECT o.number FROM shop_orders o LEFT JOIN shop_order_items i ON i.order_id=o.id WHERE i.farm_order_id=?1 OR o.fee_order_id=?1 LIMIT 1`, orderID).Scan(&number)
	if errors.Is(err, sql.ErrNoRows) {
		if strings.HasPrefix(orderID, ShopOrderPrefix) { // on a phone, which has the farm's orders but not the shop
			return Invalid("this order came from the website: change it in Website shop")
		}
		return nil
	}
	if err != nil {
		return err
	}
	return Invalid("this is website order %s: change it in Website shop", number)
}

// SellForShop takes sold plants or compost out of the farm's records without a second income entry. key makes a repeat harmless.
func (s *Store) SellForShop(ctx context.Context, tx *sql.Tx, farmID, ownerID, kind, id, key string, qty int64, note string) error {
	switch kind {
	case "propagation":
		r, err := tx.ExecContext(ctx, `UPDATE propagations SET sold=sold+?1 WHERE id=?2 AND farm_id=?3 AND started-sold-lost-kept>=?1 AND rooted-sold-kept>=?1`, qty, id, farmID)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return Invalid("fewer plants are left in the farm's records than were sold")
		}
		return s.Audit(ctx, tx, farmID, ActorShop, "propagation.sell", "propagation", id, note)
	case "houseplant":
		_, err := tx.ExecContext(ctx, `UPDATE houseplants SET status='gone' WHERE id=? AND farm_id=?`, id, farmID)
		return err
	case "store":
		_, err := tx.ExecContext(ctx, `INSERT INTO store_logs(id,farm_id,store_id,type,date,qty_kg,data,notes,created_by,created_at) VALUES (?,?,?,'sell',?,?,'{}',?,?,?)`,
			key, farmID, id, s.today(farmID), float64(qty)/1000, note, ownerID, s.stamp())
		return err
	}
	return Invalid("nothing to take stock from")
}

// UnsellForShop puts them back after a cancelled order.
func (s *Store) UnsellForShop(ctx context.Context, tx *sql.Tx, farmID, kind, id, key string, qty int64) error {
	var err error
	switch kind {
	case "propagation":
		_, err = tx.ExecContext(ctx, `UPDATE propagations SET sold=MAX(0,sold-?) WHERE id=? AND farm_id=?`, qty, id, farmID)
	case "houseplant":
		_, err = tx.ExecContext(ctx, `UPDATE houseplants SET status='active' WHERE id=? AND farm_id=?`, id, farmID)
	case "store":
		kg := float64(qty) / 1000
		if _, err = tx.ExecContext(ctx, `UPDATE store_logs SET voided_at=?, void_reason='website order cancelled' WHERE id=? AND farm_id=? AND qty_kg<=?`, s.stamp(), key, farmID, kg+1e-6); err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE store_logs SET qty_kg=qty_kg-? WHERE id=? AND farm_id=? AND voided_at IS NULL`, kg, key, farmID)
		}
	}
	return err
}

// shopReminders lists the open alerts of the website shop.
func (s *Store) shopReminders(ctx context.Context, farmID string, add func(Reminder)) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT order_id,level,title,detail FROM shop_alerts WHERE farm_id=? AND resolved_ms IS NULL ORDER BY first_ms LIMIT 50`, farmID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		r := Reminder{Kind: "shop", Date: s.today(farmID), SubjectType: "shop_order"}
		if err := rows.Scan(&r.SubjectID, &r.Level, &r.Title, &r.Detail); err != nil {
			return err
		}
		add(r)
	}
	return rows.Err()
}
