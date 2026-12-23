package farm

import (
	"context"
	"strings"
	"testing"
)

func TestReminderNotes(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01
	ctx := context.Background()
	h, err := s.CreateHive(ctx, f, u, Hive{Name: "Mango tree", Bee: "apis_cerana", BoxType: "newton", Site: "Orchard", ColonyStartedOn: str("2025-03-01"), ColonySource: "swarm", Frames: 8})
	if err != nil {
		t.Fatal(err)
	}

	// "Replace the queen tomorrow" on the hive, at 7 in the morning.
	n, err := s.CreateNote(ctx, f, u, Note{SubjectType: "hive", SubjectID: h.ID, Title: " Replace the queen ", Note: "new queen from Ravi", DueOn: "2026-06-02", DueTime: "07:00"})
	if err != nil {
		t.Fatal(err)
	}
	if n.Title != "Replace the queen" || n.Status != "open" || n.DaysLeft != 1 || n.SubjectLabel != "Mango tree ("+h.Code+")" || n.Repeats != "none" {
		t.Fatalf("new reminder: %+v", n)
	}
	rem, _ := s.Reminders(ctx, f)
	found := false
	for _, r := range rem {
		if r.NoteID == n.ID {
			found = r.Kind == "note" && r.Level == "info" && r.Time == "07:00" && r.SubjectType == "hive" && strings.Contains(r.Title, "Replace the queen")
		}
	}
	if !found {
		t.Fatalf("not on the task list: %+v", rem)
	}

	// Mistakes are refused with a reason.
	for _, bad := range []Note{
		{Title: "", DueOn: "2026-06-02"},
		{Title: "x", DueOn: "tomorrow"},
		{Title: "x", DueOn: "2026-06-02", DueTime: "25:00"},
		{Title: "x", DueOn: "2026-06-02", Repeats: "fortnightly"},
		{Title: "x", DueOn: "2026-06-02", Repeats: "days"},
		{Title: "x", DueOn: "2026-06-02", SubjectType: "hive", SubjectID: "nope"},
		{Title: "x", DueOn: "2026-06-02", SubjectType: "tractor", SubjectID: "x"},
		{Title: "x", DueOn: "2026-06-02", AssignedTo: "stranger"},
	} {
		if _, err := s.CreateNote(ctx, f, u, bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}

	// Snoozed to the day after, then done: it leaves the list and stays in the history.
	n, err = s.SnoozeNote(ctx, f, u, n.ID, "2026-06-03", "")
	if err != nil || n.DueOn != "2026-06-03" || n.DueTime != "07:00" {
		t.Fatalf("snooze: %+v %v", n, err)
	}
	done, next, err := s.CompleteNote(ctx, f, u, n.ID)
	if err != nil || done.Status != "done" || done.DoneAt == nil || next != nil {
		t.Fatalf("done: %+v %v %v", done, next, err)
	}
	if _, _, err := s.CompleteNote(ctx, f, u, n.ID); err == nil {
		t.Error("done twice")
	}
	open, _ := s.ListNotes(ctx, f, NoteFilter{SubjectType: "hive", SubjectID: h.ID})
	hist, _ := s.ListNotes(ctx, f, NoteFilter{SubjectType: "hive", SubjectID: h.ID, Status: "done"})
	if len(open) != 0 || len(hist) != 1 {
		t.Fatalf("after done: %d open, %d in the history", len(open), len(hist))
	}

	// A weekly reminder that was overdue comes back on the first week after today, not overdue again.
	w, err := s.CreateNote(ctx, f, u, Note{Title: "Check for swarm cells", SubjectType: "hive", SubjectID: h.ID, DueOn: "2026-05-20", Repeats: "weekly"})
	if err != nil {
		t.Fatal(err)
	}
	if w.DaysLeft != -12 {
		t.Fatalf("overdue days: %d", w.DaysLeft)
	}
	rem, _ = s.Reminders(ctx, f)
	for _, r := range rem {
		if r.NoteID == w.ID && r.Level != "alert" {
			t.Errorf("overdue reminder level %q", r.Level)
		}
	}
	_, next, err = s.CompleteNote(ctx, f, u, w.ID)
	if err != nil || next == nil || next.DueOn != "2026-06-03" || next.Repeats != "weekly" || next.Status != "open" {
		t.Fatalf("next weekly: %+v %v", next, err)
	}

	// Every 21 days, monthly and yearly.
	if got := nextDue("2026-06-01", "days", 21, "2026-06-01"); got != "2026-06-22" {
		t.Errorf("every 21 days: %s", got)
	}
	if got := nextDue("2026-01-31", "monthly", 0, "2026-01-31"); got != "2026-02-28" {
		t.Errorf("monthly: %s", got)
	}
	if got := nextDue("2025-06-01", "yearly", 0, "2026-06-01"); got != "2027-06-01" {
		t.Errorf("yearly: %s", got)
	}

	// A farm-wide reminder, far ahead, isn't on today's list; cancelling keeps it in the history.
	far, err := s.CreateNote(ctx, f, u, Note{Title: "Renew the pond licence", DueOn: "2026-09-01", AssignedTo: u})
	if err != nil || far.SubjectType != "farm" || far.SubjectLabel != "Farm" || far.AssignedName == "" {
		t.Fatalf("farm reminder: %+v %v", far, err)
	}
	rem, _ = s.Reminders(ctx, f)
	for _, r := range rem {
		if r.NoteID == far.ID {
			t.Error("a reminder three months away is on today's list")
		}
	}
	if err := s.CancelNote(ctx, f, u, far.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateNote(ctx, f, u, far.ID, Note{Title: "x", DueOn: "2026-09-02"}); err == nil {
		t.Error("edited a cancelled reminder")
	}
	all, _ := s.ListNotes(ctx, f, NoteFilter{Status: "all"})
	if len(all) != 4 {
		t.Fatalf("all reminders: %d", len(all))
	}
}
