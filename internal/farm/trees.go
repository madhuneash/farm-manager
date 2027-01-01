package farm

import (
	"context"
	"encoding/json"
	"math"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Trees are counted one by one. Every change is an entry of type "trees" in the plot's work log: a count, more planted,
// or some that died or were taken out, replaced or not. The number standing now is worked out from the entries, so
// nothing is overwritten and a lost tree stays on record with its day and cause.
//
// An entry's data: change (count | planted | died | removed), count, cause, replanted (how many were replaced) and
// replanted_with ("same", "main", another crop of the plot, or "other" with replanted_name). The engine adds the crop's
// name as it was, and the keys the tally goes by.

const treeLog = "trees"

const maxTrees = 1_000_000

// treeKey tells one planting from another: a plot's crop, until another crop takes its place.
func treeKey(extra, cropID, name string) string {
	k := extra + "|" + cropID
	if cropID == "custom" {
		k += "|" + strings.ToLower(strings.TrimSpace(name))
	}
	return k
}

func (p Plot) treeKey() string     { return treeKey("", p.CropID, p.CropName) }
func (c PlotCrop) treeKey() string { return treeKey(c.ID, c.CropID, c.CropName) }

// treeTally is what the entries for one crop add up to.
type treeTally struct {
	known          bool // the farmer has said how many there are
	n              int
	lost, replaced int
	short          bool // more were lost than there were
}

// tallyTrees adds up entries in the order they were made: one made today about last week changes today's number.
func tallyTrees(logs []PlotLog) map[string]*treeTally {
	out := map[string]*treeTally{}
	at := func(k string) *treeTally {
		if out[k] == nil {
			out[k] = &treeTally{}
		}
		return out[k]
	}
	for _, l := range logs {
		if l.VoidedAt != nil {
			continue
		}
		t, n := at(dataStr(l.Data, "tree_key")), int(num(l.Data, "count"))
		switch dataStr(l.Data, "change") {
		case "count":
			t.known, t.n = true, n
		case "planted":
			t.known, t.n = true, t.n+n
		case "died", "removed":
			again := int(num(l.Data, "replanted"))
			t.lost += n
			t.replaced += again
			if t.known {
				if t.n -= n; t.n < 0 {
					t.n, t.short = 0, true
				}
			}
			to := at(dataStr(l.Data, "replanted_key"))
			if l.Data["replanted_new"] == true {
				to.known = true // a group planted with these trees starts at their number
			}
			if again > 0 && to.known {
				to.n += again
			}
		}
	}
	return out
}

func (s *Store) treeLogs(ctx context.Context, q queryer, farmID, plotID string) ([]PlotLog, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+plotLogCols+` FROM plot_logs l LEFT JOIN users u ON u.id=l.created_by
		WHERE l.farm_id=? AND l.type='trees' AND l.voided_at IS NULL AND (?='' OR l.plot_id=?) ORDER BY l.created_at, l.rowid`, farmID, plotID, plotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PlotLog{}
	for rows.Next() {
		l, err := scanPlotLog(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// attachTrees puts the number of trees on the plots' tree crops.
func (s *Store) attachTrees(ctx context.Context, farmID string, plots []*Plot) error {
	only := ""
	if len(plots) == 1 {
		only = plots[0].ID
	}
	logs, err := s.treeLogs(ctx, s.DB, farmID, only)
	if err != nil {
		return err
	}
	byPlot := map[string][]PlotLog{}
	for _, l := range logs {
		byPlot[l.PlotID] = append(byPlot[l.PlotID], l)
	}
	for _, p := range plots {
		tally := tallyTrees(byPlot[p.ID])
		fill := func(key string, tree *bool, n **int, lost, replaced *int, i catalog.CropInfo, age *TreeAge, planted, chosen *string) {
			t := tally[key]
			if *tree = catalog.IsTree(i) || t != nil; *tree {
				*age = s.treeAge(farmID, i, planted, chosen)
			}
			if t == nil {
				return
			}
			*lost, *replaced = t.lost, t.replaced
			if t.known {
				have := t.n
				*n = &have
			}
		}
		if p.CropID != "" {
			fill(p.treeKey(), &p.TreeCrop, &p.Trees, &p.TreesLost, &p.TreesReplaced, infoFor(p.CropID, p.CropName, p.CropInfo), &p.TreeAge, p.PlantedOn, p.TreeStage)
		}
		for i := range p.Crops {
			c := &p.Crops[i]
			fill(c.treeKey(), &c.TreeCrop, &c.Trees, &c.TreesLost, &c.TreesReplaced, infoFor(c.CropID, c.CropName, c.CropInfo), &c.TreeAge, c.PlantedOn, c.TreeStage)
		}
	}
	return nil
}

// checkTreeNumbers checks the numbers of an entry, new or corrected.
func checkTreeNumbers(d map[string]any) error {
	n, again := num(d, "count"), num(d, "replanted")
	if n != math.Trunc(n) || again != math.Trunc(again) || n < 0 || again < 0 || n > maxTrees {
		return Invalid("give a whole number of trees")
	}
	change := dataStr(d, "change")
	if n == 0 && change != "count" {
		return Invalid("give how many trees")
	}
	if again > 0 && change != "died" && change != "removed" {
		return Invalid("only lost trees can be replaced")
	}
	if again > n {
		return Invalid("no more can be replaced than were lost: %d", int(n))
	}
	return nil
}

// checkTreeLog completes a new entry with the crop it is about, and refuses to lose more trees than there are.
func (s *Store) checkTreeLog(p Plot, l *PlotLog) error {
	d := map[string]any{"change": dataStr(l.Data, "change"), "count": num(l.Data, "count")}
	name, key, trees := p.CropName, p.treeKey(), p.Trees
	extra := dataStr(l.Data, "plot_crop_id")
	keys := map[string][2]string{"main": {p.treeKey(), p.CropName}}
	for _, c := range p.Crops {
		keys[c.ID] = [2]string{c.treeKey(), c.CropName}
		if c.ID == extra {
			name, key, trees = c.CropName, c.treeKey(), c.Trees
			d["plot_crop_id"] = extra
		}
	}
	if extra == "" && p.CropID == "" {
		return Invalid("nothing is planted in this plot")
	}
	d["crop_name"], d["tree_key"] = name, key
	switch d["change"] {
	case "count", "planted":
	case "died", "removed":
		if trees == nil {
			return Invalid("first enter how many trees there are")
		}
		if n := int(num(d, "count")); n > *trees {
			return Invalid("only %d are there", *trees)
		}
		if c := clipRunes(dataStr(l.Data, "cause"), 120); c != "" {
			d["cause"] = c
		}
		if again := num(l.Data, "replanted"); again != 0 {
			d["replanted"] = again
			with := dataStr(l.Data, "replanted_with")
			switch to, here := keys[with]; {
			case with == "" || with == "same":
				d["replanted_with"], d["replanted_name"], d["replanted_key"] = "same", name, key
			case here:
				d["replanted_with"], d["replanted_name"], d["replanted_key"] = with, to[1], to[0]
				if l.Data["replanted_new"] == true {
					d["replanted_new"] = true
				}
			case with == "other":
				other := clipRunes(dataStr(l.Data, "replanted_name"), 60)
				if other == "" {
					return Invalid("give the name of the new plant")
				}
				d["replanted_with"], d["replanted_name"] = with, other
			default:
				return Invalid("that crop isn't in this plot")
			}
		}
	default:
		return Invalid("trees are counted, planted, died or removed")
	}
	l.Data = d
	return checkTreeNumbers(d)
}

// setTrees records the number given with a newly planted crop.
func (s *Store) setTrees(ctx context.Context, farmID, userID, plotID, extra string, n *int, planted *string) error {
	if n == nil || *n <= 0 {
		return nil
	}
	l := PlotLog{PlotID: plotID, Type: treeLog, Data: map[string]any{"change": "count", "count": float64(*n)}}
	if extra != "" {
		l.Data["plot_crop_id"] = extra
	}
	if planted != nil && *planted <= s.today(farmID) {
		l.Date = *planted
	}
	_, err := s.AddPlotLog(ctx, farmID, userID, "", l)
	return err
}

func checkTrees(n *int) error {
	if n != nil && (*n < 0 || *n > maxTrees) {
		return Invalid("give a whole number of trees")
	}
	return nil
}

// treesStillAdd checks, after a correction, that no more trees are lost than there were.
func (s *Store) treesStillAdd(ctx context.Context, q queryer, farmID, plotID string, data map[string]any) error {
	logs, err := s.treeLogs(ctx, q, farmID, plotID)
	if err != nil {
		return err
	}
	if t := tallyTrees(logs)[dataStr(data, "tree_key")]; t != nil && t.short {
		return Invalid("that is more trees than there were")
	}
	return nil
}

// LostTrees is one entry of trees that died or were taken out.
type LostTrees struct {
	PlotLog
	PlotCode string `json:"plot_code"`
	PlotName string `json:"plot_name"`
}

// ListLostTrees lists every tree lost on the farm, latest first, with what replaced it.
func (s *Store) ListLostTrees(ctx context.Context, farmID string) ([]LostTrees, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+plotLogCols+`, p.code, p.name FROM plot_logs l LEFT JOIN users u ON u.id=l.created_by JOIN plots p ON p.id=l.plot_id
		WHERE l.farm_id=? AND l.type='trees' AND l.voided_at IS NULL AND json_extract(l.data,'$.change') IN ('died','removed') ORDER BY l.date DESC, l.created_at DESC LIMIT 1000`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LostTrees{}
	for rows.Next() {
		var x LostTrees
		var raw string
		if err := rows.Scan(&x.ID, &x.PlotID, &x.Type, &x.Date, &raw, &x.Notes, &x.CreatedBy, &x.CreatedByName, &x.CreatedAt, &x.VoidedAt, &x.VoidReason, &x.PlotCode, &x.PlotName); err != nil {
			return nil, err
		}
		x.Data = map[string]any{}
		_ = json.Unmarshal([]byte(raw), &x.Data)
		out = append(out, x)
	}
	return out, rows.Err()
}

// TreeLogs is a plot's whole tree record, latest first.
func (s *Store) TreeLogs(ctx context.Context, farmID, plotID string) ([]PlotLog, error) {
	logs, err := s.treeLogs(ctx, s.DB, farmID, plotID)
	for i, j := 0, len(logs)-1; i < j; i, j = i+1, j-1 {
		logs[i], logs[j] = logs[j], logs[i]
	}
	return logs, err
}
