package farm

import (
	"context"
	sl "slices"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// ownPicks is what the farm has typed before, by the kind of answer. Each query takes the farm's id once.
var ownPicks = []struct {
	key     string
	manager bool // buyers and customers are shown only to those who see the money
	query   string
}{
	{"breed:", false, `SELECT species_id, breed, created_at FROM animals WHERE farm_id=?`},
	{"site", false, `SELECT '', site, created_at FROM hives WHERE farm_id=?`},
	{"site", false, `SELECT '', site, created_at FROM stores WHERE farm_id=?`},
	{"room", false, `SELECT '', room, created_at FROM houseplants WHERE farm_id=?`},
	{"queen_mark", false, `SELECT '', queen_mark, created_at FROM hives WHERE farm_id=?`},
	{"variety", false, `SELECT '', variety, created_at FROM plots WHERE farm_id=?`},
	{"variety", false, `SELECT '', variety, created_at FROM plot_crops WHERE farm_id=?`},
	{"unit", false, `SELECT '', unit, created_at FROM stock_items WHERE farm_id=?`},
	{"medicine", false, `SELECT '', name, '' FROM health_products WHERE farm_id=?`},
	{"compost_from", false, `SELECT '', crop, created_at FROM stores WHERE farm_id=? AND kind IN (SELECT value FROM json_each(@compost))`},
	{"fodder_crop", false, `SELECT '', crop, created_at FROM stores WHERE farm_id=? AND kind NOT IN (SELECT value FROM json_each(@compost))`},
	{"used_on", false, `SELECT '', CASE WHEN name IN ('', code) THEN code || ' ' || crop_name ELSE name END, created_at FROM plots WHERE farm_id=?`},
	{"purpose", false, `SELECT '', purpose, created_at FROM batches WHERE farm_id=?`},
	{"death_cause", false, `SELECT '', json_extract(data,'$.cause'), created_at FROM events WHERE farm_id=? AND type='death' AND voided_at IS NULL`},
	{"illness:", false, `SELECT COALESCE(a.species_id,b.species_id,''), json_extract(e.data,'$.illness'), e.created_at FROM events e LEFT JOIN animals a ON a.id=e.subject_id LEFT JOIN batches b ON b.id=e.subject_id
		WHERE e.farm_id=? AND e.type='illness' AND e.voided_at IS NULL`},
	{"cull_reason", false, `SELECT '', json_extract(data,'$.cause'), created_at FROM events WHERE farm_id=? AND type='cull' AND voided_at IS NULL`},
	{"dose", false, `SELECT '', json_extract(data,'$.dose'), created_at FROM events WHERE farm_id=? AND voided_at IS NULL`},
	{"sire_note", false, `SELECT '', json_extract(data,'$.sire_note'), created_at FROM events WHERE farm_id=? AND voided_at IS NULL`},
	{"fertilizer", false, `SELECT '', json_extract(data,'$.product'), created_at FROM plot_logs WHERE farm_id=? AND type='fertilizer' AND voided_at IS NULL`},
	{"spray", false, `SELECT '', json_extract(data,'$.product'), created_at FROM plot_logs WHERE farm_id=? AND type='spray' AND voided_at IS NULL`},
	{"bee_treatment", false, `SELECT '', json_extract(data,'$.product'), created_at FROM hive_logs WHERE farm_id=? AND type='treatment' AND voided_at IS NULL`},
	{"title", false, `SELECT '', title, created_at FROM reminder_notes WHERE farm_id=?`},
	{"buyer", true, `SELECT '', json_extract(data,'$.buyer'), created_at FROM events WHERE farm_id=? AND voided_at IS NULL`},
	{"buyer", true, `SELECT '', customer, created_at FROM orders WHERE farm_id=? AND id NOT LIKE 'web-%'`},
	{"order_item", true, `SELECT '', item, created_at FROM orders WHERE farm_id=?`},
	{"shop_unit", true, `SELECT '', unit_label, created_at FROM shop_listings WHERE farm_id=?`},
	{"care:", true, `SELECT category, care, created_at FROM shop_listings WHERE farm_id=?`},
	{"courier", true, `SELECT '', courier, '' FROM shop_orders WHERE farm_id=?`},
}

// Picks are the answers a form's drop-downs offer: what this farm entered before, the most used first, then the
// usual ones. A new answer typed under "Other" is therefore in the list the next time.
func (s *Store) Picks(ctx context.Context, farmID string, manager bool) (map[string][]string, error) {
	const most, longest = 8, 80
	compost := "[]"
	if ids := compostKinds(); len(ids) > 0 {
		compost = `["` + strings.Join(ids, `","`) + `"]`
	}
	type used struct {
		text string
		n    int
		last string
	}
	own := map[string][]*used{}
	for _, q := range ownPicks {
		if q.manager && !manager {
			continue
		}
		rows, err := s.DB.QueryContext(ctx, strings.ReplaceAll(q.query, "@compost", "'"+compost+"'"), farmID)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var group string
			var text, at *string
			if err := rows.Scan(&group, &text, &at); err != nil {
				rows.Close()
				return nil, err
			}
			if text == nil || strings.TrimSpace(*text) == "" || len(*text) > longest {
				continue
			}
			key, v := q.key+group, strings.TrimSpace(*text)
			i := sl.IndexFunc(own[key], func(u *used) bool { return strings.EqualFold(u.text, v) })
			if i < 0 {
				own[key] = append(own[key], &used{text: v})
				i = len(own[key]) - 1
			}
			u := own[key][i]
			u.n++
			if at != nil && *at > u.last {
				u.last = *at
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	country, _, _, _ := s.FarmPlace(ctx, farmID) // not known: the plain lists
	out := catalog.Picks(country)
	for key, list := range own {
		sl.SortStableFunc(list, func(a, b *used) int {
			if a.n != b.n {
				return b.n - a.n
			}
			return strings.Compare(b.last, a.last)
		})
		var all []string
		for _, u := range list[:min(most, len(list))] {
			all = append(all, u.text)
		}
		for _, v := range out[key] {
			if !sl.ContainsFunc(all, func(x string) bool { return strings.EqualFold(x, v) }) {
				all = append(all, v)
			}
		}
		out[key] = all
	}
	return out, nil
}

func compostKinds() []string {
	var out []string
	for _, k := range catalog.Stores().Kinds {
		if k.Group == "compost" {
			out = append(out, k.ID)
		}
	}
	return out
}
