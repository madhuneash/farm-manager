package farm

import (
	"context"
	"testing"
)

func TestAReplacedEditIsTold(t *testing.T) {
	s, f, _ := setup(t)
	ctx := context.Background()
	for _, x := range [][]any{{"n1", "animals", "a1", "Lakshmi", "nickname", "Lakshmi", "Latha"}, {"n2", "money_entries", "m1", "", "amount_minor", "900", "500"}} {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO sync_notices(id,farm_id,tbl,record_id,name,box,kept,lost,created_at) VALUES (?,?,?,?,?,?,?,?,?)`, x[0], f, x[1], x[2], x[3], x[4], x[5], x[6], s.stamp()); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]Reminder{}
	list, err := s.Reminders(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range list {
		if r.Kind == "sync" {
			got[r.Key] = r
		}
	}
	if r := got["n1"]; r.Title != "Changed on two devices: Lakshmi" || r.Detail != "Name: “Lakshmi” was kept, “Latha” was replaced." || r.SubjectType != "animal" {
		t.Errorf("a name: %+v", r)
	}
	if r := got["n2"]; r.Detail != "Amount: the newer change was kept. Check it is right." || r.SubjectID != "" {
		t.Errorf("an amount is not shown in paise: %+v", r)
	}
}
