package api

import (
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// breedingGuide lists the animals a breeding plan can be made for, with the usual figures.
func (s *Server) breedingGuide(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	writeJSON(w, 200, catalog.Breeding())
}

// planBreeding works out the parents, eggs, room and feed behind a number to sell each month. Nothing is saved.
func (s *Server) planBreeding(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.BreedingInput
	if !decode(w, r, &in) {
		return
	}
	p, err := farm.BreedingFor(f.Country, f.Region, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}
