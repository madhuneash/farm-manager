package farm

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// syncNoticeDays is how long an alert about a replaced edit stays.
const syncNoticeDays = 7

var boxWords = map[string]string{"nickname": "Name", "own_tag": "Your own tag", "dob": "Birth date", "born_on": "Birth date", "location_id": "Place",
	"amount_minor": "Amount", "qty": "Quantity", "area_m2": "Size", "planted_on": "Planting date", "due_on": "Due date", "crop_id": "Crop", "crop_name": "Crop"}

var recordPages = map[string]string{"animals": "animal", "batches": "batch", "plots": "plot", "hives": "hive", "houseplants": "houseplant", "stores": "store"}

// syncReminders lists edits a sync replaced because two devices changed the same box.
func (s *Store) syncReminders(ctx context.Context, farmID string, add func(Reminder)) error {
	since := s.Now().UTC().AddDate(0, 0, -syncNoticeDays).Format(time.RFC3339)
	rows, err := s.DB.QueryContext(ctx, `SELECT id,tbl,record_id,name,box,kept,lost,created_at FROM sync_notices WHERE farm_id=? AND created_at>=? ORDER BY created_at DESC LIMIT 20`, farmID, since)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, tbl, record, name, box, kept, lost, at string
		if err := rows.Scan(&id, &tbl, &record, &name, &box, &kept, &lost, &at); err != nil {
			return err
		}
		word := boxWords[box]
		if word == "" {
			word = strings.ReplaceAll(box, "_", " ")
			word = strings.ToUpper(word[:1]) + word[1:]
		}
		if name == "" {
			name = "a record"
		}
		shown := func(v string) string {
			if v == "" {
				return "nothing"
			}
			return "“" + clipRunes(v, 60) + "”"
		}
		r := Reminder{Kind: "sync", Level: "warn", Date: s.today(farmID), Key: id, Title: "Changed on two devices: " + name,
			SubjectType: recordPages[tbl], SubjectID: record}
		if r.SubjectType == "" {
			r.SubjectID = ""
		}
		if box == "amount_minor" || strings.HasSuffix(box, "_id") {
			r.Detail = fmt.Sprintf("%s: the newer change was kept. Check it is right.", word)
		} else {
			r.Detail = fmt.Sprintf("%s: %s was kept, %s was replaced.", word, shown(kept), shown(lost))
		}
		add(r)
	}
	return rows.Err()
}
