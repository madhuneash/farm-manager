package farmsync

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// Box says when one box (column) of a record last changed, and on which device.
type Box struct {
	Version string `json:"v"`
	Node    string `json:"n"`
}

func (b Box) after(o Box) bool {
	return b.Version > o.Version || (b.Version == o.Version && b.Node > o.Node)
}

// together lists boxes that only make sense as a set: changing one counts as changing all of them.
var together = [][]string{{"latitude", "longitude"}, {"unit", "kg_per_unit"}, {"qty", "unit", "amount_minor"}, {"amount_minor", "currency"}}

// boxSQL is the part of the update trigger that notes which boxes a change made on this device touched.
func boxSQL(t table, cols map[string]bool) string {
	isPK := map[string]bool{}
	for _, c := range t.pk {
		isPK[c] = true
	}
	names := make([]string, 0, len(cols))
	for c := range cols {
		if !isPK[c] {
			names = append(names, c)
		}
	}
	sort.Strings(names)
	var parts []string
	for _, c := range names {
		set := map[string]bool{c: true}
		for _, g := range together {
			whole, in := true, false
			for _, x := range g {
				whole = whole && cols[x]
				in = in || x == c
			}
			if whole && in {
				for _, x := range g {
					set[x] = true
				}
			}
		}
		var tests []string
		for _, x := range names {
			if set[x] {
				tests = append(tests, "OLD."+x+" IS NOT NEW."+x)
			}
		}
		parts = append(parts, fmt.Sprintf("SELECT '%s' AS col WHERE %s", c, strings.Join(tests, " OR ")))
	}
	if len(parts) == 0 {
		return ""
	}
	pk := pkExpr(t, "NEW")
	// A compound SELECT is limited to 500 terms; no table comes near that.
	return fmt.Sprintf(` INSERT INTO sync_cols(tbl,pk,col,version,node,seq)
	SELECT r.tbl, r.pk, c.col, r.version, r.node, r.seq FROM sync_rows r, (%s) c
	WHERE r.tbl='%s' AND r.pk=%s AND NOT EXISTS (SELECT 1 FROM sync_apply)
	ON CONFLICT(tbl,pk,col) DO UPDATE SET version=excluded.version, node=excluded.node, seq=excluded.seq;`,
		strings.Join(parts, " UNION ALL "), t.name, pk)
}

type rowQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type savedBox struct {
	Box
	seq int64
}

func boxes(ctx context.Context, q rowQuerier, tbl, pk string) (map[string]savedBox, error) {
	rows, err := q.QueryContext(ctx, `SELECT col, version, node, seq FROM sync_cols WHERE tbl=? AND pk=?`, tbl, pk)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]savedBox{}
	for rows.Next() {
		var c string
		var b savedBox
		if err := rows.Scan(&c, &b.Version, &b.Node, &b.seq); err != nil {
			return nil, err
		}
		out[c] = b
	}
	return out, rows.Err()
}

// clash is one box that both devices changed before they heard from each other.
type clash struct {
	box        string
	kept, lost any
}

// merged is the outcome of putting an incoming record and the copy here together.
type merged struct {
	data    map[string]any
	boxes   map[string]Box
	same    bool // nothing here needs to change
	mixed   bool // the result is neither copy, so it must travel back
	clashes []clash
}

// merge takes, for every box, the value that changed last. Boxes neither side has changed since the
// record was made (or since this version was installed) follow the newer record.
func merge(t table, r Row, here map[string]any, mine map[string]savedBox, rowHere Box, heard int64) merged {
	m := merged{data: map[string]any{}, boxes: map[string]Box{}, same: true}
	incoming := Box{r.Version, r.Node}
	isPK := map[string]bool{}
	for _, c := range t.pk {
		isPK[c] = true
	}
	for c, hv := range here {
		rv, sent := r.Data[c]
		if isPK[c] || !sent {
			m.data[c] = hv
			continue
		}
		b, theirs := mine[c], r.Boxes[c]
		take := theirs.after(b.Box)
		if theirs == (Box{}) && b.Box == (Box{}) {
			take = incoming.after(rowHere)
		}
		newest := b.Box
		if theirs.after(newest) {
			newest = theirs
		}
		if newest != (Box{}) {
			m.boxes[c] = newest
		}
		differs := !sameValue(hv, rv)
		if take {
			m.data[c] = rv
			if differs {
				m.same = false
			}
		} else {
			m.data[c] = hv
			if differs {
				m.mixed = true
			}
		}
		if differs && theirs != (Box{}) && b.Box != (Box{}) && heard >= 0 && b.seq > heard && b.Node != r.Node {
			k := clash{c, hv, rv}
			if take {
				k.kept, k.lost = rv, hv
			}
			m.clashes = append(m.clashes, k)
		}
	}
	sort.Slice(m.clashes, func(i, j int) bool { return m.clashes[i].box < m.clashes[j].box })
	return m
}

func sameValue(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	fa, oka := number(a)
	fb, okb := number(b)
	if oka && okb {
		return fa == fb
	}
	return str(a) == str(b)
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func saveBoxes(ctx context.Context, tx *sql.Tx, tbl, pk string, set map[string]Box) error {
	for c, b := range set {
		if _, err := tx.ExecContext(ctx, `INSERT INTO sync_cols(tbl,pk,col,version,node,seq)
			VALUES (?,?,?,?,?,(SELECT COALESCE(MAX(seq),0) FROM sync_rows))
			ON CONFLICT(tbl,pk,col) DO UPDATE SET version=excluded.version, node=excluded.node, seq=excluded.seq
			WHERE version<>excluded.version OR node<>excluded.node`, tbl, pk, c, b.Version, b.Node); err != nil {
			return err
		}
	}
	return nil
}

// quiet lists boxes whose clashes the farmer need not hear about: the app works them out again.
var quiet = map[string]bool{"live_count": true, "password_hash": true, "crop_info": true, "data": true, "raw": true}

// told lists the records whose clashes are worth a notice.
var told = map[string]bool{"animals": true, "batches": true, "plots": true, "plot_crops": true, "houseplants": true, "hives": true,
	"stores": true, "stock_items": true, "money_entries": true, "orders": true, "workers": true, "locations": true, "reminder_notes": true,
	"written_notes": true, "farms": true, "land": true}

// tell records what was replaced, so both devices can show it.
func (s *Store) tell(ctx context.Context, tx *sql.Tx, t table, m merged, pk []any) error {
	if !told[t.name] {
		return nil
	}
	farmID := str(m.data[t.farm])
	name := ""
	for _, c := range []string{"nickname", "own_tag", "name", "customer", "title", "label", "crop_name", "tag", "code"} {
		if v := str(m.data[c]); v != "" {
			name = v
			break
		}
	}
	for _, k := range m.clashes {
		if quiet[k.box] || strings.HasSuffix(k.box, "_at") || strings.HasSuffix(k.box, "_id") {
			continue
		}
		if err := setApply(ctx, tx, s.nowVersion(), s.Node); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sync_notices(id,farm_id,tbl,record_id,name,box,kept,lost,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
			farm.NewID(), farmID, t.name, str(pk[0]), name, k.box, str(k.kept), str(k.lost), s.stamp()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) nowVersion() string { return s.Now().UTC().Format("2006-01-02T15:04:05.000Z") }
