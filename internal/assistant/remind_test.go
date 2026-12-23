package assistant

import (
	"context"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/farm"
)

func TestAddReminder(t *testing.T) {
	s, audit := setup(t)
	ctx := context.Background()
	for _, name := range []string{"Tomato bed", "Tomato tunnel"} {
		if _, err := s.Farms.CreatePlot(ctx, "f1", "u1", farm.Plot{Name: name, AreaM2: 10}); err != nil {
			t.Fatal(err)
		}
	}
	tomorrow := s.now().AddDate(0, 0, 1).Format("2006-01-02")
	ask := map[string]any{"title": "Add fertilizer", "day": "tomorrow", "about": "tomato bed", "time": "07:30"}
	ans, bad := call(t, s, "add_reminder", ask)
	if bad != "" {
		t.Fatal(bad)
	}
	r := ans["reminder"].(map[string]any)
	if ans["added"] != true || r["due_on"] != tomorrow || r["due_time"] != "07:30" || r["subject_type"] != "plot" {
		t.Fatalf("got %v", ans)
	}
	// Repeating the call adds nothing.
	if ans, _ = call(t, s, "add_reminder", ask); ans["already_there"] != true {
		t.Fatalf("added twice: %v", ans)
	}
	if notes, _ := s.Farms.ListNotes(ctx, "f1", farm.NoteFilter{}); len(notes) != 1 {
		t.Fatalf("%d reminders", len(notes))
	}
	// It is a task, not part of what the records say.
	ans, _ = call(t, s, "tasks", nil)
	tasks := ans["tasks"].([]any)
	if len(tasks) != 1 || tasks[0].(map[string]any)["group"] != "task" {
		t.Fatalf("tasks: %v", ans)
	}
	for _, c := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{"title": "Add fertilizer", "day": "tomorrow", "about": "tomato"}, "fits several"},
		{map[string]any{"title": "Add fertilizer", "day": "tomorrow", "about": "Banana"}, "nothing on the farm"},
		{map[string]any{"title": "Add fertilizer", "day": "2020-01-01"}, "has passed"},
		{map[string]any{"title": "Add fertilizer", "day": "someday"}, "must be today"},
		{map[string]any{"title": "Add fertilizer"}, "day is required"},
		{map[string]any{"title": "x", "day": "today", "time": "25:99"}, ""},
	} {
		if _, msg := call(t, s, "add_reminder", c.args); msg == "" || !strings.Contains(msg, c.want) {
			t.Errorf("%v: %q", c.args, msg)
		}
	}
	if ans, bad = call(t, s, "add_reminder", map[string]any{"title": "Check hooves", "day": "today", "about": "Lakshmi", "repeats": "weekly"}); bad != "" {
		t.Fatal(bad)
	}
	if ans["reminder"].(map[string]any)["subject_type"] != "animal" {
		t.Fatalf("got %v", ans)
	}
	if strings.Contains(audit.String(), "fertilizer") {
		t.Fatal("the audit holds the reminder's words")
	}
}
