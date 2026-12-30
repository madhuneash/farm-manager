package api

import (
	"context"
	"net/http"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/shop"
)

// plantSales lists what a crop can be sold as.
func (s *Server) plantSales(_ http.ResponseWriter, r *http.Request, _ account.User, sh shop.Shop) (any, error) {
	out, err := s.Shop.PlantSales(r.Context(), sh.FarmID, r.PathValue("plot"), r.URL.Query().Get("crop"))
	out.CanAsk = s.Agent != nil
	return out, err
}

// findPlantSales has the agent look the plant up, in the background. It is done once, unless "again" is asked for.
func (s *Server) findPlantSales(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
	var in struct {
		Again bool `json:"again"`
	}
	if !decode(w, r, &in) {
		return nil, nil
	}
	if s.Agent == nil {
		return nil, farm.Invalid("the AI agent isn't set up on this computer")
	}
	key, req, start, err := s.Shop.StartLook(r.Context(), sh.FarmID, r.PathValue("plot"), r.URL.Query().Get("crop"), in.Again)
	if err != nil {
		return nil, err
	}
	if start {
		if req.Country, _, _, err = s.Farms.FarmPlace(r.Context(), sh.FarmID); err != nil {
			return nil, err
		}
		go s.runPlantSales(sh.FarmID, key, req)
	}
	return s.plantSales(w, r, u, sh)
}

func (s *Server) runPlantSales(farmID, key string, req agent.ProduceRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), min(2*s.Agent.Timeout(), 50*time.Minute))
	defer cancel()
	finish := func(found agent.ProduceResult, failure string) {
		if err := s.Shop.FinishLook(context.Background(), farmID, key, found, failure); err != nil {
			s.Log.Error("what a plant is sold as: save", "farm", farmID, "err", err)
		}
	}
	select {
	case s.adviceSlots <- struct{}{}:
		defer func() { <-s.adviceSlots }()
	case <-ctx.Done():
		finish(agent.ProduceResult{}, "the agent was busy for too long; try again")
		return
	}
	res, err := s.Agent.Produce(ctx, req)
	if err != nil {
		s.Log.Warn("what a plant is sold as", "farm", farmID, "err", err)
		finish(agent.ProduceResult{}, err.Error())
		return
	}
	finish(res, "")
}
