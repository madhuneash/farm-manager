// Package shop is the farm's website shop: listings, live stock, 20-minute cart holds, customers, checkout,
// payments, invoices and the order agent. It uses the farm's own database, so what is logged in Farm Manager
// and what the website shows are the same numbers.
package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/vault"
)

// HoldFor is how long an item in a cart is kept for that customer.
const HoldFor = 20 * time.Minute

// Service is the shop.
type Service struct {
	DB    *sql.DB
	Farms *farm.Store
	Now   func() time.Time
	Log   *slog.Logger
	// BaseURL is the shop's public address, for links in emails, QR codes and sign-in.
	BaseURL string
	// Pay takes the money.
	Pay Provider
	// Mail sends email; nil keeps it in the outbox, where Farm Manager shows it.
	Mail Mailer
	// Google and Instagram sign customers in; nil when not set up.
	Google, Instagram *OAuth
	// Chat is the bare model behind the shop's assistant; nil answers by fixed rules. Never the farmer's own assistant.
	Chat *agent.Bare
	// ArchiveDir is where orders and emails go after keepFor; empty keeps them in the database.
	ArchiveDir string
	vault      atomic.Pointer[vault.Vault] // nil: locked
	keyFile    string
	archiveMu  sync.Mutex
	archived   map[string]int64 // when each farm was last looked through
	// Foods looks up what foods contain; nil uses only those that come with the app.
	Foods    FoodFinder
	foodWait atomic.Int64 // no look-ups before this moment
	talking  chan struct{}

	printMu sync.Mutex
	printed map[string]int64 // when each order's label last went to the printer
	// printer finds the connected printer and print sends it a page; tests put their own here.
	printer func(context.Context) (printer, error)
	print   func(ctx context.Context, printer, html, job string, small bool, toFile string) error
}

// New returns a shop on the farm's database with the test payment page and no email. It is locked until OpenVault or UseVault.
func New(farms *farm.Store) *Service {
	return &Service{DB: farms.DB, Farms: farms, Now: farms.Now, Log: slog.Default(), BaseURL: "http://127.0.0.1:8090", Pay: Sandbox{}, talking: make(chan struct{}, 1),
		printer: findPrinter, print: printPage, archived: map[string]int64{}}
}

func (s *Service) ms() int64 { return s.Now().UnixMilli() }

// Shop is the farm a shop belongs to.
type Shop struct {
	FarmID   string
	Name     string
	Country  string
	Currency string
	OwnerID  string // records the shop writes are the owner's
	Open     bool
	Settings Settings
}

// Settings are what the farmer sets for the shop.
type Settings struct {
	Tagline       string `json:"tagline"`
	About         string `json:"about"`
	Phone         string `json:"phone"`
	Email         string `json:"email"`
	Address       string `json:"address"`         // printed on invoices, so public
	TaxNumber     string `json:"tax_number"`      // GSTIN
	FoodLicence   string `json:"food_licence"`    // FSSAI
	DogBreederReg string `json:"dog_breeder_reg"` // needed before puppies can be listed
	LiveFish      string `json:"live_fish_policy"`
	LiveAnimals   string `json:"live_animal_policy"`
	Refunds       string `json:"refund_policy"`
	PackHours     int    `json:"pack_hours"`     // a paid order should be packed within
	DispatchHours int    `json:"dispatch_hours"` // a packed order should leave within
	Subscriptions bool   `json:"subscriptions"`  // for later
	ChatOff       bool   `json:"chat_off"`       // no assistant on the website
}

func (st *Settings) defaults() {
	def := func(p *string, v string) {
		if strings.TrimSpace(*p) == "" {
			*p = v
		}
	}
	def(&st.LiveFish, "Fish travel in oxygen-filled bags. If any arrive dead, send a photo of the unopened bag within 2 hours of delivery and we will replace or refund them.")
	def(&st.LiveAnimals, "Animals are handed over at the farm after a health check. Please bring a suitable, ventilated carrier or vehicle with water.")
	def(&st.Refunds, "Tell us within 24 hours if something is wrong with your order and we will put it right or refund it.")
	if st.PackHours <= 0 {
		st.PackHours = 24
	}
	if st.DispatchHours <= 0 {
		st.DispatchHours = 24
	}
}

// Load returns a farm's shop. It exists, closed, before anything is set.
func (s *Service) Load(ctx context.Context, farmID string) (Shop, error) {
	return s.load(ctx, `SELECT f.id,f.name,f.country,f.currency,COALESCE(st.open,0),COALESCE(st.name,''),COALESCE(st.data,'{}'),
		COALESCE((SELECT user_id FROM farm_members WHERE farm_id=f.id AND role='owner' ORDER BY user_id LIMIT 1),'')
		FROM farms f LEFT JOIN shop_settings st ON st.farm_id=f.id WHERE f.id=?`, farmID)
}

// Current is the shop the website shows: the open one.
func (s *Service) Current(ctx context.Context) (Shop, error) {
	return s.load(ctx, `SELECT f.id,f.name,f.country,f.currency,st.open,st.name,st.data,
		COALESCE((SELECT user_id FROM farm_members WHERE farm_id=f.id AND role='owner' ORDER BY user_id LIMIT 1),'')
		FROM shop_settings st JOIN farms f ON f.id=st.farm_id WHERE st.open=1 ORDER BY f.created_at LIMIT 1`)
}

func (s *Service) load(ctx context.Context, q string, args ...any) (Shop, error) {
	var sh Shop
	var name, data string
	err := s.DB.QueryRowContext(ctx, q, args...).Scan(&sh.FarmID, &sh.Name, &sh.Country, &sh.Currency, &sh.Open, &name, &data, &sh.OwnerID)
	if errors.Is(err, sql.ErrNoRows) {
		return sh, farm.ErrNotFound
	}
	if err != nil {
		return sh, err
	}
	if name != "" {
		sh.Name = name
	}
	if err := json.Unmarshal([]byte(data), &sh.Settings); err != nil {
		return sh, err
	}
	sh.Settings.defaults()
	return sh, nil
}

// SaveSettings stores the shop's name, whether it is open, and its settings.
func (s *Service) SaveSettings(ctx context.Context, farmID, userID, name string, open bool, st Settings) (Shop, error) {
	if len([]rune(name)) > 80 {
		return Shop{}, farm.Invalid("the shop's name is too long")
	}
	for _, v := range []string{st.Tagline, st.About, st.Address, st.LiveFish, st.LiveAnimals, st.Refunds} {
		if len([]rune(v)) > 2000 {
			return Shop{}, farm.Invalid("keep each text under 2000 characters")
		}
	}
	if st.PackHours < 0 || st.PackHours > 720 || st.DispatchHours < 0 || st.DispatchHours > 720 {
		return Shop{}, farm.Invalid("hours must be from 1 to 720")
	}
	if st.Email != "" {
		if _, err := cleanEmail(st.Email); err != nil {
			return Shop{}, err
		}
	}
	if _, err := farm.CleanPhone(st.Phone); err != nil {
		return Shop{}, err
	}
	data, err := json.Marshal(st)
	if err != nil {
		return Shop{}, err
	}
	err = s.tx(ctx, farmID, func(tx *sql.Tx) error {
		if open {
			var other string
			err := tx.QueryRowContext(ctx, `SELECT f.name FROM shop_settings s JOIN farms f ON f.id=s.farm_id WHERE s.open=1 AND s.farm_id<>?`, farmID).Scan(&other)
			if err == nil {
				return farm.Invalid("the website already shows the shop of %s: close that one first", other)
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_settings SET name=?, open=?, data=? WHERE farm_id=?`, strings.TrimSpace(name), open, string(data), farmID); err != nil {
			return err
		}
		what := "shop closed"
		if open {
			what = "shop open"
		}
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.settings", "shop", farmID, what)
	})
	if err != nil {
		return Shop{}, err
	}
	return s.Load(ctx, farmID)
}

// tx runs fn as the only one changing the farm's stock. The first statement is a write, so even a second
// program on the same database has to wait here instead of reading a count that is about to change.
func (s *Service) tx(ctx context.Context, farmID string, fn func(tx *sql.Tx) error) error {
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_settings(farm_id) VALUES (?) ON CONFLICT(farm_id) DO UPDATE SET lock_no=lock_no+1`, farmID); err != nil {
			return err
		}
		return fn(tx)
	})
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// each runs a query and hands over every row. The rows are closed before it returns, so the caller can query again.
func each(ctx context.Context, q queryer, fn func(scan func(...any) error) error, query string, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}

func clip(v string, n int) string {
	r := []rune(strings.TrimSpace(v))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

func round(f float64) int64 { return int64(math.Round(f)) }

func addDays(day string, n int) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, n).Format("2006-01-02")
}
