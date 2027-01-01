package farm

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Slice is one part of the deaths, e.g. one age group or one shed.
type Slice struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// DeathReport shows when, where, at what age and of what animals died or had to be culled.
type DeathReport struct {
	Days     int           `json:"days"`
	Total    int           `json:"total"`
	Kept     int           `json:"kept"` // alive now, with those that died
	Pct      float64       `json:"pct"`
	Species  []Slice       `json:"species"`
	Ages     []Slice       `json:"ages"`
	Places   []Slice       `json:"places"`
	Causes   []Slice       `json:"causes"`
	Months   []Slice       `json:"months"` // oldest first, months without deaths included
	Patterns []Insight     `json:"patterns"`
	Flocks   []FlockDeaths `json:"flocks"`
}

// FlockDeaths is one flock's losses.
type FlockDeaths struct {
	BatchID string  `json:"batch_id"`
	Label   string  `json:"label"`
	Count   int     `json:"count"`
	Of      int     `json:"of"`
	Pct     float64 `json:"pct"`
	Last7   int     `json:"last_7"`
}

// Insight is something the records show and what to do about it.
type Insight struct {
	Icon   string `json:"icon"`
	Level  string `json:"level"` // good | info | warn
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

func ageBand(days int) string {
	switch {
	case days < 0:
		return "Age not known"
	case days < 21:
		return "First 3 weeks"
	case days < 90:
		return "3 weeks to 3 months"
	case days < 365:
		return "3 months to a year"
	}
	return "Over a year"
}

func slices(m map[string]int) []Slice {
	out := []Slice{}
	for k, v := range m {
		out = append(out, Slice{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Deaths looks for patterns in the deaths and culls of the last days. species may be "" for all.
func (s *Store) Deaths(ctx context.Context, farmID, species string, days int) (DeathReport, error) {
	if days <= 0 {
		days = 365
	}
	today := s.today(farmID)
	from := addDays(today, -days+1)
	rep := DeathReport{Days: days, Patterns: []Insight{}, Flocks: []FlockDeaths{}, Months: []Slice{}}
	rows, err := s.DB.QueryContext(ctx, `SELECT e.subject_type, e.subject_id, e.date, CASE e.subject_type WHEN 'batch' THEN CAST(COALESCE(json_extract(e.data,'$.count'),1) AS INTEGER) ELSE 1 END,
			TRIM(COALESCE(json_extract(e.data,'$.cause'),'')), COALESCE(a.species_id,b.species_id,''), COALESCE(a.dob, b.born_on, b.start_date, ''),
			COALESCE(NULLIF(l.name,''), l.code, ''), COALESCE(NULLIF(b.name,''), b.tag, ''), COALESCE(b.live_count,0), COALESCE(b.tag,'')
		FROM events e LEFT JOIN animals a ON e.subject_type='animal' AND a.id=e.subject_id LEFT JOIN batches b ON e.subject_type='batch' AND b.id=e.subject_id
			LEFT JOIN locations l ON l.id=COALESCE(a.location_id,b.location_id)
		WHERE e.farm_id=? AND e.type IN ('death','cull') AND e.voided_at IS NULL AND e.date>=? ORDER BY e.date`, farmID, from)
	if err != nil {
		return rep, err
	}
	defer rows.Close()
	sp, ages, places, causes, months := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	flocks := map[string]*FlockDeaths{}
	for rows.Next() {
		var typ, id, day, cause, kind, born, place, name, tag string
		var n, live int
		if err := rows.Scan(&typ, &id, &day, &n, &cause, &kind, &born, &place, &name, &live, &tag); err != nil {
			return rep, err
		}
		if species != "" && kind != species {
			continue
		}
		rep.Total += n
		sp[kind] += n
		age := -1
		if born != "" && born <= day {
			age = daysBetween(born, day)
		}
		ages[ageBand(age)] += n
		if place == "" {
			place = "No shed recorded"
		}
		places[place] += n
		if cause == "" {
			cause = "Not known"
		} else {
			cause = strings.ToUpper(cause[:1]) + cause[1:]
		}
		causes[cause] += n
		months[day[:7]] += n
		if typ == "batch" {
			f := flocks[id]
			if f == nil {
				f = &FlockDeaths{BatchID: id, Label: called(name, tag), Of: live}
				flocks[id] = f
			}
			f.Count += n
			f.Of += n
			if day > addDays(today, -7) {
				f.Last7 += n
			}
		}
	}
	if err := rows.Err(); err != nil {
		return rep, err
	}
	counts, err := s.HeadCounts(ctx, farmID)
	if err != nil {
		return rep, err
	}
	for id, c := range counts {
		if species == "" || id == species {
			rep.Kept += c.Total
		}
	}
	rep.Kept += rep.Total
	if rep.Kept > 0 {
		rep.Pct = round1(float64(rep.Total) / float64(rep.Kept) * 100)
	}
	rep.Species, rep.Ages, rep.Places, rep.Causes = slices(sp), slices(ages), slices(places), slices(causes)
	first, _ := time.Parse("2006-01", from[:7])
	for m := first; m.Format("2006-01") <= today[:7]; m = m.AddDate(0, 1, 0) {
		k := m.Format("2006-01")
		rep.Months = append(rep.Months, Slice{k, months[k]})
	}
	for _, f := range flocks {
		if f.Of > 0 {
			f.Pct = round1(float64(f.Count) / float64(f.Of) * 100)
		}
		rep.Flocks = append(rep.Flocks, *f)
	}
	sort.Slice(rep.Flocks, func(i, j int) bool { return rep.Flocks[i].Pct > rep.Flocks[j].Pct })
	country, _, _, err := s.FarmPlace(ctx, farmID)
	if err != nil {
		return rep, err
	}
	rep.findPatterns(country == "IN") // the seasons are India's
	return rep, nil
}

func (r *DeathReport) findPatterns(india bool) {
	add := func(icon, level, title, detail string) {
		r.Patterns = append(r.Patterns, Insight{icon, level, title, detail})
	}
	if r.Total == 0 {
		add("✅", "good", "No deaths recorded", "Nothing to look into. Record each death with its cause, and patterns will show here.")
		return
	}
	for _, f := range r.Flocks {
		if deathsHigh(f.Last7, f.Of-f.Count+f.Last7) {
			add("🚨", "warn", fmt.Sprintf("%s lost %d in the last 7 days", f.Label, f.Last7), "That is more than normal. Keep them apart from the rest, burn or bury the dead deeply, and ask a vet to examine a fresh body.")
		}
	}
	if r.Total < 3 {
		add("📒", "info", "Too few deaths to show a pattern", "Three or more are needed before age, place or season says anything.")
		return
	}
	share := func(list []Slice, skip ...string) (Slice, int) {
		for _, x := range list {
			hidden := false
			for _, k := range skip {
				hidden = hidden || x.Name == k
			}
			if !hidden {
				return x, x.Count * 100 / r.Total
			}
		}
		return Slice{}, 0
	}
	if x, pct := share(r.Ages, "Age not known"); pct >= 50 && len(r.Ages) > 1 {
		switch x.Name {
		case "First 3 weeks":
			add("🐣", "warn", fmt.Sprintf("%d of %d died in their first 3 weeks", x.Count, r.Total), "Check brooding warmth first: young that crowd under the lamp are cold. Keep the floor dry, stop draughts, and give the first vaccines on time.")
		case "3 weeks to 3 months":
			add("🌱", "warn", fmt.Sprintf("%d of %d died between 3 weeks and 3 months", x.Count, r.Total), "This is the age of coccidiosis and worms. Keep litter dry, give more room, and ask the vet about deworming.")
		default:
			add("🐓", "info", fmt.Sprintf("%d of %d deaths were in the age group %s", x.Count, r.Total, strings.ToLower(x.Name)), "Grown animals seldom die of brooding faults. Look at disease, predators, heat and old age.")
		}
	}
	if x, pct := share(r.Places, "No shed recorded"); pct >= 60 && len(r.Places) > 1 {
		add("🏠", "warn", fmt.Sprintf("%d of %d died in %s", x.Count, r.Total, x.Name), "Clean and disinfect it, let it dry, and check air, crowding, damp and gaps for rats and snakes before new animals go in.")
	}
	if x, pct := share(r.Causes, "Not known"); pct >= 40 && x.Count >= 2 {
		add("🔎", "warn", fmt.Sprintf("%s caused %d of %d deaths", x.Name, x.Count, r.Total), "Deal with this one cause first: it will save the most animals.")
	}
	for _, x := range r.Causes {
		if x.Name == "Not known" && x.Count*2 >= r.Total {
			add("❓", "info", fmt.Sprintf("The cause of %d of %d deaths isn't known", x.Count, r.Total), "Note what you saw, even a guess. For a sudden death, a vet can examine the body.")
		}
	}
	seasons := map[string]int{}
	for _, m := range r.Months {
		seasons[season(m.Name[5:])] += m.Count
	}
	if x, pct := share(slices(seasons)); india && pct >= 60 && r.Days >= 300 {
		tip := map[string]string{"the hot months (March to May)": "Give shade, cool water and air before next summer, and feed in the cool hours.",
			"the monsoon (June to September)":              "Keep the roof tight and the floor dry, and store feed off the ground. Vaccinate before the rains.",
			"the north-east monsoon (October to December)": "Keep the roof tight and the floor dry, and close the windward side. Vaccinate before the rains.",
			"the cool months (January and February)":       "Close the side openings at night and give extra warmth to the young."}[x.Name]
		add("🌦️", "warn", fmt.Sprintf("%d of %d died in %s", x.Count, r.Total, x.Name), tip)
	}
	if len(r.Patterns) == 0 {
		add("📒", "info", "No clear pattern", "The deaths are spread over ages, places and months. Keep recording the cause of each.")
	}
}

func season(month string) string {
	switch month {
	case "03", "04", "05":
		return "the hot months (March to May)"
	case "06", "07", "08", "09":
		return "the monsoon (June to September)"
	case "10", "11", "12":
		return "the north-east monsoon (October to December)"
	}
	return "the cool months (January and February)"
}

// deathsHigh is true when a week's deaths are more than chance: at least two, and 3% of the flock.
// After the first three weeks about 1% a month is normal (University of Missouri Extension, G8904).
func deathsHigh(n, of int) bool { return n >= 2 && of > 0 && float64(n)/float64(of) >= 0.03 }
