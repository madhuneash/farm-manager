package api

import (
	"fmt"
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
)

// listPicks gives the answers the forms' drop-downs offer.
func (s *Server) listPicks(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	boss := f.Role != "worker"
	p, err := s.Farms.Memo(r.Context(), f.ID, fmt.Sprint("picks|", boss), func() (any, error) { return s.Farms.Picks(r.Context(), f.ID, boss) })
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}
