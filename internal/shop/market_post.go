package shop

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/markets"
)

// Posting to online markets with the farmer's own accounts. Keys and tokens are encrypted like customers' details and
// are never shown again. Nothing is posted unless the farmer pressed Post; by itself the farm only ever lowers how
// many can be bought elsewhere.

const accountTable = "shop_market_accounts"

// Posting markets: the ones with an official way in for a single seller.
var Posting = []string{"amazon", "instagram"}

// MarketAccount is a connected account, without its keys.
type MarketAccount struct {
	Market  string `json:"market"`
	Name    string `json:"name"`
	Expires int64  `json:"expires_ms,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Remote is how a post stands at the market itself.
type Remote struct {
	State  string     `json:"state,omitempty"` // "" | checked | sending | live | failed
	Note   string     `json:"note,omitempty"`
	ID     string     `json:"-"`
	Draft  string     `json:"-"`
	Offer  int64      `json:"offer,omitempty"`
	Seen   int64      `json:"-"`
	Amazon AmazonPlan `json:"amazon"`
}

// AmazonPlan is what was worked out with Amazon about a product.
type AmazonPlan struct {
	Found  *markets.Found    `json:"found,omitempty"` // its barcode is on Amazon already
	Same   string            `json:"same,omitempty"`  // the farmer's answer: yes | no
	Type   string            `json:"type,omitempty"`
	Types  []markets.Type    `json:"types,omitempty"`
	Needs  []markets.Need    `json:"needs,omitempty"`
	Hard   []string          `json:"hard,omitempty"` // only Seller Central can ask for these
	More   map[string]string `json:"more,omitempty"`
	Issues []string          `json:"issues,omitempty"`
	Mark   string            `json:"mark,omitempty"` // of what was checked
}

// MarketAccounts lists what is connected.
func (s *Service) MarketAccounts(ctx context.Context, farmID string) ([]MarketAccount, error) {
	out := []MarketAccount{}
	return out, each(ctx, s.DB, func(scan func(...any) error) error {
		var a MarketAccount
		if err := scan(&a.Market, &a.Name, &a.Expires, &a.Error); err != nil {
			return err
		}
		out = append(out, a)
		return nil
	}, `SELECT market,name,expires_ms,error FROM shop_market_accounts WHERE farm_id=? ORDER BY market`, farmID)
}

// SaveMarketAccount keeps an account that has just been tried. userID is "" when the farm renews it by itself.
func (s *Service) SaveMarketAccount(ctx context.Context, farmID, userID, market, name string, keys map[string]string, expires int64) error {
	raw, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		k, err := s.dataKey(ctx, tx, farmID, farmOwner(farmID), true)
		if err != nil {
			return err
		}
		secret := string(raw)
		if err := sealAll(k, accountTable, farmID+"/"+market, "secret", &secret); err != nil {
			return err
		}
		now := s.Now().UnixMilli()
		if userID == "" { // never brings back an account the farmer has just removed
			_, err := tx.ExecContext(ctx, `UPDATE shop_market_accounts SET secret=?,saved_ms=?,expires_ms=?,error='' WHERE farm_id=? AND market=?`, secret, now, expires, farmID, market)
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_market_accounts(farm_id,market,name,secret,saved_ms,expires_ms) VALUES (?,?,?,?,?,?)
			ON CONFLICT DO UPDATE SET name=excluded.name,secret=excluded.secret,saved_ms=excluded.saved_ms,expires_ms=excluded.expires_ms,error=''`, farmID, market, name, secret, now, expires); err != nil {
			return err
		}
		m, _ := markets.Get(market)
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.market.connect", "shop", farmID, "Connected "+m.Name+": "+name)
	})
}

// RemoveMarketAccount forgets an account's keys. What is posted stays posted.
func (s *Service) RemoveMarketAccount(ctx context.Context, farmID, userID, market string) error {
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_market_accounts WHERE farm_id=? AND market=?`, farmID, market); err != nil {
			return err
		}
		m, _ := markets.Get(market)
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.market.disconnect", "shop", farmID, "Removed the connection to "+m.Name)
	})
}

// MarketKeys opens an account's keys for one use.
func (s *Service) MarketKeys(ctx context.Context, farmID, market string) (keys map[string]string, err error) {
	err = s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		var secret string
		if err := tx.QueryRowContext(ctx, `SELECT secret FROM shop_market_accounts WHERE farm_id=? AND market=?`, farmID, market).Scan(&secret); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				m, _ := markets.Get(market)
				return farm.Invalid("connect your %s account first", m.Name)
			}
			return err
		}
		k, err := s.dataKey(ctx, tx, farmID, farmOwner(farmID), false)
		if err != nil {
			return err
		}
		if err := openAll(k, accountTable, farmID+"/"+market, "secret", &secret); err != nil {
			return err
		}
		return json.Unmarshal([]byte(secret), &keys)
	})
	return keys, err
}

// MarketTrouble notes that an account has stopped working, or with "" that it works.
func (s *Service) MarketTrouble(ctx context.Context, farmID, market, say string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE shop_market_accounts SET error=? WHERE farm_id=? AND market=?`, clip(say, 300), farmID, market)
	return err
}

// Renewal is an account whose connection ends soon.
type Renewal struct{ FarmID, Market string }

// ToRenew lists Instagram connections with less than three weeks left, each tried once a day.
func (s *Service) ToRenew(ctx context.Context) ([]Renewal, error) {
	now := s.Now()
	out := []Renewal{}
	return out, each(ctx, s.DB, func(scan func(...any) error) error {
		var r Renewal
		if err := scan(&r.FarmID, &r.Market); err != nil {
			return err
		}
		out = append(out, r)
		return nil
	}, `SELECT farm_id,market FROM shop_market_accounts WHERE market='instagram' AND error='' AND expires_ms>? AND expires_ms<? AND saved_ms<?`, now.UnixMilli(), now.Add(21*24*time.Hour).UnixMilli(), now.Add(-25*time.Hour).UnixMilli())
}

// ------------------------------------------------ photos for markets

// PhotoDoor is the public address markets fetch photos through, or "".
func (s *Service) PhotoDoor(ctx context.Context, farmID string) (string, error) {
	var base string
	err := s.DB.QueryRowContext(ctx, `SELECT base FROM shop_photo_door WHERE farm_id=?`, farmID).Scan(&base)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return base, err
}

// SavePhotoDoor keeps that address; "" forgets it.
func (s *Service) SavePhotoDoor(ctx context.Context, farmID, userID, base string) error {
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		q, args, say := `DELETE FROM shop_photo_door WHERE farm_id=?`, []any{farmID}, "Removed the public photo address"
		if base != "" {
			q, args, say = `INSERT INTO shop_photo_door(farm_id,base) VALUES (?,?) ON CONFLICT DO UPDATE SET base=excluded.base`, []any{farmID, base}, "Set the public photo address"
		}
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return err
		}
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.photo_door", "shop", farmID, say)
	})
}

// PhotoLink makes an address for one of the farm's product photos that works for a while and can't be guessed.
func (s *Service) PhotoLink(ctx context.Context, farmID, base, photoID string, lasts time.Duration) (string, error) {
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token, now := hex.EncodeToString(raw), s.Now()
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM shop_photo_links WHERE until_ms<?`, now.UnixMilli()); err != nil {
		return "", err
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO shop_photo_links(token,photo_id,until_ms) SELECT ?,p.id,? FROM shop_photos p JOIN shop_listings l ON l.id=p.listing_id WHERE p.id=? AND l.farm_id=?`, token, now.Add(lasts).UnixMilli(), photoID, farmID)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return "", farm.ErrNotFound
	}
	return strings.TrimRight(base, "/") + "/p/" + token + ".jpg", nil
}

// LinkedPhoto is the photo behind such an address.
func (s *Service) LinkedPhoto(ctx context.Context, token string) ([]byte, error) {
	var raw []byte
	err := s.DB.QueryRowContext(ctx, `SELECT p.data FROM shop_photo_links k JOIN shop_photos p ON p.id=k.photo_id WHERE k.token=? AND k.until_ms>?`, token, s.Now().UnixMilli()).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		err = farm.ErrNotFound
	}
	return raw, err
}

// ------------------------------------------------ posts

// PostOf finds a product and what is prepared for a market.
func (s *Service) PostOf(ctx context.Context, sh Shop, listing, market string) (MarketProduct, MarketPost, error) {
	_, p, err := s.marketProduct(ctx, sh, listing, market)
	if err != nil {
		return p, MarketPost{}, err
	}
	for _, x := range p.Posts {
		if x.Market == market {
			return p, x, nil
		}
	}
	return p, MarketPost{}, farm.ErrNotFound
}

// StartSend marks a post as being sent, once: a second press while it is under way changes nothing.
func (s *Service) StartSend(ctx context.Context, farmID, listing, market string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE shop_market_posts SET remote_state='sending',remote_note='',remote_ms=? WHERE farm_id=? AND listing_id=? AND market=? AND remote_state<>'sending' AND status<>'posted'`, s.Now().UnixMilli(), farmID, listing, market)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return farm.Invalid("it is posted already, or being posted now")
	}
	return nil
}

// SetRemote saves how a post stands at the market.
func (s *Service) SetRemote(ctx context.Context, farmID, listing, market string, r Remote) error {
	info, err := json.Marshal(r.Amazon)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE shop_market_posts SET remote_state=?,remote_note=?,remote_id=?,remote_draft=?,remote_qty=?,remote_info=?,remote_ms=? WHERE farm_id=? AND listing_id=? AND market=?`,
		r.State, clip(r.Note, 600), r.ID, r.Draft, r.Offer, string(info), s.Now().UnixMilli(), farmID, listing, market)
	return err
}

// Posted marks a post as shown at the market.
func (s *Service) Posted(ctx context.Context, farmID, userID, listing, market, name, link string, r Remote) error {
	r.State = "live"
	if err := s.SetRemote(ctx, farmID, listing, market, r); err != nil {
		return err
	}
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		now := s.Now().UnixMilli()
		if _, err := tx.ExecContext(ctx, `UPDATE shop_market_posts SET status='posted',url=CASE WHEN ?<>'' THEN ? ELSE url END,posted_ms=?,updated_ms=? WHERE farm_id=? AND listing_id=? AND market=?`, link, link, now, now, farmID, listing, market); err != nil {
			return err
		}
		m, _ := markets.Get(market)
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.market.posted", "listing", listing, name+", "+m.Name)
	})
}

// SetPostLink fills in a post's own page once the market tells it.
func (s *Service) SetPostLink(ctx context.Context, farmID, listing, market, link string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE shop_market_posts SET url=? WHERE farm_id=? AND listing_id=? AND market=? AND url=''`, link, farmID, listing, market)
	return err
}

// RestartPosts says that posts under way when the program closed may or may not have gone out.
func (s *Service) RestartPosts(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE shop_market_posts SET remote_state='failed',remote_note='Farm Manager closed while this was being posted. Press Post again: it looks first whether the post is there.' WHERE remote_state='sending'`)
	return err
}

// Offered is a product on sale at Amazon through the farm's own account.
type Offered struct {
	FarmID, Listing string
	Most            int64 // how many the farm can still sell
	Remote          Remote
}

// AmazonOffers lists what is on sale there, with how many the farm really has.
func (s *Service) AmazonOffers(ctx context.Context) ([]Offered, error) {
	var ids []string
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		ids = append(ids, id)
		return err
	}, `SELECT DISTINCT p.farm_id FROM shop_market_posts p JOIN shop_market_accounts a ON a.farm_id=p.farm_id AND a.market='amazon' WHERE p.market='amazon' AND p.remote_state='live'`); err != nil {
		return nil, err
	}
	var out []Offered
	for _, id := range ids {
		sh, err := s.Load(ctx, id)
		if err != nil {
			return nil, err
		}
		list, err := s.MarketProducts(ctx, sh)
		if err != nil {
			return nil, err
		}
		most := map[string]int64{} // one that has left the shop has none
		for _, p := range list {
			if p.TakeDown == "" {
				most[p.ListingID] = p.Available
			}
		}
		posts, err := s.marketPosts(ctx, id)
		if err != nil {
			return nil, err
		}
		for listing, ps := range posts {
			for _, p := range ps {
				if p.Market == "amazon" && p.Remote.State == "live" {
					out = append(out, Offered{id, listing, most[listing], p.Remote})
				}
			}
		}
	}
	return out, nil
}

// SKU is the farm's own code for a listing at Amazon.
func SKU(listing string) string {
	if len(listing) > 32 {
		listing = listing[:32]
	}
	return "FM-" + listing
}

// Rupees reads a price such as "450" or "1,250.50" and writes it the way Amazon wants it.
func Rupees(v string) (string, error) {
	v = strings.ReplaceAll(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "₹")), ",", "")
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || n < 1 || n > 10_000_000 {
		return "", farm.Invalid("enter the price in rupees, such as 450")
	}
	return strconv.FormatFloat(n, 'f', 2, 64), nil
}

// OfferOf reads how many to offer: never more than the farm has.
func OfferOf(v string, have int64) (int64, error) {
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil || n < 1 {
		return 0, farm.Invalid("enter how many to offer on Amazon")
	}
	if n > have {
		return 0, farm.Invalid("you can offer %d at most: that is what your shop has", have)
	}
	return n, nil
}

// Mark tells whether anything changed since Amazon looked a product over.
func Mark(p MarketProduct, x MarketPost) string {
	photo := ""
	if len(p.Photos) > 0 {
		photo = p.Photos[0].ID
	}
	a := x.Remote.Amazon
	asin := ""
	if a.Found != nil && a.Same == "yes" {
		asin = a.Found.ASIN
	}
	raw, _ := json.Marshal([]any{x.Title, x.Body, x.Details, photo, asin, a.Same, a.Type, a.More})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// PublicAddress checks that markets could reach an address. local lets tests use this computer.
func PublicAddress(v string, local bool) (string, error) {
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	u, err := url.Parse(v)
	if err == nil && local && u.Scheme == "http" && u.Hostname() == "127.0.0.1" {
		return v, nil
	}
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(v) > 300 || !strings.Contains(u.Hostname(), ".") || slices.ContainsFunc([]string{".local", ".internal", ".lan", ".home"}, func(x string) bool { return strings.HasSuffix(strings.ToLower(u.Hostname()), x) }) || strings.Trim(u.Hostname(), "0123456789.") == "" || strings.Contains(u.Hostname(), ":") {
		return "", farm.Invalid("enter a public address that starts with https://")
	}
	return v, nil
}
