package api

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/advisor"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/weather"
)

// ---------- Land ----------

func (s *Server) getLand(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	l, err := s.Farms.GetLand(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, l)
}

func (s *Server) setLand(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Land
	if !decode(w, r, &in) {
		return
	}
	l, err := s.Farms.SetLand(r.Context(), f.ID, u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, l)
}

// ---------- Plots ----------

// plotSummary is a plot with the parts of its plan the list page shows.
type plotSummary struct {
	farm.Plot
	DayOfCrop int              `json:"day_of_crop"`
	Age       string           `json:"age,omitempty"`
	Stage     advisor.Stage    `json:"stage"`
	Harvest   *advisor.Harvest `json:"harvest"`
	NextWater string           `json:"next_water"`
	WaterL    float64          `json:"water_l"`
	Water     string           `json:"water_status"` // water_today, rain_skip ... (see advisor.Water)
	WaterWhen string           `json:"water_window"`
	WaterNote string           `json:"water_headline"`
	DueDoses  int              `json:"due_doses"`
}

func (s *Server) listPlots(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	ctx := r.Context()
	plots, err := s.Farms.ListPlots(ctx, f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := []plotSummary{}
	for _, p := range plots {
		plan, err := s.Farms.PlotPlan(ctx, f.ID, p.ID, "", false)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		ps := plotSummary{Plot: p, DayOfCrop: plan.DayOfCrop, Age: plan.Age, Stage: plan.Stage, Harvest: plan.Harvest}
		if plan.Planted && !plan.Water.Rainfed {
			ps.NextWater, ps.WaterL = plan.Water.NextDate, plan.Water.PerWateringL
		}
		if plan.Planted {
			ps.Water, ps.WaterWhen, ps.WaterNote = plan.Water.Status, plan.Water.Window, plan.Water.Headline
		}
		for _, d := range plan.Fertilizer.Doses {
			if d.Status == "due" {
				ps.DueDoses++
			}
		}
		out = append(out, ps)
	}
	writeJSON(w, 200, out)
}

func (s *Server) createPlot(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Plot
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Farms.CreatePlot(r.Context(), f.ID, u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) updatePlot(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Plot
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Farms.UpdatePlot(r.Context(), f.ID, u.ID, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) getPlot(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	ctx := r.Context()
	id := r.PathValue("id")
	p, err := s.Farms.GetPlot(ctx, f.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	plan, err := s.Farms.PlotPlan(ctx, f.ID, id, r.URL.Query().Get("method"), true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	logs, err := s.Farms.ListPlotLogs(ctx, f.ID, id, 100)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	adv, err := s.Farms.ListAdvice(ctx, f.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	more, err := s.Farms.PlotCropPlans(ctx, f.ID, p, r.URL.Query().Get("method"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	units, err := s.Farms.HarvestUnits(ctx, f.ID, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	trees, err := s.Farms.TreeLogs(ctx, f.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := map[string]any{"plot": p, "trees": trees, "crops": more, "mix": farm.PlotMix(p), "plan": plan, "logs": logs, "advice": adv, "harvest_units": units, "agent_enabled": s.Agent != nil}
	if f.Role != "worker" {
		entries, err := s.Farms.ListMoney(ctx, f.ID, farm.MoneyFilter{LinkType: "plot", LinkID: id})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		var cost, income int64
		kept := []farm.MoneyEntry{}
		for _, m := range entries {
			if m.VoidedAt != nil {
				continue
			}
			kept = append(kept, m)
			if m.Currency != f.Currency {
				continue
			}
			if m.Kind == "income" {
				income += m.AmountMinor
			} else {
				cost += m.AmountMinor
			}
		}
		out["money"] = map[string]int64{"cost": cost, "income": income, "net": income - cost}
		out["money_entries"] = kept
	}
	writeJSON(w, 200, out)
}

func (s *Server) plotPlan(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	plan, err := s.Farms.PlotPlan(r.Context(), f.ID, r.PathValue("id"), r.URL.Query().Get("method"), true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, plan)
}

func (s *Server) addPlotLog(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.PlotLog
	if !decode(w, r, &in) {
		return
	}
	in.PlotID = r.PathValue("id")
	if f.Role == "worker" {
		delete(in.Data, "price_minor") // workers record the harvest; managers add the sale money
		if in.Type == "labour" {
			delete(in.Data, "cost_minor") // nor what they are paid
		}
	}
	l, err := s.Farms.AddPlotLog(r.Context(), f.ID, u.ID, f.Currency, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

func (s *Server) voidPlotLog(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct{ Reason string }
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.VoidPlotLog(r.Context(), f.ID, u.ID, r.PathValue("id"), in.Reason); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) lostTrees(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	list, err := s.Farms.ListLostTrees(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"lost": list})
}

// ---------- Local agent ----------

func (s *Server) askAdvice(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	if s.Agent == nil {
		writeErr(w, http.StatusConflict, "no local agent is set up on this server: see docs/AGENT.md")
		return
	}
	var in struct{ Question string }
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	id := r.PathValue("id")
	req, err := s.adviceRequest(ctx, f, id, in.Question)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	a, err := s.Farms.CreateAdvice(ctx, f.ID, id, u.ID, in.Question)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	go s.runAdvice(a.ID, req)
	writeJSON(w, http.StatusAccepted, a)
}

// adviceRequest gathers what the agent needs. No names or emails are included, and the location is rounded.
func (s *Server) adviceRequest(ctx context.Context, f account.Farm, plotID, question string) (agent.Request, error) {
	p, err := s.Farms.GetPlot(ctx, f.ID, plotID)
	if err != nil {
		return agent.Request{}, err
	}
	land, err := s.Farms.GetLand(ctx, f.ID)
	if err != nil {
		return agent.Request{}, err
	}
	plan, err := s.Farms.PlotPlan(ctx, f.ID, plotID, "", true)
	if err != nil {
		return agent.Request{}, err
	}
	counts, err := s.Farms.HeadCounts(ctx, f.ID)
	if err != nil {
		return agent.Request{}, err
	}
	herd := map[string]int{}
	for sp, c := range counts {
		if c.Total > 0 {
			herd[sp] = c.Total
		}
	}
	info := agent.FarmInfo{Country: f.Country, Region: f.Region, Units: f.Units, Currency: f.Currency, Soil: land.Soil, Water: land.WaterSource}
	if land.Latitude != nil {
		lat, lon := weather.Round(*land.Latitude), weather.Round(*land.Longitude)
		info.Latitude, info.Longitude = &lat, &lon
	}
	planted := ""
	if p.PlantedOn != nil {
		planted = *p.PlantedOn
	}
	weatherSum := plan.Weather
	plan.Weather = nil // sent once, at the top level
	return agent.Request{
		Question: question,
		Today:    s.Farms.Today(f.ID),
		Farm:     info,
		Plot: agent.PlotInfo{Crop: plan.CropName, CropID: p.CropID, Variety: p.Variety, AreaM2: p.AreaM2, Status: p.Status, PlantedOn: planted,
			DayOfCrop: plan.DayOfCrop, Stage: plan.Stage.Name, Method: p.Method, Irrigation: p.Irrigation, Soil: p.Soil},
		Herd:    herd,
		Weather: weatherSum,
		Builtin: plan,
	}, nil
}

func (s *Server) runAdvice(id string, req agent.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), s.Agent.Timeout())
	defer cancel()
	select {
	case s.adviceSlots <- struct{}{}:
		defer func() { <-s.adviceSlots }()
	case <-ctx.Done():
		_ = s.Farms.FinishAdvice(context.Background(), id, nil, "the agent was busy for too long; ask again")
		return
	}
	res, err := s.Agent.Ask(ctx, req)
	if err != nil {
		s.Log.Warn("agent advice failed", "advice", id, "err", err)
		_ = s.Farms.FinishAdvice(context.Background(), id, nil, err.Error())
		return
	}
	raw, err := json.Marshal(res)
	if err != nil {
		_ = s.Farms.FinishAdvice(context.Background(), id, nil, "couldn't store the answer")
		return
	}
	if err := s.Farms.FinishAdvice(context.Background(), id, raw, ""); err != nil {
		s.Log.Error("storing advice", "advice", id, "err", err)
	}
}

func (s *Server) getAdvice(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	a, err := s.Farms.GetAdvice(r.Context(), f.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, a)
}
