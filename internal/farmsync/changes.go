package farmsync

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// Row is one record change as it travels between devices.
type Row struct {
	Table   string         `json:"t"`
	PK      []any          `json:"k"`
	Farm    string         `json:"f,omitempty"`
	Version string         `json:"v"`
	Node    string         `json:"n"`
	Deleted bool           `json:"d,omitempty"`
	Data    map[string]any `json:"r,omitempty"` // every column; absent when deleted
	Boxes   map[string]Box `json:"b,omitempty"` // when each box last changed, for those changed since the record was made
}

// Sequence is a number counter (COW, 2026 → 7), merged by keeping the higher.
type Sequence struct {
	Farm string `json:"f"`
	Key  string `json:"k"`
	Year int    `json:"y"`
	Next int    `json:"n"`
}

// Scope limits what is exported: nil means everything (a phone sends all it has).
type Scope struct {
	Farms map[string]bool
	User  string // users other than this one are sent without a password hash
	// SkipNode leaves out changes that came from the device asking, which already has them.
	SkipNode string
}

func (sc *Scope) allows(farmID string) bool { return sc == nil || sc.Farms == nil || sc.Farms[farmID] }

// PageBytes bounds one page of changes, so a page full of photos stays well under the 64 MB a sync reads.
const PageBytes = 16 << 20

// Export returns up to limit changes made after seq (fewer once they pass PageBytes), the seq reached, and
// whether more are waiting.
func (s *Store) Export(ctx context.Context, since int64, limit int, sc *Scope) ([]Row, int64, bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT tbl, pk, farm, version, node, deleted, seq FROM sync_rows WHERE seq > ? ORDER BY seq LIMIT ?`, since, limit+1)
	if err != nil {
		return nil, since, false, err
	}
	type entry struct {
		Row
		pkText string
		seq    int64
	}
	var entries []entry
	for rows.Next() {
		var e entry
		var del int
		if err := rows.Scan(&e.Table, &e.pkText, &e.Farm, &e.Version, &e.Node, &del, &e.seq); err != nil {
			rows.Close()
			return nil, since, false, err
		}
		e.Deleted = del == 1
		entries = append(entries, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, since, false, err
	}
	more := len(entries) > limit
	if more {
		entries = entries[:limit]
	}
	upto := since
	var out []Row
	size := 0
	for _, e := range entries {
		if size > PageBytes {
			more = true
			break
		}
		upto = e.seq
		t, ok := tableByName(e.Table)
		if !ok {
			continue
		}
		if sc != nil && sc.SkipNode != "" && e.Node == sc.SkipNode {
			continue
		}
		if err := json.Unmarshal([]byte(e.pkText), &e.PK); err != nil {
			return nil, since, false, fmt.Errorf("sync: bad key %s %s", e.Table, e.pkText)
		}
		if !e.Deleted {
			data, err := load(ctx, s.DB, t, e.PK)
			if err == sql.ErrNoRows {
				continue // changed and then removed again; the removal has its own entry
			}
			if err != nil {
				return nil, since, false, err
			}
			e.Data = data
			known, err := boxes(ctx, s.DB, t.name, e.pkText)
			if err != nil {
				return nil, since, false, err
			}
			if len(known) > 0 {
				e.Boxes = make(map[string]Box, len(known))
				for c, b := range known {
					e.Boxes[c] = b.Box
				}
			}
			for _, v := range data {
				if str, ok := v.(string); ok {
					size += len(str)
				}
			}
		}
		if sc != nil && sc.Farms != nil {
			if t.name == "users" {
				if !e.Deleted && !s.userInScope(ctx, e.PK, sc) {
					continue
				}
				if e.Data != nil && fmt.Sprint(e.PK[0]) != sc.User {
					e.Data["password_hash"] = "!" // another member's sign-in stays on the laptop
				}
			} else if !sc.allows(e.Farm) {
				continue
			}
		}
		out = append(out, e.Row)
	}
	return out, upto, more, nil
}

func (s *Store) userInScope(ctx context.Context, pk []any, sc *Scope) bool {
	id := fmt.Sprint(pk[0])
	if id == sc.User {
		return true
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT farm_id FROM farm_members WHERE user_id=?`, id)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var f string
		if rows.Scan(&f) == nil && sc.Farms[f] {
			return true
		}
	}
	return false
}

func where(t table) string {
	parts := make([]string, len(t.pk))
	for i, c := range t.pk {
		parts[i] = c + "=?"
	}
	return strings.Join(parts, " AND ")
}

func load(ctx context.Context, q rowQuerier, t table, pk []any) (map[string]any, error) {
	rows, err := q.QueryContext(ctx, `SELECT * FROM `+t.name+` WHERE `+where(t), pk...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, sql.ErrNoRows
	}
	vals := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, err
	}
	out := make(map[string]any, len(cols))
	for i, c := range cols {
		if b, ok := vals[i].([]byte); ok {
			vals[i] = string(b)
		}
		out[c] = vals[i]
	}
	return out, nil
}

// Sequences returns this device's number counters, for every farm in scope.
func (s *Store) Sequences(ctx context.Context, sc *Scope) ([]Sequence, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT farm_id, seq_key, year, next FROM sequences`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Sequence
	for rows.Next() {
		var q Sequence
		if err := rows.Scan(&q.Farm, &q.Key, &q.Year, &q.Next); err != nil {
			return nil, err
		}
		if sc.allows(q.Farm) {
			out = append(out, q)
		}
	}
	return out, rows.Err()
}

// Role says how a device settles two records with the same number.
type Role int

const (
	// AsHub is the laptop: it gives the incoming record a new number and sends it back.
	AsHub Role = iota
	// AsSpoke is a phone: it sets its own clashing record aside, because the laptop's renumbered copy
	// of it is on its way in the same sync.
	AsSpoke
)

// Result counts what an apply did.
type Result struct {
	Applied  int      `json:"applied"`
	Skipped  int      `json:"skipped"` // older than the copy already here
	Refused  int      `json:"refused"` // outside what the sending device may change
	Renumber []string `json:"renumbered,omitempty"`
}

// Accept decides whether a record from the other device may be written (the laptop's check of a phone).
type Accept func(r Row) bool

// Apply writes other devices' changes in one transaction, keeping the newer value of each box. heard is
// the last change of this device the sender had already received, or -1 when that isn't known.
func (s *Store) Apply(ctx context.Context, rows []Row, seqs []Sequence, role Role, accept Accept, heard int64) (Result, error) {
	var res Result
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	// Records arrive in the order they changed, not parents first; foreign keys are checked at commit.
	if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return res, err
	}
	recount := map[[2]string]bool{}
	for _, r := range rows {
		t, ok := tableByName(r.Table)
		if !ok || len(r.PK) != len(t.pk) || r.Version == "" || r.Node == "" {
			res.Refused++
			continue
		}
		if accept != nil && !accept(r) {
			res.Refused++
			continue
		}
		pkText, err := pkJSON(r.PK)
		if err != nil {
			res.Refused++
			continue
		}
		var lv, ln string
		err = tx.QueryRowContext(ctx, `SELECT version, node FROM sync_rows WHERE tbl=? AND pk=?`, t.name, pkText).Scan(&lv, &ln)
		if err != nil && err != sql.ErrNoRows {
			return res, err
		}
		known := err == nil
		if known && r.Version == lv && r.Node == ln {
			res.Skipped++
			continue
		}
		if known && !r.Deleted && t.name != "users" { // an account keeps its newest copy whole
			done, err := s.applyMerged(ctx, tx, t, r, pkText, role, Box{lv, ln}, heard, &res)
			if err != nil {
				return res, fmt.Errorf("sync: %s %v: %w", t.name, r.PK, err)
			}
			if done {
				if t.name == "batches" {
					recount[[2]string{str(r.Data["farm_id"]), str(r.Data["id"])}] = true
				}
				continue
			}
		}
		if known && !(Box{r.Version, r.Node}).after(Box{lv, ln}) {
			res.Skipped++
			continue
		}
		if err := s.applyRow(ctx, tx, t, r, pkText, role, &res); err != nil {
			return res, fmt.Errorf("sync: %s %v: %w", t.name, r.PK, err)
		}
		res.Applied++
		switch {
		case t.name == "batches" && r.Data != nil:
			recount[[2]string{str(r.Data["farm_id"]), str(r.Data["id"])}] = true
		case t.name == "events" && r.Data != nil && str(r.Data["subject_type"]) == "batch":
			recount[[2]string{str(r.Data["farm_id"]), str(r.Data["subject_id"])}] = true
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sync_apply`); err != nil {
		return res, err
	}
	for _, q := range seqs {
		if q.Farm == "" || q.Key == "" || q.Next < 1 {
			continue
		}
		if accept != nil && !accept(Row{Table: "sequences", Farm: q.Farm}) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sequences(farm_id,seq_key,year,next) VALUES (?,?,?,?)
			ON CONFLICT(farm_id,seq_key,year) DO UPDATE SET next = MAX(next, excluded.next)`, q.Farm, q.Key, q.Year, q.Next); err != nil {
			return res, err
		}
	}
	keys := make([][2]string, 0, len(recount))
	for k := range recount {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i][1] < keys[j][1] })
	for _, k := range keys {
		if err := farm.RecountBatch(ctx, tx, k[0], k[1]); err != nil {
			return res, err
		}
	}
	if err := tx.Commit(); err != nil {
		return res, fmt.Errorf("sync: %w", err)
	}
	return res, nil
}

func (s *Store) applyRow(ctx context.Context, tx *sql.Tx, t table, r Row, pkText string, role Role, res *Result) error {
	if err := setApply(ctx, tx, r.Version, r.Node); err != nil {
		return err
	}
	if r.Deleted {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+t.name+` WHERE `+where(t), r.PK...); err != nil {
			return err
		}
		// Remember the removal even when the record never reached this device.
		_, err := tx.ExecContext(ctx, `INSERT INTO sync_rows(tbl,pk,farm,version,node,deleted,seq)
			VALUES (?,?,?,?,?,1,(SELECT COALESCE(MAX(seq),0)+1 FROM sync_rows))
			ON CONFLICT(tbl,pk) DO UPDATE SET version=excluded.version, node=excluded.node, deleted=1`, t.name, pkText, r.Farm, r.Version, r.Node)
		return err
	}
	data := map[string]any{}
	for k, v := range r.Data {
		if !s.cols[t.name][k] {
			return fmt.Errorf("unknown column %q", k)
		}
		data[k] = v
	}
	for i, c := range t.pk {
		data[c] = r.PK[i]
	}
	err := upsert(ctx, tx, t, data)
	if err == nil {
		return saveBoxes(ctx, tx, t.name, pkText, s.trusted(t, r.Boxes))
	}
	if !isUnique(err) {
		return err
	}
	col := farm.CodeColumn(t.name)
	if col == "" || data[col] == nil {
		return err
	}
	farmID, code := str(data["farm_id"]), str(data[col])
	switch role {
	case AsHub:
		fresh, ferr := farm.FreeCode(ctx, tx, t.name, farmID, code)
		if ferr != nil {
			return ferr
		}
		data[col] = fresh
		// Stamped as a change made here, so the phone gets the new number back.
		if _, err := tx.ExecContext(ctx, `DELETE FROM sync_apply`); err != nil {
			return err
		}
		res.Renumber = append(res.Renumber, code+" → "+fresh)
		return upsert(ctx, tx, t, data)
	default:
		// Oldest possible stamp: the laptop's renumbered copy of this record replaces it.
		if err := setApply(ctx, tx, "0", ""); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE `+t.name+` SET `+col+` = `+col+` || '~' || substr(id,1,6) WHERE farm_id=? AND `+col+`=? AND id<>?`,
			farmID, code, str(data["id"])); err != nil {
			return err
		}
		if err := setApply(ctx, tx, r.Version, r.Node); err != nil {
			return err
		}
		return upsert(ctx, tx, t, data)
	}
}

// trusted keeps only boxes this table really has.
func (s *Store) trusted(t table, in map[string]Box) map[string]Box {
	out := make(map[string]Box, len(in))
	for c, b := range in {
		if s.cols[t.name][c] && b.Version != "" && b.Node != "" {
			out[c] = b
		}
	}
	return out
}

// applyMerged puts an incoming record together with the copy here. It reports false when there is no
// copy to merge with, so the record is written whole.
func (s *Store) applyMerged(ctx context.Context, tx *sql.Tx, t table, r Row, pkText string, role Role, rowHere Box, heard int64, res *Result) (bool, error) {
	for k := range r.Data {
		if !s.cols[t.name][k] {
			return false, fmt.Errorf("unknown column %q", k)
		}
	}
	here, err := load(ctx, tx, t, r.PK)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	mine, err := boxes(ctx, tx, t.name, pkText)
	if err != nil {
		return false, err
	}
	r.Boxes = s.trusted(t, r.Boxes)
	m := merge(t, r, here, mine, rowHere, heard)
	if m.same && !m.mixed {
		// Same values on both sides; keep the newer stamps so neither sends it again.
		if (Box{r.Version, r.Node}).after(rowHere) {
			if _, err := tx.ExecContext(ctx, `UPDATE sync_rows SET version=?, node=? WHERE tbl=? AND pk=?`, r.Version, r.Node, t.name, pkText); err != nil {
				return false, err
			}
		}
		res.Skipped++
		return true, saveBoxes(ctx, tx, t.name, pkText, m.boxes)
	}
	if m.same && rowHere.after(Box{r.Version, r.Node}) && len(m.clashes) == 0 {
		res.Skipped++ // the copy here is newer in every box, and is already on its way to the other device
		return true, nil
	}
	version, node := r.Version, r.Node
	if m.mixed {
		// Neither copy: stamp it as made here and now, so the other device gets the result.
		version, node = max(s.nowVersion(), rowHere.Version, r.Version), s.Node
	}
	if err := setApply(ctx, tx, version, node); err != nil {
		return false, err
	}
	if m.same {
		// Nothing to write here, but the other device still needs this copy.
		if _, err := tx.ExecContext(ctx, `UPDATE sync_rows SET version=?, node=?, seq=(SELECT MAX(seq)+1 FROM sync_rows) WHERE tbl=? AND pk=?`, version, node, t.name, pkText); err != nil {
			return false, err
		}
		res.Skipped++
	} else {
		err := update(ctx, tx, t, r.PK, m.data)
		if isUnique(err) {
			if (Box{r.Version, r.Node}).after(rowHere) {
				r.Data = m.data
				if err := s.applyRow(ctx, tx, t, r, pkText, role, res); err != nil {
					return false, err
				}
				res.Applied++
				return true, nil
			}
			res.Skipped++
			return true, nil
		}
		if err != nil {
			return false, err
		}
		res.Applied++
	}
	if err := saveBoxes(ctx, tx, t.name, pkText, m.boxes); err != nil {
		return false, err
	}
	return true, s.tell(ctx, tx, t, m, r.PK)
}

func update(ctx context.Context, tx *sql.Tx, t table, pk []any, data map[string]any) error {
	isPK := map[string]bool{}
	for _, c := range t.pk {
		isPK[c] = true
	}
	var sets []string
	var args []any
	for c, v := range data {
		if !isPK[c] {
			sets = append(sets, c+"=?")
			args = append(args, v)
		}
	}
	_, err := tx.ExecContext(ctx, `UPDATE `+t.name+` SET `+strings.Join(sets, ",")+` WHERE `+where(t), append(args, pk...)...)
	return err
}

func setApply(ctx context.Context, tx *sql.Tx, version, node string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM sync_apply`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO sync_apply(version,node) VALUES (?,?)`, version, node)
	return err
}

func upsert(ctx context.Context, tx *sql.Tx, t table, data map[string]any) error {
	cols := make([]string, 0, len(data))
	for c := range data {
		cols = append(cols, c)
	}
	sort.Strings(cols)
	isPK := map[string]bool{}
	for _, c := range t.pk {
		isPK[c] = true
	}
	marks := make([]string, len(cols))
	args := make([]any, len(cols))
	var sets []string
	for i, c := range cols {
		marks[i] = "?"
		args[i] = data[c]
		if !isPK[c] {
			sets = append(sets, c+"=excluded."+c)
		}
	}
	q := `INSERT INTO ` + t.name + `(` + strings.Join(cols, ",") + `) VALUES (` + strings.Join(marks, ",") + `)`
	if len(sets) > 0 {
		q += ` ON CONFLICT(` + strings.Join(t.pk, ",") + `) DO UPDATE SET ` + strings.Join(sets, ",")
	} else {
		q += ` ON CONFLICT DO NOTHING`
	}
	_, err := tx.ExecContext(ctx, q, args...)
	return err
}

func isUnique(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func pkJSON(pk []any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(pk); err != nil {
		return "", err
	}
	// SQLite's json_array writes no spaces; match it exactly so keys compare equal.
	return strings.TrimSpace(buf.String()), nil
}

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// DecodeRows reads rows keeping whole numbers whole (JSON would make every number a float).
func DecodeRows(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return err
	}
	return nil
}

// normalize turns json.Number values into int64 or float64 for SQLite.
func normalize(rows []Row) {
	fix := func(v any) any {
		if n, ok := v.(json.Number); ok {
			if i, err := n.Int64(); err == nil {
				return i
			}
			f, _ := n.Float64()
			return f
		}
		return v
	}
	for i := range rows {
		for j := range rows[i].PK {
			rows[i].PK[j] = fix(rows[i].PK[j])
		}
		for k, v := range rows[i].Data {
			rows[i].Data[k] = fix(v)
		}
	}
}
