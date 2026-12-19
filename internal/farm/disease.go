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
	"unicode"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Disease alerts come from two places: outbreaks near the farm that the local agent found in official
// sources (origin "watch"), and signs on the farm itself that a disease may be spreading (origin "farm"),
// worked out each time from deaths and treatments.

// AlertSource is a page an outbreak alert came from.
type AlertSource struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// DiseaseAlert is one alert.
type DiseaseAlert struct {
	ID          string        `json:"id"`
	Origin      string        `json:"origin"` // watch | farm
	Key         string        `json:"key"`
	Disease     string        `json:"disease"`
	Species     []string      `json:"species"`
	Level       string        `json:"level"` // info | warn | alert
	Place       string        `json:"place"`
	Scope       string        `json:"scope"` // farm | village | district | state | neighbouring | country
	ReportedOn  string        `json:"reported_on"`
	Summary     string        `json:"summary"`
	Advice      string        `json:"advice"`
	Sources     []AlertSource `json:"sources"`
	VaccineIDs  []string      `json:"vaccine_ids,omitempty"`
	Unprotected []string      `json:"unprotected,omitempty"` // tags on the farm not covered by a matching vaccine
	FoundAt     string        `json:"found_at"`
	UpdatedAt   string        `json:"updated_at"`
	DismissedAt *string       `json:"dismissed_at,omitempty"`
}

// Headline is the alert in one line, for reminders and notices.
func (a DiseaseAlert) Headline() string {
	if a.Origin == "farm" {
		return a.Summary
	}
	where := a.Place
	if where == "" {
		where = "your area"
	}
	h := fmt.Sprintf("%s reported in %s", a.Disease, where)
	if a.ReportedOn != "" {
		if t, err := time.Parse(dateLayout, a.ReportedOn); err == nil {
			h += " (" + t.Format("2 Jan") + ")"
		}
	}
	if n := len(a.Unprotected); n > 0 {
		h += fmt.Sprintf(": %d of your animals or groups aren't vaccinated against it", n)
	}
	return h
}

// WatchRun is one check of official sources by the local agent.
type WatchRun struct {
	ID      string        `json:"id"`
	Status  string        `json:"status"` // pending | done | failed
	Summary string        `json:"summary"`
	Checked []AlertSource `json:"checked"`
	Error   string        `json:"error,omitempty"`
	// What the same check found about free camps and government schemes.
	BenefitsSummary string  `json:"benefits_summary"`
	BenefitsError   string  `json:"benefits_error,omitempty"`
	StartedBy       string  `json:"started_by"`
	StartedAt       string  `json:"started_at"`
	FinishedAt      *string `json:"finished_at"`
}

// WatchFinding is one outbreak the agent reported, before it is stored.
type WatchFinding struct {
	Disease    string        `json:"disease"`
	Species    []string      `json:"species"`
	Level      string        `json:"level"`
	Place      string        `json:"place"`
	Scope      string        `json:"scope"`
	ReportedOn string        `json:"reported_on"`
	Summary    string        `json:"summary"`
	Advice     string        `json:"advice"`
	VaccineIDs []string      `json:"vaccine_ids"`
	Sources    []AlertSource `json:"sources"`
}

// alertAge is how long an outbreak alert stays up after it was last reported or found again.
const alertAge = 45

const alertCols = `id, origin, key, disease, species, level, place, scope, reported_on, summary, advice, sources, found_at, updated_at, dismissed_at`

func scanAlert(sc interface{ Scan(...any) error }) (DiseaseAlert, error) {
	var a DiseaseAlert
	var species, sources string
	err := sc.Scan(&a.ID, &a.Origin, &a.Key, &a.Disease, &species, &a.Level, &a.Place, &a.Scope, &a.ReportedOn, &a.Summary, &a.Advice, &sources, &a.FoundAt, &a.UpdatedAt, &a.DismissedAt)
	if err != nil {
		return a, err
	}
	_ = json.Unmarshal([]byte(species), &a.Species)
	var src struct {
		Sources    []AlertSource `json:"sources"`
		VaccineIDs []string      `json:"vaccine_ids"`
	}
	if err := json.Unmarshal([]byte(sources), &src); err != nil {
		_ = json.Unmarshal([]byte(sources), &src.Sources) // a plain list
	}
	a.Sources, a.VaccineIDs = src.Sources, src.VaccineIDs
	if a.Species == nil {
		a.Species = []string{}
	}
	if a.Sources == nil {
		a.Sources = []AlertSource{}
	}
	return a, nil
}

// DiseaseAlerts returns the current alerts: recent outbreak reports and today's signs on the farm.
// Dismissed ones are left out unless asked for.
func (s *Store) DiseaseAlerts(ctx context.Context, farmID string, withDismissed bool) ([]DiseaseAlert, error) {
	cutoff := addDays(s.today(), -alertAge)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+alertCols+` FROM disease_alerts WHERE farm_id=? ORDER BY updated_at DESC LIMIT 500`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DiseaseAlert{}
	dismissed := map[string]bool{}
	for rows.Next() {
		a, err := scanAlert(rows)
		if err != nil {
			return nil, err
		}
		if a.DismissedAt != nil {
			dismissed[a.Key] = true
		}
		if a.Origin != "watch" {
			continue
		}
		last := a.ReportedOn
		if u := a.UpdatedAt; len(u) >= 10 && u[:10] > last {
			last = u[:10]
		}
		if last < cutoff || (a.DismissedAt != nil && !withDismissed) {
			continue
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	signs, err := s.SpreadSigns(ctx, farmID)
	if err != nil {
		return nil, err
	}
	for _, a := range signs {
		if dismissed[a.Key] && !withDismissed {
			continue
		}
		out = append(out, a)
	}
	if err := s.markUnprotected(ctx, farmID, out); err != nil {
		return nil, err
	}
	rank := map[string]int{"alert": 0, "warn": 1, "info": 2}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].Level] != rank[out[j].Level] {
			return rank[out[i].Level] < rank[out[j].Level]
		}
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	return out, nil
}

// markUnprotected lists, for each outbreak, the animals and batches of the affected species that are old
// enough for a vaccine against it but have no current dose.
func (s *Store) markUnprotected(ctx context.Context, farmID string, alerts []DiseaseAlert) error {
	need := false
	for _, a := range alerts {
		if a.Origin == "watch" && len(a.VaccineIDs) > 0 {
			need = true
		}
	}
	if !need {
		return nil
	}
	plan, err := s.VaccinePlan(ctx, farmID)
	if err != nil {
		return err
	}
	for i := range alerts {
		a := &alerts[i]
		if a.Origin != "watch" || len(a.VaccineIDs) == 0 {
			continue
		}
		ids := map[string]bool{}
		for _, v := range a.VaccineIDs {
			ids[v] = true
		}
		for _, sub := range plan.Subjects {
			covered, applies := false, false
			for _, d := range sub.Doses {
				if !ids[d.VaccineID] {
					continue
				}
				if len(d.Given) == 0 && d.Due > plan.Today {
					continue // too young for its first dose yet
				}
				applies = true
				// Protected: given, and the next dose isn't overdue yet.
				if len(d.Given) > 0 && d.Status != "overdue" {
					covered = true
				}
			}
			if applies && !covered {
				a.Unprotected = append(a.Unprotected, sub.Tag)
			}
		}
	}
	return nil
}

// DismissAlert hides an alert. A sign of spread on the farm stays hidden until the signs change.
func (s *Store) DismissAlert(ctx context.Context, farmID, userID, key string) error {
	now := s.stamp()
	res, err := s.DB.ExecContext(ctx, `UPDATE disease_alerts SET dismissed_at=?, dismissed_by=? WHERE farm_id=? AND key=?`, now, userID, farmID, key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		signs, err := s.SpreadSigns(ctx, farmID)
		if err != nil {
			return err
		}
		var sign *DiseaseAlert
		for i := range signs {
			if signs[i].Key == key {
				sign = &signs[i]
			}
		}
		if sign == nil {
			return ErrNotFound
		}
		sp, _ := json.Marshal(sign.Species)
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO disease_alerts(id,farm_id,origin,key,disease,species,level,summary,found_at,updated_at,dismissed_at,dismissed_by)
			VALUES (?,?,'farm',?,?,?,?,?,?,?,?,?)`, NewID(), farmID, key, sign.Disease, string(sp), sign.Level, sign.Summary, now, now, now, userID); err != nil {
			return err
		}
	}
	return s.Audit(ctx, s.DB, farmID, userID, "disease.dismiss", "alert", key, "")
}

// ---------- Signs of spread on the farm ----------

// SpreadSigns looks at the last week's deaths, sick animals and treatments for each species and batch, and
// warns when they look like a disease moving through the animals rather than one-off losses.
func (s *Store) SpreadSigns(ctx context.Context, farmID string) ([]DiseaseAlert, error) {
	today := s.today()
	week := addDays(today, -6)
	evs, err := s.ListEvents(ctx, farmID, EventFilter{Types: []string{"death", "treatment"}, From: addDays(today, -13), Limit: 5000})
	if err != nil {
		return nil, err
	}
	type tally struct {
		deaths, prevDeaths, sick int
		sickIDs                  map[string]bool
		batch                    *Batch
	}
	animals, err := s.ListAnimals(ctx, farmID, AnimalFilter{Status: "all"})
	if err != nil {
		return nil, err
	}
	speciesOf := map[string]string{}
	herd := map[string]int{}
	for _, a := range animals {
		speciesOf[a.ID] = a.SpeciesID
		if isActive(a.Status) {
			herd[a.SpeciesID]++
		}
	}
	batches, err := s.ListBatches(ctx, farmID, "", "all", "")
	if err != nil {
		return nil, err
	}
	batchByID := map[string]*Batch{}
	for i := range batches {
		batchByID[batches[i].ID] = &batches[i]
	}
	bySpecies := map[string]*tally{}
	byBatch := map[string]*tally{}
	get := func(m map[string]*tally, k string) *tally {
		if m[k] == nil {
			m[k] = &tally{sickIDs: map[string]bool{}}
		}
		return m[k]
	}
	for _, e := range evs {
		if e.VoidedAt != nil {
			continue
		}
		thisWeek := e.Date >= week
		switch e.SubjectType {
		case "animal":
			sp := speciesOf[e.SubjectID]
			if sp == "" {
				continue
			}
			t := get(bySpecies, sp)
			switch {
			case e.Type == "death" && thisWeek:
				t.deaths++
			case e.Type == "death":
				t.prevDeaths++
			case e.Type == "treatment" && thisWeek:
				t.sickIDs[e.SubjectID] = true
			}
		case "batch":
			b := batchByID[e.SubjectID]
			if b == nil {
				continue
			}
			t := get(byBatch, b.ID)
			t.batch = b
			n := 1
			if c, ok := e.Data["count"].(float64); ok && c > 0 {
				n = int(c)
			}
			switch {
			case e.Type == "death" && thisWeek:
				t.deaths += n
			case e.Type == "death":
				t.prevDeaths += n
			case e.Type == "treatment" && thisWeek:
				t.sick++
			}
		}
	}
	// Animals marked sick or in quarantine count as sick too.
	for _, a := range animals {
		if a.Status == "sick" || a.Status == "quarantine" {
			get(bySpecies, a.SpeciesID).sickIDs[a.ID] = true
		}
	}

	out := []DiseaseAlert{}
	stamp := s.stamp()
	for sp, t := range bySpecies {
		sick := len(t.sickIDs)
		alive := herd[sp]
		level := ""
		switch {
		case t.deaths >= 2 || (t.deaths >= 1 && sick >= 2):
			level = "alert"
		case sick >= 3 || (alive >= 4 && sick >= 2 && sick*5 >= alive):
			level = "warn"
		}
		if level == "" {
			continue
		}
		name := speciesName(sp)
		var parts []string
		if t.deaths > 0 {
			parts = append(parts, countWord(t.deaths, "death", "deaths"))
		}
		if sick > 0 {
			parts = append(parts, countWord(sick, "animal sick or treated", "animals sick or treated"))
		}
		out = append(out, DiseaseAlert{
			ID: "farm-" + sp, Origin: "farm", Key: fmt.Sprintf("farm|%s|%d|%d", sp, t.deaths, sick),
			Disease: "Possible disease spread", Species: []string{sp}, Level: level, Place: "Your farm", Scope: "farm",
			ReportedOn: today, Summary: fmt.Sprintf("Possible disease spread in your %s: %s in the last 7 days", plural(strings.ToLower(name)), strings.Join(parts, " and ")),
			Advice: spreadAdvice(sp), Sources: []AlertSource{}, FoundAt: stamp, UpdatedAt: stamp,
		})
	}
	for id, t := range byBatch {
		b := t.batch
		start := b.LiveCount + t.deaths
		if start <= 0 {
			continue
		}
		pct := float64(t.deaths) * 100 / float64(start)
		level := ""
		switch {
		case t.deaths >= 5 && pct >= 3:
			level = "alert"
		case t.deaths >= 3 && (pct >= 1 || t.deaths > 2*t.prevDeaths+2):
			level = "warn"
		}
		if level == "" {
			continue
		}
		label := b.Tag
		if b.Name != "" {
			label += " (" + b.Name + ")"
		}
		sum := fmt.Sprintf("Possible disease spread in %s: %s in the last 7 days (%.1f%% of the group)", label, countWord(t.deaths, "death", "deaths"), pct)
		if t.prevDeaths > 0 {
			sum += fmt.Sprintf(", against %d the week before", t.prevDeaths)
		}
		out = append(out, DiseaseAlert{
			ID: "farm-" + id, Origin: "farm", Key: fmt.Sprintf("farm|%s|%d", id, t.deaths),
			Disease: "Possible disease spread", Species: []string{b.SpeciesID}, Level: level, Place: label, Scope: "farm",
			ReportedOn: today, Summary: sum, Advice: spreadAdvice(b.SpeciesID), Sources: []AlertSource{}, FoundAt: stamp, UpdatedAt: stamp,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func isActive(status string) bool {
	return strings.Contains(activeStatusesSQL, "'"+status+"'")
}

func speciesName(id string) string {
	if c, ok := catalog.Get(id); ok {
		return c.Name
	}
	return id
}

func countWord(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func spreadAdvice(species string) string {
	a := "Separate sick animals from the rest, call your vet, and don't sell, move or bring in animals until the cause is known. " +
		"Clean and disinfect pens, feeders and water troughs, and wash hands and boots between groups. "
	c, _ := catalog.Get(species)
	switch {
	case c.Category == "poultry":
		a += "Bury or burn dead birds; don't throw them out. Sudden heavy deaths in poultry must be reported to the veterinary department (bird flu and Ranikhet disease are notifiable)."
	case strings.HasPrefix(c.Category, "fish"):
		a += "Test the water (oxygen, ammonia, pH), stop feeding for a day and remove dead fish quickly."
	default:
		a += "If an animal died suddenly with dark blood from the nose or mouth, don't open the carcass (anthrax risk) and tell the veterinary department at once."
	}
	return a
}

// ---------- Outbreak watch (local agent) ----------

// StartWatch records that a check of official sources has started. Only one runs per farm at a time.
func (s *Store) StartWatch(ctx context.Context, farmID, userID string) (WatchRun, error) {
	var pending int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM disease_watch_runs WHERE farm_id=? AND status='pending'`, farmID).Scan(&pending); err != nil {
		return WatchRun{}, err
	}
	if pending > 0 {
		return WatchRun{}, Invalid("a check is already running; it takes a few minutes")
	}
	r := WatchRun{ID: NewID(), Status: "pending", StartedBy: userID, StartedAt: s.stamp(), Checked: []AlertSource{}}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO disease_watch_runs(id,farm_id,status,started_by,started_at) VALUES (?,?,?,?,?)`, r.ID, farmID, r.Status, userID, r.StartedAt)
	return r, err
}

// FinishWatch stores the agent's findings: a new alert for each new outbreak, an update for one seen before.
func (s *Store) FinishWatch(ctx context.Context, farmID, runID, summary string, checked []AlertSource, found []WatchFinding, failure string) error {
	now := s.stamp()
	if failure != "" {
		_, err := s.DB.ExecContext(ctx, `UPDATE disease_watch_runs SET status='failed', error=?, finished_at=? WHERE id=? AND farm_id=?`, clipRunes(failure, 500), now, runID, farmID)
		return err
	}
	_, vaccines, err := s.FarmVaccines(ctx, farmID)
	if err != nil {
		return err
	}
	knownVaccine := map[string]bool{}
	for _, v := range vaccines {
		knownVaccine[v.ID] = true
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := rekey(ctx, tx, "disease_alerts", "watch", "disease", farmID); err != nil {
			return err
		}
		for _, f := range found {
			f.Disease = clipRunes(strings.TrimSpace(f.Disease), 120)
			if f.Disease == "" {
				continue
			}
			if f.Level != "info" && f.Level != "warn" && f.Level != "alert" {
				f.Level = "warn"
			}
			if _, err := time.Parse(dateLayout, f.ReportedOn); err != nil {
				f.ReportedOn = ""
			}
			var sp []string
			for _, id := range f.Species {
				if _, ok := catalog.Get(id); ok {
					sp = append(sp, id)
				}
			}
			var vids []string
			for _, id := range f.VaccineIDs {
				if knownVaccine[id] {
					vids = append(vids, id)
				}
			}
			spJSON, _ := json.Marshal(nonNil(sp))
			srcJSON, _ := json.Marshal(map[string]any{"sources": nonNilSources(f.Sources), "vaccine_ids": nonNil(vids)})
			key := findingKey("watch", f.Disease, f.Place)
			_, err := tx.ExecContext(ctx, `INSERT INTO disease_alerts(id,farm_id,origin,key,disease,species,level,place,scope,reported_on,summary,advice,sources,found_at,updated_at)
				VALUES (?,?,'watch',?,?,?,?,?,?,?,?,?,?,?,?)
				ON CONFLICT(farm_id,key) DO UPDATE SET species=excluded.species, level=excluded.level, scope=excluded.scope,
				  reported_on=CASE WHEN excluded.reported_on > disease_alerts.reported_on THEN excluded.reported_on ELSE disease_alerts.reported_on END,
				  summary=excluded.summary, advice=excluded.advice, sources=excluded.sources, updated_at=excluded.updated_at,
				  dismissed_at=CASE WHEN excluded.reported_on > disease_alerts.reported_on THEN NULL ELSE disease_alerts.dismissed_at END`,
				NewID(), farmID, clipRunes(key, 300), f.Disease, string(spJSON), f.Level, clipRunes(f.Place, 160), clipRunes(f.Scope, 40), f.ReportedOn,
				clipRunes(f.Summary, 1200), clipRunes(f.Advice, 1200), string(srcJSON), now, now)
			if err != nil {
				return err
			}
		}
		ck, _ := json.Marshal(nonNilSources(checked))
		_, err := tx.ExecContext(ctx, `UPDATE disease_watch_runs SET status='done', summary=?, checked=?, finished_at=? WHERE id=? AND farm_id=?`,
			clipRunes(summary, 1500), string(ck), now, runID, farmID)
		return err
	})
}

// findingKey names a found outbreak or scheme so that a later check that words it a little differently updates
// it instead of adding another: text in brackets, punctuation and case are ignored, so "Lumpy skin disease
// (LSD)" in "Tamil Nadu statewide, worst in Madurai" matches "Lumpy skin disease" in "Tamil Nadu statewide; worst in Madurai".
func findingKey(prefix, name, place string) string {
	norm := func(s string) string {
		var b strings.Builder
		depth := 0
		for _, r := range strings.ToLower(s) {
			switch {
			case r == '(' || r == '[':
				depth++
			case r == ')' || r == ']':
				if depth > 0 {
					depth--
				}
				b.WriteRune(' ')
			case depth > 0:
			case unicode.IsLetter(r) || unicode.IsDigit(r):
				b.WriteRune(r)
			default:
				b.WriteRune(' ')
			}
		}
		return strings.Join(strings.Fields(b.String()), " ")
	}
	return clipRunes(prefix+"|"+norm(name)+"|"+norm(place), 300)
}

// rekey brings rows saved before findingKey under it, merging duplicates into the most recently updated one.
func rekey(ctx context.Context, tx *sql.Tx, table, prefix, nameCol, farmID string) error {
	rows, err := tx.QueryContext(ctx, "SELECT id, key, "+nameCol+", place FROM "+table+" WHERE farm_id=? AND key LIKE ? ORDER BY updated_at DESC", farmID, prefix+"|%")
	if err != nil {
		return err
	}
	type row struct{ id, key, want string }
	var all []row
	for rows.Next() {
		var r row
		var name, place string
		if err := rows.Scan(&r.id, &r.key, &name, &place); err != nil {
			rows.Close()
			return err
		}
		r.want = findingKey(prefix, name, place)
		all = append(all, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	kept := map[string]bool{}
	for _, r := range all {
		if kept[r.want] {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE id=?", r.id); err != nil {
				return err
			}
			continue
		}
		kept[r.want] = true
		if r.key != r.want {
			if _, err := tx.ExecContext(ctx, "UPDATE "+table+" SET key=? WHERE id=?", r.want, r.id); err != nil {
				return err
			}
		}
	}
	return nil
}

// LastWatch returns the most recent check, or nil when there has been none.
func (s *Store) LastWatch(ctx context.Context, farmID string) (*WatchRun, error) {
	var r WatchRun
	var checked string
	err := s.DB.QueryRowContext(ctx, `SELECT id, status, summary, checked, error, benefits_summary, benefits_error, started_by, started_at, finished_at FROM disease_watch_runs WHERE farm_id=? ORDER BY started_at DESC LIMIT 1`, farmID).
		Scan(&r.ID, &r.Status, &r.Summary, &checked, &r.Error, &r.BenefitsSummary, &r.BenefitsError, &r.StartedBy, &r.StartedAt, &r.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(checked), &r.Checked)
	if r.Checked == nil {
		r.Checked = []AlertSource{}
	}
	return &r, nil
}

// FailStaleWatch marks checks left pending by a restart as failed.
func (s *Store) FailStaleWatch(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE disease_watch_runs SET status='failed', error='the server restarted during the check', finished_at=? WHERE status='pending'`, s.stamp())
	return err
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func nonNilSources(v []AlertSource) []AlertSource {
	out := []AlertSource{}
	for _, s := range v {
		if (strings.HasPrefix(s.URL, "https://") || strings.HasPrefix(s.URL, "http://")) && len(out) < 12 {
			out = append(out, AlertSource{Title: clipRunes(strings.TrimSpace(s.Title), 200), URL: clipRunes(s.URL, 500)})
		}
	}
	return out
}
