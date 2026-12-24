package api

import (
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// housing lists the sheds, pens and ponds with who lives in them, how many fit and, for managers, what they cost.
func (s *Server) housing(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	places, err := s.Farms.ListLocations(r.Context(), f.ID)
	if err == nil && f.Role != "worker" {
		err = s.Farms.AddPlaceMoney(r.Context(), f.ID, f.Currency, places)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	plans, err := s.Farms.FarmPlans(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"places": places, "guide": catalog.Housing(), "plans": plans, "currency": f.Currency})
}

func (s *Server) getLocation(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	l, err := s.Farms.GetLocation(r.Context(), f.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := map[string]any{"guide": catalog.Housing(), "currency": f.Currency}
	if f.Role != "worker" {
		one := []farm.Location{l}
		money, err := s.Farms.PlaceMoney(r.Context(), f.ID, l.ID)
		if err == nil {
			err = s.Farms.AddPlaceMoney(r.Context(), f.ID, f.Currency, one)
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		l = one[0]
		out["money"] = money
	}
	out["place"] = l
	writeJSON(w, 200, out)
}

func (s *Server) updateLocation(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Location
	if !decode(w, r, &in) {
		return
	}
	l, err := s.Farms.UpdateLocation(r.Context(), f.ID, u.ID, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, l)
}

// previewPlan works out a new farm without keeping it.
func (s *Server) previewPlan(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.PlanInput
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Farms.PlanFor(r.Context(), f.ID, f.Country, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}

// drawLand works out the corners and size of each piece of land while it is being typed.
func (s *Server) drawLand(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Pieces []farm.LandPiece `json:"pieces"`
	}
	if !decode(w, r, &in) {
		return
	}
	writeJSON(w, 200, map[string]any{"pieces": farm.OutlineAll(in.Pieces)})
}

// matchPhoto finds the camera from the land's corners marked on a photo. The photo itself is never sent.
func (s *Server) matchPhoto(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.PhotoAsk
	if !decode(w, r, &in) {
		return
	}
	v, err := farm.MatchPhoto(in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) savePlan(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		ID    string         `json:"id"`
		Input farm.PlanInput `json:"input"`
	}
	if !decode(w, r, &in) {
		return
	}
	id, err := s.Farms.SaveFarmPlan(r.Context(), f.ID, u.ID, in.ID, in.Input)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.sendPlan(w, r, f, id, http.StatusCreated)
}

func (s *Server) sendPlan(w http.ResponseWriter, r *http.Request, f account.Farm, id string, status int) {
	p, err := s.Farms.GetFarmPlan(r.Context(), f.ID, f.Country, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, status, p)
}

func (s *Server) getPlan(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	s.sendPlan(w, r, f, r.PathValue("id"), 200)
}

func (s *Server) removePlan(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	s.done(w, r, s.Farms.RemoveFarmPlan(r.Context(), f.ID, u.ID, r.PathValue("id")))
}

// buildPlan adds the plan's sheds and ponds to the farm.
func (s *Server) buildPlan(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	l, err := s.Farms.BuildFarmPlan(r.Context(), f.ID, u.ID, f.Country, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"places": l})
}
