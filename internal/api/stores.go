package api

import (
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// stores returns every compost heap and fodder store, and how long the fodder lasts.
func (s *Server) stores(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	sum, err := s.Farms.Stores(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"stores": sum, "currency": f.Currency, "can_see_money": f.Role != "worker"})
}

func (s *Server) createStore(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.FarmStore
	if !decode(w, r, &in) {
		return
	}
	st, err := s.Farms.CreateStore(r.Context(), f.ID, u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, st)
}

func (s *Server) getStore(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	st, err := s.Farms.GetStore(r.Context(), f.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	logs, err := s.Farms.ListStoreLogs(r.Context(), f.ID, st.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"store": st, "logs": logs})
}

func (s *Server) updateStore(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.FarmStore
	if !decode(w, r, &in) {
		return
	}
	st, err := s.Farms.UpdateStore(r.Context(), f.ID, u.ID, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, st)
}

func (s *Server) addStoreLog(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.StoreLog
	if !decode(w, r, &in) {
		return
	}
	in.StoreID = r.PathValue("id")
	if f.Role == "worker" {
		delete(in.Data, "cost_minor")
		delete(in.Data, "price_minor")
	}
	l, err := s.Farms.AddStoreLog(r.Context(), f.ID, u.ID, f.Currency, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

func (s *Server) voidStoreLog(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct{ Reason string }
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.VoidStoreLog(r.Context(), f.ID, u.ID, r.PathValue("id"), in.Reason); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
