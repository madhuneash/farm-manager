package farm

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// ComingUpDays is how far ahead the Planning page looks.
const ComingUpDays = 90

// ComingUp lists what the next [days] days hold, soonest first: the farmer's own reminders, births, eggs hatching,
// vaccine doses and harvests. What is due today or overdue is on Today's page, not here.
func (s *Store) ComingUp(ctx context.Context, farmID string, days int) ([]Reminder, error) {
	today := s.today(farmID)
	out := []Reminder{}
	add := func(r Reminder) {
		if r.DaysLeft = daysBetween(today, r.Date); r.DaysLeft < 1 || r.DaysLeft > days {
			return
		}
		r.Level, r.Group = "info", groupOf(r.Kind)
		out = append(out, r)
	}

	notes, err := s.ListNotes(ctx, farmID, NoteFilter{})
	if err != nil {
		return nil, err
	}
	for _, n := range notes {
		r := Reminder{Kind: "note", Date: n.DueOn, Title: n.Title, NoteID: n.ID, Time: n.DueTime, AssignedTo: n.AssignedTo}
		if n.SubjectType != "farm" {
			r.SubjectType, r.SubjectID, r.SubjectTag, r.Detail = n.SubjectType, n.SubjectID, n.SubjectLabel, n.SubjectLabel
		}
		add(r)
	}

	due, err := s.Pregnancies(ctx, farmID)
	if err != nil {
		return nil, err
	}
	for _, p := range due {
		if p.ExpectedDue != "" {
			add(Reminder{Kind: "birth_due", Date: p.ExpectedDue, Title: called(p.Nickname, p.Tag) + " due to give birth", SubjectType: "animal", SubjectID: p.AnimalID, SubjectTag: p.Tag})
		}
	}

	batches, err := s.ListBatches(ctx, farmID, "", "", "")
	if err != nil {
		return nil, err
	}
	for _, b := range batches {
		sp, err := s.SpeciesFor(ctx, s.DB, farmID, b.SpeciesID)
		if err != nil || b.Stage != "incubating" || sp.IncubationDays == 0 {
			continue
		}
		add(Reminder{Kind: "hatch_due", Date: addDays(b.StartDate, sp.IncubationDays), Title: fmt.Sprintf("%s eggs in %s should hatch", sp.Name, called(b.Name, b.Tag)), SubjectType: "batch", SubjectID: b.ID, SubjectTag: b.Tag})
	}

	// One line for each vaccine and day, however many animals need it.
	plan, err := s.VaccinePlan(ctx, farmID)
	if err != nil {
		return nil, err
	}
	type dose struct{ vaccine, day string }
	who, names, order := map[dose][]SubjectVaccines{}, map[dose]string{}, []dose{}
	for _, sv := range plan.Subjects {
		for _, d := range sv.Doses {
			if d.Due == "" || d.DaysLeft < 1 || d.DaysLeft > days || d.Status == "done" || d.Status == "too_old" {
				continue
			}
			k := dose{d.VaccineID, d.Due}
			if who[k] == nil {
				order = append(order, k)
			}
			who[k], names[k] = append(who[k], sv), d.Name
		}
	}
	for _, k := range order {
		r := Reminder{Kind: "vaccine_due", Date: k.day, Title: names[k]}
		tags := []string{}
		for _, sv := range who[k] {
			tags = append(tags, called(sv.Name, sv.Tag))
		}
		if len(tags) > 4 {
			tags = append(tags[:4], fmt.Sprintf("and %d more", len(tags)-4))
		}
		r.Detail = strings.Join(tags, ", ")
		if len(who[k]) == 1 {
			r.SubjectType, r.SubjectID, r.SubjectTag = who[k][0].SubjectType, who[k][0].SubjectID, who[k][0].Tag
		}
		add(r)
	}

	plots, err := s.ListPlots(ctx, farmID)
	if err != nil {
		return nil, err
	}
	land, err := s.GetLand(ctx, farmID)
	if err != nil {
		return nil, err
	}
	for _, p := range plots {
		for _, c := range append([]Plot{p}, cropsOf(p)...) {
			if c.Status != "growing" || c.CropID == "" {
				continue
			}
			care, err := s.planFor(ctx, farmID, c, land, "", false)
			if err != nil {
				return nil, err
			}
			if h := care.Harvest; h != nil {
				name := care.CropName
				if p.Name != "" && p.Name != p.Code && !strings.EqualFold(p.Name, name) {
					name = p.Name + ", " + name
				}
				add(Reminder{Kind: "harvest_due", Date: h.From, Title: h.Label + ": " + name, SubjectType: "plot", SubjectID: p.ID, SubjectTag: p.Code, Detail: p.Code})
			}
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out, nil
}

// cropsOf is each extra crop of a plot, as a plot of its own.
func cropsOf(p Plot) []Plot {
	out := []Plot{}
	for _, c := range p.Crops {
		out = append(out, p.asPlot(c))
	}
	return out
}
