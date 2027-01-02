package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Vaccination plan: the country's (and state's) schedule from the catalog, with the farm's own changes,
// applied to every animal and batch on the farm from its date of birth or hatch.

// FarmVaccine is one vaccine of the farm's schedule, with whether the farm uses it.
type FarmVaccine struct {
	catalog.Vaccine
	Enabled bool   `json:"enabled"`
	Edited  bool   `json:"edited,omitempty"` // a built-in one the farm changed
	Origin  string `json:"origin"`           // builtin | custom | agent
	Status  string `json:"status"`           // active | suggested (from the agent, waiting for a manager)
	Own     string `json:"own,omitempty"`    // in a batch's or animal's own schedule: "changed" for it, or "only" it gets it
}

// VaccineDose is the next dose of one vaccine for one animal or batch.
type VaccineDose struct {
	Unrecorded bool     `json:"unrecorded,omitempty"` // old enough to have had it before it came, and nobody has said
	VaccineID  string   `json:"vaccine_id"`
	Name       string   `json:"name"`
	Disease    string   `json:"disease"`
	Controls   string   `json:"controls"`
	Dose       string   `json:"dose"` // first dose | booster | repeat
	Due        string   `json:"due,omitempty"`
	DaysLeft   int      `json:"days_left"`
	Status     string   `json:"status"` // overdue | due | soon | upcoming | done | not_recorded | too_old
	Given      []string `json:"given,omitempty"`
	Note       string   `json:"note,omitempty"`
	Verified   bool     `json:"verified"`
}

// SubjectVaccines is the plan for one animal or batch.
type SubjectVaccines struct {
	SubjectType string        `json:"subject_type"`
	SubjectID   string        `json:"subject_id"`
	Tag         string        `json:"tag"`
	Name        string        `json:"name,omitempty"`
	SpeciesID   string        `json:"species_id"`
	Sex         string        `json:"sex,omitempty"`
	Count       int           `json:"count"`
	Born        string        `json:"born,omitempty"`
	BornAssumed bool          `json:"born_assumed,omitempty"` // a batch with no hatch date: its start date is used
	AgeDays     int           `json:"age_days"`
	Doses       []VaccineDose `json:"doses"`
}

// VaccinePlan is the whole farm's plan.
type VaccinePlan struct {
	Schedule catalog.Schedule  `json:"schedule"`
	Vaccines []FarmVaccine     `json:"vaccines"`
	Subjects []SubjectVaccines `json:"subjects"`
	// Own holds, for each batch and animal ("type|id") with a schedule of its own, only the vaccines that differ from the farm's list.
	Own         map[string][]FarmVaccine `json:"own"`
	NoBirthDate []string                 `json:"no_birth_date"` // animals with no date of birth: they can't be planned
	Today       string                   `json:"today"`
}

// recentGiven is how long a one-off dose may go unrecorded before the plan stops calling it overdue and
// asks instead whether it was given: bought animals often had their early doses elsewhere.
const recentGiven = 60

// FarmPlace returns the farm's country, state (region) and district.
func (s *Store) FarmPlace(ctx context.Context, farmID string) (country, region, district string, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT f.country, f.region, COALESCE(l.district,'') FROM farms f LEFT JOIN land l ON l.farm_id=f.id WHERE f.id=?`, farmID).
		Scan(&country, &region, &district)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

// FarmVaccines returns the farm's schedule: the built-in one for its country and state plus its own changes.
func (s *Store) FarmVaccines(ctx context.Context, farmID string) (catalog.Schedule, []FarmVaccine, error) {
	country, region, _, err := s.FarmPlace(ctx, farmID)
	if err != nil {
		return catalog.Schedule{}, nil, err
	}
	sched := catalog.VaccineSchedule(country, region)
	type row struct {
		enabled        bool
		origin, status string
		data           string
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT vaccine_id, enabled, origin, status, data FROM farm_vaccines WHERE farm_id=? ORDER BY updated_at`, farmID)
	if err != nil {
		return sched, nil, err
	}
	defer rows.Close()
	own := map[string]row{}
	var order []string
	for rows.Next() {
		var id string
		var r row
		if err := rows.Scan(&id, &r.enabled, &r.origin, &r.status, &r.data); err != nil {
			return sched, nil, err
		}
		own[id] = r
		order = append(order, id)
	}
	if err := rows.Err(); err != nil {
		return sched, nil, err
	}
	var out []FarmVaccine
	builtin := map[string]bool{}
	for _, v := range sched.Vaccines {
		builtin[v.ID] = true
		fv := FarmVaccine{Vaccine: v, Enabled: !v.RiskBased, Origin: "builtin", Status: "active"}
		if r, ok := own[v.ID]; ok {
			fv.Enabled = r.enabled
			var own catalog.Vaccine
			if json.Unmarshal([]byte(r.data), &own) == nil && own.Name != "" {
				own.ID = v.ID
				fv.Vaccine, fv.Edited = own, true
			}
		}
		out = append(out, fv)
	}
	for _, id := range order {
		r := own[id]
		if builtin[id] || r.origin == "builtin" {
			continue
		}
		var v catalog.Vaccine
		if err := json.Unmarshal([]byte(r.data), &v); err != nil || v.Name == "" {
			continue
		}
		v.ID, v.Custom = id, true
		out = append(out, FarmVaccine{Vaccine: v, Enabled: r.enabled && r.status == "active", Origin: r.origin, Status: r.status})
	}
	return sched, out, nil
}

// SetFarmVaccine turns a vaccine on or off for the farm.
func (s *Store) SetFarmVaccine(ctx context.Context, farmID, userID, vaccineID string, enabled bool) error {
	_, list, err := s.FarmVaccines(ctx, farmID)
	if err != nil {
		return err
	}
	var found *FarmVaccine
	for i := range list {
		if list[i].ID == vaccineID {
			found = &list[i]
		}
	}
	if found == nil {
		return ErrNotFound
	}
	if found.Origin == "builtin" {
		_, err = s.DB.ExecContext(ctx, `INSERT INTO farm_vaccines(id,farm_id,vaccine_id,enabled,origin,status,data,updated_by,updated_at) VALUES (?,?,?,?,'builtin','active','{}',?,?)
			ON CONFLICT(farm_id,vaccine_id) DO UPDATE SET enabled=excluded.enabled, updated_by=excluded.updated_by, updated_at=excluded.updated_at`,
			NewID(), farmID, vaccineID, enabled, userID, s.stamp())
	} else {
		// Turning on a suggestion from the agent accepts it.
		_, err = s.DB.ExecContext(ctx, `UPDATE farm_vaccines SET enabled=?, status=CASE WHEN ? THEN 'active' ELSE status END, updated_by=?, updated_at=? WHERE farm_id=? AND vaccine_id=?`,
			enabled, enabled, userID, s.stamp(), farmID, vaccineID)
	}
	if err != nil {
		return err
	}
	return s.Audit(ctx, s.DB, farmID, userID, "vaccine.set", "vaccine", vaccineID, fmt.Sprint(enabled))
}

// cleanVaccine checks a vaccine typed in by the farm.
func cleanVaccine(v catalog.Vaccine) (catalog.Vaccine, error) {
	v.Name, v.Disease = clipRunes(strings.TrimSpace(v.Name), 120), clipRunes(strings.TrimSpace(v.Disease), 160)
	v.Controls, v.Note = clipRunes(strings.TrimSpace(v.Controls), 400), clipRunes(strings.TrimSpace(v.Note), 600)
	if v.Name == "" || v.Disease == "" {
		return v, Invalid("give the vaccine's name and the disease it prevents")
	}
	var known []string
	for _, sp := range v.Species {
		if _, ok := catalog.Get(sp); ok {
			known = append(known, sp)
		}
	}
	if len(known) == 0 {
		return v, Invalid("choose which animals get it")
	}
	v.Species = known
	if v.Sex != "" && v.Sex != "female" && v.Sex != "male" {
		return v, Invalid("sex must be female, male or empty")
	}
	if v.FirstAge < 1 || v.FirstAge > 3650 || v.Booster < 0 || v.Booster > 730 || v.Repeat < 0 || v.Repeat > 3650 || v.UntilAge < 0 || (v.UntilAge > 0 && v.UntilAge < v.FirstAge) {
		return v, Invalid("check the ages and intervals (in days)")
	}
	for _, m := range v.Months {
		if m < 1 || m > 12 {
			return v, Invalid("months must be 1 to 12")
		}
	}
	var src []string
	for _, u := range v.Sources {
		if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
			src = append(src, clipRunes(u, 500))
		}
		if len(src) == 6 {
			break
		}
	}
	v.Sources = src
	return v, nil
}

// UpdateFarmVaccine changes a vaccine's name, ages and intervals. A built-in one keeps its source and can be
// put back as it was with RemoveFarmVaccine.
func (s *Store) UpdateFarmVaccine(ctx context.Context, farmID, userID, vaccineID string, v catalog.Vaccine) error {
	_, list, err := s.FarmVaccines(ctx, farmID)
	if err != nil {
		return err
	}
	for _, cur := range list {
		if cur.ID != vaccineID {
			continue
		}
		if len(v.Sources) == 0 {
			v.Sources = cur.Sources
		}
		if v, err = cleanVaccine(v); err != nil {
			return err
		}
		v.ID, v.Verified, v.Custom, v.RiskBased, v.RegionNote = "", false, cur.Origin != "builtin", cur.RiskBased, ""
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if cur.Origin == "builtin" {
			_, err = s.DB.ExecContext(ctx, `INSERT INTO farm_vaccines(id,farm_id,vaccine_id,enabled,origin,status,data,updated_by,updated_at) VALUES (?,?,?,?,'builtin','active',?,?,?)
				ON CONFLICT(farm_id,vaccine_id) DO UPDATE SET data=excluded.data, updated_by=excluded.updated_by, updated_at=excluded.updated_at`,
				NewID(), farmID, vaccineID, cur.Enabled, string(raw), userID, s.stamp())
		} else {
			_, err = s.DB.ExecContext(ctx, `UPDATE farm_vaccines SET data=?, updated_by=?, updated_at=? WHERE farm_id=? AND vaccine_id=?`, string(raw), userID, s.stamp(), farmID, vaccineID)
		}
		if err != nil {
			return err
		}
		return s.Audit(ctx, s.DB, farmID, userID, "vaccine.edit", "vaccine", vaccineID, v.Name)
	}
	return ErrNotFound
}

// AddFarmVaccine adds a vaccine of the farm's own (origin custom) or one suggested by the agent (origin
// agent, which waits for a manager to turn it on).
func (s *Store) AddFarmVaccine(ctx context.Context, farmID, userID, origin string, v catalog.Vaccine) (FarmVaccine, error) {
	v, err := cleanVaccine(v)
	if err != nil {
		return FarmVaccine{}, err
	}
	v.Custom, v.Verified = true, false
	status, enabled := "active", true
	if origin == "agent" {
		status, enabled = "suggested", false
	} else {
		origin = "custom"
	}
	id := "own_" + NewID()[:10]
	raw, err := json.Marshal(v)
	if err != nil {
		return FarmVaccine{}, err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO farm_vaccines(id,farm_id,vaccine_id,enabled,origin,status,data,updated_by,updated_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		NewID(), farmID, id, enabled, origin, status, string(raw), userID, s.stamp()); err != nil {
		return FarmVaccine{}, err
	}
	_ = s.Audit(ctx, s.DB, farmID, userID, "vaccine.add", "vaccine", id, v.Name)
	v.ID = id
	return FarmVaccine{Vaccine: v, Enabled: enabled, Origin: origin, Status: status}, nil
}

// RemoveFarmVaccine deletes one of the farm's own or suggested vaccines. A built-in one the farm changed goes
// back to the official schedule.
func (s *Store) RemoveFarmVaccine(ctx context.Context, farmID, userID, vaccineID string) error {
	back, err := s.DB.ExecContext(ctx, `UPDATE farm_vaccines SET data='{}', updated_by=?, updated_at=? WHERE farm_id=? AND vaccine_id=? AND origin='builtin' AND data<>'{}'`, userID, s.stamp(), farmID, vaccineID)
	if err != nil {
		return err
	}
	if n, _ := back.RowsAffected(); n > 0 {
		return s.Audit(ctx, s.DB, farmID, userID, "vaccine.reset", "vaccine", vaccineID, "")
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM farm_vaccines WHERE farm_id=? AND vaccine_id=? AND origin<>'builtin'`, farmID, vaccineID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return s.Audit(ctx, s.DB, farmID, userID, "vaccine.remove", "vaccine", vaccineID, "")
}

// VaccinePlan works out the next dose of every vaccine for every animal and batch on the farm.
func (s *Store) VaccinePlan(ctx context.Context, farmID string) (VaccinePlan, error) {
	today := s.today(farmID)
	sched, vaccines, err := s.FarmVaccines(ctx, farmID)
	if err != nil {
		return VaccinePlan{}, err
	}
	plan := VaccinePlan{Schedule: sched, Vaccines: vaccines, Subjects: []SubjectVaccines{}, Own: map[string][]FarmVaccine{}, NoBirthDate: []string{}, Today: today}

	given, err := s.givenDoses(ctx, farmID)
	if err != nil {
		return plan, err
	}
	changes, err := s.ownChanges(ctx, farmID)
	if err != nil {
		return plan, err
	}
	// own is the schedule of one batch or animal, and whether it differs from the farm's. One that differs stays in
	// the plan even with every vaccine off, so they can be found and turned on again.
	own := func(subject, species string) ([]FarmVaccine, bool) {
		list := ownList(vaccines, species, changes[subject])
		for _, v := range list {
			if v.Own != "" {
				plan.Own[subject] = append(plan.Own[subject], v)
			}
		}
		return list, len(plan.Own[subject]) > 0
	}
	animals, err := s.ListAnimals(ctx, farmID, AnimalFilter{})
	if err != nil {
		return plan, err
	}
	for _, a := range animals {
		list, differs := own("animal|"+a.ID, a.SpeciesID)
		if !differs && !hasVaccines(list, a.SpeciesID) {
			continue
		}
		if a.DOB == nil || *a.DOB == "" {
			plan.NoBirthDate = append(plan.NoBirthDate, a.Tag)
			continue
		}
		sv := SubjectVaccines{SubjectType: "animal", SubjectID: a.ID, Tag: a.Tag, Name: a.Nickname, SpeciesID: a.SpeciesID, Sex: a.Sex, Count: 1, Born: *a.DOB}
		sv.AgeDays = daysBetween(sv.Born, today)
		sv.Doses = dosesFor(list, a.SpeciesID, a.Sex, sv.Born, today, given["animal|"+a.ID])
		sinceAdded(sv.Doses, a.CreatedAt, today)
		plan.Subjects = append(plan.Subjects, sv)
	}
	batches, err := s.ListBatches(ctx, farmID, "", "", "")
	if err != nil {
		return plan, err
	}
	for _, b := range batches {
		list, differs := own("batch|"+b.ID, b.SpeciesID)
		if (!differs && !hasVaccines(list, b.SpeciesID)) || b.LiveCount == 0 {
			continue
		}
		sv := SubjectVaccines{SubjectType: "batch", SubjectID: b.ID, Tag: b.Tag, Name: b.Name, SpeciesID: b.SpeciesID, Count: b.LiveCount, Born: b.StartDate, BornAssumed: true}
		if b.BornOn != nil && *b.BornOn != "" {
			sv.Born, sv.BornAssumed = *b.BornOn, false
		}
		sv.AgeDays = daysBetween(sv.Born, today)
		sv.Doses = dosesFor(list, b.SpeciesID, "", sv.Born, today, given["batch|"+b.ID])
		sinceAdded(sv.Doses, b.CreatedAt, today)
		plan.Subjects = append(plan.Subjects, sv)
	}
	return plan, nil
}

// sinceAdded keeps a grown animal that is new in the app from being years late with every vaccine: what it was given
// before is not known, so a first dose that fell before it was added is asked for a week after it was added.
func sinceAdded(doses []VaccineDose, created, today string) {
	if len(created) < 10 {
		return
	}
	added := created[:10]
	for i := range doses {
		d := &doses[i]
		if len(d.Given) > 0 || d.Status != "overdue" || daysBetween(d.Due, added) <= recentGiven {
			continue
		}
		d.Due, d.Unrecorded = addDays(added, 7), true
		d.DaysLeft = daysBetween(today, d.Due)
		if d.DaysLeft >= 0 {
			d.Status = "due"
		}
		d.Note = strings.TrimSpace("No dose is written down yet. If it was given before, record the date it was given. " + d.Note)
	}
	sort.SliceStable(doses, func(i, j int) bool { return doseRank(doses[i]) < doseRank(doses[j]) })
}

func hasVaccines(list []FarmVaccine, species string) bool {
	for _, v := range list {
		if v.Enabled && v.ForSpecies(species) {
			return true
		}
	}
	return false
}

// givenDoses returns, per subject, the dates each vaccine was given, from vaccination events that name it.
func (s *Store) givenDoses(ctx context.Context, farmID string) (map[string]map[string][]string, error) {
	evs, err := s.ListEvents(ctx, farmID, EventFilter{Types: []string{"vaccination"}, Limit: 20000})
	if err != nil {
		return nil, err
	}
	out := map[string]map[string][]string{}
	for _, e := range evs {
		vid, _ := e.Data["vaccine_id"].(string)
		if e.VoidedAt != nil || vid == "" {
			continue
		}
		k := e.SubjectType + "|" + e.SubjectID
		if out[k] == nil {
			out[k] = map[string][]string{}
		}
		out[k][vid] = append(out[k][vid], e.Date)
	}
	for _, m := range out {
		for _, d := range m {
			sort.Strings(d)
		}
	}
	return out, nil
}

// dosesFor works out the next dose of each vaccine for one animal or batch.
func dosesFor(list []FarmVaccine, species, sex, born, today string, given map[string][]string) []VaccineDose {
	out := []VaccineDose{}
	for _, v := range list {
		if !v.Enabled || !v.ForSpecies(species) {
			continue
		}
		if v.Sex != "" && sex != "" && v.Sex != sex {
			continue
		}
		if v.Sex != "" && sex == "" { // a mixed batch: the dose applies to some of it
			v.Note = strings.TrimSpace("For " + v.Sex + "s only. " + v.Note)
		}
		out = append(out, nextDose(v.Vaccine, born, today, given[v.ID]))
	}
	sort.SliceStable(out, func(i, j int) bool { return doseRank(out[i]) < doseRank(out[j]) })
	return out
}

func doseRank(d VaccineDose) string {
	order := map[string]string{"overdue": "0", "due": "1", "soon": "2", "upcoming": "3", "not_recorded": "4", "done": "5", "too_old": "6"}
	due := d.Due
	if due == "" {
		due = "9999"
	}
	return order[d.Status] + due
}

// nextDose applies one vaccine's schedule to a date of birth and the doses already given.
func nextDose(v catalog.Vaccine, born, today string, given []string) VaccineDose {
	d := VaccineDose{VaccineID: v.ID, Name: v.Name, Disease: v.Disease, Controls: v.Controls, Given: given, Note: v.Note, Verified: v.Verified}
	if v.RegionNote != "" {
		d.Note = strings.TrimSpace(d.Note + " " + v.RegionNote)
	}
	n := len(given)
	switch {
	case n == 0:
		d.Dose = "first dose"
		first := addDays(born, v.FirstAge)
		if v.UntilAge > 0 && today > addDays(born, v.UntilAge) {
			d.Status = "too_old"
			return d
		}
		d.Due = first
		late := recentGiven
		if v.FirstAge <= 3 { // given at the hatchery, and of no use to older birds
			late = 14
		}
		if v.Repeat == 0 && daysBetween(first, today) > late {
			// A one-off dose long past: probably given before the animal came, or never recorded.
			d.Status = "not_recorded"
			return d
		}
	case n == 1 && v.Booster > 0:
		d.Dose = "booster"
		d.Due = addDays(given[0], v.Booster)
		if v.Repeat == 0 && daysBetween(d.Due, today) > recentGiven {
			d.Status = "not_recorded"
			return d
		}
	case v.Repeat > 0:
		d.Dose = "repeat"
		d.Due = repeatDate(given[n-1], v.Repeat, v.Months)
	default:
		d.Status = "done"
		return d
	}
	d.DaysLeft = daysBetween(today, d.Due)
	switch {
	case d.DaysLeft < 0:
		d.Status = "overdue"
	case d.DaysLeft <= 7:
		d.Status = "due"
	case d.DaysLeft <= 30:
		d.Status = "soon"
	default:
		d.Status = "upcoming"
	}
	return d
}

// repeatDate is when a repeat dose falls: the interval after the last dose, or, for seasonal campaigns, the
// first campaign month once three quarters of the interval has passed.
func repeatDate(last string, every int, months []int) string {
	due := addDays(last, every)
	if len(months) == 0 {
		return due
	}
	from, err := time.Parse(dateLayout, addDays(last, every*3/4))
	if err != nil {
		return due
	}
	in := map[int]bool{}
	for _, m := range months {
		in[m] = true
	}
	for i := 0; i < 400; i++ {
		d := from.AddDate(0, 0, i)
		if in[int(d.Month())] {
			return d.Format(dateLayout)
		}
	}
	return due
}

// VaccineGroup is one vaccine due for one or more animals or batches, for reminders and notices.
type VaccineGroup struct {
	VaccineID string   `json:"vaccine_id"`
	Name      string   `json:"name"`
	Disease   string   `json:"disease"`
	Controls  string   `json:"controls"`
	SpeciesID string   `json:"species_id"`
	Due       string   `json:"due"` // the earliest due date in the group
	Overdue   bool     `json:"overdue"`
	Tags      []string `json:"tags"`
	Subjects  []string `json:"subjects"` // subject_type|subject_id
	Head      int      `json:"head"`     // animals covered (batches count every bird)
}

// DueVaccines groups the doses due within `days` days (and overdue ones) by vaccine and species.
func (p VaccinePlan) DueVaccines(days int) []VaccineGroup {
	idx := map[string]int{}
	var out []VaccineGroup
	for _, s := range p.Subjects {
		for _, d := range s.Doses {
			if d.Due == "" || d.DaysLeft > days || (d.Status != "overdue" && d.Status != "due" && d.Status != "soon" && d.Status != "upcoming") {
				continue
			}
			k := d.VaccineID + "|" + d.Name + "|" + s.SpeciesID + "|" // a batch may have renamed its own
			k += fmt.Sprint(d.Status == "overdue")
			i, ok := idx[k]
			if !ok {
				i = len(out)
				idx[k] = i
				out = append(out, VaccineGroup{VaccineID: d.VaccineID, Name: d.Name, Disease: d.Disease, Controls: d.Controls, SpeciesID: s.SpeciesID, Due: d.Due, Overdue: d.Status == "overdue"})
			}
			g := &out[i]
			if d.Due < g.Due {
				g.Due = d.Due
			}
			g.Tags = append(g.Tags, called(s.Name, s.Tag))
			g.Subjects = append(g.Subjects, s.SubjectType+"|"+s.SubjectID)
			g.Head += s.Count
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Overdue != out[j].Overdue {
			return out[i].Overdue
		}
		return out[i].Due < out[j].Due
	})
	return out
}

// Title is the reminder line: which vaccine, for which animals, against which disease.
func (g VaccineGroup) Title(today string) string {
	who := g.Tags[0]
	if len(g.Tags) > 1 {
		sp := g.SpeciesID
		if c, ok := catalog.Get(g.SpeciesID); ok {
			sp = strings.ToLower(c.Name)
		}
		tags := make([]string, len(g.Tags))
		for i, t := range g.Tags {
			tags[i] = strings.SplitN(t, " (", 2)[0] // the first name only: numbers in brackets would nest
		}
		who = fmt.Sprintf("%d %s groups (%s)", len(tags), sp, listTags(tags, 3))
		if !strings.Contains(g.Subjects[0], "batch|") {
			who = fmt.Sprintf("%d %s (%s)", len(tags), plural(sp), listTags(tags, 3))
		}
	}
	when := "due"
	switch {
	case g.Overdue:
		when = "overdue"
	case g.Due == today:
		when = "due today"
	case daysBetween(today, g.Due) <= 7:
		when = "due " + dayWord(today, g.Due)
	}
	return fmt.Sprintf("%s %s for %s: protects against %s", g.Name, when, who, g.Disease)
}

func listTags(tags []string, n int) string {
	if len(tags) <= n {
		return strings.Join(tags, ", ")
	}
	return strings.Join(tags[:n], ", ") + fmt.Sprintf(" and %d more", len(tags)-n)
}

func plural(s string) string {
	switch {
	case s == "" || strings.HasSuffix(s, "s") || s == "fish" || s == "quail" || s == "sheep" || s == "buffalo":
		if s == "buffalo" {
			return "buffaloes"
		}
		return s
	case s == "cow":
		return "cattle"
	}
	return s + "s"
}

func dayWord(today, date string) string {
	if daysBetween(today, date) == 1 {
		return "tomorrow"
	}
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return date
	}
	return "on " + t.Format("Mon 2 Jan")
}

// RecordVaccination records one dose of a vaccine for several animals or batches at once.
func (s *Store) RecordVaccination(ctx context.Context, farmID, userID, currency, vaccineID, date, productID, notes string, subjects []string) (int, error) {
	_, list, err := s.FarmVaccines(ctx, farmID)
	if err != nil {
		return 0, err
	}
	if len(subjects) == 0 || len(subjects) > 2000 {
		return 0, Invalid("choose the animals or batches that were vaccinated")
	}
	changes, err := s.ownChanges(ctx, farmID)
	if err != nil {
		return 0, err
	}
	// Every subject is checked before anything is written.
	find := func(list []FarmVaccine) *FarmVaccine {
		for i := range list {
			if list[i].ID == vaccineID {
				return &list[i]
			}
		}
		return nil
	}
	var events []Event
	for _, sub := range subjects {
		typ, id, ok := strings.Cut(sub, "|")
		if !ok || (typ != "animal" && typ != "batch") {
			return 0, Invalid("bad subject %q", sub)
		}
		v := find(list)
		if len(changes[sub]) > 0 {
			b, err := s.ownSubject(ctx, farmID, typ, id)
			if err != nil {
				return 0, err
			}
			if own := find(ownList(list, b.SpeciesID, changes[sub])); own != nil {
				v = own
			}
		}
		if v == nil {
			return 0, Invalid("unknown vaccine")
		}
		data := map[string]any{"vaccine_id": v.ID, "vaccine_name": v.Name, "disease": v.Disease}
		if productID != "" {
			data["product_id"] = productID
		}
		if notes != "" {
			data["notes"] = clipRunes(notes, 500)
		}
		events = append(events, Event{SubjectType: typ, SubjectID: id, Type: "vaccination", Date: date, Data: data})
	}
	for n, e := range events {
		if _, err := s.RecordEvent(ctx, farmID, userID, currency, e); err != nil {
			return n, err
		}
	}
	return len(events), nil
}

func checkBornOn(born, notAfter string) error {
	if _, err := ParseDate(born); err != nil {
		return err
	}
	if notAfter != "" && born > notAfter {
		return Invalid("the hatch or birth date can't be after the batch started")
	}
	return nil
}

func clipRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
