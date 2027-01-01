package farm

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// MaxHelpPhotos is how many photos one question may carry.
const MaxHelpPhotos = 3

// HelpRequest is one question about a sick animal, a pest or a crop disease, and its answer.
type HelpRequest struct {
	ID          string          `json:"id"`
	SubjectType string          `json:"subject_type"`
	SubjectID   string          `json:"subject_id"`
	Label       string          `json:"label"`
	Status      string          `json:"status"`
	Question    string          `json:"question"`
	Result      json.RawMessage `json:"result"`
	Error       string          `json:"error"`
	CreatedAt   string          `json:"created_at"`
	FinishedAt  *string         `json:"finished_at"`
	Photos      []string        `json:"photos"` // ids, served by /photos/{id}
}

const helpCols = `id, subject_type, subject_id, label, status, question, result, error, created_at, finished_at`

func scanHelp(sc interface{ Scan(...any) error }) (HelpRequest, error) {
	var h HelpRequest
	var res string
	err := sc.Scan(&h.ID, &h.SubjectType, &h.SubjectID, &h.Label, &h.Status, &h.Question, &res, &h.Error, &h.CreatedAt, &h.FinishedAt)
	h.Result, h.Photos = json.RawMessage(res), []string{}
	return h, err
}

// CreateHelp saves a question with its photos (base64), waiting for its answer. A farm has at most two waiting.
func (s *Store) CreateHelp(ctx context.Context, farmID, userID string, h HelpRequest, images []string) (HelpRequest, error) {
	h.Question = strings.TrimSpace(h.Question)
	if h.Question == "" && len(images) == 0 {
		return h, Invalid("type what you see, or add a photo")
	}
	if len([]rune(h.Question)) > 1000 {
		return h, Invalid("the question is too long (1000 letters at most)")
	}
	if len(images) > MaxHelpPhotos {
		return h, Invalid("send at most %d photos", MaxHelpPhotos)
	}
	type pic struct {
		raw  []byte
		mime string
	}
	var pics []pic
	for _, d := range images {
		raw, mime, err := readPhoto(d)
		if err != nil {
			return h, err
		}
		pics = append(pics, pic{raw, mime})
	}
	h.ID, h.Status, h.Result, h.CreatedAt = NewID(), "pending", json.RawMessage("{}"), s.stamp()
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM help_requests WHERE farm_id=? AND status='pending'`, farmID).Scan(&n); err != nil {
			return err
		}
		if n >= 2 {
			return fmt.Errorf("%w: two questions are already being answered; wait for them to finish", ErrConflict)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO help_requests(id,farm_id,subject_type,subject_id,label,status,question,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
			h.ID, farmID, h.SubjectType, h.SubjectID, h.Label, h.Status, h.Question, userID, h.CreatedAt); err != nil {
			return err
		}
		for _, p := range pics {
			if _, err := tx.ExecContext(ctx, `INSERT INTO photos(id,farm_id,subject_type,subject_id,mime,data,taken_on,created_by,created_at) VALUES (?,?,'help',?,?,?,?,?,?)`,
				NewID(), farmID, h.ID, p.mime, base64.StdEncoding.EncodeToString(p.raw), s.today(farmID), userID, h.CreatedAt); err != nil {
				return err
			}
		}
		return s.Audit(ctx, tx, farmID, userID, "help.ask", h.SubjectType, h.SubjectID, h.ID)
	})
	if err != nil {
		return h, err
	}
	return s.GetHelp(ctx, farmID, h.ID)
}

// FinishHelp stores the answer, or why there is none.
func (s *Store) FinishHelp(ctx context.Context, id string, result json.RawMessage, failure string) error {
	status := "done"
	if failure != "" {
		status, result = "failed", json.RawMessage("{}")
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE help_requests SET status=?, result=?, error=?, finished_at=? WHERE id=? AND status='pending'`, status, string(result), failure, s.stamp(), id)
	return err
}

func (s *Store) helpPhotos(ctx context.Context, farmID string, h *HelpRequest) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM photos WHERE farm_id=? AND subject_type='help' AND subject_id=? ORDER BY rowid`, farmID, h.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		h.Photos = append(h.Photos, id)
	}
	return rows.Err()
}

// GetHelp returns one question.
func (s *Store) GetHelp(ctx context.Context, farmID, id string) (HelpRequest, error) {
	h, err := scanHelp(s.DB.QueryRowContext(ctx, `SELECT `+helpCols+` FROM help_requests WHERE id=? AND farm_id=?`, id, farmID))
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNotFound
	}
	if err != nil {
		return h, err
	}
	return h, s.helpPhotos(ctx, farmID, &h)
}

// ListHelp returns the questions about one thing, newest first; every question when typ is empty.
func (s *Store) ListHelp(ctx context.Context, farmID, typ, id string) ([]HelpRequest, error) {
	q, args := `SELECT `+helpCols+` FROM help_requests WHERE farm_id=?`, []any{farmID}
	if typ != "" {
		q += ` AND subject_type=? AND subject_id=?`
		args = append(args, typ, id)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY created_at DESC, rowid DESC LIMIT 30`, args...)
	if err != nil {
		return nil, err
	}
	out := []HelpRequest{}
	for rows.Next() {
		h, err := scanHelp(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, h)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	for i := range out {
		if err := s.helpPhotos(ctx, farmID, &out[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// DeleteHelp removes a finished question with its photos. One still being answered is kept, so its answer
// has somewhere to land.
func (s *Store) DeleteHelp(ctx context.Context, farmID, userID, id string) error {
	h, err := s.GetHelp(ctx, farmID, id)
	if err != nil {
		return err
	}
	if h.Status == "pending" {
		return fmt.Errorf("%w: this question is still being answered", ErrConflict)
	}
	return s.withTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM photos WHERE farm_id=? AND subject_type='help' AND subject_id=?`, farmID, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM help_requests WHERE farm_id=? AND id=?`, farmID, id); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "help.delete", h.SubjectType, h.SubjectID, id)
	})
}

// FailStaleHelp marks questions left waiting by a restart as failed.
func (s *Store) FailStaleHelp(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE help_requests SET status='failed', error='Farm Manager restarted before the answer came; ask again', finished_at=? WHERE status='pending'`, s.stamp())
	return err
}
