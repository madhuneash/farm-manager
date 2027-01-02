package farm

import (
	"context"
	"math"
)

// How costs of the whole farm are shared: among the animals by what each eats, because a buffalo uses far more of
// everything than a quail, and among the crops by their land.

// feedShares is what each animal and flock eats a day, in units of 10 g, by "animal|id" and "batch|id".
func (s *Store) feedShares(ctx context.Context, farmID string) (map[string]int, error) {
	growth, err := s.FarmGrowth(ctx, farmID)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	units := func(kg float64, head int) int { return max(1, int(math.Round(kg*float64(head)*100))) }
	for _, g := range growth {
		if g.Stage.KgPerDay > 0 && g.Head > 0 {
			out[g.SubjectType+"|"+g.SubjectID] = units(g.Stage.KgPerDay, g.Head)
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT 'animal|'||id, species_id, 1 FROM animals WHERE farm_id=?1 AND status IN (`+activeStatusesSQL+`)
		UNION ALL SELECT 'batch|'||id, species_id, live_count FROM batches WHERE farm_id=?1 AND status='active' AND stage<>'incubating' AND live_count>0`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key, sp string
		var head int
		if err := rows.Scan(&key, &sp, &head); err != nil {
			return nil, err
		}
		if out[key] == 0 {
			kg := dailyFeedKg[sp]
			if kg == 0 {
				kg = 0.01 // a fish or a bird with no usual amount on file
			}
			out[key] = units(kg, head)
		}
	}
	return out, rows.Err()
}

// Costs that only animals or only crops have, whatever they were entered for.
var animalCosts = map[string]bool{"feed": true, "medicine": true, "vet": true, "bedding": true, "breeding": true, "livestock_purchase": true, "fodder": true, "housing": true, "ponds_tanks": true, "silage_pit": true, "milking": true}
var cropCosts = map[string]bool{"seeds": true, "fertilizer": true, "crop_protection": true, "land_preparation": true, "irrigation": true}

// shareFarm splits a cost of the whole farm. Where both animals and crops had it, each side's part follows what was
// spent on it directly; with nothing to go by, half each.
func (al *allocator) shareFarm(m MoneyEntry) map[string]int64 {
	animals, crops := len(al.farmWeights) > 0, len(al.cropWeights) > 0
	switch {
	case !animals && !crops:
		return map[string]int64{Unallocated: m.AmountMinor}
	case !crops || animals && animalCosts[m.Category]:
		return Split(m.AmountMinor, al.farmWeights)
	case !animals || cropCosts[m.Category]:
		return Split(m.AmountMinor, al.cropWeights)
	}
	a, c := al.animalSpent, al.cropSpent
	if a == 0 || c == 0 {
		a, c = 1, 1
	}
	part := int64(math.Round(float64(m.AmountMinor) * float64(c) / float64(a+c)))
	out := Split(m.AmountMinor-part, al.farmWeights)
	for k, v := range Split(part, al.cropWeights) {
		out[k] += v
	}
	return out
}
