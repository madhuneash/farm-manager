package farm

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
)

// Note is a reminder someone wrote themselves, such as "replace the queen" on a hive tomorrow. It hangs
// on one thing on the farm (or on the farm itself), is due on a day and maybe at a time, and can repeat.
type Note struct {
	ID           string  `json:"id"`
	SubjectType  string  `json:"subject_type"` // farm, animal, batch, hive, plot, houseplant, store
	SubjectID    string  `json:"subject_id"`
	SubjectLabel string  `json:"subject_label"` // COW-26-0001 (Lakshmi), HIV-01 ...: worked out, not stored
	Title        string  `json:"title"`
	Note         string  `json:"note"`
	DueOn        string  `json:"due_on"`
	DueTime      string  `json:"due_time"` // HH:MM, or empty
	Repeats      string  `json:"repeats"`  // none, daily, weekly, monthly, yearly, days
	RepeatDays   int     `json:"repeat_days"`
	AssignedTo   string  `json:"assigned_to"`
	AssignedName string  `json:"assigned_name"`
	Status       string  `json:"status"` // open, done, cancelled
	DoneAt       *string `json:"done_at"`
	DoneBy       string  `json:"done_by"`
	CreatedBy    string  `json:"created_by"`
	CreatedAt    string  `json:"created_at"`
	DaysLeft     int     `json:"days_left"` // until it is due; below 0 when overdue
}

// NoteFilter narrows ListNotes: one thing's reminders, and open, done or all.
type NoteFilter struct {
	SubjectType string
	SubjectID   string
	Status      string // open (default), done, all
}

const noteCols = `id, subject_type, subject_id, title, note, due_on, due_time, repeats, repeat_days, assigned_to, status, done_at, done_by, created_by, created_at`

var (
	noteSubjects = map[string]string{ // subject type -> its table
		"animal": "animals", "batch": "batches", "hive": "hives", "plot": "plots", "houseplant": "houseplants", "store": "stores",
	}
	noteRepeats = map[string]bool{"none": true, "daily": true, "weekly": true, "monthly": true, "yearly": true, "days": true}
	clockTime   = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

func scanNote(sc interface{ Scan(...any) error }) (Note, error) {
	var n Note
	var done sql.NullString
	err := sc.Scan(&n.ID, &n.SubjectType, &n.SubjectID, &n.Title, &n.Note, &n.DueOn, &n.DueTime, &n.Repeats, &n.RepeatDays,
		&n.AssignedTo, &n.Status, &done, &n.DoneBy, &n.CreatedBy, &n.CreatedAt)
	if done.Valid {
		n.DoneAt = &done.String
	}
	return n, err
}

func (s *Store) validateNote(ctx context.Context, farmID string, n *Note) error {
	n.Title, n.Note = strings.TrimSpace(n.Title), strings.TrimSpace(n.Note)
	n.DueTime = strings.TrimSpace(n.DueTime)
	if n.Title == "" {
		return Invalid("say what to be reminded of")
	}
	if len([]rune(n.Title)) > 120 || len([]rune(n.Note)) > 1000 {
		return Invalid("the reminder is too long (120 characters for the title, 1000 for the note)")
	}
	if _, err := time.Parse(dateLayout, n.DueOn); err != nil {
		return Invalid("pick the day to be reminded")
	}
	if n.DueTime != "" && !clockTime.MatchString(n.DueTime) {
		return Invalid("the time should look like 06:30")
	}
	if n.Repeats == "" {
		n.Repeats = "none"
	}
	if !noteRepeats[n.Repeats] {
		return Invalid("unknown repeat %q", n.Repeats)
	}
	if n.Repeats == "days" && (n.RepeatDays < 1 || n.RepeatDays > 365) {
		return Invalid("repeat every 1 to 365 days")
	}
	if n.Repeats != "days" {
		n.RepeatDays = 0
	}
	if n.SubjectType == "" || n.SubjectType == "farm" {
		n.SubjectType, n.SubjectID = "farm", ""
	} else {
		tbl, ok := noteSubjects[n.SubjectType]
		if !ok {
			return Invalid("a reminder can be on an animal, a flock or batch, a hive, a plot, a house plant, a store or the farm")
		}
		var one int
		err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM `+tbl+` WHERE id=? AND farm_id=?`, n.SubjectID, farmID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return Invalid("that %s isn't on this farm", n.SubjectType)
		}
		if err != nil {
			return err
		}
	}
	if n.AssignedTo != "" {
		var one int
		err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM farm_members WHERE farm_id=? AND user_id=?`, farmID, n.AssignedTo).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return Invalid("that person isn't on this farm's team")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// CreateNote adds a reminder.
func (s *Store) CreateNote(ctx context.Context, farmID, userID string, n Note) (Note, error) {
	if err := s.validateNote(ctx, farmID, &n); err != nil {
		return n, err
	}
	if n.DueOn < s.today(farmID) {
		if err := ask(ctx, "%s has already passed. Save the reminder anyway?", shortDate(n.DueOn)); err != nil {
			return n, err
		}
	}
	n.ID = NewID()
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		if err := insertNote(ctx, tx, farmID, userID, n, s.stamp()); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "reminder.create", "reminder", n.ID, n.Title)
	})
	if err != nil {
		return n, err
	}
	return s.GetNote(ctx, farmID, n.ID)
}

func insertNote(ctx context.Context, q queryer, farmID, userID string, n Note, now string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO reminder_notes(id,farm_id,subject_type,subject_id,title,note,due_on,due_time,repeats,repeat_days,assigned_to,status,created_by,created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,'open',?,?)`, n.ID, farmID, n.SubjectType, n.SubjectID, n.Title, n.Note, n.DueOn, n.DueTime,
		n.Repeats, n.RepeatDays, n.AssignedTo, userID, now)
	return err
}

// UpdateNote changes an open reminder: what it says, when, how it repeats, who it is for. Its subject
// stays.
func (s *Store) UpdateNote(ctx context.Context, farmID, userID, id string, n Note) (Note, error) {
	cur, err := s.GetNote(ctx, farmID, id)
	if err != nil {
		return n, err
	}
	if cur.Status != "open" {
		return n, Invalid("this reminder is already %s", cur.Status)
	}
	n.SubjectType, n.SubjectID = cur.SubjectType, cur.SubjectID
	if err := s.validateNote(ctx, farmID, &n); err != nil {
		return n, err
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE reminder_notes SET title=?, note=?, due_on=?, due_time=?, repeats=?, repeat_days=?, assigned_to=?
			WHERE id=? AND farm_id=?`, n.Title, n.Note, n.DueOn, n.DueTime, n.Repeats, n.RepeatDays, n.AssignedTo, id, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "reminder.update", "reminder", id, n.Title)
	})
	if err != nil {
		return n, err
	}
	return s.GetNote(ctx, farmID, id)
}

// SnoozeNote moves an open reminder to another day (and time, when given).
func (s *Store) SnoozeNote(ctx context.Context, farmID, userID, id, dueOn, dueTime string) (Note, error) {
	cur, err := s.GetNote(ctx, farmID, id)
	if err != nil {
		return cur, err
	}
	cur.DueOn = dueOn
	if dueTime != "" {
		cur.DueTime = dueTime
	}
	return s.UpdateNote(ctx, farmID, userID, id, cur)
}

// CompleteNote marks a reminder done. A repeating one makes its next reminder, on the first repeat day
// after today, and returns it too.
func (s *Store) CompleteNote(ctx context.Context, farmID, userID, id string) (Note, *Note, error) {
	cur, err := s.GetNote(ctx, farmID, id)
	if err != nil {
		return cur, nil, err
	}
	if cur.Status != "open" {
		return cur, nil, Invalid("this reminder is already %s", cur.Status)
	}
	var next *Note
	if cur.Repeats != "none" {
		n := cur
		n.ID = NewID()
		n.DueOn = nextDue(cur.DueOn, cur.Repeats, cur.RepeatDays, s.today(farmID))
		next = &n
	}
	now := s.stamp()
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE reminder_notes SET status='done', done_at=?, done_by=? WHERE id=? AND farm_id=?`, now, userID, id, farmID); err != nil {
			return err
		}
		if next != nil {
			if err := insertNote(ctx, tx, farmID, cur.CreatedBy, *next, now); err != nil {
				return err
			}
		}
		return s.Audit(ctx, tx, farmID, userID, "reminder.done", "reminder", id, cur.Title)
	})
	if err != nil {
		return cur, nil, err
	}
	done, err := s.GetNote(ctx, farmID, id)
	if err != nil || next == nil {
		return done, nil, err
	}
	n, err := s.GetNote(ctx, farmID, next.ID)
	return done, &n, err
}

// CancelNote takes a reminder off without marking it done. It stays in the history.
func (s *Store) CancelNote(ctx context.Context, farmID, userID, id string) error {
	cur, err := s.GetNote(ctx, farmID, id)
	if err != nil {
		return err
	}
	if cur.Status != "open" {
		return Invalid("this reminder is already %s", cur.Status)
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE reminder_notes SET status='cancelled', done_at=?, done_by=? WHERE id=? AND farm_id=?`, s.stamp(), userID, id, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "reminder.cancel", "reminder", id, cur.Title)
	})
}

// nextDue is the first repeat of due that falls after today, so a reminder done late doesn't come back
// already overdue.
func nextDue(due, repeats string, every int, today string) string {
	t, err := time.Parse(dateLayout, due)
	if err != nil {
		return today
	}
	step := func(t time.Time) time.Time {
		switch repeats {
		case "daily":
			return t.AddDate(0, 0, 1)
		case "weekly":
			return t.AddDate(0, 0, 7)
		case "monthly":
			// The same day next month, or its last day when the month is shorter (31 Jan, then 28 Feb).
			first := time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC)
			last := first.AddDate(0, 1, -1).Day()
			return time.Date(first.Year(), first.Month(), min(t.Day(), last), 0, 0, 0, 0, time.UTC)
		case "yearly":
			return t.AddDate(1, 0, 0)
		default:
			return t.AddDate(0, 0, max(every, 1))
		}
	}
	for i := 0; i < 5000; i++ {
		t = step(t)
		if t.Format(dateLayout) > today {
			break
		}
	}
	return t.Format(dateLayout)
}

// GetNote returns one reminder.
func (s *Store) GetNote(ctx context.Context, farmID, id string) (Note, error) {
	n, err := scanNote(s.DB.QueryRowContext(ctx, `SELECT `+noteCols+` FROM reminder_notes WHERE id=? AND farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	if err != nil {
		return n, err
	}
	ns := []*Note{&n}
	return n, s.fillNotes(ctx, farmID, ns)
}

// ListNotes returns reminders: open ones soonest first, done and cancelled ones latest first.
func (s *Store) ListNotes(ctx context.Context, farmID string, f NoteFilter) ([]Note, error) {
	q := `SELECT ` + noteCols + ` FROM reminder_notes WHERE farm_id=?`
	args := []any{farmID}
	if f.SubjectType != "" {
		q += ` AND subject_type=?`
		args = append(args, f.SubjectType)
		if f.SubjectType != "farm" {
			q += ` AND subject_id=?`
			args = append(args, f.SubjectID)
		}
	}
	switch f.Status {
	case "", "open":
		q += ` AND status='open' ORDER BY due_on, (due_time=''), due_time, created_at`
	case "done":
		q += ` AND status<>'open' ORDER BY done_at DESC LIMIT 200`
	case "all":
		q += ` ORDER BY (status<>'open'), CASE WHEN status='open' THEN due_on END, done_at DESC LIMIT 300`
	default:
		return nil, Invalid("unknown status %q", f.Status)
	}
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Note{}
	for rows.Next() {
		n, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ps := make([]*Note, len(out))
	for i := range out {
		ps[i] = &out[i]
	}
	return out, s.fillNotes(ctx, farmID, ps)
}

// fillNotes works out the days left, the subject's label and the assignee's name.
func (s *Store) fillNotes(ctx context.Context, farmID string, ns []*Note) error {
	today := s.today(farmID)
	labels := map[string]string{}
	names := map[string]string{}
	for _, n := range ns {
		n.DaysLeft = daysBetween(today, n.DueOn)
		key := n.SubjectType + "|" + n.SubjectID
		if _, ok := labels[key]; !ok {
			labels[key] = s.subjectLabel(ctx, farmID, n.SubjectType, n.SubjectID)
		}
		n.SubjectLabel = labels[key]
		if n.AssignedTo != "" {
			if _, ok := names[n.AssignedTo]; !ok {
				var name string
				_ = s.DB.QueryRowContext(ctx, `SELECT name FROM users WHERE id=?`, n.AssignedTo).Scan(&name)
				names[n.AssignedTo] = name
			}
			n.AssignedName = names[n.AssignedTo]
		}
	}
	return nil
}

// subjectLabel names what a reminder is on, the way the rest of the app does.
func (s *Store) subjectLabel(ctx context.Context, farmID, typ, id string) string {
	var code, name string
	var q string
	switch typ {
	case "farm":
		return "Farm"
	case "animal":
		q = `SELECT tag, nickname FROM animals WHERE id=? AND farm_id=?`
	case "batch":
		q = `SELECT tag, name FROM batches WHERE id=? AND farm_id=?`
	case "hive":
		q = `SELECT code, name FROM hives WHERE id=? AND farm_id=?`
	case "plot":
		q = `SELECT code, CASE WHEN name<>'' AND name<>code THEN name ELSE crop_name END FROM plots WHERE id=? AND farm_id=?`
	case "houseplant":
		q = `SELECT code, CASE WHEN nickname<>'' THEN nickname ELSE custom_name END FROM houseplants WHERE id=? AND farm_id=?`
	case "store":
		q = `SELECT code, name FROM stores WHERE id=? AND farm_id=?`
	default:
		return ""
	}
	if err := s.DB.QueryRowContext(ctx, q, id, farmID).Scan(&code, &name); err != nil {
		return ""
	}
	return called(name, code)
}

// called is how the app names a record: what the farmer calls it, with its number after it, or the number alone.
func called(name, code string) string {
	if name == "" || name == code {
		return code
	}
	return name + " (" + code + ")"
}

// noteReminders puts open reminders due within three days, and overdue ones, on the task list.
func (s *Store) noteReminders(ctx context.Context, farmID string, add func(Reminder)) error {
	notes, err := s.ListNotes(ctx, farmID, NoteFilter{})
	if err != nil {
		return err
	}
	for _, n := range notes {
		if n.DaysLeft > 3 {
			break // soonest first
		}
		r := Reminder{Kind: "note", Level: "info", Date: n.DueOn, NoteID: n.ID, Time: n.DueTime, AssignedTo: n.AssignedTo}
		if n.SubjectType != "farm" {
			r.SubjectType, r.SubjectID, r.SubjectTag = n.SubjectType, n.SubjectID, n.SubjectLabel
		}
		switch {
		case n.DaysLeft < 0:
			r.Level = "alert"
		case n.DaysLeft == 0:
			r.Level = "warn"
		}
		r.Title = n.Title
		if n.SubjectType != "farm" && n.SubjectLabel != "" {
			r.Title += " · " + n.SubjectLabel
		}
		add(r)
	}
	return nil
}

// InvalidMessage returns the plain message of an input error made with Invalid.
func InvalidMessage(err error) (string, bool) {
	if err == nil || !errors.Is(err, ErrInvalid) {
		return "", false
	}
	return strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "), true
}
