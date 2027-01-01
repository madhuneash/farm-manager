package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/password"
)

// What customers change about themselves: their addresses, and whether the shop keeps anything at all.

// MyDetails are what a customer saves for their next order.
type MyDetails struct {
	Name    string   `json:"name"`
	Phone   string   `json:"phone"`
	Address Address  `json:"address"`
	Billing *Address `json:"billing"` // nil: the same as the delivery address
}

// SaveMine checks and stores them. Orders already placed keep the address they were placed with.
func (s *Service) SaveMine(ctx context.Context, sh Shop, c Customer, d MyDetails) error {
	var err error
	if d.Name = clip(d.Name, 80); d.Name == "" {
		return farm.Invalid("enter your name")
	}
	if d.Phone, err = cleanContact(sh.Country, d.Phone); err != nil {
		return err
	}
	if err = d.Address.check(sh.Country); err != nil {
		return err
	}
	if d.Billing == nil && d.Address.Name != "" { // it goes to someone else: the bill still is the customer's
		same := d.Address
		same.Name, same.Phone = "", ""
		d.Billing = &same
	}
	if d.Billing != nil {
		if err = d.Billing.check(sh.Country); err != nil {
			return err
		}
		if d.Billing.Name == "" && d.Address.Name == "" {
			d.Billing.Name = d.Name
		}
	}
	bill := ""
	if d.Billing != nil {
		raw, _ := json.Marshal(d.Billing)
		bill = string(raw)
	}
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error { return s.saveDetails(ctx, tx, c, d.Name, c.Email, d.Phone, d.Address, bill) })
}

// ForgetDetails removes the saved phone number and addresses, and keeps the account.
func (s *Service) ForgetDetails(ctx context.Context, c Customer) error {
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_addresses WHERE customer_id=?`, c.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE shop_customers SET phone='' WHERE id=?`, c.ID)
		return err
	})
}

// ErrWrongPassword is shown as it is.
var ErrWrongPassword = farm.Invalid("that isn't your password")

// DeleteAccount removes a customer: how they sign in, their name, email, phone, addresses and cart. Their orders and the
// emails about them stay, encrypted, as the farm's sales records, until the archive takes them over without the
// personal details. An order on its way has to arrive first, or be cancelled by the farm.
func (s *Service) DeleteAccount(ctx context.Context, sh Shop, c Customer, typed string) error {
	_, pw, err := s.customer(ctx, s.DB, `c.id=? AND c.deleted_ms IS NULL`, c.ID)
	if err != nil {
		return err
	}
	if pw != "" {
		if ok, _ := password.Check(pw, typed); !ok {
			return ErrWrongPassword
		}
	}
	unpaid, err := s.orders(ctx, s.DB, false, `o.customer_id=? AND o.status='awaiting_payment'`, c.ID)
	if err != nil {
		return err
	}
	return s.changed(ctx, sh.FarmID, func(tx *sql.Tx) error {
		var number string
		err := tx.QueryRowContext(ctx, `SELECT number FROM shop_orders WHERE customer_id=? AND status IN ('paid','preparing','packed','out_for_delivery') LIMIT 1`, c.ID).Scan(&number)
		if err == nil {
			return farm.Invalid("order %s is still on its way: you can delete your account once it has arrived", number)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		for _, o := range unpaid {
			if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET status='cancelled', status_ms=? WHERE id=? AND status='awaiting_payment'`, s.ms(), o.ID); err != nil {
				return err
			}
			if err := s.event(ctx, tx, o.ID, "customer", "status", "cancelled", "The account was deleted"); err != nil {
				return err
			}
		}
		for _, q := range []string{
			`DELETE FROM shop_waitlist WHERE email_find<>'' AND email_find=(SELECT email_find FROM shop_customers WHERE id=?1) AND listing_id IN (SELECT id FROM shop_listings WHERE farm_id=(SELECT farm_id FROM shop_customers WHERE id=?1))`,
			`DELETE FROM shop_cart_items WHERE cart_id IN (SELECT id FROM shop_carts WHERE customer_id=?)`,
			`DELETE FROM shop_carts WHERE customer_id=?`,
			`DELETE FROM shop_sessions WHERE customer_id=?`,
			`DELETE FROM shop_resets WHERE customer_id=?`,
			`DELETE FROM shop_identities WHERE customer_id=?`,
			`DELETE FROM shop_subscriptions WHERE customer_id=?`,
			`DELETE FROM shop_addresses WHERE customer_id=?`,
			`DELETE FROM shop_emails WHERE customer_id=? AND order_id=''`, // password links and "back in stock": no record of a sale
		} {
			if _, err := tx.ExecContext(ctx, q, c.ID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_customers SET email='',email_find='',email_verified=0,name='',phone='',password_hash='',deleted_ms=? WHERE id=?`, s.ms(), c.ID); err != nil {
			return err
		}
		return s.dropGone(ctx, tx, sh.FarmID)
	})
}

// dropGone finishes off deleted customers nothing points to any more. Without their key, nothing that was ever
// encrypted with it, in any backup or archive, can be read.
func (s *Service) dropGone(ctx context.Context, tx *sql.Tx, farmID string) error {
	const gone = `SELECT c.id FROM shop_customers c WHERE c.farm_id=? AND c.deleted_ms IS NOT NULL AND NOT EXISTS (SELECT 1 FROM shop_orders WHERE customer_id=c.id) AND NOT EXISTS (SELECT 1 FROM shop_emails WHERE customer_id=c.id)`
	if _, err := tx.ExecContext(ctx, `DELETE FROM shop_keys WHERE owner IN (`+gone+`)`, farmID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM shop_customers WHERE id IN (`+gone+`)`, farmID)
	return err
}
