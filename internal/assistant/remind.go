package assistant

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farm"
)

func inGroup(all []farm.Reminder, group string) []farm.Reminder {
	out := []farm.Reminder{}
	for _, r := range all {
		if r.Group == group {
			out = append(out, r)
		}
	}
	return out
}

// addReminder adds one reminder for the owner. It is the only tool that writes: it can't change or remove anything.
func (s *Server) addReminder(ctx context.Context, f account.Farm, args map[string]any, out map[string]any) error {
	u, err := s.owner(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	today := now.Format("2006-01-02")
	day := strings.ToLower(strings.TrimSpace(str(args, "day")))
	switch day {
	case "today":
		day = today
	case "tomorrow":
		day = now.AddDate(0, 0, 1).Format("2006-01-02")
	}
	if !dateRe.MatchString(day) {
		return refuse("day must be today, tomorrow or a date as YYYY-MM-DD")
	}
	if day < today {
		return refuse("that day has passed (today is %s): ask the owner which day they mean", today)
	}
	n := farm.Note{Title: str(args, "title"), Note: str(args, "note"), DueOn: day, DueTime: str(args, "time"), Repeats: str(args, "repeats"), SubjectType: "farm"}
	if about := strings.TrimSpace(str(args, "about")); about != "" && !strings.EqualFold(about, "farm") && !strings.EqualFold(about, f.Name) {
		subject, err := s.subject(ctx, f, about)
		if err != nil {
			return err
		}
		n.SubjectType, n.SubjectID = subject.kind, subject.id
	}
	open, err := s.Farms.ListNotes(ctx, f.ID, farm.NoteFilter{})
	if err != nil {
		return err
	}
	for _, o := range open {
		if strings.EqualFold(o.Title, strings.TrimSpace(n.Title)) && o.SubjectType == n.SubjectType && o.SubjectID == n.SubjectID && o.DueOn == n.DueOn && (n.DueTime == "" || o.DueTime == n.DueTime) {
			out["reminder"], out["already_there"] = o, true // asked twice, or the call was repeated
			return nil
		}
	}
	saved, err := s.Farms.CreateNote(ctx, f.ID, u.ID, n)
	if msg, ok := farm.InvalidMessage(err); ok {
		return refuse("%s", msg)
	}
	if err != nil {
		return err
	}
	out["reminder"], out["added"] = saved, true
	return nil
}

type subject struct{ kind, id, label string }

// subject finds the one thing the owner named. Its exact code or name wins over a part of one; when several
// fit, the assistant is told which, so it can ask.
func (s *Server) subject(ctx context.Context, f account.Farm, about string) (subject, error) {
	want := strings.ToLower(about)
	var exact, part []subject
	add := func(kind, id, code string, names ...string) {
		label := code
		hit, whole := false, strings.EqualFold(code, about)
		for _, n := range append([]string{code}, names...) {
			if n == "" {
				continue
			}
			if n != code && label == code {
				label += " (" + n + ")"
			}
			l := strings.ToLower(n)
			whole = whole || l == want
			// "the tomato plot" names Tomato, and "tomato" names Tomato beds.
			hit = hit || strings.Contains(l, want) || (len(l) > 3 && strings.Contains(" "+want+" ", " "+l+" "))
		}
		switch {
		case whole:
			exact = append(exact, subject{kind, id, label})
		case hit:
			part = append(part, subject{kind, id, label})
		}
	}
	plots, err := s.Farms.ListPlots(ctx, f.ID)
	if err != nil {
		return subject{}, err
	}
	for _, p := range plots {
		names := []string{p.Name, p.CropName}
		for _, c := range p.Crops {
			names = append(names, c.CropName)
		}
		add("plot", p.ID, p.Code, names...)
	}
	animals, err := s.Farms.ListAnimals(ctx, f.ID, farm.AnimalFilter{})
	if err != nil {
		return subject{}, err
	}
	for _, a := range animals {
		add("animal", a.ID, a.Tag, a.Nickname)
	}
	batches, err := s.Farms.ListBatches(ctx, f.ID, "", "", "")
	if err != nil {
		return subject{}, err
	}
	for _, b := range batches {
		add("batch", b.ID, b.Tag, b.Name)
	}
	plants, err := s.Farms.ListHousePlants(ctx, f.ID)
	if err != nil {
		return subject{}, err
	}
	for _, p := range plants {
		add("houseplant", p.ID, p.Code, p.Nickname, p.Name)
	}
	hives, err := s.Farms.ListHives(ctx, f.ID)
	if err != nil {
		return subject{}, err
	}
	for _, h := range hives {
		add("hive", h.ID, h.Code, h.Name)
	}
	stores, err := s.Farms.ListStores(ctx, f.ID)
	if err != nil {
		return subject{}, err
	}
	for _, st := range stores {
		add("store", st.ID, st.Code, st.Name)
	}
	found := exact
	if len(found) == 0 {
		found = part
	}
	switch len(found) {
	case 0:
		return subject{}, refuse("nothing on the farm is called %q: ask the owner which one they mean, or leave out about to put it on the whole farm", about)
	case 1:
		return found[0], nil
	}
	labels := []string{}
	for _, x := range found {
		labels = append(labels, x.label)
	}
	sort.Strings(labels)
	return subject{}, refuse("%q fits several: %s. Ask the owner which one", about, strings.Join(firstN(labels, 8), "; "))
}

// notes finds what people wrote about things on the farm. When nothing fits, it says whether other words would.
func (s *Server) notes(ctx context.Context, f account.Farm, args map[string]any, out map[string]any) error {
	found, onIt, err := s.Farms.SearchNotes(ctx, f.ID, str(args, "about"), str(args, "search"))
	if err != nil {
		return err
	}
	kept := firstN(found, num(args, "limit", 50))
	out["notes"], out["found"] = kept, len(found)
	if len(found) == 0 {
		out["note"] = "No notes fit."
		if onIt > 0 {
			out["note"] = fmt.Sprintf("No note has all those words, but there are %d without them: call again without search and read those.", onIt)
		}
	}
	return nil
}
