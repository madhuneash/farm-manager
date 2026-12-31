package farm

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

const maxUnitGrams = 50_000_000 // 50 tonnes

// checkHarvest works out a harvest's weight from what was counted, so stock, yields and totals can go on using kg:
// qty and unit are what the farmer counted, unit_g is about what one weighs and qty_kg the whole. A weight that was given
// wins over the estimate. Harvests with only qty_kg, from before units, stay as they are.
func checkHarvest(d map[string]any) error {
	unit := strings.Join(strings.Fields(dataStr(d, "unit")), " ")
	if unit == "" {
		delete(d, "unit")
		delete(d, "unit_g")
		return nil
	}
	qty, one, kg := num(d, "qty"), num(d, "unit_g"), num(d, "qty_kg")
	if !(qty > 0) || qty > 1e8 {
		return Invalid("say how many %s were harvested", unit)
	}
	if utf8.RuneCountInString(unit) > 30 {
		return Invalid("the unit's name is too long")
	}
	if one < 0 || one > maxUnitGrams {
		return Invalid("check what one weighs")
	}
	if w, times, ok := catalog.WeightUnit(unit); ok {
		qty *= times
		d["qty"], d["unit"], d["unit_g"], d["qty_kg"] = qty, w.Label, float64(w.Grams), round3(qty*float64(w.Grams)/1000)
		return nil
	}
	d["qty"], d["unit"] = qty, unit
	switch {
	case kg > 0:
		d["qty_kg"], d["unit_g"] = kg, round3(kg*1000/qty)
	case one > 0:
		d["qty_kg"], d["unit_g"] = round3(qty*one/1000), one
	default: // counted, and nobody knows the weight
		delete(d, "qty_kg")
		delete(d, "unit_g")
	}
	return nil
}

// FindKey is what the agent's findings about a crop are kept under.
func FindKey(cropID, cropName string) string { return strings.ToLower(CropKey(cropID, cropName)) }

// SaveCropFind keeps how the agent says a crop's harvest is counted. An empty list is kept too, so it isn't asked again.
func (s *Store) SaveCropFind(ctx context.Context, farmID, key string, units []catalog.HarvestUnit, sources any) error {
	raw, err := json.Marshal(catalog.CleanHarvest(units))
	if err != nil {
		return err
	}
	src, err := json.Marshal(sources)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO crop_finds(id,farm_id,crop_key,harvest,sources,found_at) VALUES (?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET harvest=excluded.harvest, sources=excluded.sources, found_at=excluded.found_at`, farmID+"|"+key, farmID, key, string(raw), string(src), s.stamp())
	return err
}

func (s *Store) harvestFinds(ctx context.Context, farmID string) (map[string][]catalog.HarvestUnit, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT crop_key, harvest FROM crop_finds WHERE farm_id=?`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]catalog.HarvestUnit{}
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		var list []catalog.HarvestUnit
		if json.Unmarshal([]byte(raw), &list) == nil {
			out[key] = list
		}
	}
	return out, rows.Err()
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }

// recheckHarvest brings a corrected harvest back in step. Whichever number was changed decides: the count or what one
// weighs gives a new weight, and a new weight gives what one weighs.
func recheckHarvest(old, d map[string]any) error {
	if dataStr(d, "unit") != "" && num(d, "qty_kg") == num(old, "qty_kg") {
		delete(d, "qty_kg")
	}
	return checkHarvest(d)
}

// HarvestUnits lists how the harvest of each crop in a plot is counted, by plot crop id ("" is the plot's own crop).
// The unit used last comes first, with the weight it had then.
func (s *Store) HarvestUnits(ctx context.Context, farmID string, p Plot) (map[string][]catalog.HarvestUnit, error) {
	found, err := s.harvestFinds(ctx, farmID)
	if err != nil {
		return nil, err
	}
	out := map[string][]catalog.HarvestUnit{"": catalog.MoreHarvest(p.CropID, p.CropName, p.Category, found[FindKey(p.CropID, p.CropName)])}
	for _, c := range p.Crops {
		out[c.ID] = catalog.MoreHarvest(c.CropID, c.CropName, c.Category, found[FindKey(c.CropID, c.CropName)])
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(json_extract(data,'$.plot_crop_id'),''), json_extract(data,'$.unit'), COALESCE(json_extract(data,'$.unit_g'),0) FROM plot_logs
		WHERE farm_id=? AND plot_id=? AND type='harvest' AND voided_at IS NULL AND COALESCE(json_extract(data,'$.unit'),'')<>''
		AND date>=COALESCE((SELECT planted_on FROM plots WHERE id=plot_logs.plot_id AND COALESCE(json_extract(plot_logs.data,'$.plot_crop_id'),'')=''),'')
		ORDER BY date DESC, created_at DESC LIMIT 200`, farmID, p.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var crop, unit string
		var grams float64
		if err := rows.Scan(&crop, &unit, &grams); err != nil {
			return nil, err
		}
		list, ok := out[crop]
		if !ok || seen[crop] {
			continue
		}
		seen[crop] = true
		last := catalog.HarvestUnit{Label: unit, Grams: int64(math.Round(grams))}
		rest := []catalog.HarvestUnit{}
		for _, u := range list {
			if !strings.EqualFold(u.Label, unit) {
				rest = append(rest, u)
				continue
			}
			last.Weight = u.Weight
			last.Guess = u.Guess && (last.Grams == 0 || last.Grams == u.Grams)
			if last.Grams == 0 {
				last.Grams = u.Grams
			} else {
				last.Own = !u.Weight && last.Grams != u.Grams
			}
		}
		if w, _, ok := catalog.WeightUnit(unit); ok {
			last = w
		}
		out[crop] = append([]catalog.HarvestUnit{last}, rest...)
	}
	return out, rows.Err()
}
