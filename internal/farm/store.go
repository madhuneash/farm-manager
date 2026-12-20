// Package farm holds the farm domain: animals, batches, events, breeding, money, stock and reminders.
package farm

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/weather"
)

// Store is the data access layer for everything inside a farm.
type Store struct {
	DB *sql.DB
	// Now is the clock; tests replace it.
	Now func() time.Time
	// Weather gives local weather for crop advice; nil turns it off.
	Weather *weather.Client
}

// New returns a Store using the real clock.
func New(db *sql.DB) *Store { return &Store{DB: db, Now: time.Now} }

// Errors the API maps to HTTP status codes.
var (
	ErrNotFound  = errors.New("not found")
	ErrInvalid   = errors.New("invalid input")
	ErrConflict  = errors.New("conflict")
	ErrForbidden = errors.New("forbidden")
)

// Invalid wraps ErrInvalid with a message for the user.
func Invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

type queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// NewID returns a random 128-bit id as hex.
func NewID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

const dateLayout = "2006-01-02"

func (s *Store) today() string { return s.Now().Format(dateLayout) }

// Today is the farm's date, YYYY-MM-DD.
func (s *Store) Today() string { return s.today() }
func (s *Store) stamp() string { return s.Now().UTC().Format(time.RFC3339) }

// ParseDate checks a YYYY-MM-DD date.
func ParseDate(v string) (time.Time, error) {
	t, err := time.Parse(dateLayout, v)
	if err != nil {
		return time.Time{}, Invalid("date must be YYYY-MM-DD, got %q", v)
	}
	return t, nil
}

func addDays(date string, days int) string {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, days).Format(dateLayout)
}

func daysBetween(from, to string) int {
	a, err1 := time.Parse(dateLayout, from)
	b, err2 := time.Parse(dateLayout, to)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(b.Sub(a).Hours() / 24)
}

// withTx runs fn in a transaction.
func (s *Store) withTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Audit records who changed what.
func (s *Store) Audit(ctx context.Context, q queryer, farmID, userID, action, entity, entityID, detail string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO audit_log(farm_id,user_id,action,entity,entity_id,detail,at) VALUES (?,?,?,?,?,?,?)`,
		farmID, userID, action, entity, entityID, detail, s.stamp())
	return err
}

// ---------- Species configuration ----------

// SpeciesConfig is a catalog species as one farm keeps it.
type SpeciesConfig struct {
	catalog.Species
	Enabled   bool           `json:"enabled"`
	Overrides map[string]any `json:"overrides"`
}

// SpeciesFor returns a farm's view of a species (catalog values plus overrides), whether or not it is enabled.
func (s *Store) SpeciesFor(ctx context.Context, q queryer, farmID, speciesID string) (SpeciesConfig, error) {
	base, ok := catalog.Get(speciesID)
	if !ok {
		return SpeciesConfig{}, Invalid("unknown species %q", speciesID)
	}
	cfg := SpeciesConfig{Species: base, Overrides: map[string]any{}}
	var mode, overrides string
	var enabled int
	err := q.QueryRowContext(ctx, `SELECT mode, enabled, overrides FROM species_configs WHERE farm_id=? AND species_id=?`,
		farmID, speciesID).Scan(&mode, &enabled, &overrides)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	_ = json.Unmarshal([]byte(overrides), &cfg.Overrides)
	cfg.Species = catalog.WithOverrides(base, cfg.Overrides)
	cfg.Mode = mode
	cfg.Enabled = enabled == 1
	return cfg, nil
}

// ListSpecies returns the whole catalog with this farm's settings.
func (s *Store) ListSpecies(ctx context.Context, farmID string) ([]SpeciesConfig, error) {
	var out []SpeciesConfig
	for _, sp := range catalog.All() {
		cfg, err := s.SpeciesFor(ctx, s.DB, farmID, sp.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, nil
}

// SetSpecies enables/disables a species, sets its tracking mode and overrides.
func (s *Store) SetSpecies(ctx context.Context, farmID, userID, speciesID string, enabled bool, mode string, overrides map[string]any) error {
	base, ok := catalog.Get(speciesID)
	if !ok {
		return Invalid("unknown species %q", speciesID)
	}
	if mode == "" {
		mode = base.Mode
	}
	if mode != "individual" && mode != "batch" {
		return Invalid("mode must be individual or batch")
	}
	if overrides == nil {
		overrides = map[string]any{}
	}
	ob, _ := json.Marshal(overrides)
	en := 0
	if enabled {
		en = 1
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO species_configs(farm_id,species_id,mode,enabled,overrides) VALUES (?,?,?,?,?)
		ON CONFLICT(farm_id,species_id) DO UPDATE SET mode=excluded.mode, enabled=excluded.enabled, overrides=excluded.overrides`,
		farmID, speciesID, mode, en, string(ob))
	if err != nil {
		return err
	}
	return s.Audit(ctx, s.DB, farmID, userID, "species.set", "species", speciesID, fmt.Sprintf("enabled=%v mode=%s", enabled, mode))
}

// ---------- Numbering ----------

// nextNumber reserves the next number of a sequence for a farm and year.
func nextNumber(ctx context.Context, q queryer, farmID, key string, year int) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `INSERT INTO sequences(farm_id,seq_key,year,next) VALUES (?,?,?,2)
		ON CONFLICT(farm_id,seq_key,year) DO UPDATE SET next = next + 1
		RETURNING next - 1`, farmID, key, year).Scan(&n)
	return n, err
}

// AnimalTag formats an individual ID: COW-26-0012.
func AnimalTag(code string, year, n int) string {
	return fmt.Sprintf("%s-%02d-%04d", code, year%100, n)
}

// BatchTag formats a batch ID: CHK-26-B004.
func BatchTag(code string, year, n int) string {
	return fmt.Sprintf("%s-%02d-B%03d", code, year%100, n)
}

// LocationKinds maps a location kind to its code prefix.
var LocationKinds = map[string]string{
	"shed": "SHD", "pen": "PEN", "pond": "PND", "tank": "TNK", "cage": "CAG",
	"incubator": "INC", "field": "FLD", "store": "STR",
}

// LocationCode formats a location ID: PND-02.
func LocationCode(prefix string, n int) string { return fmt.Sprintf("%s-%02d", prefix, n) }

func yearOf(date string) int {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return time.Now().Year()
	}
	return t.Year()
}

// ---------- Locations ----------

// Location is a shed, pen, pond, tank, cage, incubator or field.
type Location struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Capacity *int   `json:"capacity"`
	Notes    string `json:"notes"`
	Count    int    `json:"count"` // animals + batch heads currently there
}

// CreateLocation adds a location with the next code for its kind.
func (s *Store) CreateLocation(ctx context.Context, farmID, userID string, l Location) (Location, error) {
	prefix, ok := LocationKinds[l.Kind]
	if !ok {
		return l, Invalid("unknown location kind %q", l.Kind)
	}
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		_, code, err := freeNumber(ctx, tx, farmID, "LOC-"+prefix, 0, "locations", "code", func(n int) string { return LocationCode(prefix, n) })
		if err != nil {
			return err
		}
		l.ID, l.Code = NewID(), code
		if strings.TrimSpace(l.Name) == "" {
			l.Name = l.Code
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO locations(id,farm_id,code,kind,name,capacity,notes,created_at) VALUES (?,?,?,?,?,?,?,?)`,
			l.ID, farmID, l.Code, l.Kind, l.Name, l.Capacity, l.Notes, s.stamp()); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "location.create", "location", l.ID, l.Code)
	})
	return l, err
}

// ListLocations returns all locations with current head counts.
func (s *Store) ListLocations(ctx context.Context, farmID string) ([]Location, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT l.id, l.code, l.kind, l.name, l.capacity, l.notes,
		(SELECT COUNT(*) FROM animals a WHERE a.location_id=l.id AND a.status IN (`+activeStatusesSQL+`)) +
		(SELECT COALESCE(SUM(b.live_count),0) FROM batches b WHERE b.location_id=l.id AND b.status='active' AND b.stage<>'incubating')
		FROM locations l WHERE l.farm_id=? ORDER BY l.code`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Location{}
	for rows.Next() {
		var l Location
		if err := rows.Scan(&l.ID, &l.Code, &l.Kind, &l.Name, &l.Capacity, &l.Notes, &l.Count); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Store) locationBelongs(ctx context.Context, q queryer, farmID string, id *string) error {
	if id == nil || *id == "" {
		return nil
	}
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM locations WHERE id=? AND farm_id=?`, *id, farmID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return Invalid("location not found on this farm")
	}
	return nil
}
