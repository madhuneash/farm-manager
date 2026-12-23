package api

import (
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// Notes written on one animal, flock, hive, plot, house plant, store or stock item. Like reminders, they are the
// team's: anyone on it may add, change or remove them, and the audit log says who did.

func (s *Server) writtenNotes(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	q := r.URL.Query()
	l, err := s.Farms.WrittenNotes(r.Context(), f.ID, q.Get("subject_type"), q.Get("subject_id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, l)
}

func (s *Server) addWrittenNote(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.WrittenNote
	if !decode(w, r, &in) {
		return
	}
	n, err := s.Farms.AddWrittenNote(r.Context(), f.ID, u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

func (s *Server) updateWrittenNote(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &in) {
		return
	}
	n, err := s.Farms.UpdateWrittenNote(r.Context(), f.ID, u.ID, r.PathValue("id"), in.Text)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, n)
}

func (s *Server) removeWrittenNote(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	s.done(w, r, s.Farms.RemoveWrittenNote(r.Context(), f.ID, u.ID, r.PathValue("id")))
}
