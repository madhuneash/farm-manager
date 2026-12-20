package farm

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// FeedSwitchDays is how far ahead the farm is told to get the next stage's feed ready.
const FeedSwitchDays = 7

// Growth is where one animal, flock or fish batch is in its growth: its age, stage, the feed for that stage and
// when it moves on to the next.
type Growth struct {
	SubjectType string                `json:"subject_type"` // animal | batch
	SubjectID   string                `json:"subject_id"`
	Tag         string                `json:"tag"`
	Label       string                `json:"label"`
	SpeciesID   string                `json:"species_id"`
	Head        int                   `json:"head"`
	AgeDays     int                   `json:"age_days"`             // since birth or hatching; for fish, days in this stage
	BornOn      string                `json:"born_on,omitempty"`    // the date the age counts from
	FromStart   bool                  `json:"from_start,omitempty"` // no birth date: counted from the batch's start date
	InStage     bool                  `json:"in_stage,omitempty"`   // fish: AgeDays counts from entering the stage
	Stage       catalog.GrowthStage   `json:"stage"`
	Next        *catalog.GrowthStage  `json:"next,omitempty"`
	NextOn      string                `json:"next_on,omitempty"` // when the next stage starts
	DaysToNext  int                   `json:"days_to_next"`
	Stages      []catalog.GrowthStage `json:"stages"`
	StageSince  string                `json:"stage_since"` // when this stage started
	// StageKg is about how much bought feed one animal eats in this whole stage, and StageLeftKg what is left of
	// it; CycleKg is the total from birth to the last stage (0 when a stage has no daily figure).
	StageKg     float64 `json:"stage_kg"`
	StageLeftKg float64 `json:"stage_left_kg"`
	CycleKg     float64 `json:"cycle_kg"`
}

// SwitchSoon is true when the next stage's feed is due within FeedSwitchDays.
func (g Growth) SwitchSoon() bool {
	return g.Next != nil && g.DaysToNext <= FeedSwitchDays && g.Next.Feed != g.Stage.Feed
}

// FarmGrowth works out the growth stage of every animal with a birth date and every active flock or batch on
// the farm. Animals without a birth date, eggs in an incubator and species with no plan are left out.
func (s *Store) FarmGrowth(ctx context.Context, farmID string) ([]Growth, error) {
	today := s.today()
	out := []Growth{}
	animals, err := s.ListAnimals(ctx, farmID, AnimalFilter{})
	if err != nil {
		return nil, err
	}
	for _, a := range animals {
		if a.DOB == nil || *a.DOB == "" {
			continue
		}
		plan, ok := catalog.Growth(a.SpeciesID, "")
		if !ok || plan.FromStage {
			continue
		}
		label := a.Tag
		if a.Nickname != "" {
			label += " (" + a.Nickname + ")"
		}
		g := Growth{SubjectType: "animal", SubjectID: a.ID, Tag: a.Tag, Label: label, SpeciesID: a.SpeciesID, Head: 1, BornOn: *a.DOB}
		fill(&g, plan, daysBetween(*a.DOB, today), *a.DOB)
		totals(&g)
		out = append(out, g)
	}
	batches, err := s.ListBatches(ctx, farmID, "", "active", "")
	if err != nil {
		return nil, err
	}
	for _, b := range batches {
		if b.Stage == "incubating" || b.LiveCount <= 0 {
			continue
		}
		plan, ok := catalog.Growth(b.SpeciesID, b.Purpose)
		if !ok {
			continue
		}
		label := b.Tag
		if b.Name != "" {
			label += " (" + b.Name + ")"
		}
		g := Growth{SubjectType: "batch", SubjectID: b.ID, Tag: b.Tag, Label: label, SpeciesID: b.SpeciesID, Head: b.LiveCount}
		if plan.FromStage {
			// Fish are stocked at any stage, so the clock runs from when the batch entered its stage.
			idx := plan.Index(b.Stage)
			if idx < 0 {
				continue
			}
			since := b.StartDate
			if ev, _ := s.lastBatchEvent(ctx, farmID, b.ID, "stage"); ev != nil {
				since = ev.Date
			}
			g.InStage = true
			g.BornOn = since
			g.Stages = plan.Stages
			g.Stage, g.StageSince = plan.Stages[idx], since
			g.AgeDays = daysBetween(since, today)
			if idx+1 < len(plan.Stages) {
				n := plan.Stages[idx+1]
				g.Next = &n
				g.NextOn = addDays(since, n.FromDays-g.Stage.FromDays)
				g.DaysToNext = daysBetween(today, g.NextOn)
			}
			totals(&g)
			out = append(out, g)
			continue
		}
		born := b.StartDate
		if b.BornOn != nil && *b.BornOn != "" {
			born = *b.BornOn
		} else {
			// No hatch date: the start date may be when grown birds were bought. If the flock's stage is later than its
			// age from the start date says, count its age from the start of that stage instead.
			g.FromStart = true
			if idx := plan.Index(b.Stage); idx >= 0 && plan.Stages[idx].FromDays > daysBetween(born, today) {
				born = addDays(b.StartDate, -plan.Stages[idx].FromDays)
			}
		}
		g.BornOn = born
		fill(&g, plan, daysBetween(born, today), born)
		totals(&g)
		out = append(out, g)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Tag < out[j].Tag })
	return out, nil
}

// totals works out the feed for the stage and the whole cycle from each stage's daily amount and length.
func totals(g *Growth) {
	for i, st := range g.Stages {
		if i+1 >= len(g.Stages) {
			break // the last stage has no end
		}
		kg := st.KgPerDay * float64(g.Stages[i+1].FromDays-st.FromDays)
		g.CycleKg += kg
		if st.ID == g.Stage.ID {
			g.StageKg = kg
			if g.Next != nil && g.DaysToNext > 0 {
				g.StageLeftKg = st.KgPerDay * float64(g.DaysToNext)
			}
		}
	}
	g.StageKg, g.StageLeftKg, g.CycleKg = round1(g.StageKg), round1(g.StageLeftKg), round1(g.CycleKg)
}

func fill(g *Growth, plan catalog.GrowthPlan, age int, born string) {
	if age < 0 {
		age = 0
	}
	g.AgeDays, g.Stages = age, plan.Stages
	now, next := plan.StageAt(age)
	g.Stage, g.StageSince = now, addDays(born, now.FromDays)
	if next != nil {
		g.Next = next
		g.NextOn = addDays(born, next.FromDays)
		g.DaysToNext = next.FromDays - age
	}
}

// lastBatchEvent is a batch's most recent event of a type that hasn't been voided.
func (s *Store) lastBatchEvent(ctx context.Context, farmID, batchID, typ string) (*Event, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM events WHERE farm_id=? AND subject_type='batch' AND subject_id=? AND type=? AND voided_at IS NULL
		ORDER BY date DESC, created_at DESC LIMIT 1`, farmID, batchID, typ).Scan(&id)
	if err != nil {
		return nil, nil
	}
	e, err := s.getEvent(ctx, s.DB, farmID, id)
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// AdvanceStages moves flocks and fish batches on to the stage their age has reached, recording a "stage" event
// marked auto so it shows in their history and can be undone. It only moves forward, and never past a stage
// someone set by hand after the new stage began.
func (s *Store) AdvanceStages(ctx context.Context, farmID string) ([]string, error) {
	growth, err := s.FarmGrowth(ctx, farmID)
	if err != nil {
		return nil, err
	}
	var owner, currency string
	if err := s.DB.QueryRowContext(ctx, `SELECT m.user_id, f.currency FROM farm_members m JOIN farms f ON f.id=m.farm_id WHERE m.farm_id=? AND m.role='owner' LIMIT 1`, farmID).Scan(&owner, &currency); err != nil {
		return nil, nil
	}
	moved := []string{}
	for _, g := range growth {
		if g.SubjectType != "batch" {
			continue
		}
		b, err := s.GetBatch(ctx, farmID, g.SubjectID)
		if err != nil {
			continue
		}
		target, since := g.Stage.BatchStage, g.StageSince
		if g.InStage {
			if g.Next == nil || g.DaysToNext > 0 {
				continue
			}
			target, since = g.Next.BatchStage, g.NextOn
		}
		if target == "" || target == b.Stage || !laterStage(b.SpeciesID, b.Stage, target) {
			continue
		}
		if ev, _ := s.lastBatchEvent(ctx, farmID, b.ID, "stage"); ev != nil && ev.Date >= since && ev.Data["auto"] != true {
			continue // someone set the stage by hand since: leave it
		}
		name := target
		if g.InStage {
			name = g.Next.Name
		} else {
			name = g.Stage.Name
		}
		_, err = s.RecordEvent(ctx, farmID, owner, currency, Event{SubjectType: "batch", SubjectID: b.ID, Type: "stage", Date: s.today(),
			Data: map[string]any{"stage": target, "auto": true, "note": "Moved on by age: " + name + ". Feed now: " + feedOf(g, target)}})
		if err != nil {
			return moved, err
		}
		moved = append(moved, b.Tag+" → "+strings.ReplaceAll(target, "_", " "))
	}
	return moved, nil
}

func feedOf(g Growth, target string) string {
	if g.InStage && g.Next != nil {
		return g.Next.Feed
	}
	return g.Stage.Feed
}

// laterStage is true when to comes after from in the species' own stage order (or the growth plan's, for fish).
func laterStage(species, from, to string) bool {
	order := []string{}
	if cs, ok := catalog.Get(species); ok && len(cs.Stages) > 0 {
		order = cs.Stages
	} else if plan, ok := catalog.Growth(species, ""); ok {
		for _, st := range plan.Stages {
			order = append(order, st.BatchStage)
		}
	}
	fi, ti := -1, -1
	for i, st := range order {
		if st == from {
			fi = i
		}
		if st == to {
			ti = i
		}
	}
	return fi >= 0 && ti > fi
}

// FarmsWithGrowing lists farms with flocks or fish batches that may need moving on.
func (s *Store) FarmsWithGrowing(ctx context.Context) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT farm_id FROM batches WHERE status='active' AND stage<>'incubating' AND live_count>0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// switchReminder is the task telling the farm to get the next stage's feed ready.
func switchReminder(g Growth) Reminder {
	when := "today"
	switch {
	case g.DaysToNext == 1:
		when = "tomorrow"
	case g.DaysToNext > 1:
		when = "by " + shortDate(g.NextOn)
	}
	title := fmt.Sprintf("%s: switch to %s feed %s", g.Label, strings.ToLower(g.Next.Name), when)
	if g.InStage {
		title = fmt.Sprintf("%s: moving to %s %s, change the feed", g.Label, g.Next.Name, when)
	}
	detail := g.Next.Feed + ". Mix it in over 5–7 days: a quarter new, then half, then three quarters."
	if len(g.Next.Care) > 0 {
		detail += " " + g.Next.Care[0] + "."
	}
	level := "info"
	if g.DaysToNext <= 1 {
		level = "warn"
	}
	return Reminder{Kind: "feed_switch", Level: level, Date: g.NextOn, Title: title, Detail: detail,
		SubjectType: g.SubjectType, SubjectID: g.SubjectID, SubjectTag: g.Tag}
}

// typicalFeedKg is about how much bought feed each species on the farm eats a day: each animal or flock at its
// stage's amount when its age is known, otherwise the species' usual adult amount.
func (s *Store) typicalFeedKg(ctx context.Context, farmID string) (map[string]float64, error) {
	counts, err := s.HeadCounts(ctx, farmID)
	if err != nil {
		return nil, err
	}
	growth, err := s.FarmGrowth(ctx, farmID)
	if err != nil {
		return nil, err
	}
	out := map[string]float64{}
	known := map[string]int{}
	for _, g := range growth {
		if g.Stage.KgPerDay > 0 {
			out[g.SpeciesID] += g.Stage.KgPerDay * float64(g.Head)
			known[g.SpeciesID] += g.Head
		}
	}
	for sp, c := range counts {
		if rest := c.Total - known[sp]; rest > 0 {
			out[sp] += dailyFeedKg[sp] * float64(rest)
		}
	}
	for sp, v := range out {
		out[sp] = round2(v)
	}
	return out, nil
}

// ExcessShare is how far above the usual amount logged use can go before the farm is told it may be overfeeding.
const ExcessShare = 1.3

// excessReminder tells the farm when logged use runs well above what its animals should eat at their age.
func excessReminder(it StockItem) (Reminder, bool) {
	if it.Kind != "feed" || it.UseBasis != "logs" || it.TypicalDailyUse <= 0 || it.AvgDailyUse < it.TypicalDailyUse*ExcessShare {
		return Reminder{}, false
	}
	over := int((it.AvgDailyUse/it.TypicalDailyUse - 1) * 100)
	return Reminder{Kind: "feed_excess", Level: "info", SubjectType: "stock", SubjectID: it.ID, SubjectTag: it.Name,
		Title: fmt.Sprintf("%s: about %d%% more is being used than %d animals need at their age", it.Name, over, it.Head),
		Detail: fmt.Sprintf("About %s %s a day is used; they need about %s %s. Check for spilled, wet or mouldy feed and rats, "+
			"use feeders that don't let birds scratch feed out, and weigh out the day's amount.", strconvFloat(round1(it.AvgDailyUse)), it.Unit, strconvFloat(round1(it.TypicalDailyUse)), it.Unit)}, true
}
