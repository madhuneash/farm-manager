package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// The least to wait when nobody knows a medicine's own waiting time. India's Drugs Rules, rule 97(3A), set it: 7 days
// for milk and eggs, 28 days for meat.
const (
	LeastMilkWait = 7
	LeastMeatWait = 28
	LeastEggsWait = 7
)

// harmless are words in the names of what leaves nothing behind in milk, eggs or meat.
var harmless = []string{"vitamin", "calcium", "mineral", "electrolyte", "glucose", "dextrose", "probiotic", "tonic", "ors", "salt lick", "saline", "herbal", "bloat oil"}

// strong are parts of names that always leave something behind, whatever is mixed in.
var strong = []string{"cycl", "cillin", "floxacin", "mycin", "micin", "sulf", "sulph", "cef", "colistin", "fenicol", "tylosin", "mectin", "dazole", "fluke", "meloxicam", "dexa", "pred"}

func leavesNothing(name string) bool {
	words := " " + strings.Join(strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r == ' ' || r == '-' || r == ',' || r == '/' || r == '(' || r == ')' }), " ") + " "
	for _, w := range strong {
		if strings.Contains(words, w) {
			return false
		}
	}
	for _, w := range harmless {
		if strings.Contains(words, " "+w+" ") || strings.Contains(words, " "+w+"s ") {
			return true
		}
	}
	return false
}

// typedWait is the waiting time of a medicine that was typed in: the days given with it, those of the same name in
// the farm's list, or the least the law allows. usual says that it is that last one.
func (a *applier) typedWait(name string) (milk, meat, eggs int, usual bool, err error) {
	given := false
	for k, to := range map[string]*int{"wait_milk": &milk, "wait_meat": &meat, "wait_eggs": &eggs} {
		if v, ok := a.e.Data[k]; ok && v != nil && v != "" {
			n := num(a.e.Data, k)
			if n < 0 || n > 365 {
				return 0, 0, 0, false, Invalid("the days to wait must be from 0 to 365")
			}
			*to, given = int(n), true
		}
	}
	if given {
		return milk, meat, eggs, false, nil
	}
	err = a.tx.QueryRowContext(a.ctx, `SELECT withdrawal_milk_days, withdrawal_meat_days, withdrawal_eggs_days FROM health_products WHERE farm_id=? AND name=? COLLATE NOCASE ORDER BY withdrawal_meat_days DESC LIMIT 1`, a.farmID, name).Scan(&milk, &meat, &eggs)
	if err == nil || !errors.Is(err, sql.ErrNoRows) {
		return milk, meat, eggs, false, err
	}
	if a.e.Type == "vaccination" || leavesNothing(name) {
		return 0, 0, 0, false, nil
	}
	return LeastMilkWait, LeastMeatWait, LeastEggsWait, true, nil
}

// WaitUntil is the last day a product ("meat", "milk", "eggs") of an animal or flock must not be used, or "".
// A flock split off another carries the medicine it was given before the split.
func WaitUntil(ctx context.Context, q queryer, farmID, subjectType, subjectID, product, today string) (string, error) {
	until, before := "", "9999-12-31"
	for hop := 0; subjectID != "" && hop < 10; hop++ {
		rows, err := q.QueryContext(ctx, `SELECT data FROM events WHERE farm_id=? AND subject_type=? AND subject_id=? AND voided_at IS NULL AND date<=? AND type IN ('treatment','vaccination','deworming')`, farmID, subjectType, subjectID, before)
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var raw string
			if err := rows.Scan(&raw); err != nil {
				rows.Close()
				return "", err
			}
			var d map[string]any
			if json.Unmarshal([]byte(raw), &d) != nil {
				continue
			}
			w, _ := d["withdrawal_until"].(map[string]any)
			if v, _ := w[product].(string); v >= today && v > until {
				until = v
			}
		}
		if err := rows.Close(); err != nil {
			return "", err
		}
		if subjectType != "batch" {
			break
		}
		var from, start string
		if err := q.QueryRowContext(ctx, `SELECT COALESCE(split_from,''), start_date FROM batches WHERE id=? AND farm_id=?`, subjectID, farmID).Scan(&from, &start); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		subjectID, before = from, min(before, start)
	}
	return until, nil
}

// notForMeatYet asks before an animal or flock leaves for someone's table while medicine is still in its meat.
func (a *applier) notForMeatYet(subjectType, id, name string, sp SpeciesConfig) error {
	if !strings.Contains(strings.Join(sp.Products, " "), "meat") {
		return nil
	}
	until, err := WaitUntil(a.ctx, a.tx, a.farmID, subjectType, id, "meat", a.e.Date)
	if err != nil || until == "" {
		return err
	}
	return ask(a.ctx, "%s had medicine, so its meat can't be eaten until after %s. Tell the buyer. Save it anyway?", name, dayOf(until))
}
