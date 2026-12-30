package api

import (
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
)

// listPicks gives the answers the forms' drop-downs offer.
func (s *Server) listPicks(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	p, err := s.Farms.Picks(r.Context(), f.ID, f.Role != "worker")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}
