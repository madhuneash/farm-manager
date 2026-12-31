package api

import (
	"encoding/base64"
	"github.com/madhuneash/farm-manager/internal/agent"
	"net/http"
	"strings"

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

// latestPhotos: GET /photos/latest maps "type|id" to the newest photo id, so lists can show each
// animal's, flock's or plant's profile picture.
func (s *Server) latestPhotos(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	m, err := s.Farms.LatestPhotos(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, m)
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

// setPhotoFocus: PUT /photos/{id}/focus {x,y,w,h}, or {} to clear. The part of the photo to show, usually the head.
func (s *Server) setPhotoFocus(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		X, Y, W, H *float64
	}
	if !decode(w, r, &in) {
		return
	}
	var fc *farm.Focus
	if in.X != nil && in.Y != nil && in.W != nil && in.H != nil {
		fc = &farm.Focus{X: *in.X, Y: *in.Y, W: *in.W, H: *in.H}
	}
	p, err := s.Farms.SetPhotoFocus(r.Context(), f.ID, u.ID, r.PathValue("id"), fc)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}

// findHead: POST /photos/{id}/find-head asks the AI where the animal's head is. Nothing is saved: the app shows
// the box for the person to adjust and save.
func (s *Server) findHead(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	if s.Agent == nil || !s.Agent.Local() {
		writeErr(w, http.StatusConflict, "finding the head needs a cloud or local AI: see Settings → AI")
		return
	}
	id := r.PathValue("id")
	p, err := s.Farms.PhotoMeta(r.Context(), f.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	mime, raw, err := s.Farms.PhotoData(r.Context(), f.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	what := s.Farms.SubjectLabel(r.Context(), f.ID, p.SubjectType, p.SubjectID)
	box, err := s.Agent.Head(r.Context(), mime, base64.StdEncoding.EncodeToString(raw), what)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, 200, box)
}

// slides: GET /slides, the photos for the background slideshow.
func (s *Server) slides(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	l, err := s.Farms.Slides(r.Context(), f.ID, 20)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, l)
}

func agentName(a *agent.Client) string {
	switch {
	case a == nil:
		return ""
	case a.Cloud() != "":
		return a.Cloud()
	case a.Local():
		return "local model"
	}
	return "agent"
}

// testAgent: POST /agent/test sends a tiny question to check the key or local model works.
func (s *Server) testAgent(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	if s.Agent == nil {
		writeErr(w, http.StatusConflict, "no AI is set up: add a key in Settings → AI")
		return
	}
	model, err := s.Agent.Test(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "model": model, "usage": agentUsage(s.Agent)})
}

// agentModels: POST /api/agent/models lists what a key can use, which also shows that it works. The key goes only to its own service.
func (s *Server) agentModels(w http.ResponseWriter, r *http.Request, u account.User) {
	var in struct {
		Provider string `json:"provider"`
		Key      string `json:"key"`
	}
	if !decode(w, r, &in) {
		return
	}
	if k := strings.TrimSpace(in.Key); len(k) < 16 || len(k) > 300 || strings.ContainsAny(k, " \t\r\n") {
		writeErr(w, http.StatusBadRequest, "that doesn't look like an API key")
		return
	}
	list, err := agent.CloudModels(r.Context(), in.Provider, in.Key, "")
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"models": list})
}

func agentUsage(a *agent.Client) map[string]int {
	n, limit, ok := a.Usage()
	if !ok {
		return nil
	}
	return map[string]int{"requests": n, "limit": limit}
}
