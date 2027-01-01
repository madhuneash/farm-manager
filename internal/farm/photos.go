package farm

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

// MaxPhotoBytes is the largest photo kept. The apps shrink photos to about 800 px first, which is far smaller.
const MaxPhotoBytes = 600 << 10

// MaxPhotosPer is how many photos one animal, batch or plant keeps; adding another drops the oldest.
const MaxPhotosPer = 6

// Photo is one picture of an animal, batch or house plant. Data is left out of lists.
type Photo struct {
	ID          string `json:"id"`
	SubjectType string `json:"subject_type"`
	SubjectID   string `json:"subject_id"`
	Mime        string `json:"mime"`
	TakenOn     string `json:"taken_on"`
	CreatedAt   string `json:"created_at"`
	Size        int    `json:"size"`
	Focus       *Focus `json:"focus,omitempty"`
}

// Focus is the part of a photo to show: usually the animal's head. Fractions of the width and height.
type Focus struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Check makes sure the box lies inside the picture and isn't a sliver.
func (f Focus) Check() error {
	const e = 0.001
	if f.X < -e || f.Y < -e || f.W < 0.05 || f.H < 0.05 || f.X+f.W > 1+e || f.Y+f.H > 1+e {
		return Invalid("the frame must lie inside the photo")
	}
	return nil
}

// photoMime tells a JPEG, PNG or WebP from its first bytes.
func photoMime(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

func (s *Store) checkSubject(ctx context.Context, farmID, typ, id string) error {
	table := map[string]string{"animal": "animals", "batch": "batches", "houseplant": "houseplants"}[typ]
	if table == "" {
		return Invalid("photos are for an animal, a batch or a house plant")
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE id=? AND farm_id=?`, id, farmID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// readPhoto decodes a base64 photo (a data URL or bare) and checks its size and kind.
func readPhoto(data string) (raw []byte, mime string, err error) {
	data = strings.TrimSpace(data)
	if i := strings.Index(data, ","); strings.HasPrefix(data, "data:") && i > 0 {
		data = data[i+1:]
	}
	raw, err = base64.StdEncoding.DecodeString(data)
	if err != nil || len(raw) == 0 {
		return nil, "", Invalid("the photo isn't readable")
	}
	if len(raw) > MaxPhotoBytes {
		return nil, "", Invalid("the photo is too large (at most %d KB)", MaxPhotoBytes>>10)
	}
	if mime = photoMime(raw); mime == "" {
		return nil, "", Invalid("the photo must be a JPEG, PNG or WebP")
	}
	return raw, mime, nil
}

// AddPhoto keeps a photo (base64) of an animal, batch or house plant and drops the oldest past MaxPhotosPer.
func (s *Store) AddPhoto(ctx context.Context, farmID, userID string, p Photo, data string) (Photo, error) {
	if len(p.ID) > 64 {
		return p, Invalid("id too long")
	}
	if p.ID == "" {
		p.ID = NewID()
	} else if got, err := s.photo(ctx, farmID, p.ID); err == nil {
		return got, nil // offline retry: already saved
	}
	if err := s.checkSubject(ctx, farmID, p.SubjectType, p.SubjectID); err != nil {
		return p, err
	}
	raw, mime, err := readPhoto(data)
	if err != nil {
		return p, err
	}
	p.Mime = mime
	if p.TakenOn == "" || p.TakenOn > s.today(farmID) {
		p.TakenOn = s.today(farmID)
	}
	if _, err := ParseDate(p.TakenOn); err != nil {
		return p, err
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO photos(id,farm_id,subject_type,subject_id,mime,data,taken_on,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
			p.ID, farmID, p.SubjectType, p.SubjectID, p.Mime, base64.StdEncoding.EncodeToString(raw), p.TakenOn, userID, s.stamp()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM photos WHERE farm_id=? AND subject_type=? AND subject_id=? AND id NOT IN
			(SELECT id FROM photos WHERE farm_id=? AND subject_type=? AND subject_id=? ORDER BY created_at DESC, rowid DESC LIMIT ?)`,
			farmID, p.SubjectType, p.SubjectID, farmID, p.SubjectType, p.SubjectID, MaxPhotosPer); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "photo.add", p.SubjectType, p.SubjectID, p.ID)
	})
	if err != nil {
		return p, err
	}
	return s.photo(ctx, farmID, p.ID)
}

const photoCols = `id, subject_type, subject_id, mime, taken_on, created_at,
	(length(data)*3)/4 - (CASE WHEN substr(data, -2) = '==' THEN 2 WHEN substr(data, -1) = '=' THEN 1 ELSE 0 END), focus`

func scanPhoto(r interface{ Scan(...any) error }) (Photo, error) {
	var p Photo
	var focus string
	err := r.Scan(&p.ID, &p.SubjectType, &p.SubjectID, &p.Mime, &p.TakenOn, &p.CreatedAt, &p.Size, &focus)
	if focus != "" {
		var f Focus
		if json.Unmarshal([]byte(focus), &f) == nil && f.Check() == nil {
			p.Focus = &f
		}
	}
	return p, err
}

func (s *Store) photo(ctx context.Context, farmID, id string) (Photo, error) {
	p, err := scanPhoto(s.DB.QueryRowContext(ctx, `SELECT `+photoCols+` FROM photos WHERE id=? AND farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// Photos lists the photos of one animal, batch or house plant, newest first, without the pictures.
func (s *Store) Photos(ctx context.Context, farmID, typ, id string) ([]Photo, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+photoCols+` FROM photos WHERE farm_id=? AND subject_type=? AND subject_id=?
		ORDER BY created_at DESC, rowid DESC`, farmID, typ, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Photo{}
	for rows.Next() {
		p, err := scanPhoto(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PhotoData returns a photo's type and bytes.
func (s *Store) PhotoData(ctx context.Context, farmID, id string) (string, []byte, error) {
	var mime, data string
	err := s.DB.QueryRowContext(ctx, `SELECT mime, data FROM photos WHERE id=? AND farm_id=?`, id, farmID).Scan(&mime, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	return mime, raw, err
}

// DeletePhoto removes a photo.
func (s *Store) DeletePhoto(ctx context.Context, farmID, userID, id string) error {
	p, err := s.photo(ctx, farmID, id)
	if err != nil {
		return err
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM photos WHERE id=? AND farm_id=?`, id, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "photo.delete", p.SubjectType, p.SubjectID, id)
	})
}

// LatestPhotos maps "type|id" to the newest photo id, for showing a picture next to each animal in a list.
func (s *Store) LatestPhotos(ctx context.Context, farmID string) (map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT subject_type, subject_id, id FROM photos WHERE farm_id=? AND subject_type<>'help' ORDER BY created_at, rowid`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var t, sid, id string
		if err := rows.Scan(&t, &sid, &id); err != nil {
			return nil, err
		}
		out[t+"|"+sid] = id
	}
	return out, rows.Err()
}

// SetPhotoFocus saves which part of a photo to show (nil clears it).
func (s *Store) SetPhotoFocus(ctx context.Context, farmID, userID, id string, f *Focus) (Photo, error) {
	p, err := s.photo(ctx, farmID, id)
	if err != nil {
		return p, err
	}
	val := ""
	if f != nil {
		if err := f.Check(); err != nil {
			return p, err
		}
		b, _ := json.Marshal(f)
		val = string(b)
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE photos SET focus=? WHERE id=? AND farm_id=?`, val, id, farmID); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "photo.focus", p.SubjectType, p.SubjectID, id)
	})
	if err != nil {
		return p, err
	}
	return s.photo(ctx, farmID, id)
}

// Slide is one picture for the background slideshow, with a label for the animal or flock in it.
type Slide struct {
	Photo
	Label string `json:"label"`
}

// Slides lists the newest photo of each animal and flock still on the farm, newest first, for the
// background slideshow. Framed photos come first, since they show the head.
func (s *Store) Slides(ctx context.Context, farmID string, limit int) ([]Slide, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+photoCols+`, label FROM (
		SELECT p.*, CASE WHEN a.nickname<>'' THEN a.nickname || ' · ' ELSE '' END || a.tag AS label,
			ROW_NUMBER() OVER (PARTITION BY p.subject_type, p.subject_id ORDER BY p.created_at DESC, p.rowid DESC) AS n
		FROM photos p JOIN animals a ON p.subject_type='animal' AND a.id=p.subject_id AND a.farm_id=p.farm_id
		WHERE p.farm_id=? AND a.status IN (`+activeStatusesSQL+`)
		UNION ALL
		SELECT p.*, CASE WHEN b.name<>'' THEN b.name || ' · ' ELSE '' END || b.tag,
			ROW_NUMBER() OVER (PARTITION BY p.subject_type, p.subject_id ORDER BY p.created_at DESC, p.rowid DESC)
		FROM photos p JOIN batches b ON p.subject_type='batch' AND b.id=p.subject_id AND b.farm_id=p.farm_id
		WHERE p.farm_id=? AND b.status='active'
	) WHERE n=1 ORDER BY focus<>'' DESC, created_at DESC LIMIT ?`, farmID, farmID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Slide{}
	for rows.Next() {
		var sl Slide
		var focus string
		if err := rows.Scan(&sl.ID, &sl.SubjectType, &sl.SubjectID, &sl.Mime, &sl.TakenOn, &sl.CreatedAt, &sl.Size, &focus, &sl.Label); err != nil {
			return nil, err
		}
		if focus != "" {
			var f Focus
			if json.Unmarshal([]byte(focus), &f) == nil && f.Check() == nil {
				sl.Focus = &f
			}
		}
		out = append(out, sl)
	}
	return out, rows.Err()
}

// PhotoMeta returns a photo's details without the picture.
func (s *Store) PhotoMeta(ctx context.Context, farmID, id string) (Photo, error) {
	return s.photo(ctx, farmID, id)
}

// SubjectLabel describes what a photo shows, e.g. "Cow (Gir)" or "Chicken flock", for the AI.
func (s *Store) SubjectLabel(ctx context.Context, farmID, typ, id string) string {
	var sp, extra string
	switch typ {
	case "animal":
		_ = s.DB.QueryRowContext(ctx, `SELECT species_id, breed FROM animals WHERE id=? AND farm_id=?`, id, farmID).Scan(&sp, &extra)
	case "batch":
		_ = s.DB.QueryRowContext(ctx, `SELECT species_id, 'group' FROM batches WHERE id=? AND farm_id=?`, id, farmID).Scan(&sp, &extra)
	case "houseplant":
		return "a house plant"
	}
	if sp == "" {
		return "a farm animal"
	}
	label := "a " + strings.ReplaceAll(sp, "_", " ")
	if extra != "" {
		label += " (" + extra + ")"
	}
	return label
}
