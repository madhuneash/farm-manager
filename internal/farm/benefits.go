package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Benefit is help the farm could use: a free vaccination or health camp, a government scheme, a subsidy,
// insurance, a loan, training, or free seed, fodder or fish seed. The nightly check finds them.
type Benefit struct {
	ID          string        `json:"id"`
	Key         string        `json:"key"`
	Title       string        `json:"title"`
	Kind        string        `json:"kind"`
	Species     []string      `json:"species"`
	Crops       []string      `json:"crops"`
	Place       string        `json:"place"`
	Scope       string        `json:"scope"`
	StartsOn    string        `json:"starts_on"`
	EndsOn      string        `json:"ends_on"`
	Deadline    string        `json:"deadline"`
	ReportedOn  string        `json:"reported_on"`
	Summary     string        `json:"summary"`
	HowTo       string        `json:"how_to"`
	Sources     []AlertSource `json:"sources"`
	FoundAt     string        `json:"found_at"`
	UpdatedAt   string        `json:"updated_at"`
	DismissedAt *string       `json:"dismissed_at"`
}

// BenefitFinding is one item the agent reported, before it is stored.
type BenefitFinding struct {
	Title      string
	Kind       string
	Species    []string
	Crops      []string
	Place      string
	Scope      string
	StartsOn   string
	EndsOn     string
	Deadline   string
	ReportedOn string
	Summary    string
	HowTo      string
	Sources    []AlertSource
}

var benefitKinds = map[string]bool{"vaccination_camp": true, "health_camp": true, "scheme": true, "subsidy": true,
	"insurance": true, "loan": true, "training": true, "input_supply": true, "other": true}

// benefitAge is how long an item with no end date stays up after it was last found.
const benefitAge = 60

// BenefitIcon is the emoji shown for a kind of benefit.
func BenefitIcon(kind string) string {
	switch kind {
	case "vaccination_camp":
		return "💉"
	case "health_camp":
		return "🩺"
	case "insurance":
		return "🛡️"
	case "loan":
		return "🏦"
	case "training":
		return "🎓"
	case "input_supply":
		return "🌾"
	case "subsidy":
		return "💰"
	}
	return "🎁"
}

// Headline is the one-line text for the dashboard and notifications.
func (b Benefit) Headline(today string) string {
	h := b.Title
	// Only the main part of the place ("Coimbatore district" from "Coimbatore district, Tamil Nadu (all villages)"),
	// and not when the title already names it.
	place := b.Place
	if k := strings.IndexAny(place, ",(;"); k >= 0 {
		place = place[:k]
	}
	place = strings.TrimSpace(place)
	if place != "" && !strings.Contains(strings.ToLower(h), strings.ToLower(place)) {
		h += " (" + place + ")"
	}
	switch {
	case b.StartsOn != "" && b.StartsOn > today:
		h += ": from " + shortDate(b.StartsOn)
		if b.EndsOn != "" {
			h += " to " + shortDate(b.EndsOn)
		}
	case b.EndsOn != "":
		h += ": until " + shortDate(b.EndsOn)
	}
	if b.Deadline != "" && b.Deadline >= today {
		h += ", apply by " + shortDate(b.Deadline)
	}
	return h
}

func shortDate(d string) string {
	t, err := time.Parse(dateLayout, d)
	if err != nil {
		return d
	}
	return t.Format("2 Jan")
}

// lastDay is the last day the item is any use: its end date or deadline, whichever is later.
func (b Benefit) lastDay() string {
	if b.EndsOn > b.Deadline {
		return b.EndsOn
	}
	return b.Deadline
}

const benefitCols = `id, key, title, kind, species, crops, place, scope, starts_on, ends_on, deadline, reported_on, summary, how_to, sources, found_at, updated_at, dismissed_at`

// Benefits returns the items still of use: not past their end date or deadline, and for those without one,
// found again in the last 60 days. Dismissed ones are left out unless asked for. Soonest first.
func (s *Store) Benefits(ctx context.Context, farmID string, withDismissed bool) ([]Benefit, error) {
	today := s.today()
	cutoff := s.Now().AddDate(0, 0, -benefitAge).UTC().Format(time.RFC3339)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+benefitCols+` FROM farm_benefits WHERE farm_id=? ORDER BY updated_at DESC LIMIT 300`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Benefit{}
	for rows.Next() {
		var b Benefit
		var sp, cr, src string
		if err := rows.Scan(&b.ID, &b.Key, &b.Title, &b.Kind, &sp, &cr, &b.Place, &b.Scope, &b.StartsOn, &b.EndsOn, &b.Deadline,
			&b.ReportedOn, &b.Summary, &b.HowTo, &src, &b.FoundAt, &b.UpdatedAt, &b.DismissedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(sp), &b.Species)
		_ = json.Unmarshal([]byte(cr), &b.Crops)
		_ = json.Unmarshal([]byte(src), &b.Sources)
		b.Species, b.Crops, b.Sources = nonNil(b.Species), nonNil(b.Crops), nonNilSources(b.Sources)
		if last := b.lastDay(); last != "" && last < today {
			continue
		}
		if b.lastDay() == "" && b.UpdatedAt < cutoff {
			continue
		}
		if b.DismissedAt != nil && !withDismissed {
			continue
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Running now or starting soonest first; open-ended schemes after.
	when := func(b Benefit) string {
		switch {
		case b.StartsOn > today:
			return b.StartsOn
		case b.lastDay() != "":
			return today
		}
		return "9999"
	}
	sort.SliceStable(out, func(i, j int) bool { return when(out[i]) < when(out[j]) })
	return out, nil
}

// DismissBenefit hides an item until it is found again with a later date.
func (s *Store) DismissBenefit(ctx context.Context, farmID, userID, key string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE farm_benefits SET dismissed_at=?, dismissed_by=? WHERE farm_id=? AND key=?`, s.stamp(), userID, farmID, key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func cleanDate(d string) string {
	if _, err := time.Parse(dateLayout, strings.TrimSpace(d)); err != nil {
		return ""
	}
	return strings.TrimSpace(d)
}

// SaveBenefits stores what the check found about schemes and camps, and its summary or failure, on the run.
func (s *Store) SaveBenefits(ctx context.Context, farmID, runID, summary string, found []BenefitFinding, failure string) error {
	now := s.stamp()
	if failure != "" {
		_, err := s.DB.ExecContext(ctx, `UPDATE disease_watch_runs SET benefits_error=? WHERE id=? AND farm_id=?`, clipRunes(failure, 500), runID, farmID)
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if err := rekey(ctx, tx, "farm_benefits", "benefit", "title", farmID); err != nil {
			return err
		}
		for _, f := range found {
			f.Title = clipRunes(strings.TrimSpace(f.Title), 160)
			if f.Title == "" || len(f.Sources) == 0 {
				continue
			}
			if !benefitKinds[f.Kind] {
				f.Kind = "other"
			}
			var sp []string
			for _, id := range f.Species {
				if _, ok := catalog.Get(id); ok {
					sp = append(sp, id)
				}
			}
			var crops []string
			for _, c := range f.Crops {
				if c = clipRunes(strings.TrimSpace(c), 60); c != "" && len(crops) < 10 {
					crops = append(crops, c)
				}
			}
			spJSON, _ := json.Marshal(nonNil(sp))
			crJSON, _ := json.Marshal(nonNil(crops))
			srcJSON, _ := json.Marshal(nonNilSources(f.Sources))
			start, end, deadline, reported := cleanDate(f.StartsOn), cleanDate(f.EndsOn), cleanDate(f.Deadline), cleanDate(f.ReportedOn)
			if end != "" && start > end {
				start, end = end, start
			}
			key := findingKey("benefit", f.Title, f.Place)
			_, err := tx.ExecContext(ctx, `INSERT INTO farm_benefits(id,farm_id,key,title,kind,species,crops,place,scope,starts_on,ends_on,deadline,reported_on,summary,how_to,sources,found_at,updated_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
				ON CONFLICT(farm_id,key) DO UPDATE SET kind=excluded.kind, species=excluded.species, crops=excluded.crops, scope=excluded.scope,
				  starts_on=excluded.starts_on, ends_on=excluded.ends_on, deadline=excluded.deadline,
				  reported_on=CASE WHEN excluded.reported_on > farm_benefits.reported_on THEN excluded.reported_on ELSE farm_benefits.reported_on END,
				  summary=excluded.summary, how_to=excluded.how_to, sources=excluded.sources, updated_at=excluded.updated_at,
				  dismissed_at=CASE WHEN excluded.reported_on > farm_benefits.reported_on OR excluded.starts_on > farm_benefits.starts_on THEN NULL ELSE farm_benefits.dismissed_at END`,
				NewID(), farmID, clipRunes(key, 300), f.Title, f.Kind, string(spJSON), string(crJSON), clipRunes(f.Place, 160), clipRunes(f.Scope, 40),
				start, end, deadline, reported, clipRunes(f.Summary, 1200), clipRunes(f.HowTo, 1200), string(srcJSON), now, now)
			if err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE disease_watch_runs SET benefits_summary=?, benefits_error='' WHERE id=? AND farm_id=?`, clipRunes(summary, 1500), runID, farmID)
		return err
	})
}

// FarmsDueForCheck lists farms whose nightly check hasn't run since the last scheduled time: farms with a
// country and some animals or crops. A computer that slept through the night catches up when it wakes.
func (s *Store) FarmsDueForCheck(ctx context.Context, since time.Time) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id FROM farms f
		WHERE f.country<>'' AND (EXISTS (SELECT 1 FROM animals a WHERE a.farm_id=f.id AND a.status IN (`+activeStatusesSQL+`))
		    OR EXISTS (SELECT 1 FROM batches b WHERE b.farm_id=f.id AND b.status='active' AND b.live_count>0)
		    OR EXISTS (SELECT 1 FROM plots p WHERE p.farm_id=f.id AND p.status IN ('planned','growing')))
		AND NOT EXISTS (SELECT 1 FROM disease_watch_runs r WHERE r.farm_id=f.id AND r.started_at >= ?)`, since.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// LastScheduled is the most recent time the nightly check was due: today at hh:mm if that has passed, else
// yesterday at hh:mm, in the computer's own time zone.
func LastScheduled(now time.Time, at string) (time.Time, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(at))
	if err != nil {
		return time.Time{}, fmt.Errorf("the nightly check time must look like 02:00")
	}
	local := now.Local()
	due := time.Date(local.Year(), local.Month(), local.Day(), t.Hour(), t.Minute(), 0, 0, time.Local)
	if due.After(local) {
		due = due.AddDate(0, 0, -1)
	}
	return due, nil
}
