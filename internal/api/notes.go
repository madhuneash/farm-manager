package api

import (
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// Reminders people write themselves, on an animal, flock, hive, plot, house plant, store or the farm.
// Anyone on the team may add, edit, snooze, finish or cancel them: they are the farm's shared to-do list.

func (s *Server) listNotes(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	q := r.URL.Query()
	notes, err := s.Farms.ListNotes(r.Context(), f.ID, farm.NoteFilter{SubjectType: q.Get("subject_type"), SubjectID: q.Get("subject_id"), Status: q.Get("status")})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, notes)
}

func (s *Server) createNote(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Note
	if !decode(w, r, &in) {
		return
	}
	n, err := s.Farms.CreateNote(r.Context(), f.ID, u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, n)
}

func (s *Server) updateNote(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Note
	if !decode(w, r, &in) {
		return
	}
	n, err := s.Farms.UpdateNote(r.Context(), f.ID, u.ID, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, n)
}

func (s *Server) completeNote(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	done, next, err := s.Farms.CompleteNote(r.Context(), f.ID, u.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"done": done, "next": next})
}

func (s *Server) snoozeNote(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		DueOn   string `json:"due_on"`
		DueTime string `json:"due_time"`
	}
	if !decode(w, r, &in) {
		return
	}
	n, err := s.Farms.SnoozeNote(r.Context(), f.ID, u.ID, r.PathValue("id"), in.DueOn, in.DueTime)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, n)
}

func (s *Server) cancelNote(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	if err := s.Farms.CancelNote(r.Context(), f.ID, u.ID, r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
