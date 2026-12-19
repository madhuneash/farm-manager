package farm

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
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
	data = strings.TrimSpace(data)
	if i := strings.Index(data, ","); strings.HasPrefix(data, "data:") && i > 0 {
		data = data[i+1:]
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil || len(raw) == 0 {
		return p, Invalid("the photo isn't readable")
	}
	if len(raw) > MaxPhotoBytes {
		return p, Invalid("the photo is too large (at most %d KB)", MaxPhotoBytes>>10)
	}
	if p.Mime = photoMime(raw); p.Mime == "" {
		return p, Invalid("the photo must be a JPEG, PNG or WebP")
	}
	if p.TakenOn == "" || p.TakenOn > s.today() {
		p.TakenOn = s.today()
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
	(length(data)*3)/4 - (CASE WHEN substr(data, -2) = '==' THEN 2 WHEN substr(data, -1) = '=' THEN 1 ELSE 0 END)`

func scanPhoto(r interface{ Scan(...any) error }) (Photo, error) {
	var p Photo
	err := r.Scan(&p.ID, &p.SubjectType, &p.SubjectID, &p.Mime, &p.TakenOn, &p.CreatedAt, &p.Size)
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
	rows, err := s.DB.QueryContext(ctx, `SELECT subject_type, subject_id, id FROM photos WHERE farm_id=? ORDER BY created_at, rowid`, farmID)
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
