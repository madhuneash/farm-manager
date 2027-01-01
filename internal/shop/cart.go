package shop

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/mail"
	"net/url"
	"strings"

	"github.com/madhuneash/farm-manager/internal/farm"
)

const maxCartLines = 30

func newToken() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// hash is what the database keeps of a token, so a copy of it can't be used to open a cart or an account.
func hash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// CartItem is one line of a cart.
type CartItem struct {
	ID        string   `json:"id"`
	Listing   *Listing `json:"listing"`
	Qty       int64    `json:"qty"`
	ExpiresMS int64    `json:"expires_ms"`
	Expired   bool     `json:"expired"`
	Gone      bool     `json:"gone"` // no longer sold
}

// Cart is what a visitor has put aside. NowMS lets the page count down by the shop's clock, not the phone's.
type Cart struct {
	ID    string     `json:"-"`
	NowMS int64      `json:"now_ms"`
	Items []CartItem `json:"items"`
	Total int64      `json:"total"` // of what is still held
}

// CartFor finds a visitor's cart by its token; ok is false when there is none.
func (s *Service) CartFor(ctx context.Context, farmID, token string) (id string, ok bool, err error) {
	if token == "" {
		return "", false, nil
	}
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM shop_carts WHERE token_hash=? AND farm_id=?`, hash(token), farmID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

// NewCart starts a cart and returns its token.
func (s *Service) NewCart(ctx context.Context, farmID, customerID string) (id, token string, err error) {
	id, token = farm.NewID(), newToken()
	var who any
	if customerID != "" {
		who = customerID
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO shop_carts(id,farm_id,token_hash,customer_id,seen_ms) VALUES (?,?,?,?,?)`, id, farmID, hash(token), who, s.ms())
	return id, token, err
}

// Cart reads a cart. An item whose time ran out stays, marked expired.
func (s *Service) Cart(ctx context.Context, sh Shop, cartID string) (Cart, error) {
	c := Cart{ID: cartID, NowMS: s.ms(), Items: []CartItem{}}
	type row struct {
		CartItem
		listing string
	}
	var rows []row
	err := each(ctx, s.DB, func(scan func(...any) error) error {
		var r row
		err := scan(&r.ID, &r.listing, &r.Qty, &r.ExpiresMS)
		rows = append(rows, r)
		return err
	}, `SELECT id,listing_id,qty,expires_ms FROM shop_cart_items WHERE cart_id=? ORDER BY rowid`, cartID)
	if err != nil || len(rows) == 0 {
		return c, err
	}
	list, err := s.Listings(ctx, sh, false)
	if err != nil {
		return c, err
	}
	at := map[string]*Listing{}
	for _, l := range list {
		at[l.ID] = l
	}
	for _, r := range rows {
		r.Listing = at[r.listing]
		if r.Listing == nil {
			continue
		}
		r.Expired, r.Gone = r.ExpiresMS <= c.NowMS, !r.Listing.OnShow
		if !r.Expired && !r.Gone {
			c.Total += r.Listing.Price * r.Qty
		}
		c.Items = append(c.Items, r.CartItem)
	}
	return c, nil
}

// errStock says how many are left, for the page to show.
type errStock struct {
	Left int64
	Msg  string
}

func (e errStock) Error() string { return e.Msg }

func short(l *Listing) error {
	msg := "Sorry, " + l.Title + " has just sold out"
	if l.Available > 0 {
		msg = "Only " + itoa(l.Available) + " of " + l.Title + " left"
	}
	return errStock{l.Available, msg}
}

// Add puts qty more of a listing in a cart and holds them. The check and the hold are one transaction, so the last
// one can go to only one cart. An item already held keeps its first deadline: adding one more doesn't restart the clock.
func (s *Service) Add(ctx context.Context, sh Shop, cartID, listingID string, qty int64) error {
	if qty < 1 || qty > 1000 {
		return farm.Invalid("choose how many")
	}
	return s.hold(ctx, sh, cartID, func(tx *sql.Tx) (string, int64, error) {
		l, err := s.listing(ctx, tx, sh.FarmID, listingID)
		if err != nil {
			return "", 0, err
		}
		var have, expires int64
		err = tx.QueryRowContext(ctx, `SELECT qty,expires_ms FROM shop_cart_items WHERE cart_id=? AND listing_id=?`, cartID, l.ID).Scan(&have, &expires)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", 0, err
		}
		if expires <= s.ms() {
			have = 0 // what ran out went back: this starts afresh
		}
		return l.ID, have + qty, nil
	})
}

// SetQty changes how many of an item are held. Raising it needs the stock; lowering it gives some back.
func (s *Service) SetQty(ctx context.Context, sh Shop, cartID, itemID string, qty int64) error {
	if qty < 1 || qty > 1000 {
		return farm.Invalid("choose how many")
	}
	return s.hold(ctx, sh, cartID, func(tx *sql.Tx) (string, int64, error) {
		listing, _, expires, err := s.item(ctx, tx, cartID, itemID)
		if err == nil && expires <= s.ms() {
			err = farm.Invalid("the reservation ran out: add it to the cart again")
		}
		return listing, qty, err
	})
}

// Readd holds an expired item again, for another 20 minutes, if it is still in stock.
func (s *Service) Readd(ctx context.Context, sh Shop, cartID, itemID string) error {
	return s.hold(ctx, sh, cartID, func(tx *sql.Tx) (string, int64, error) {
		listing, qty, _, err := s.item(ctx, tx, cartID, itemID)
		return listing, qty, err
	})
}

func (s *Service) item(ctx context.Context, tx *sql.Tx, cartID, itemID string) (listing string, qty, expires int64, err error) {
	err = tx.QueryRowContext(ctx, `SELECT listing_id,qty,expires_ms FROM shop_cart_items WHERE id=? AND cart_id=?`, itemID, cartID).Scan(&listing, &qty, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		err = farm.ErrNotFound
	}
	return
}

// hold makes a cart hold exactly the quantity want returns, or changes nothing.
func (s *Service) hold(ctx context.Context, sh Shop, cartID string, want func(tx *sql.Tx) (listingID string, qty int64, err error)) error {
	market, crops, err := s.prices(ctx, sh)
	if err != nil {
		return err
	}
	return s.changed(ctx, sh.FarmID, func(tx *sql.Tx) error {
		listingID, qty, err := want(tx)
		if err != nil {
			return err
		}
		now := s.ms()
		var itemID string
		var expires int64
		err = tx.QueryRowContext(ctx, `SELECT id,expires_ms FROM shop_cart_items WHERE cart_id=? AND listing_id=?`, cartID, listingID).Scan(&itemID, &expires)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// Its own hold goes first, so that the free stock read next is what this cart may take in all.
		if itemID != "" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM shop_holds WHERE cart_item_id=?`, itemID); err != nil {
				return err
			}
		}
		l, err := s.listing(ctx, tx, sh.FarmID, listingID)
		if err != nil {
			return err
		}
		if l.price(market, crops); !l.OnShow {
			return farm.Invalid("%s isn't for sale at the moment", l.Title)
		}
		if qty > l.MaxPerCart {
			return farm.Invalid("you can order at most %d of %s", l.MaxPerCart, l.Title)
		}
		if l.Available < qty {
			return short(l)
		}
		if expires <= now {
			expires = now + HoldFor.Milliseconds()
		}
		if itemID == "" {
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_cart_items WHERE cart_id=?`, cartID).Scan(&n); err != nil {
				return err
			}
			if n >= maxCartLines {
				return farm.Invalid("a cart holds at most %d different products", maxCartLines)
			}
			itemID = farm.NewID()
			_, err = tx.ExecContext(ctx, `INSERT INTO shop_cart_items(id,cart_id,listing_id,qty,expires_ms) VALUES (?,?,?,?,?)`, itemID, cartID, l.ID, qty, expires)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE shop_cart_items SET qty=?, expires_ms=?, swept=0 WHERE id=?`, qty, expires, itemID)
		}
		if err != nil {
			return err
		}
		for _, p := range l.Parts {
			if _, err := tx.ExecContext(ctx, `INSERT INTO shop_holds(cart_item_id,pool_id,qty_base,expires_ms) VALUES (?,?,?,?)`, itemID, p.PoolID, p.Qty*qty, expires); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE shop_carts SET seen_ms=? WHERE id=?`, now, cartID)
		return err
	})
}

// RemoveItem takes an item out of a cart and gives its stock back.
func (s *Service) RemoveItem(ctx context.Context, farmID, cartID, itemID string) error {
	return s.changed(ctx, farmID, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM shop_cart_items WHERE id=? AND cart_id=?`, itemID, cartID)
		return err
	})
}

// Sweep deals with holds that ran out: their stock is already free, so what is left is to tell people waiting for it.
// It also forgets guest carts nobody has opened for a month.
func (s *Service) Sweep(ctx context.Context, farmID string) (int64, error) {
	var n int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_cart_items i JOIN shop_carts c ON c.id=i.cart_id WHERE c.farm_id=? AND i.swept=0 AND i.expires_ms<=?`, farmID, s.ms()).Scan(&n); err != nil || n == 0 {
		return 0, err
	}
	err := s.changed(ctx, farmID, func(tx *sql.Tx) error {
		now := s.ms()
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_holds WHERE expires_ms<=?`, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_cart_items SET swept=1 WHERE swept=0 AND expires_ms<=?`, now); err != nil {
			return err
		}
		old := now - 30*24*3600*1000
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_cart_items WHERE cart_id IN (SELECT id FROM shop_carts WHERE customer_id IS NULL AND seen_ms<?)`, old); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM shop_carts WHERE customer_id IS NULL AND seen_ms<?`, old)
		return err
	})
	return n, err
}

// JoinCart gives a signed-in customer their guest cart. What they had in an older cart comes along with its
// time left; the guest cart wins when both have the same product.
func (s *Service) JoinCart(ctx context.Context, farmID, cartID, customerID string) error {
	return s.changed(ctx, farmID, func(tx *sql.Tx) error {
		var owner sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT customer_id FROM shop_carts WHERE id=? AND farm_id=?`, cartID, farmID).Scan(&owner); err != nil {
			return err
		}
		if owner.Valid && owner.String != customerID {
			return farm.ErrForbidden
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_cart_items SET cart_id=?1 WHERE cart_id IN (SELECT id FROM shop_carts WHERE customer_id=?2 AND id<>?1)
			AND listing_id NOT IN (SELECT listing_id FROM shop_cart_items WHERE cart_id=?1)`, cartID, customerID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_cart_items WHERE cart_id IN (SELECT id FROM shop_carts WHERE customer_id=? AND id<>?)`, customerID, cartID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_carts WHERE customer_id=? AND id<>?`, customerID, cartID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE shop_carts SET customer_id=?, seen_ms=? WHERE id=?`, customerID, s.ms(), cartID)
		return err
	})
}

// AwaitingPayment is how many units other shoppers hold. It is told only when none is left.
func (s *Service) AwaitingPayment(ctx context.Context, l *Listing, cartID string) (int64, error) {
	if l.Available > 0 || l.ReservedNote != "" {
		return 0, nil
	}
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(qty),0) FROM shop_cart_items WHERE listing_id=? AND cart_id<>? AND expires_ms>?`, l.ID, cartID, s.ms()).Scan(&n)
	return n, err
}

// ---------- Email me when it's back ----------

func cleanEmail(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	a, err := mail.ParseAddress(v)
	if err != nil || a.Address != v || len(v) > 200 || !strings.Contains(v[strings.LastIndex(v, "@")+1:], ".") {
		return "", farm.Invalid("enter a valid email address")
	}
	return v, nil
}

// Wait asks for one email when a sold-out product is back. Asking twice is the same as asking once.
func (s *Service) Wait(ctx context.Context, sh Shop, listingID, email string) error {
	v, err := s.open()
	if err != nil {
		return err
	}
	if email, err = cleanEmail(email); err != nil {
		return err
	}
	find := v.Find(sh.FarmID, email)
	l, err := s.Listing(ctx, sh, listingID)
	if err != nil {
		return err
	}
	if !l.OnShow {
		return farm.ErrNotFound
	}
	if l.Available > 0 {
		return farm.Invalid("good news: it is in stock now")
	}
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		k, err := s.dataKey(ctx, tx, sh.FarmID, farmOwner(sh.FarmID), true)
		if err != nil {
			return err
		}
		id := farm.NewID()
		if err := sealAll(k, "shop_waitlist", id, "email", &email); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO shop_waitlist(id,listing_id,email,email_find,token,created_ms) VALUES (?,?,?,?,?,?)
			ON CONFLICT(listing_id,email_find) WHERE email_find<>'' DO UPDATE SET notified_ms=NULL, created_ms=excluded.created_ms WHERE notified_ms IS NOT NULL`, id, l.ID, email, find, newToken(), s.ms())
		return err
	})
}

// Unwait is the unsubscribe link.
func (s *Service) Unwait(ctx context.Context, token string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM shop_waitlist WHERE token=?`, token)
	return err
}

// tellWaiting queues the emails for everything waited for that is back in stock.
func (s *Service) tellWaiting(ctx context.Context, tx *sql.Tx, farmID string) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_waitlist w JOIN shop_listings l ON l.id=w.listing_id WHERE l.farm_id=? AND w.notified_ms IS NULL`, farmID).Scan(&n); err != nil || n == 0 {
		return err
	}
	list, err := s.listings(ctx, tx, farmID, `AND l.status='live' AND l.id IN (SELECT listing_id FROM shop_waitlist WHERE notified_ms IS NULL)`)
	if err != nil {
		return err
	}
	ks := s.keyring(tx)
	for _, l := range list {
		if l.Available <= 0 {
			continue
		}
		type who struct{ id, email, token, customer string }
		var all []who
		if err := each(ctx, tx, func(scan func(...any) error) error {
			var w who
			err := scan(&w.id, &w.email, &w.token, &w.customer)
			all = append(all, w)
			return err
		}, `SELECT w.id,w.email,w.token,COALESCE((SELECT c.id FROM shop_customers c WHERE c.farm_id=?2 AND c.email_find=w.email_find AND c.email_find<>''),'') FROM shop_waitlist w WHERE w.listing_id=?1 AND w.notified_ms IS NULL`, l.ID, farmID); err != nil {
			return err
		}
		for _, w := range all {
			k, err := ks.of(ctx, farmOwner(farmID))
			if err == nil {
				err = openAll(k, "shop_waitlist", w.id, "email", &w.email)
			}
			if err != nil {
				return err
			}
			body := l.Title + " is back in stock.\n\nSee it here: " + s.BaseURL + "/p/" + l.Slug +
				"\n\nIt isn't held for you, so it may sell again soon. Putting it in your cart keeps it for 20 minutes.\n\nStop these emails: " + s.BaseURL + "/unsubscribe?t=" + url.QueryEscape(w.token)
			if err := s.email(ctx, tx, farmID, w.customer, "", w.email, l.Title+" is back in stock", body, false); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE shop_waitlist SET notified_ms=? WHERE id=?`, s.ms(), w.id); err != nil {
				return err
			}
		}
	}
	return nil
}

// email puts a message in the outbox, encrypted, together with the change it tells of. customerID is empty for someone
// without an account.
func (s *Service) email(ctx context.Context, tx *sql.Tx, farmID, customerID, orderID, to, subject, body string, invoice bool) error {
	k, err := s.dataKey(ctx, tx, farmID, mailOwner(farmID, customerID), true)
	if err != nil {
		return err
	}
	id := farm.NewID()
	if err := sealAll(k, "shop_emails", id, "recipient", &to, "body", &body); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO shop_emails(id,farm_id,customer_id,order_id,recipient,subject,body,invoice,created_ms) VALUES (?,?,?,?,?,?,?,?,?)`,
		id, farmID, customerID, orderID, to, subject, body, invoice, s.ms())
	return err
}
