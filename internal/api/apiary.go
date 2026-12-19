package api

import (
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// apiary returns every hive, the yearly honey per box, the apiary's money and the bee guide.
// Workers see the hives but not the money.
func (s *Server) apiary(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	a, err := s.Farms.Apiary(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if f.Role == "worker" {
		a.SetupMinor, a.RunningMinor, a.IncomeMinor, a.ProfitMinor = 0, 0, 0, 0
		for i := range a.Years {
			a.Years[i].IncomeMinor = 0
		}
	}
	writeJSON(w, 200, map[string]any{"apiary": a, "currency": f.Currency, "can_see_money": f.Role != "worker"})
}

func (s *Server) createHive(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Hive
	if !decode(w, r, &in) {
		return
	}
	h, err := s.Farms.CreateHive(r.Context(), f.ID, u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, h)
}

func (s *Server) getHive(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	h, err := s.Farms.GetHive(r.Context(), f.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	logs, err := s.Farms.ListHiveLogs(r.Context(), f.ID, h.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"hive": h, "logs": logs})
}

func (s *Server) updateHive(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Hive
	if !decode(w, r, &in) {
		return
	}
	h, err := s.Farms.UpdateHive(r.Context(), f.ID, u.ID, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, h)
}

func (s *Server) splitHive(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		farm.Hive
		Date string `json:"date"`
	}
	if !decode(w, r, &in) {
		return
	}
	h, err := s.Farms.SplitHive(r.Context(), f.ID, u.ID, r.PathValue("id"), in.Hive, in.Date)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, h)
}

func (s *Server) addHiveLog(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.HiveLog
	if !decode(w, r, &in) {
		return
	}
	in.HiveID = r.PathValue("id")
	if f.Role == "worker" {
		// Workers log the work; owners and managers record the money.
		delete(in.Data, "cost_minor")
		delete(in.Data, "price_minor")
	}
	l, err := s.Farms.AddHiveLog(r.Context(), f.ID, u.ID, f.Currency, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

func (s *Server) voidHiveLog(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct{ Reason string }
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.VoidHiveLog(r.Context(), f.ID, u.ID, r.PathValue("id"), in.Reason); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
