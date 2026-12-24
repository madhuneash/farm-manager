package farm

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// MaxWrittenNote is the longest note kept, in characters.
const MaxWrittenNote = 4000

// WrittenNote is something a person wrote down about one thing on the farm, such as "kicks when milked from the
// left". Reminders, which are due on a day, are Note.
type WrittenNote struct {
	ID            string `json:"id"`
	SubjectType   string `json:"subject_type"` // animal, batch, hive, plot, houseplant, store, stock
	SubjectID     string `json:"subject_id"`
	Text          string `json:"text"`
	CreatedBy     string `json:"created_by"`
	CreatedByName string `json:"created_by_name"`
	CreatedAt     string `json:"created_at"`
	UpdatedAt     string `json:"updated_at"` // "" when never changed
}

// writtenSubjects are the things a note can be on, with their tables and the columns that name them.
var writtenSubjects = []struct{ typ, table, code, names string }{
	{"animal", "animals", "tag", "nickname||' '||own_tag"},
	{"batch", "batches", "tag", "name"},
	{"hive", "hives", "code", "name"},
	{"plot", "plots", "code", "name||' '||crop_name"},
	{"houseplant", "houseplants", "code", "nickname||' '||custom_name"},
	{"store", "stores", "code", "name"},
	{"stock", "stock_items", "name", "''"},
	{"location", "locations", "code", "name"},
}

const writtenCols = `w.id, w.subject_type, w.subject_id, w.text, w.created_by, COALESCE(u.name,''), w.created_at, w.updated_at`
const writtenFrom = ` FROM written_notes w LEFT JOIN users u ON u.id=w.created_by WHERE w.farm_id=? AND w.deleted_at IS NULL`

func scanWritten(r interface{ Scan(...any) error }) (WrittenNote, error) {
	var n WrittenNote
	err := r.Scan(&n.ID, &n.SubjectType, &n.SubjectID, &n.Text, &n.CreatedBy, &n.CreatedByName, &n.CreatedAt, &n.UpdatedAt)
	return n, err
}

func (s *Store) writtenNote(ctx context.Context, farmID, id string) (WrittenNote, error) {
	n, err := scanWritten(s.DB.QueryRowContext(ctx, `SELECT `+writtenCols+writtenFrom+` AND w.id=?`, farmID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	return n, err
}

func (s *Store) writtenNotes(ctx context.Context, where string, args ...any) ([]WrittenNote, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+writtenCols+writtenFrom+where+` ORDER BY w.created_at DESC, w.rowid DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WrittenNote{}
	for rows.Next() {
		n, err := scanWritten(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// WrittenNotes lists the notes on one thing, newest first.
func (s *Store) WrittenNotes(ctx context.Context, farmID, typ, id string) ([]WrittenNote, error) {
	return s.writtenNotes(ctx, ` AND w.subject_type=? AND w.subject_id=?`, farmID, typ, id)
}

func noteText(t string) (string, error) {
	t = strings.TrimSpace(t)
	if t == "" {
		return t, Invalid("write the note first")
	}
	if len([]rune(t)) > MaxWrittenNote {
		return t, Invalid("the note is too long (at most %d characters)", MaxWrittenNote)
	}
	return t, nil
}

// AddWrittenNote keeps a note on one thing. With an id already saved (a retry), it returns that note.
func (s *Store) AddWrittenNote(ctx context.Context, farmID, userID string, n WrittenNote) (WrittenNote, error) {
	var err error
	if n.Text, err = noteText(n.Text); err != nil {
		return n, err
	}
	if len(n.ID) > 64 {
		return n, Invalid("id too long")
	}
	if n.ID == "" {
		n.ID = NewID()
	} else if got, err := s.writtenNote(ctx, farmID, n.ID); err == nil {
		return got, nil
	}
	table := ""
	for _, x := range writtenSubjects {
		if x.typ == n.SubjectType {
			table = x.table
		}
	}
	if table == "" {
		return n, Invalid("a note can be on an animal, a flock or batch, a hive, a plot, a house plant, a store, a stock item or a shed or pond")
	}
	var one int
	err = s.DB.QueryRowContext(ctx, `SELECT 1 FROM `+table+` WHERE id=? AND farm_id=?`, n.SubjectID, farmID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	if err != nil {
		return n, err
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO written_notes(id,farm_id,subject_type,subject_id,text,created_by,created_at) VALUES (?,?,?,?,?,?,?)`,
			n.ID, farmID, n.SubjectType, n.SubjectID, n.Text, userID, s.stamp()); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "note.add", n.SubjectType, n.SubjectID, n.ID)
	})
	if err != nil {
		return n, err
	}
	return s.writtenNote(ctx, farmID, n.ID)
}

// UpdateWrittenNote changes what a note says.
func (s *Store) UpdateWrittenNote(ctx context.Context, farmID, userID, id, text string) (WrittenNote, error) {
	n, err := s.writtenNote(ctx, farmID, id)
	if err != nil {
		return n, err
	}
	if text, err = noteText(text); err != nil {
		return n, err
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE written_notes SET text=?, updated_by=?, updated_at=? WHERE id=? AND farm_id=?`, text, userID, s.stamp(), id, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "note.update", n.SubjectType, n.SubjectID, id)
	})
	if err != nil {
		return n, err
	}
	return s.writtenNote(ctx, farmID, id)
}

// RemoveWrittenNote takes a note off its page. The row stays, marked.
func (s *Store) RemoveWrittenNote(ctx context.Context, farmID, userID, id string) error {
	n, err := s.writtenNote(ctx, farmID, id)
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE written_notes SET deleted_at=?, updated_by=? WHERE id=? AND farm_id=?`, s.stamp(), userID, id, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "note.remove", n.SubjectType, n.SubjectID, id)
	})
}

// FarmNote is one note found by SearchNotes.
type FarmNote struct {
	About string `json:"about"` // the tag or code, with the name
	Kind  string `json:"kind"`  // animal, batch, hive, plot, houseplant, store, stock
	Text  string `json:"text"`
	Date  string `json:"date,omitempty"` // when it was written; the note kept on the record itself has none
	By    string `json:"by,omitempty"`
}

// SearchNotes finds notes across the farm: those on things whose tag, code, name or crop contains about, holding
// every word of words. Both may be empty. Newest first, then the notes kept on the records themselves. It also
// returns how many notes about fits whatever their words, so an empty answer can say why.
func (s *Store) SearchNotes(ctx context.Context, farmID, about, words string) (found []FarmNote, onIt int, err error) {
	about = strings.ToLower(strings.TrimSpace(about))
	want := strings.Fields(strings.ToLower(words))
	type thing struct{ label, names string }
	things := map[string]thing{}
	record := []WrittenNote{} // the notes kept on the records themselves
	for _, x := range writtenSubjects {
		rows, err := s.DB.QueryContext(ctx, `SELECT id, `+x.code+`, TRIM(`+x.names+`), `+map[bool]string{true: "''", false: "notes"}[x.typ == "stock"]+` FROM `+x.table+` WHERE farm_id=? ORDER BY `+x.code, farmID)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var id, code, name, notes string
			if err := rows.Scan(&id, &code, &name, &notes); err != nil {
				rows.Close()
				return nil, 0, err
			}
			t := thing{code, strings.ToLower(code + " " + name)}
			t.label = called(name, code)
			things[x.typ+"|"+id] = t
			if strings.TrimSpace(notes) != "" {
				record = append(record, WrittenNote{SubjectType: x.typ, SubjectID: id, Text: notes})
			}
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, 0, err
		}
	}
	// The names of built-in crops and house plants are in the catalog, not in the tables.
	named := func(typ, id, code string, names ...string) {
		t := thing{label: code, names: strings.ToLower(code + " " + strings.Join(names, " "))}
		for _, n := range names {
			if n != "" && n != code {
				t.label = called(n, code)
				break
			}
		}
		things[typ+"|"+id] = t
	}
	plots, err := s.ListPlots(ctx, farmID)
	if err != nil {
		return nil, 0, err
	}
	for _, p := range plots {
		names := []string{p.Name, p.CropName}
		for _, c := range p.Crops {
			names = append(names, c.CropName)
		}
		named("plot", p.ID, p.Code, names...)
	}
	plants, err := s.ListHousePlants(ctx, farmID)
	if err != nil {
		return nil, 0, err
	}
	for _, p := range plants {
		named("houseplant", p.ID, p.Code, p.Nickname, p.Name)
	}
	found = []FarmNote{}
	add := func(w WrittenNote) {
		t := things[w.SubjectType+"|"+w.SubjectID]
		n, names := FarmNote{About: t.label, Kind: w.SubjectType, Text: w.Text, Date: w.CreatedAt[:min(10, len(w.CreatedAt))], By: w.CreatedByName}, t.names
		// "the tomato plot" names Tomato, and "tomato" names Tomato beds.
		fits := about == "" || strings.Contains(names, about)
		for _, w := range strings.Fields(names) {
			fits = fits || (len([]rune(w)) > 3 && strings.Contains(" "+about+" ", " "+w+" "))
		}
		if !fits {
			return
		}
		onIt++
		text := strings.ToLower(n.Text) + " " + names
		for _, w := range want {
			if !strings.Contains(text, w) {
				return
			}
		}
		found = append(found, n)
	}
	written, err := s.writtenNotes(ctx, ``, farmID)
	if err != nil {
		return nil, 0, err
	}
	for _, n := range append(written, record...) {
		add(n)
	}
	return found, onIt, nil
}
