package api

import (
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// planning is what the Planning page shows: the farm plans kept, and what the next months hold.
func (s *Server) planning(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	plans, err := s.Farms.FarmPlans(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	soon, err := s.Farms.ComingUp(r.Context(), f.ID, farm.ComingUpDays)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"plans": plans, "coming_up": soon, "days": farm.ComingUpDays})
}
