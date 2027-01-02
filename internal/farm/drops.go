package farm

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Early warnings: each flock's eggs, each animal's milk and what each group eats, compared with its own last weeks.
// A fall often shows before an animal looks sick. Today is left out, because its entries may not be complete.

const (
	dropRecentDays = 3  // the last days, before today
	dropUsualDays  = 14 // the days before those
	dropMinUsual   = 5  // entries needed before the usual amount is known
	dropMinRecent  = 2
)

// dropLimits is how far each may fall, in %, before it is worth a warning. Milk varies less from day to day than eggs.
var dropLimits = map[string]int{"eggs": 20, "milk": 15, "feed": 20}

// weightLimit is the loss between two weighings, in %, that is more than a full or empty stomach explains.
const weightLimit = 6

// DropSignal is one thing that fell.
type DropSignal struct {
	What   string  `json:"what"` // eggs | milk | feed | weight
	Pct    int     `json:"pct"`
	Recent float64 `json:"recent"` // a day, over the last days
	Usual  float64 `json:"usual"`
	Unit   string  `json:"unit"`
}

// Drop is a warning about one flock, animal or feed.
type Drop struct {
	SubjectType string       `json:"subject_type"`
	SubjectID   string       `json:"subject_id"`
	Tag         string       `json:"tag"`
	Label       string       `json:"label"`
	SpeciesID   string       `json:"species_id"`
	Level       string       `json:"level"` // warn | alert
	Title       string       `json:"title"`
	Detail      string       `json:"detail"`
	Checks      []string     `json:"checks"`
	Signals     []DropSignal `json:"signals"`
	inYoung     bool
}

// Watched is one flock, animal or feed the early warning follows, and how many more days of entries it needs.
type Watched struct {
	SubjectType string `json:"subject_type"`
	SubjectID   string `json:"subject_id"`
	Label       string `json:"label"`
	What        string `json:"what"`
	DaysNeeded  int    `json:"days_needed"` // 0 = it can judge
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	v = append([]float64{}, v...)
	sort.Float64s(v)
	n := len(v)
	if n%2 == 1 {
		return v[n/2]
	}
	return (v[n/2-1] + v[n/2]) / 2
}

// judgeDrop compares a day's amount over the last days with the usual one. need is how many more entries it takes.
func judgeDrop(days map[string]float64, today string) (recent, usual float64, need int) {
	var r, u []float64
	for i := 1; i <= dropRecentDays+dropUsualDays; i++ {
		v, ok := days[addDays(today, -i)]
		if !ok {
			continue
		}
		if i <= dropRecentDays {
			r = append(r, v)
		} else {
			u = append(u, v)
		}
	}
	need = max(0, dropMinUsual-len(u)) + max(0, dropMinRecent-len(r))
	if need > 0 {
		return 0, 0, need
	}
	for _, v := range r {
		recent += v
	}
	return recent / float64(len(r)), median(u), 0
}

// headsOn gives how many of a batch were alive at the end of a day, from its count changes since.
func (s *Store) headsOn(ctx context.Context, farmID, batchID string, now int, from string) (func(day string) int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT date, CAST(json_extract(data,'$._undo.count_delta') AS INTEGER) FROM events
		WHERE farm_id=? AND subject_type='batch' AND subject_id=? AND voided_at IS NULL AND date>=? AND json_extract(data,'$._undo.count_delta') IS NOT NULL`, farmID, batchID, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type change struct {
		day string
		n   int
	}
	var list []change
	for rows.Next() {
		var c change
		if err := rows.Scan(&c.day, &c.n); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return func(day string) int {
		n := now
		for _, c := range list {
			if c.day > day {
				n -= c.n
			}
		}
		return n
	}, rows.Err()
}

type dropSubject struct {
	typ, id string
}

// dropSeries adds up eggs, milk and feed by subject and day since from. Feed not logged for one flock or animal is
// followed by the feed itself.
func (s *Store) dropSeries(ctx context.Context, farmID, from string) (map[dropSubject]map[string]map[string]float64, map[string]StockItem, error) {
	out := map[dropSubject]map[string]map[string]float64{}
	add := func(k dropSubject, what, day string, v float64) {
		if out[k] == nil {
			out[k] = map[string]map[string]float64{}
		}
		if out[k][what] == nil {
			out[k][what] = map[string]float64{}
		}
		out[k][what][day] += v
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT subject_type, subject_id, json_extract(data,'$.product'), date, COALESCE(json_extract(data,'$.qty'),0) FROM events
		WHERE farm_id=? AND type='production' AND voided_at IS NULL AND date>=? AND json_extract(data,'$.product') IN ('eggs','milk')`, farmID, from)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k dropSubject
		var what, day string
		var qty float64
		if err := rows.Scan(&k.typ, &k.id, &what, &day, &qty); err != nil {
			return nil, nil, err
		}
		add(k, what, day, qty)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	stock, err := s.ListStock(ctx, farmID)
	if err != nil {
		return nil, nil, err
	}
	items := map[string]StockItem{}
	for _, it := range stock {
		if it.Kind == "feed" {
			items[it.ID] = it
		}
	}
	moves, err := s.DB.QueryContext(ctx, `SELECT item_id, link_type, link_id, date, qty FROM stock_moves WHERE farm_id=? AND direction='out' AND date>=?`, farmID, from)
	if err != nil {
		return nil, nil, err
	}
	defer moves.Close()
	for moves.Next() {
		var item, linkID, day string
		var link sql.NullString
		var qty float64
		if err := moves.Scan(&item, &link, &linkID, &day, &qty); err != nil {
			return nil, nil, err
		}
		it, ok := items[item]
		if !ok {
			continue
		}
		k := dropSubject{"stock", item}
		if link.String == "batch" || link.String == "animal" {
			if kgPer(it) <= 0 {
				continue
			}
			k, qty = dropSubject{link.String, linkID}, qty*kgPer(it)
		}
		add(k, "feed", day, qty)
	}
	return out, items, moves.Err()
}

// weightLoss compares each animal's last two weighings, when the newer is from the last 60 days. A birth in between explains a loss.
func (s *Store) weightLoss(ctx context.Context, farmID, today string) (map[string]DropSignal, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT subject_id, type, date, COALESCE(json_extract(data,'$.weight_kg'),0) FROM events
		WHERE farm_id=? AND subject_type='animal' AND type IN ('weigh','birth','abortion') AND voided_at IS NULL AND date>=? ORDER BY subject_id, date DESC, created_at DESC`, farmID, addDays(today, -180))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out, now, settled := map[string]DropSignal{}, map[string]float64{}, map[string]bool{}
	for rows.Next() {
		var id, typ, day string
		var kg float64
		if err := rows.Scan(&id, &typ, &day, &kg); err != nil {
			return nil, err
		}
		switch {
		case settled[id]:
		case typ != "weigh" || now[id] == 0 && day < addDays(today, -60):
			settled[id] = true
		case kg <= 0:
		case now[id] == 0:
			now[id] = kg
		default:
			settled[id] = true
			if pct := int(math.Round((1 - now[id]/kg) * 100)); pct >= weightLimit {
				out[id] = DropSignal{"weight", pct, round1(now[id]), round1(kg), "kg"}
			}
		}
	}
	return out, rows.Err()
}

// EarlyWarnings lists what fell below its usual amount, the worst first, and what is being followed.
func (s *Store) EarlyWarnings(ctx context.Context, farmID string) ([]Drop, []Watched, error) {
	today := s.today(farmID)
	from := addDays(today, -(dropRecentDays + dropUsualDays))
	series, items, err := s.dropSeries(ctx, farmID, from)
	if err != nil {
		return nil, nil, err
	}
	out, watched := []Drop{}, []Watched{}
	thin, err := s.weightLoss(ctx, farmID, today)
	if err != nil {
		return nil, nil, err
	}
	judge := func(d Drop, per func(day string) int, headsNow int) {
		for _, what := range []string{"eggs", "milk", "feed"} {
			days := series[dropSubject{d.SubjectType, d.SubjectID}][what]
			if len(days) == 0 {
				continue
			}
			scaled := days
			if per != nil && headsNow > 0 { // fewer birds lay fewer eggs: compare for the same number
				scaled = map[string]float64{}
				for day, v := range days {
					if n := per(day); n > 0 {
						scaled[day] = v / float64(n) * float64(headsNow)
					}
				}
			}
			recent, usual, need := judgeDrop(scaled, today)
			watched = append(watched, Watched{d.SubjectType, d.SubjectID, d.Label, what, need})
			if need > 0 || usual <= 0 {
				continue
			}
			pct := int(math.Round((1 - recent/usual) * 100))
			if pct < dropLimits[what] {
				continue
			}
			unit := map[string]string{"eggs": "eggs", "milk": "litres", "feed": "kg"}[what]
			if d.SubjectType == "stock" {
				it := items[d.SubjectID]
				if per := kgPer(it); per > 0 {
					recent, usual = recent*per, usual*per
				} else {
					unit = it.Unit
				}
			}
			d.Signals = append(d.Signals, DropSignal{what, pct, round1(recent), round1(usual), unit})
		}
		if w, ok := thin[d.SubjectID]; ok && d.SubjectType == "animal" {
			d.Signals = append(d.Signals, w)
		}
		if len(d.Signals) == 0 {
			return
		}
		tellDrop(&d)
		out = append(out, d)
	}
	animals, err := s.ListAnimals(ctx, farmID, AnimalFilter{})
	if err != nil {
		return nil, nil, err
	}
	for _, a := range animals {
		if a.Status == "dry" || !isActiveStatus(a.Status) {
			continue // drying off on purpose
		}
		judge(Drop{SubjectType: "animal", SubjectID: a.ID, Tag: a.Tag, Label: called(a.Nickname, a.Tag), SpeciesID: a.SpeciesID, inYoung: a.Status == "pregnant" || a.Status == "served"}, nil, 1)
	}
	batches, err := s.ListBatches(ctx, farmID, "", "active", "")
	if err != nil {
		return nil, nil, err
	}
	for _, b := range batches {
		if series[dropSubject{"batch", b.ID}] == nil || b.LiveCount <= 0 {
			continue
		}
		per, err := s.headsOn(ctx, farmID, b.ID, b.LiveCount, from)
		if err != nil {
			return nil, nil, err
		}
		judge(Drop{SubjectType: "batch", SubjectID: b.ID, Tag: b.Tag, Label: called(b.Name, b.Tag), SpeciesID: b.SpeciesID}, per, b.LiveCount)
	}
	ids := make([]string, 0, len(items))
	for id := range items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		judge(Drop{SubjectType: "stock", SubjectID: id, Tag: items[id].Name, Label: items[id].Name, SpeciesID: items[id].SpeciesID}, nil, 0)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Level != out[j].Level {
			return out[i].Level == "alert"
		}
		return out[i].Signals[0].Pct > out[j].Signals[0].Pct
	})
	return out, watched, nil
}

// tellDrop puts the fall in words, with what to look at first.
func tellDrop(d *Drop) {
	d.Level = "warn"
	parts, detail := []string{}, []string{}
	for _, g := range d.Signals {
		if g.Pct >= 30 || g.What == "weight" && (d.inYoung || g.Pct >= 15) {
			d.Level = "alert"
		}
		verb := map[string]string{"eggs": "laid %d%% fewer eggs", "milk": "gave %d%% less milk", "feed": "ate %d%% less feed", "weight": "lost %d%% of the weight"}[g.What]
		if d.SubjectType == "stock" {
			verb = "%d%% less is being used"
		}
		parts = append(parts, fmt.Sprintf(verb, g.Pct))
		if g.What == "weight" {
			detail = append(detail, fmt.Sprintf("weighed %s kg, was %s kg at the weighing before", strconvFloat(g.Recent), strconvFloat(g.Usual)))
			continue
		}
		detail = append(detail, fmt.Sprintf("about %s %s a day in the last days, usually %s", strconvFloat(g.Recent), g.Unit, strconvFloat(g.Usual)))
	}
	if len(d.Signals) > 1 {
		d.Level = "alert" // two things falling together are rarely chance
	}
	if d.SubjectType == "stock" {
		d.Title = d.Label + ": " + parts[0] + " than usual"
	} else {
		d.Title = d.Label + " " + strings.Join(parts, " and ")
		if d.Signals[len(d.Signals)-1].What != "weight" {
			d.Title += " than usual"
		}
	}
	text := strings.Join(detail, "; ")
	d.Detail = strings.ToUpper(text[:1]) + text[1:] + "."
	switch d.Signals[0].What {
	case "eggs":
		d.Checks = []string{"Look for sick, limp or separate birds, and for loose or green droppings", "Check that every drinker gives clean, cool water", "Check the feed: enough, dry, and not changed suddenly",
			"Think of heat, a change in light, moulting, a predator or eggs laid in hidden nests"}
	case "milk":
		d.Checks = []string{"Feel the udder for heat, swelling or pain, and look for clots in the first milk: signs of mastitis", "See if she is eating and chewing cud, and take her temperature",
			"Check water, feed and heat, and whether she may be on heat", "Call the vet the same day if the udder is hard or she has a fever"}
	case "weight":
		d.Checks = []string{"Weigh again to be sure, then feel the back and ribs for how thin the animal is", "Look at the teeth and feet, and ask the vet for a dung test for worms",
			"See if it gets its share at the trough", "Call the vet if it is dull or off its feed"}
		if d.inYoung {
			d.Checks = append([]string{"Call the vet: losing weight while carrying young can turn into twin lamb disease or ketosis within days"}, d.Checks...)
		}
	default:
		d.Checks = []string{"Look for animals that stand apart, are dull or have loose droppings", "Smell and look at the feed: damp, mouldy or changed feed is left uneaten",
			"Check the drinkers: animals that can't drink stop eating", "Hot days cut appetite: feed in the cool hours"}
	}
}
