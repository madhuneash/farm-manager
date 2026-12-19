package api

import (
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// listPhotos: GET /photos?subject_type=animal&subject_id=…, newest first, without the pictures.
func (s *Server) listPhotos(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	q := r.URL.Query()
	l, err := s.Farms.Photos(r.Context(), f.ID, q.Get("subject_type"), q.Get("subject_id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, l)
}

// addPhoto: POST /photos {subject_type, subject_id, image (base64), taken_on}.
func (s *Server) addPhoto(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		ID          string `json:"id"`
		SubjectType string `json:"subject_type"`
		SubjectID   string `json:"subject_id"`
		Image       string `json:"image"`
		TakenOn     string `json:"taken_on"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Farms.AddPhoto(r.Context(), f.ID, u.ID, farm.Photo{ID: in.ID, SubjectType: in.SubjectType, SubjectID: in.SubjectID, TakenOn: in.TakenOn}, in.Image)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

// photo: GET /photos/{id}, the picture itself.
func (s *Server) photo(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	mime, raw, err := s.Farms.PhotoData(r.Context(), f.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // a photo never changes; a new one gets a new id
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(raw)
}

// deletePhoto: DELETE /photos/{id}.
func (s *Server) deletePhoto(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	if err := s.Farms.DeletePhoto(r.Context(), f.ID, u.ID, r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
