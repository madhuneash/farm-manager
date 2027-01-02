package shop

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/vault"
)

// Orders and emails stay in the database for keepYears after their last change. Then they move to an archive file and
// are deleted. Each line of a file is encrypted with the archive key. What a customer typed is encrypted once more with
// their own key, which goes with their account; for an account already deleted it isn't written at all.

const (
	keepYears    = 3
	archiveEvery = 24 * time.Hour
	archiveMost  = 300 // orders, and emails, in one go
)

// Archived is one line of an archive file.
type Archived struct {
	Kind     string           `json:"kind"` // order, email, or end with how many came before it
	FarmID   string           `json:"farm_id,omitempty"`
	ID       string           `json:"id,omitempty"`
	Customer string           `json:"customer_id,omitempty"` // empty when the account was deleted
	Row      map[string]any   `json:"row,omitempty"`
	Items    []map[string]any `json:"items,omitempty"`
	Payments []map[string]any `json:"payments,omitempty"`
	Refunds  []map[string]any `json:"refunds,omitempty"`
	Credits  []map[string]any `json:"credits,omitempty"`
	Events   []map[string]any `json:"events,omitempty"`
	Personal string           `json:"personal,omitempty"` // encrypted with the customer's key
	Count    int              `json:"count,omitempty"`
}

// rows reads whole rows, whatever their columns are.
func rows(ctx context.Context, q queryer, query string, args ...any) ([]map[string]any, error) {
	r, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	cols, err := r.Columns()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for r.Next() {
		vals, into := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			into[i] = &vals[i]
		}
		if err := r.Scan(into...); err != nil {
			return nil, err
		}
		m := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			m[c] = vals[i]
		}
		out = append(out, m)
	}
	return out, r.Err()
}

func without(m map[string]any, cols ...string) map[string]any {
	for _, c := range cols {
		delete(m, c)
	}
	return m
}

const oldOrders = `SELECT o.id FROM shop_orders o WHERE o.farm_id=?1 AND o.status IN ('delivered','cancelled','refunded') AND o.status_ms<?2
	AND NOT EXISTS (SELECT 1 FROM shop_order_events e WHERE e.order_id=o.id AND e.at_ms>=?2)
	AND NOT EXISTS (SELECT 1 FROM shop_refunds r WHERE r.order_id=o.id AND r.status='due')
	AND NOT EXISTS (SELECT 1 FROM shop_sales x JOIN shop_order_items i ON i.id=x.order_item_id WHERE i.order_id=o.id AND x.applied=0 AND x.returned=0)
	ORDER BY o.created_ms LIMIT ?3`

// Emails about an order go with it. The rest go by their own age.
const oldEmails = `SELECT id FROM shop_emails WHERE farm_id=?1 AND created_ms<?2 AND (order_id='' OR NOT EXISTS (SELECT 1 FROM shop_orders o WHERE o.id=order_id)) ORDER BY created_ms LIMIT ?3`

// archive moves what is old enough, at most once a day for each start of the program.
func (s *Service) archive(ctx context.Context, farmID string) error {
	if s.ArchiveDir == "" {
		return nil
	}
	s.archiveMu.Lock()
	defer s.archiveMu.Unlock()
	if s.ms()-s.archived[farmID] < archiveEvery.Milliseconds() {
		return nil
	}
	n, err := s.archiveOld(ctx, farmID)
	if err != nil {
		s.archived[farmID] = s.ms() - (archiveEvery - time.Hour).Milliseconds() // again in an hour
		return err
	}
	if n == 0 { // a full day's rest only when nothing is left to do
		s.archived[farmID] = s.ms()
	}
	return nil
}

func ids(ctx context.Context, q queryer, query string, args ...any) (out []string, err error) {
	err = each(ctx, q, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		out = append(out, id)
		return err
	}, query, args...)
	return out, err
}

func (s *Service) archiveOld(ctx context.Context, farmID string) (int, error) {
	v, err := s.open()
	if err != nil {
		return 0, err
	}
	cut := s.Now().AddDate(-keepYears, 0, 0).UnixMilli()
	orders, err := ids(ctx, s.DB, oldOrders, farmID, cut, archiveMost)
	if err != nil {
		return 0, err
	}
	loose, err := ids(ctx, s.DB, oldEmails, farmID, cut, archiveMost)
	if err != nil || len(orders)+len(loose) == 0 {
		return 0, err
	}
	gone := map[string]bool{}
	dead, err := ids(ctx, s.DB, `SELECT id FROM shop_customers WHERE farm_id=? AND deleted_ms IS NOT NULL`, farmID)
	if err != nil {
		return 0, err
	}
	for _, id := range dead {
		gone[id] = true
	}
	ks := s.keyring(s.DB)
	var list []Archived
	mails := append([]string{}, loose...)
	for _, id := range orders {
		a, err := s.archivedOrder(ctx, ks, id, gone)
		if err != nil {
			return 0, err
		}
		list = append(list, a)
		own, err := ids(ctx, s.DB, `SELECT id FROM shop_emails WHERE order_id=?`, id)
		if err != nil {
			return 0, err
		}
		mails = append(mails, own...)
	}
	for _, id := range mails {
		a, err := s.archivedEmail(ctx, ks, id, gone)
		if err != nil {
			return 0, err
		}
		list = append(list, a)
	}
	if err := s.writeArchive(v, list); err != nil {
		return 0, fmt.Errorf("write the archive: %w", err)
	}
	// Only now, with the file written and read back, do they leave the database.
	err = s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		for _, id := range orders {
			// What was sold still counts as gone: without it, the farm's old harvests would be for sale again.
			if _, err := tx.ExecContext(ctx, `INSERT INTO shop_stock_moves(id,farm_id,pool_id,qty_base,date,note,user_id,at_ms)
				SELECT 'archived-'||x.id,?1,x.pool_id,-x.qty_base,x.date,'Website order, archived',?2,?3 FROM shop_sales x JOIN shop_order_items i ON i.id=x.order_item_id WHERE i.order_id=?4 AND x.returned=0`, farmID, farm.ActorShop, s.ms(), id); err != nil {
				return err
			}
			for _, q := range []string{
				`DELETE FROM shop_sales WHERE order_item_id IN (SELECT id FROM shop_order_items WHERE order_id=?)`,
				`DELETE FROM shop_refunds WHERE order_id=?`, `DELETE FROM shop_payments WHERE order_id=?`, `DELETE FROM shop_invoices WHERE order_id=?`, `DELETE FROM shop_credit_notes WHERE order_id=?`,
				`DELETE FROM shop_order_events WHERE order_id=?`, `DELETE FROM shop_order_items WHERE order_id=?`, `DELETE FROM shop_alerts WHERE order_id=?`,
				`DELETE FROM shop_orders WHERE id=?`,
			} {
				if _, err := tx.ExecContext(ctx, q, id); err != nil {
					return err
				}
			}
		}
		for _, id := range mails {
			if _, err := tx.ExecContext(ctx, `DELETE FROM shop_emails WHERE id=?`, id); err != nil {
				return err
			}
		}
		if err := s.dropGone(ctx, tx, farmID); err != nil {
			return err
		}
		return s.Farms.Audit(ctx, tx, farmID, farm.ActorShop, "shop.archive", "shop", farmID, fmt.Sprintf("%d orders and %d emails from over %d years ago moved to the archive", len(orders), len(mails), keepYears))
	})
	return len(list), err
}

func (s *Service) archivedOrder(ctx context.Context, ks *keyring, id string, gone map[string]bool) (Archived, error) {
	a := Archived{Kind: "order", ID: id}
	o, err := s.order(ctx, s.DB, id)
	if err != nil {
		return a, err
	}
	a.FarmID = o.FarmID
	for into, q := range map[*[]map[string]any]string{
		&a.Items: `SELECT * FROM shop_order_items WHERE order_id=? ORDER BY rowid`, &a.Payments: `SELECT * FROM shop_payments WHERE order_id=? ORDER BY created_ms`,
		&a.Refunds: `SELECT * FROM shop_refunds WHERE order_id=? ORDER BY created_ms`, &a.Credits: `SELECT number,issued_on,amount_minor,reason,lines FROM shop_credit_notes WHERE order_id=? ORDER BY number`, &a.Events: `SELECT at_ms,actor,kind,status,note FROM shop_order_events WHERE order_id=? ORDER BY id`,
	} {
		if *into, err = rows(ctx, s.DB, q, id); err != nil {
			return a, err
		}
	}
	all, err := rows(ctx, s.DB, `SELECT o.*,(SELECT number FROM shop_invoices WHERE order_id=o.id) AS invoice FROM shop_orders o WHERE o.id=?`, id)
	if err != nil {
		return a, err
	}
	a.Row = without(all[0], "name", "email", "phone", "address", "billing", "note", "cart_id")
	if gone[o.CustomerID] { // only what was sold, when and for how much
		without(a.Row, "customer_id", "trace_code", "courier", "tracking", "bill_no")
		for _, e := range a.Events {
			without(e, "note", "actor")
		}
		for _, p := range a.Payments {
			without(p, "provider_ref", "payment_ref")
		}
		for _, c := range a.Credits {
			without(c, "reason")
		}
		for _, r := range a.Refunds {
			without(r, "reason", "error", "provider_ref")
		}
		return a, nil
	}
	a.Customer = o.CustomerID
	raw, _ := json.Marshal(map[string]any{"name": o.Name, "email": o.Email, "phone": o.Phone, "address": o.Address, "billing": o.Billing, "note": o.Note})
	k, err := ks.of(ctx, o.CustomerID)
	if err == nil {
		a.Personal, err = k.Seal(at("archive", id, "personal"), string(raw))
	}
	return a, err
}

func (s *Service) archivedEmail(ctx context.Context, ks *keyring, id string, gone map[string]bool) (Archived, error) {
	a := Archived{Kind: "email", ID: id}
	all, err := rows(ctx, s.DB, `SELECT * FROM shop_emails WHERE id=?`, id)
	if err != nil {
		return a, err
	}
	m := all[0]
	a.FarmID, _ = m["farm_id"].(string)
	owner, _ := m["customer_id"].(string)
	to, _ := m["recipient"].(string)
	body, _ := m["body"].(string)
	a.Row = without(m, "recipient", "body", "customer_id", "error", "tries", "next_ms")
	if owner == "" || gone[owner] { // nobody's any more: that it was sent is all there is to keep
		return a, nil
	}
	a.Customer = owner
	k, err := ks.of(ctx, owner)
	if err == nil {
		err = openAll(k, "shop_emails", id, "recipient", &to, "body", &body)
	}
	if err != nil {
		return a, err
	}
	raw, _ := json.Marshal(map[string]any{"recipient": to, "body": body})
	a.Personal, err = k.Seal(at("archive", id, "personal"), string(raw))
	return a, err
}

// writeArchive writes one new file, and reads it back before saying it is there.
func (s *Service) writeArchive(v *vault.Vault, list []Archived) error {
	if err := os.MkdirAll(s.ArchiveDir, 0o700); err != nil {
		return err
	}
	name := "shop-" + s.Now().UTC().Format("20060102-150405") + "-" + farm.NewID()[:8] + ".archive"
	path := filepath.Join(s.ArchiveDir, name)
	tmp := path + ".part"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	w, k := bufio.NewWriter(f), v.Archive()
	for i, a := range append(list, Archived{Kind: "end", Count: len(list)}) {
		raw, err := json.Marshal(a)
		if err == nil {
			var line string
			if line, err = k.Seal(at("archive", name, itoa(int64(i))), string(raw)); err == nil {
				_, err = w.WriteString(line + "\n")
			}
		}
		if err != nil {
			f.Close()
			return err
		}
	}
	err = w.Flush()
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	back, err := readArchive(v, path)
	if err == nil && len(back) != len(list) {
		err = errors.New("the archive could not be read back")
	}
	return err
}

func readArchive(v *vault.Vault, path string) ([]Archived, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	name, k := filepath.Base(path), v.Archive()
	var list []Archived
	for i, line := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
		text, err := k.Open(at("archive", name, itoa(int64(i))), strings.TrimSpace(line))
		if err != nil {
			return nil, err
		}
		var a Archived
		if err := json.Unmarshal([]byte(text), &a); err != nil {
			return nil, err
		}
		if a.Kind == "end" {
			if a.Count != len(list) {
				break
			}
			return list, nil
		}
		list = append(list, a)
	}
	return nil, errors.New("the archive file is incomplete")
}

// PrintArchive writes an archive file as readable lines of JSON, with the personal details of customers who still have
// an account.
func (s *Service) PrintArchive(ctx context.Context, path string, out io.Writer) error {
	v, err := s.open()
	if err != nil {
		return err
	}
	list, err := readArchive(v, path)
	if err != nil {
		return err
	}
	ks, enc := s.keyring(s.DB), json.NewEncoder(out)
	for _, a := range list {
		line := struct {
			Archived
			Personal json.RawMessage `json:"personal,omitempty"`
		}{Archived: a}
		if a.Personal != "" {
			if k, err := ks.of(ctx, a.Customer); err == nil { // no key: the account was deleted since
				text, err := k.Open(at("archive", a.ID, "personal"), a.Personal)
				if err != nil {
					return err
				}
				line.Personal = json.RawMessage(text)
			}
		}
		if err := enc.Encode(line); err != nil {
			return err
		}
	}
	return nil
}
