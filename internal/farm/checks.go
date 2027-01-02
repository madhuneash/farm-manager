package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Entries that can't be true are refused with Invalid. Entries that are only unlikely (5,000 eggs from
// 1,000 hens) are asked about once: the apps show the question, and send the same request again with the
// answer. Code that nobody is sitting in front of (the shop, tests, a sync) is never asked.

// Unsure is a question to put to the farmer before saving.
type Unsure struct {
	Question string
	Code     string // names this question, sent back when the farmer says yes
}

func (u *Unsure) Error() string { return u.Question }

type sureKey struct{}

// WithQuestions makes unlikely entries ask. sure lists the codes already answered with yes; "*" answers all.
func WithQuestions(ctx context.Context, sure []string) context.Context {
	set := map[string]bool{}
	for _, c := range sure {
		if c = strings.TrimSpace(c); c != "" {
			set[c] = true
		}
	}
	return context.WithValue(ctx, sureKey{}, set)
}

// ask returns the question unless it was already answered or nobody is there to answer.
func ask(ctx context.Context, format string, args ...any) error {
	sure, ok := ctx.Value(sureKey{}).(map[string]bool)
	if !ok || sure["*"] {
		return nil
	}
	q := fmt.Sprintf(format, args...)
	h := fnv.New32a()
	h.Write([]byte(q))
	code := fmt.Sprintf("%08x", h.Sum32())
	if sure[code] {
		return nil
	}
	return &Unsure{Question: q, Code: code}
}

// Ask is the same for the shop's pages: a question unless it was answered, or nobody is there to answer.
func Ask(ctx context.Context, format string, args ...any) error { return ask(ctx, format, args...) }

// limits are the most an animal of each kind gives or weighs. Above it the app asks, as a farmer may enter a
// week's milk in one go; far above it the entry is refused.
type limit struct {
	milk   float64 // litres a day
	litter int     // young at one birth
	weight float64 // kg, grown
}

var limits = map[string]limit{
	"cow": {45, 2, 1200}, "buffalo": {30, 2, 1300}, "goat": {8, 5, 150}, "sheep": {6, 5, 200}, "pig": {0, 20, 450}, "horse": {30, 2, 1100},
	"rabbit": {0, 14, 10}, "dog": {0, 15, 100}, "chicken": {0, 0, 8}, "duck": {0, 0, 8}, "quail": {0, 0, 0.6},
}

func amountText(v float64) string {
	return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.2f", v), "0"), ".0")
}

// sanity checks one entry in an animal's or flock's history. born and started may be empty.
func (a *applier) sanity(sp SpeciesConfig, sex, born, started string, heads int) error {
	e := a.e
	if e.Type == "note" {
		return nil
	}
	if born != "" && e.Date < born {
		return Invalid("that is before it was born (%s)", dayOf(born))
	}
	if started != "" && e.Date < started && (born == "" || e.Date < born) {
		return Invalid("that is before this group was started (%s)", dayOf(started))
	}
	if a.num("price_minor") < 0 || a.num("cost_minor") < 0 {
		return Invalid("the amount can't be below zero")
	}
	lim := limits[sp.ID]
	switch e.Type {
	case "production":
		product, qty := strings.ToLower(a.str("product")), a.num("qty")
		if qty < 0 {
			return Invalid("the quantity can't be below zero")
		}
		day, err := a.sameDay("production", "qty", product)
		if err != nil {
			return err
		}
		switch product {
		case "eggs", "egg":
			if sp.Category == "livestock" {
				return Invalid("a %s doesn't lay eggs", strings.ToLower(sp.Name))
			}
			if sex == "male" {
				return Invalid("a male doesn't lay eggs")
			}
			if heads > 0 && sp.Category == "poultry" {
				if all := qty + day.sum; all > float64(heads)*60 { // a few weeks' eggs may be entered as one
					return Invalid("%s eggs in a day is not possible from %d birds", amountText(all), heads)
				} else if all > float64(heads) {
					if err := ask(a.ctx, "That makes %s eggs in one day from %d birds, more than one each. Is that right?", amountText(all), heads); err != nil {
						return err
					}
				}
			}
		case "milk":
			if sp.Category != "livestock" {
				return Invalid("a %s doesn't give milk", strings.ToLower(sp.Name))
			}
			if sex == "male" {
				return Invalid("a male doesn't give milk")
			}
			most := lim.milk
			if most == 0 {
				most = 20
			}
			most *= float64(max(heads, 1))
			if all := qty + day.sum; all > most*10 {
				return Invalid("%s litres in a day is not possible from %s", amountText(all), e.SubjectTag)
			} else if all > most {
				if err := ask(a.ctx, "That makes %s litres of milk in one day from %s. Is that right?", amountText(all), e.SubjectTag); err != nil {
					return err
				}
			}
		}
		for _, v := range day.vals {
			if v == qty && a.str("session") == "" {
				if err := ask(a.ctx, "%s %s from %s is already saved for %s. Add it again?", amountText(qty), product, e.SubjectTag, dayOf(e.Date)); err != nil {
					return err
				}
				break
			}
		}
	case "weigh":
		w := a.num("weight_kg")
		if most := lim.weight; most > 0 && w > most*3 {
			return Invalid("%s kg is not possible for a %s", amountText(w), strings.ToLower(sp.Name))
		} else if most > 0 && w > most {
			return ask(a.ctx, "%s kg is very heavy for a %s. Is that right?", amountText(w), strings.ToLower(sp.Name))
		}
	case "death", "cull", "sale":
		if e.SubjectType != "batch" {
			return nil
		}
		n := a.num("count")
		day, err := a.sameDay(e.Type, "count", "")
		if err != nil {
			return err
		}
		for _, v := range day.vals {
			if n > 0 && v == n {
				word := map[string]string{"death": "%s deaths are", "cull": "%s culled are", "sale": "A sale of %s is"}[e.Type]
				return ask(a.ctx, word+" already saved for %s on %s. Add it again?", amountText(n), e.SubjectTag, dayOf(e.Date))
			}
		}
	case "stock":
		if n := a.num("count"); n > 100000 {
			return ask(a.ctx, "%s is a very large number. Is that right?", amountText(n))
		}
	}
	return nil
}

type daySum struct {
	sum  float64
	vals []float64
}

// sameDay adds up what is already recorded that day for this animal or flock.
func (a *applier) sameDay(kind, key, product string) (daySum, error) {
	var d daySum
	rows, err := a.tx.QueryContext(a.ctx, `SELECT data FROM events WHERE farm_id=? AND subject_type=? AND subject_id=? AND type=? AND date=? AND voided_at IS NULL AND id<>?`,
		a.farmID, a.e.SubjectType, a.e.SubjectID, kind, a.e.Date, a.e.ID)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return d, err
		}
		var m map[string]any
		if json.Unmarshal([]byte(raw), &m) != nil {
			continue
		}
		if p, _ := m["product"].(string); product != "" && !strings.EqualFold(p, product) {
			continue
		}
		v := num(m, key)
		d.sum += v
		d.vals = append(d.vals, v)
	}
	return d, rows.Err()
}

// breedingSanity asks about a pregnancy or birth that doesn't fit what was recorded before.
func (a *applier) breedingSanity(an Animal, sp SpeciesConfig) error {
	g := sp.GestationOrIncubation()
	if g <= 0 {
		return nil
	}
	svc, err := a.s.lastEvent(a.ctx, a.tx, a.farmID, an.ID, "service", a.e.Date)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if an.DOB != nil && *an.DOB != "" && daysBetween(*an.DOB, a.e.Date) < g {
		return ask(a.ctx, "%s was only %d days old then. Is that right?", an.Tag, daysBetween(*an.DOB, a.e.Date))
	}
	switch a.e.Type {
	case "preg_check":
		if a.str("result") == "positive" && svc == nil && an.Status != "served" {
			return ask(a.ctx, "No mating is saved for %s, so the birth date can't be worked out. Save her as pregnant anyway?", an.Tag)
		}
	case "birth":
		alive, dead := a.num("alive"), a.num("dead")
		if alive+dead == 0 {
			return Invalid("enter how many were born")
		}
		most := limits[sp.ID].litter
		if most == 0 {
			most = 15
		}
		if n := alive + dead; n > float64(most*3) {
			return Invalid("%s at one birth is not possible for a %s", amountText(n), strings.ToLower(sp.Name))
		} else if n > float64(most) {
			if err := ask(a.ctx, "%s young at one birth is a lot for a %s. Is that right?", amountText(n), strings.ToLower(sp.Name)); err != nil {
				return err
			}
		}
		last, err := a.s.lastEvent(a.ctx, a.tx, a.farmID, an.ID, "birth", a.e.Date)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if last != nil {
			if d := daysBetween(last.Date, a.e.Date); d < g*2/3 {
				return ask(a.ctx, "%s already gave birth on %s. Save another birth?", an.Tag, dayOf(last.Date))
			}
		}
		if svc != nil {
			if d := daysBetween(svc.Date, a.e.Date); d < g*4/5 {
				return ask(a.ctx, "%s was mated only %d days before, and carries for about %d. Save the birth anyway?", an.Tag, d, g)
			}
		}
	}
	return nil
}

// checkBirthDay checks a birth date against today and the day the animal came.
func (s *Store) checkBirthDay(ctx context.Context, farmID, born, came string) error {
	if born > addDays(s.today(farmID), 1) {
		return Invalid("the birth date can't be in the future")
	}
	if came != "" && born > came {
		return Invalid("it can't arrive (%s) before it was born (%s)", dayOf(came), dayOf(born))
	}
	if years := daysBetween(born, s.today(farmID)) / 365; years > 80 {
		return Invalid("that birth date would make it %d years old", years)
	} else if years > 30 {
		return ask(ctx, "That birth date makes it %d years old. Is that right?", years)
	}
	return nil
}

// checkAmount asks about money far above anything this farm has recorded.
func (s *Store) checkAmount(ctx context.Context, q queryer, farmID string, m MoneyEntry) error {
	if m.Date > addDays(s.today(farmID), 1) {
		return Invalid("the date can't be in the future")
	}
	if m.AmountMinor > 1e13 {
		return Invalid("that amount is too large")
	}
	if m.AmountMinor < 1e7 {
		return nil
	}
	var most int64
	if err := q.QueryRowContext(ctx, `SELECT COALESCE(MAX(amount_minor),0) FROM money_entries WHERE farm_id=? AND kind=? AND id<>?`, farmID, m.Kind, m.ID).Scan(&most); err != nil {
		return err
	}
	if m.AmountMinor >= 1e9 && most < m.AmountMinor || most > 0 && m.AmountMinor > most*10 {
		return ask(ctx, "%s is much more than you usually enter. Is that right?", FormatMoney(m.AmountMinor, m.Currency))
	}
	return nil
}

// alreadyThere asks before a second record with the same name is made.
func alreadyThere(ctx context.Context, q queryer, query, question, name string, args ...any) error {
	var n int
	if err := q.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ask(ctx, question, name)
	}
	return nil
}

// dayOf is a date in words, with its year when that isn't this year's.
func dayOf(d string) string {
	t, err := ParseDate(d)
	if err != nil {
		return d
	}
	if t.Year() == time.Now().Year() {
		return t.Format("2 Jan")
	}
	return t.Format("2 Jan 2006")
}

// mostKgM2 is more than a very good year gives from a square metre of a crop: past it, a figure is likely a slip.
func mostKgM2(crop string) float64 {
	if c, ok := catalog.GetCrop(crop); ok && crop != "napier" {
		if n := map[string]float64{"cereal": 2, "oilseed": 1, "vegetable": 15, "fruit": 15, "spice": 8, "fodder": 15, "cash": 20}[c.Category]; n > 0 {
			return n
		}
	}
	return 60
}

// harvestSanity asks about a harvest that doesn't fit the field it came from.
func (s *Store) harvestSanity(ctx context.Context, farmID string, p Plot, extra string, l PlotLog) error {
	planted, crop, status, kind := p.PlantedOn, p.CropName, p.Status, p.CropID
	for _, c := range p.Crops {
		if c.ID == extra && extra != "" {
			planted, crop, status, kind = c.PlantedOn, c.CropName, c.Status, c.CropID
		}
	}
	kg := num(l.Data, "qty_kg")
	if kg <= 0 && num(l.Data, "qty") <= 0 {
		return ask(ctx, "No amount is filled in. Save the harvest without one?")
	}
	if planted != nil && *planted != "" && l.Date < *planted {
		return ask(ctx, "%s is saved as planted on %s, after this harvest. Is the date right?", crop, dayOf(*planted))
	}
	if status == "planned" && (planted == nil || *planted == "") {
		return ask(ctx, "%s is only planned here, with no sowing date. Was it really harvested from this plot?", crop)
	}
	if p.AreaM2 > 0 && kg > 0 {
		var before float64
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(json_extract(data,'$.qty_kg')),0) FROM plot_logs WHERE farm_id=? AND plot_id=? AND type='harvest' AND voided_at IS NULL AND date>? AND date<=?`,
			farmID, p.ID, addDays(l.Date, -365), l.Date).Scan(&before); err != nil {
			return err
		}
		if kg+before > p.AreaM2*mostKgM2(kind) {
			return ask(ctx, "%s kg is more than this plot can usually give in a year. Is that right?", amountText(kg+before))
		}
	}
	return nil
}
