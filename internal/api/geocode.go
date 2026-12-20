package api

import (
	"errors"
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/weather"
)

// geocode finds a typed village, town or district, so a farm can be placed for weather and local alerts.
func (s *Server) geocode(w http.ResponseWriter, r *http.Request, u account.User) {
	places, err := weather.Geocode(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("country"))
	if err != nil {
		var ue *weather.UnreachableError
		if errors.As(err, &ue) && s.Log != nil {
			s.Log.Warn("place search unreachable", "err", ue.Err)
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, places)
}
