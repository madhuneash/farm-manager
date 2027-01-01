package farm

import (
	"context"
	"fmt"
	"math"
	"sort"
)

// Earner is one animal or flock with what it earned, what it cost and what that suggests.
type Earner struct {
	SubjectType  string  `json:"subject_type"`
	SubjectID    string  `json:"subject_id"`
	Label        string  `json:"label"`
	SpeciesID    string  `json:"species_id"`
	Head         int     `json:"head"`
	Income       int64   `json:"income"`
	Costs        int64   `json:"costs"`
	Net          int64   `json:"net"`
	NetHeadMonth int64   `json:"net_head_month"` // for each animal and month
	Product      string  `json:"product,omitempty"`
	Unit         string  `json:"unit,omitempty"`
	Qty          float64 `json:"qty,omitempty"`
	CostPerUnit  int64   `json:"cost_per_unit,omitempty"`
	PerHeadDay   float64 `json:"per_head_day,omitempty"`
	Against      int     `json:"against,omitempty"` // its yield as % of the others of its kind
	Verdict      string  `json:"verdict"`           // breed | keep | watch | sell | early
	Why          string  `json:"why"`
}

// EarnersReport ranks what is on the farm now.
type EarnersReport struct {
	Days     int      `json:"days"`
	Currency string   `json:"currency"`
	Items    []Earner `json:"items"`
	Loose    int64    `json:"loose_income"` // milk and egg money that couldn't be tied to an animal: no yield logged
}

// Earners works out, for each animal and flock now on the farm, what the last days brought and cost. Milk and egg money
// entered for the whole farm is shared by the litres and eggs each one gave, and shared running costs by head count.
func (s *Store) Earners(ctx context.Context, farmID, currency string, days int) (EarnersReport, error) {
	if days <= 0 {
		days = 90
	}
	today := s.today(farmID)
	from := addDays(today, -days+1)
	rep := EarnersReport{Days: days, Currency: currency, Items: []Earner{}}

	type who struct {
		Earner
		since string // on the farm, or old enough, since
		young bool
		rest  string // why it gives nothing now
	}
	list := []*who{}
	at := map[string]*who{}
	animals, err := s.ListAnimals(ctx, farmID, AnimalFilter{})
	if err != nil {
		return rep, err
	}
	growth, err := s.FarmGrowth(ctx, farmID)
	if err != nil {
		return rep, err
	}
	growing := map[string]bool{}
	for _, g := range growth {
		if g.Next != nil {
			growing[g.SubjectType+"|"+g.SubjectID] = true
		}
	}
	for _, a := range animals {
		if !isActiveStatus(a.Status) {
			continue
		}
		w := &who{Earner: Earner{SubjectType: "animal", SubjectID: a.ID, Label: called(a.Nickname, a.Tag), SpeciesID: a.SpeciesID, Head: 1}, since: a.CreatedAt[:min(10, len(a.CreatedAt))]}
		if a.DOB != nil && *a.DOB > w.since {
			w.since = *a.DOB
		}
		w.young = growing["animal|"+a.ID]
		switch {
		case a.SpeciesID == "dog" || a.SpeciesID == "horse":
			w.rest = "Kept for its work, so money alone doesn't judge it."
		case a.Status == "pregnant" || a.Status == "served" || a.Status == "dry":
			w.rest = "Between births. Judge her after she gives birth again."
		case a.Sex == "male":
			w.rest = "A male earns through his young. Judge him by them."
		}
		list = append(list, w)
	}
	batches, err := s.ListBatches(ctx, farmID, "", "active", "")
	if err != nil {
		return rep, err
	}
	for _, b := range batches {
		if b.LiveCount <= 0 || b.Stage == "incubating" {
			continue
		}
		w := &who{Earner: Earner{SubjectType: "batch", SubjectID: b.ID, Label: called(b.Name, b.Tag), SpeciesID: b.SpeciesID, Head: b.LiveCount}, since: b.StartDate}
		w.young = b.Stage == "brooding" || b.Stage == "growing" || growing["batch|"+b.ID] && b.Stage != "laying"
		list = append(list, w)
	}
	for _, w := range list {
		at[w.SubjectType+"|"+w.SubjectID] = w
	}
	// An animal added to the app later, with its older entries typed in, counts from its first entry.
	first, err := s.DB.QueryContext(ctx, `SELECT subject_id, MIN(date) FROM events WHERE farm_id=? AND subject_type='animal' AND voided_at IS NULL GROUP BY subject_id`, farmID)
	if err != nil {
		return rep, err
	}
	for first.Next() {
		var id, day string
		if err := first.Scan(&id, &day); err != nil {
			first.Close()
			return rep, err
		}
		if w := at["animal|"+id]; w != nil && day != "" && day < w.since {
			w.since = day
		}
	}
	if err := first.Err(); err != nil {
		return rep, err
	}

	// What each gave, and the totals to share the milk and egg money by.
	type key struct{ species, product string }
	given := map[key]float64{}
	rows, err := s.DB.QueryContext(ctx, `SELECT e.subject_type, e.subject_id, json_extract(e.data,'$.product'), SUM(COALESCE(json_extract(e.data,'$.qty'),0)), COALESCE(a.species_id,b.species_id,'')
		FROM events e LEFT JOIN animals a ON e.subject_type='animal' AND a.id=e.subject_id LEFT JOIN batches b ON e.subject_type='batch' AND b.id=e.subject_id
		WHERE e.farm_id=? AND e.type='production' AND e.voided_at IS NULL AND e.date>=? AND e.date<=? AND json_extract(e.data,'$.product') IN ('eggs','milk') GROUP BY 1,2,3`, farmID, from, today)
	if err != nil {
		return rep, err
	}
	for rows.Next() {
		var typ, id, product, species string
		var qty float64
		if err := rows.Scan(&typ, &id, &product, &qty, &species); err != nil {
			rows.Close()
			return rep, err
		}
		given[key{species, product}] += qty
		given[key{"", product}] += qty
		if w := at[typ+"|"+id]; w != nil && qty > w.Qty {
			w.Product, w.Qty, w.Unit = product, round1(qty), map[string]string{"eggs": "egg", "milk": "litre"}[product]
		}
	}
	if err := rows.Err(); err != nil {
		return rep, err
	}
	rows.Close()

	money, err := s.ListMoney(ctx, farmID, MoneyFilter{})
	if err != nil {
		return rep, err
	}
	al, err := s.newAllocator(ctx, farmID)
	if err != nil {
		return rep, err
	}
	for _, m := range money {
		if m.Currency != currency || m.Date < from || m.Date > today || m.Kind == "setup" {
			continue
		}
		if m.LinkType == "animal" || m.LinkType == "batch" {
			if w := at[m.LinkType+"|"+m.LinkID]; w != nil {
				if m.Kind == "income" {
					w.Income += m.AmountMinor
				} else {
					w.Costs += m.AmountMinor
				}
			}
			continue
		}
		if m.LinkType != "species" && m.LinkType != "location" && m.LinkType != "farm" {
			continue
		}
		if m.Kind == "income" {
			if m.Category != "milk" && m.Category != "eggs" {
				continue // a subsidy or manure isn't one animal's doing
			}
			k := key{"", m.Category}
			if m.LinkType == "species" {
				k.species = m.LinkID
			}
			if given[k] <= 0 {
				rep.Loose += m.AmountMinor
				continue
			}
			for _, w := range list {
				if w.Product == m.Category && (k.species == "" || k.species == w.SpeciesID) {
					w.Income += int64(math.Round(float64(m.AmountMinor) * w.Qty / given[k]))
				}
			}
			continue
		}
		parts := al.allocate(m)
		for _, w := range list {
			if n := al.farmWeights[w.SpeciesID]; n > 0 {
				w.Costs += parts[w.SpeciesID] * int64(w.Head) / int64(n)
			}
		}
	}

	// Yield against the others of its kind.
	yields := map[key][]float64{}
	spans := map[*who]int{}
	for _, w := range list {
		start := max(from, w.since)
		spans[w] = max(1, daysBetween(start, today)+1)
		if w.Qty > 0 {
			w.PerHeadDay = math.Round(w.Qty/float64(w.Head)/float64(spans[w])*100) / 100
			yields[key{w.SpeciesID, w.Product}] = append(yields[key{w.SpeciesID, w.Product}], w.PerHeadDay)
		}
	}
	for _, w := range list {
		w.Net = w.Income - w.Costs
		w.NetHeadMonth = int64(math.Round(float64(w.Net) / float64(w.Head) / float64(spans[w]) * 30))
		if w.Qty > 0 && w.Costs > 0 {
			w.CostPerUnit = int64(math.Round(float64(w.Costs) / w.Qty))
		}
		if same := yields[key{w.SpeciesID, w.Product}]; w.Qty > 0 && len(same) > 1 {
			sum := 0.0
			for _, v := range same {
				sum += v
			}
			if others := (sum - w.PerHeadDay) / float64(len(same)-1); others > 0 {
				w.Against = int(math.Round(w.PerHeadDay / others * 100))
			}
		}
		judgeEarner(&w.Earner, w.young, w.rest, spans[w])
		rep.Items = append(rep.Items, w.Earner)
	}
	sort.SliceStable(rep.Items, func(i, j int) bool {
		a, b := rep.Items[i], rep.Items[j]
		if (a.Verdict == "early") != (b.Verdict == "early") {
			return b.Verdict == "early"
		}
		return a.NetHeadMonth > b.NetHeadMonth
	})
	return rep, nil
}

func judgeEarner(e *Earner, young bool, rest string, days int) {
	say := func(v, why string, args ...any) { e.Verdict, e.Why = v, fmt.Sprintf(why, args...) }
	many := e.Head > 1
	pick := func(one, more string) string {
		if many {
			return more
		}
		return one
	}
	switch {
	case young && e.Income == 0:
		say("early", "Still growing: it costs money before it earns.")
	case rest != "" && e.Net <= 0:
		say("early", "%s", rest)
	case days < 30:
		say("early", "Days of records so far: %d. A month is needed.", days)
	case e.Income == 0 && e.Costs == 0:
		say("early", "Nothing is recorded yet. Log eggs, milk, sales and feed costs to judge it.")
	case e.Income == 0 && e.Qty > 0:
		say("early", "It gives %s, but no money from them is recorded. Add what you sell, or their value at home.", map[string]string{"egg": "eggs", "litre": "milk"}[e.Unit])
	case e.Net < 0 && e.Against > 0 && e.Against < 80:
		say("sell", "It costs more than it brings and gives %d%% less than the others of its kind. %s", 100-e.Against, pick("Think of selling it.", "Think of selling these first."))
	case e.Net < 0:
		say("watch", "It costs more than it brings. Feed is usually the biggest cost: check for waste, or ask a better price.")
	case e.Against >= 115:
		say("breed", "It pays its way and gives %d%% more than the others of its kind. Breed from %s.", e.Against-100, pick("it", "these"))
	case e.Against > 0 && e.Against < 70:
		say("watch", "It pays its way, but gives %d%% less than the others of its kind. See if age, health or feed explains it.", 100-e.Against)
	default:
		say("keep", "It brings more than it costs.")
	}
}
