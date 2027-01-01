package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/vault"
)

// Customers' details are encrypted wherever the shop stores them. Until the key is open the shop can't read or take
// orders: it says so instead of showing nothing or, worse, storing something unencrypted.

// ErrLocked is shown as it is.
var ErrLocked = farm.Invalid("customers' details are locked on this computer: enter the recovery key in Website shop, Setup")

// at names the place of an encrypted value, which it can't be moved away from.
func at(table, id, col string) string { return table + "|" + id + "|" + col }

func farmOwner(farmID string) string { return "farm:" + farmID }

func (s *Service) open() (*vault.Vault, error) {
	if v := s.vault.Load(); v != nil {
		return v, nil
	}
	return nil, ErrLocked
}

// Locked says whether the customers' details can't be read.
func (s *Service) Locked() bool { return s.vault.Load() == nil }

// dataKey is an owner's key. With make it is created when there is none; without, farm.ErrNotFound.
func (s *Service) dataKey(ctx context.Context, q queryer, farmID, owner string, make bool) (vault.Key, error) {
	v, err := s.open()
	if err != nil {
		return vault.Key{}, err
	}
	var wrapped string
	err = q.QueryRowContext(ctx, `SELECT wrapped FROM shop_keys WHERE owner=?`, owner).Scan(&wrapped)
	if err == nil {
		return v.Unwrap(owner, wrapped)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return vault.Key{}, err
	}
	if !make {
		return vault.Key{}, farm.ErrNotFound
	}
	k, wrapped, err := v.NewKey(owner)
	if err != nil {
		return k, err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO shop_keys(owner,farm_id,wrapped) VALUES (?,?,?)`, owner, farmID, wrapped)
	return k, err
}

// keyring reads each owner's key once. Never use it inside each(): the database has one connection.
type keyring struct {
	s    *Service
	q    queryer
	have map[string]vault.Key
}

func (s *Service) keyring(q queryer) *keyring { return &keyring{s, q, map[string]vault.Key{}} }

func (k *keyring) of(ctx context.Context, owner string) (vault.Key, error) {
	if got, ok := k.have[owner]; ok {
		return got, nil
	}
	got, err := k.s.dataKey(ctx, k.q, "", owner, false)
	if errors.Is(err, farm.ErrNotFound) {
		err = vault.ErrDamaged
	}
	if err == nil {
		k.have[owner] = got
	}
	return got, err
}

// sealAll encrypts the values of one row in place: columns and values take turns.
func sealAll(k vault.Key, table, id string, colsAndValues ...any) error {
	for i := 0; i < len(colsAndValues); i += 2 {
		p := colsAndValues[i+1].(*string)
		v, err := k.Seal(at(table, id, colsAndValues[i].(string)), *p)
		if err != nil {
			return err
		}
		*p = v
	}
	return nil
}

func openAll(k vault.Key, table, id string, colsAndValues ...any) error {
	for i := 0; i < len(colsAndValues); i += 2 {
		p := colsAndValues[i+1].(*string)
		v, err := k.Open(at(table, id, colsAndValues[i].(string)), *p)
		if err != nil {
			return err
		}
		*p = v
	}
	return nil
}

// ---------- Opening the key ----------

// OpenVault opens the customers' details with the recovery key given, or else with the key file, which it makes the
// first time. A key that is missing although things are encrypted with it is never replaced: the shop stays locked
// until someone enters the recovery key.
func (s *Service) OpenVault(ctx context.Context, keyFile, given string) error {
	s.keyFile = keyFile
	var v *vault.Vault
	var err error
	if given != "" {
		v, err = vault.FromRecovery(given)
	} else if v, err = vault.Load(keyFile); errors.Is(err, vault.ErrNoKey) {
		var used int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_vault`).Scan(&used); err != nil {
			return err
		}
		if used > 0 {
			return errors.New("the key file is missing: enter the recovery key in Website shop, Setup")
		}
		if v, err = vault.New(); err == nil {
			err = v.Save(keyFile)
		}
	}
	if err != nil {
		return err
	}
	return s.UseVault(ctx, v)
}

// UseVault opens the details with this key, after encrypting whatever isn't yet.
func (s *Service) UseVault(ctx context.Context, v *vault.Vault) error {
	var id string
	var tidied bool
	err := s.DB.QueryRowContext(ctx, `SELECT key_id,tidied FROM shop_vault`).Scan(&id, &tidied)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// A shop nobody has used yet has nothing to wipe.
		if err := s.DB.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM shop_customers) AND NOT EXISTS (SELECT 1 FROM shop_waitlist)`).Scan(&tidied); err != nil {
			return err
		}
		if err := s.encryptOld(ctx, v, tidied); err != nil {
			return fmt.Errorf("encrypt the customers' details: %w", err)
		}
	case err != nil:
		return err
	case id != v.ID():
		return errors.New("this key belongs to another shop")
	}
	if !tidied {
		// Deleted text stays in a database file until it is rewritten. It is tried again at the next start.
		if err := s.wipe(ctx); err != nil {
			s.Log.Warn("shop: the old unencrypted details couldn't be wiped from the file yet", "err", err)
		}
	}
	s.vault.Store(v)
	s.Farms.WebBuyers = s.Buyers
	return nil
}

func (s *Service) wipe(ctx context.Context) error {
	for _, q := range []string{`VACUUM`, `UPDATE shop_vault SET tidied=1`, `PRAGMA wal_checkpoint(TRUNCATE)`} {
		if _, err := s.DB.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

// Recover opens a locked shop with the recovery key, and keeps the key on this computer from now on.
func (s *Service) Recover(ctx context.Context, farmID, userID, text string) error {
	if !s.Locked() {
		return farm.Invalid("the customers' details are already open")
	}
	v, err := vault.FromRecovery(text)
	if err != nil {
		return farm.Invalid("%s", err.Error())
	}
	var id string
	if err := s.DB.QueryRowContext(ctx, `SELECT key_id FROM shop_vault`).Scan(&id); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if id != "" && id != v.ID() {
		return farm.Invalid("this is a recovery key, but not the one of this shop")
	}
	if s.keyFile != "" {
		if _, err := os.Stat(s.keyFile); err == nil { // one that can't be opened here; kept, never thrown away
			if err := os.Rename(s.keyFile, fmt.Sprintf("%s.old-%d", s.keyFile, s.ms())); err != nil {
				return err
			}
		}
		if err := v.Save(s.keyFile); err != nil {
			return err
		}
	}
	if err := s.UseVault(ctx, v); err != nil {
		return err
	}
	return s.Farms.Audit(ctx, s.DB, farmID, userID, "shop.key", "shop", farmID, "Customers' details opened with the recovery key")
}

// RecoveryKey is what the owner keeps away from this computer. Whoever has it and the database can read everything.
func (s *Service) RecoveryKey(ctx context.Context, farmID, userID string) (string, error) {
	v, err := s.open()
	if err != nil {
		return "", err
	}
	return v.RecoveryKey(), s.Farms.Audit(ctx, s.DB, farmID, userID, "shop.key", "shop", farmID, "Looked at the recovery key")
}

// KeySaved remembers that the owner wrote it down; KeyIsSaved asks.
func (s *Service) KeySaved(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE shop_vault SET saved_ms=?`, s.ms())
	return err
}

func (s *Service) KeyIsSaved(ctx context.Context) (yes bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT COUNT(*)>0 FROM shop_vault WHERE saved_ms IS NOT NULL`).Scan(&yes)
	return yes, err
}

// ---------- What was stored before ----------

// shopBuyer is the name the farm's own records know a website customer by.
func shopBuyer(number string) string { return "Website order " + number }

// encryptOld encrypts everything stored by earlier versions, all or nothing, and takes customers' names out of the
// farm's own records, which also go to phones.
func (s *Service) encryptOld(ctx context.Context, v *vault.Vault, tidied bool) error {
	s.vault.Store(v) // dataKey needs it; taken back if this fails
	err := s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		type row struct{ id, farm, owner, a, b, c, d, e, f, g string }
		read := func(n int, q string) ([]row, error) {
			var list []row
			err := each(ctx, tx, func(scan func(...any) error) error {
				var r row
				into := []any{&r.id, &r.farm, &r.owner, &r.a, &r.b, &r.c, &r.d, &r.e, &r.f, &r.g}
				err := scan(into[:3+n]...)
				list = append(list, r)
				return err
			}, q)
			return list, err
		}
		run := func(q string, args ...any) error { _, err := tx.ExecContext(ctx, q, args...); return err }

		who := map[string]string{} // farm and email: the customer
		list, err := read(3, `SELECT id,farm_id,id,email,name,phone FROM shop_customers`)
		if err != nil {
			return err
		}
		for _, r := range list {
			k, err := s.dataKey(ctx, tx, r.farm, r.id, true)
			if err != nil {
				return err
			}
			find := v.Find(r.farm, r.a)
			if find != "" {
				who[find] = r.id
			}
			if err := sealAll(k, "shop_customers", r.id, "email", &r.a, "name", &r.b, "phone", &r.c); err != nil {
				return err
			}
			if err := run(`UPDATE shop_customers SET email=?,name=?,phone=?,email_find=? WHERE id=?`, r.a, r.b, r.c, find, r.id); err != nil {
				return err
			}
		}
		if list, err = read(7, `SELECT a.customer_id,c.farm_id,a.customer_id,a.line1,a.line2,a.city,a.region,a.postcode,a.name,a.phone FROM shop_addresses a JOIN shop_customers c ON c.id=a.customer_id`); err != nil {
			return err
		}
		for _, r := range list {
			var bill string
			if err := tx.QueryRowContext(ctx, `SELECT billing FROM shop_addresses WHERE customer_id=?`, r.id).Scan(&bill); err != nil {
				return err
			}
			if err := s.putAddress(ctx, tx, r.farm, r.id, Address{Line1: r.a, Line2: r.b, City: r.c, Region: r.d, Postcode: r.e, Name: r.f, Phone: r.g}, bill); err != nil {
				return err
			}
		}
		if list, err = read(6, `SELECT id,farm_id,customer_id,name,email,phone,address,billing,note FROM shop_orders`); err != nil {
			return err
		}
		for _, r := range list {
			k, err := s.dataKey(ctx, tx, r.farm, r.owner, true)
			if err != nil {
				return err
			}
			if err := sealAll(k, "shop_orders", r.id, "name", &r.a, "email", &r.b, "phone", &r.c, "address", &r.d, "billing", &r.e, "note", &r.f); err != nil {
				return err
			}
			if err := run(`UPDATE shop_orders SET name=?,email=?,phone=?,address=?,billing=?,note=? WHERE id=?`, r.a, r.b, r.c, r.d, r.e, r.f, r.id); err != nil {
				return err
			}
		}
		if list, err = read(1, `SELECT w.id,l.farm_id,'',w.email FROM shop_waitlist w JOIN shop_listings l ON l.id=w.listing_id`); err != nil {
			return err
		}
		for _, r := range list {
			k, err := s.dataKey(ctx, tx, r.farm, farmOwner(r.farm), true)
			if err != nil {
				return err
			}
			find := v.Find(r.farm, r.a)
			if err := sealAll(k, "shop_waitlist", r.id, "email", &r.a); err != nil {
				return err
			}
			if err := run(`UPDATE shop_waitlist SET email=?,email_find=? WHERE id=?`, r.a, find, r.id); err != nil {
				return err
			}
		}
		if list, err = read(3, `SELECT e.id,e.farm_id,COALESCE(o.customer_id,''),e.recipient,e.body,e.error FROM shop_emails e LEFT JOIN shop_orders o ON o.id=e.order_id`); err != nil {
			return err
		}
		for _, r := range list {
			if r.owner == "" {
				r.owner = who[v.Find(r.farm, r.a)]
			}
			k, err := s.dataKey(ctx, tx, r.farm, mailOwner(r.farm, r.owner), true)
			if err != nil {
				return err
			}
			said := noAddress(r.c, r.a)
			if err := sealAll(k, "shop_emails", r.id, "recipient", &r.a, "body", &r.b); err != nil {
				return err
			}
			if err := run(`UPDATE shop_emails SET recipient=?,body=?,error=?,customer_id=? WHERE id=?`, r.a, r.b, said, r.owner, r.id); err != nil {
				return err
			}
		}

		// The farm's own records.
		if list, err = read(3, `SELECT b.id,o.farm_id,'',o.number,o.mode,b.item FROM shop_orders o JOIN orders b ON b.id=o.fee_order_id OR b.id IN (SELECT farm_order_id FROM shop_order_items WHERE order_id=o.id)`); err != nil {
			return err
		}
		for _, r := range list {
			if err := run(`UPDATE orders SET customer=?,phone='',notes=? WHERE id=?`, shopBuyer(r.a), (&Order{Number: r.a, Mode: r.b}).bookNote(), r.id); err != nil {
				return err
			}
			if err := run(`UPDATE money_entries SET description=? WHERE id IN (SELECT money_entry_id FROM order_payments WHERE order_id=?)`, r.c+": "+shopBuyer(r.a), r.id); err != nil {
				return err
			}
		}
		if list, err = read(3, `SELECT id,farm_id,'',number,CAST(total_minor AS TEXT),currency FROM shop_orders`); err != nil {
			return err
		}
		for _, r := range list {
			var total int64
			if _, err := fmt.Sscan(r.b, &total); err != nil {
				return err
			}
			if err := run(`UPDATE audit_log SET detail=? WHERE action='shop.order' AND entity='shop_order' AND entity_id=?`, r.a+": "+farm.FormatMoney(total, r.c), r.id); err != nil {
				return err
			}
		}
		// Open alerts are written again within seconds.
		if err := run(`UPDATE shop_alerts SET detail='' WHERE key LIKE 'order-%' OR key LIKE 'mail-%'`); err != nil {
			return err
		}
		return run(`INSERT INTO shop_vault(id,key_id,tidied) VALUES (1,?,?)`, v.ID(), tidied)
	})
	if err != nil {
		s.vault.Store(nil)
	}
	return err
}

// putAddress stores a customer's address, encrypted. billing is an address as JSON, or nothing when it is the same.
func (s *Service) putAddress(ctx context.Context, tx *sql.Tx, farmID, customerID string, a Address, billing string) error {
	k, err := s.dataKey(ctx, tx, farmID, customerID, true)
	if err != nil {
		return err
	}
	if err := sealAll(k, "shop_addresses", customerID, addressParts(&a, &billing)...); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO shop_addresses(customer_id,line1,line2,city,region,postcode,name,phone,billing) VALUES (?,?,?,?,?,?,?,?,?)
		ON CONFLICT(customer_id) DO UPDATE SET line1=excluded.line1,line2=excluded.line2,city=excluded.city,region=excluded.region,postcode=excluded.postcode,name=excluded.name,phone=excluded.phone,billing=excluded.billing`,
		customerID, a.Line1, a.Line2, a.City, a.Region, a.Postcode, a.Name, a.Phone, billing)
	return err
}

func addressParts(a *Address, billing *string) []any {
	return []any{"line1", &a.Line1, "line2", &a.Line2, "city", &a.City, "region", &a.Region, "postcode", &a.Postcode, "name", &a.Name, "phone", &a.Phone, "billing", billing}
}

func mailOwner(farmID, customerID string) string {
	if customerID == "" {
		return farmOwner(farmID)
	}
	return customerID
}

// noAddress takes an email address out of what a mail server answered.
func noAddress(said, address string) string {
	if address == "" {
		return said
	}
	for {
		i := strings.Index(strings.ToLower(said), strings.ToLower(address))
		if i < 0 {
			return said
		}
		said = said[:i] + "the customer" + said[i+len(address):]
	}
}

// openOrder decrypts the customer's part of an order.
func openOrder(k vault.Key, o *Order, addr, bill string) error {
	if err := openAll(k, "shop_orders", o.ID, "name", &o.Name, "email", &o.Email, "phone", &o.Phone, "address", &addr, "billing", &bill, "note", &o.Note); err != nil {
		return err
	}
	if bill != "" {
		if err := json.Unmarshal([]byte(bill), &o.Billing); err != nil {
			return err
		}
	}
	return json.Unmarshal([]byte(addr), &o.Address)
}

// Buyers are the website's paying customers, for the farm's list of buyers. Who deleted their account isn't named.
func (s *Service) Buyers(ctx context.Context, farmID string) ([]farm.WebBuy, error) {
	if s.Locked() {
		return nil, nil
	}
	type row struct {
		farm.WebBuy
		owner string
		gone  bool
	}
	var list []row
	err := each(ctx, s.DB, func(scan func(...any) error) error {
		var r row
		err := scan(&r.OrderID, &r.owner, &r.gone, &r.Name, &r.Phone, &r.Email, &r.Date, &r.PriceMinor, &r.Items)
		list = append(list, r)
		return err
	}, `SELECT o.id,o.customer_id,c.deleted_ms IS NOT NULL,o.name,o.phone,o.email,date(o.created_ms/1000,'unixepoch','localtime'),o.paid_minor-o.refunded_minor,
			COALESCE((SELECT group_concat(i.qty||' × '||i.title,', ') FROM shop_order_items i WHERE i.order_id=o.id),'')
		FROM shop_orders o JOIN shop_customers c ON c.id=o.customer_id WHERE o.farm_id=? AND o.status NOT IN ('awaiting_payment','cancelled','refunded') ORDER BY o.created_ms DESC`, farmID)
	if err != nil {
		return nil, err
	}
	ks, out := s.keyring(s.DB), []farm.WebBuy{}
	for _, r := range list {
		if r.gone {
			r.Name, r.Phone, r.Email = "Website customer", "", ""
		} else {
			k, err := ks.of(ctx, r.owner)
			if err == nil {
				err = openAll(k, "shop_orders", r.OrderID, "name", &r.Name, "phone", &r.Phone, "email", &r.Email)
			}
			if err != nil {
				return nil, err
			}
		}
		out = append(out, r.WebBuy)
	}
	return out, nil
}
