// Package farmsync keeps a full copy of the farm on each device (a laptop and its phones) and syncs
// the copies over the local network, the way the Money tracker's phone link does.
//
// Every record change is stamped by a trigger with its time and device (sync_rows). A sync sends the
// records changed since the other side last heard. When both sides changed one record, the newer value
// of each box is kept (sync_cols, merge.go), so two edits of different boxes both survive.
// Records are voided rather than deleted, so most syncs only add records. Two exceptions are handled
// on purpose: a flock's live count is worked out again from both sides' events, and two records given
// the same number on different devices (COW-26-0005) are told apart by giving the phone's a new number.
package farmsync

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// table describes a synced table.
type table struct {
	name string
	pk   []string
	farm string // column holding the farm id, "id" for farms, "" for users
}

// tables lists what syncs, parents first. Sessions, the audit log, sensor readings and the sync
// tables themselves stay on each device; number counters are merged separately.
var tables = []table{
	{"users", []string{"id"}, ""},
	{"farms", []string{"id"}, "id"},
	{"farm_members", []string{"farm_id", "user_id"}, "farm_id"},
	{"species_configs", []string{"farm_id", "species_id"}, "farm_id"},
	{"land", []string{"farm_id"}, "farm_id"},
	{"locations", []string{"id"}, "farm_id"},
	{"health_products", []string{"id"}, "farm_id"},
	{"stock_items", []string{"id"}, "farm_id"},
	{"animals", []string{"id"}, "farm_id"},
	{"batches", []string{"id"}, "farm_id"},
	{"batch_vaccines", []string{"batch_id", "vaccine_id"}, "farm_id"},
	{"animal_vaccines", []string{"animal_id", "vaccine_id"}, "farm_id"},
	{"events", []string{"id"}, "farm_id"},
	{"money_entries", []string{"id"}, "farm_id"},
	{"stock_moves", []string{"id"}, "farm_id"},
	{"water_logs", []string{"id"}, "farm_id"},
	{"devices", []string{"id"}, "farm_id"},
	{"plots", []string{"id"}, "farm_id"},
	{"plot_crops", []string{"id"}, "farm_id"},
	{"plot_logs", []string{"id"}, "farm_id"},
	{"advice", []string{"id"}, "farm_id"},
	{"houseplants", []string{"id"}, "farm_id"},
	{"houseplant_logs", []string{"id"}, "farm_id"},
	{"propagations", []string{"id"}, "farm_id"},
	{"plant_ids", []string{"id"}, "farm_id"},
	{"farm_vaccines", []string{"id"}, "farm_id"},
	{"disease_alerts", []string{"id"}, "farm_id"},
	{"disease_watch_runs", []string{"id"}, "farm_id"},
	{"farm_benefits", []string{"id"}, "farm_id"},
	{"photos", []string{"id"}, "farm_id"},
	{"hives", []string{"id"}, "farm_id"},
	{"hive_logs", []string{"id"}, "farm_id"},
	{"stores", []string{"id"}, "farm_id"},
	{"store_logs", []string{"id"}, "farm_id"},
	{"reminder_notes", []string{"id"}, "farm_id"},
	{"feed_offers", []string{"id"}, "farm_id"},
	{"feed_runs", []string{"id"}, "farm_id"},
	{"help_requests", []string{"id"}, "farm_id"},
	{"written_notes", []string{"id"}, "farm_id"},
	{"farm_plans", []string{"id"}, "farm_id"},
	{"workers", []string{"id"}, "farm_id"},
	{"work_days", []string{"id"}, "farm_id"},
	{"worker_payments", []string{"id"}, "farm_id"},
	{"orders", []string{"id"}, "farm_id"},
	{"order_payments", []string{"id"}, "farm_id"},
	{"market_prices", []string{"id"}, "farm_id"},
	{"market_runs", []string{"id"}, "farm_id"},
	{"crop_history", []string{"id"}, "farm_id"},
	{"crop_finds", []string{"id"}, "farm_id"},
	{"sync_notices", []string{"id"}, "farm_id"},
}

func tableByName(name string) (table, bool) {
	for _, t := range tables {
		if t.name == name {
			return t, true
		}
	}
	return table{}, false
}

// SchemaVersion is the newest migration both sides must have to sync.
const SchemaVersion = "033_sync_boxes.sql"

// Store is the sync state of one device's database.
type Store struct {
	DB   *sql.DB
	Node string // this device's id
	Now  func() time.Time

	cols map[string]map[string]bool // real column names per table, so incoming names can be trusted
}

// Open installs the change triggers (again, so they always match this version), records any
// records made before sync existed, and returns the device's sync state.
func Open(ctx context.Context, db *sql.DB) (*Store, error) {
	s := &Store{DB: db, Now: time.Now, cols: map[string]map[string]bool{}}
	err := db.QueryRowContext(ctx, `SELECT value FROM sync_meta WHERE key='node_id'`).Scan(&s.Node)
	if errors.Is(err, sql.ErrNoRows) {
		s.Node = randomHex(16)
		_, err = db.ExecContext(ctx, `INSERT INTO sync_meta(key,value) VALUES ('node_id',?)`, s.Node)
	}
	if err != nil {
		return nil, fmt.Errorf("sync: %w", err)
	}
	for _, t := range tables {
		cols, err := columns(ctx, db, t.name)
		if err != nil {
			return nil, err
		}
		s.cols[t.name] = cols
		for _, sql := range triggerSQL(t, cols) {
			if _, err := db.ExecContext(ctx, sql); err != nil {
				return nil, fmt.Errorf("sync trigger on %s: %w", t.name, err)
			}
		}
	}
	if err := s.backfill(ctx); err != nil {
		return nil, err
	}
	// A crash while applying could leave the marker row behind; it must never outlive a sync.
	_, err = db.ExecContext(ctx, `DELETE FROM sync_apply`)
	return s, err
}

func columns(ctx context.Context, db *sql.DB, tbl string) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT name FROM pragma_table_info(?)`, tbl)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("sync: table %s not found", tbl)
	}
	return out, rows.Err()
}

func pkExpr(t table, ref string) string {
	parts := make([]string, len(t.pk))
	for i, c := range t.pk {
		parts[i] = ref + "." + c
	}
	return "json_array(" + strings.Join(parts, ",") + ")"
}

func farmExpr(t table, ref string) string {
	if t.farm == "" {
		return "''"
	}
	return ref + "." + t.farm
}

const nowExpr = `strftime('%Y-%m-%dT%H:%M:%fZ','now')`

// triggerSQL makes the three triggers that stamp each change of a table in sync_rows.
func triggerSQL(t table, cols map[string]bool) []string {
	stamp := func(ref string, deleted int) string {
		pk := pkExpr(t, ref)
		// A local change is never older than the copy it replaces, even if this device's clock is behind.
		version := fmt.Sprintf(`COALESCE((SELECT version FROM sync_apply), MAX(%s, COALESCE((SELECT version FROM sync_rows WHERE tbl='%s' AND pk=%s),'')))`, nowExpr, t.name, pk)
		node := `COALESCE((SELECT node FROM sync_apply), (SELECT value FROM sync_meta WHERE key='node_id'))`
		return fmt.Sprintf(`INSERT INTO sync_rows(tbl,pk,farm,version,node,deleted,seq) VALUES ('%s', %s, %s, %s, %s, %d, (SELECT COALESCE(MAX(seq),0)+1 FROM sync_rows))
	ON CONFLICT(tbl,pk) DO UPDATE SET farm=excluded.farm, version=excluded.version, node=excluded.node, deleted=excluded.deleted, seq=excluded.seq;`,
			t.name, pk, farmExpr(t, ref), version, node, deleted)
	}
	n := t.name
	return []string{
		`DROP TRIGGER IF EXISTS sync_` + n + `_ins`,
		`DROP TRIGGER IF EXISTS sync_` + n + `_upd`,
		`DROP TRIGGER IF EXISTS sync_` + n + `_del`,
		`CREATE TRIGGER sync_` + n + `_ins AFTER INSERT ON ` + n + ` BEGIN ` + stamp("NEW", 0) + ` END`,
		`CREATE TRIGGER sync_` + n + `_upd AFTER UPDATE ON ` + n + ` BEGIN ` + stamp("NEW", 0) + boxSQL(t, cols) + ` END`,
		`CREATE TRIGGER sync_` + n + `_del AFTER DELETE ON ` + n + ` BEGIN ` + stamp("OLD", 1) + ` DELETE FROM sync_cols WHERE tbl='` + n + `' AND pk=` + pkExpr(t, "OLD") + `; END`,
	}
}

// backfill stamps records that existed before sync was installed, so they are sent too.
func (s *Store) backfill(ctx context.Context) error {
	for _, t := range tables {
		q := fmt.Sprintf(`INSERT INTO sync_rows(tbl,pk,farm,version,node,deleted,seq)
			SELECT '%s', %s, %s, %s, ?, 0, (SELECT COALESCE(MAX(seq),0) FROM sync_rows) + ROW_NUMBER() OVER ()
			FROM %s AS r WHERE NOT EXISTS (SELECT 1 FROM sync_rows WHERE tbl='%s' AND pk=%s)`,
			t.name, pkExpr(t, "r"), farmExpr(t, "r"), nowExpr, t.name, t.name, pkExpr(t, "r"))
		if _, err := s.DB.ExecContext(ctx, q, s.Node); err != nil {
			return fmt.Errorf("sync backfill %s: %w", t.name, err)
		}
	}
	return nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (s *Store) stamp() string { return s.Now().UTC().Format(time.RFC3339) }

// MaxSeq is the newest change number on this device.
func (s *Store) MaxSeq(ctx context.Context) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(seq),0) FROM sync_rows`).Scan(&n)
	return n, err
}
