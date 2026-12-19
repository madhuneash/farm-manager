package api

import (
	"context"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// ---------- Vaccination plan ----------

func (s *Server) vaccinePlan(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	plan, err := s.Farms.VaccinePlan(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"plan": plan, "due": nonNilGroups(plan.DueVaccines(30)), "countries": catalog.VaccineCountries(), "agent_enabled": s.Agent != nil})
}

func nonNilGroups(g []farm.VaccineGroup) []farm.VaccineGroup {
	if g == nil {
		return []farm.VaccineGroup{}
	}
	return g
}

func (s *Server) setVaccine(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.SetFarmVaccine(r.Context(), f.ID, u.ID, r.PathValue("id"), in.Enabled); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) addVaccine(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in catalog.Vaccine
	if !decode(w, r, &in) {
		return
	}
	v, err := s.Farms.AddFarmVaccine(r.Context(), f.ID, u.ID, "custom", in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) removeVaccine(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	if err := s.Farms.RemoveFarmVaccine(r.Context(), f.ID, u.ID, r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) vaccinate(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		VaccineID string   `json:"vaccine_id"`
		Date      string   `json:"date"`
		ProductID string   `json:"product_id"`
		Notes     string   `json:"notes"`
		Subjects  []string `json:"subjects"`
	}
	if !decode(w, r, &in) {
		return
	}
	n, err := s.Farms.RecordVaccination(r.Context(), f.ID, u.ID, f.Currency, in.VaccineID, in.Date, in.ProductID, in.Notes, in.Subjects)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]int{"recorded": n})
}

// ---------- Disease alerts and the outbreak watch ----------

func (s *Server) diseaseAlerts(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	ctx := r.Context()
	alerts, err := s.Farms.DiseaseAlerts(ctx, f.ID, r.URL.Query().Get("all") == "1")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	last, err := s.Farms.LastWatch(ctx, f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	country, region, district, err := s.Farms.FarmPlace(ctx, f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"alerts": alerts, "last_check": last, "agent_enabled": s.Agent != nil,
		"place": map[string]string{"country": country, "state": region, "district": district}, "watch_every_hours": s.WatchEvery.Hours()})
}

func (s *Server) dismissAlert(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Key string `json:"key"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.DismissAlert(r.Context(), f.ID, u.ID, in.Key); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) checkOutbreaks(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	if s.Agent == nil {
		writeErr(w, http.StatusConflict, "no local agent is set up on this server: see docs/AGENT.md")
		return
	}
	run, err := s.startWatch(r.Context(), f.ID, u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, run)
}

// startWatch builds the request and runs the check in the background.
func (s *Server) startWatch(ctx context.Context, farmID, userID string) (farm.WatchRun, error) {
	req, err := s.watchRequest(ctx, farmID)
	if err != nil {
		return farm.WatchRun{}, err
	}
	run, err := s.Farms.StartWatch(ctx, farmID, userID)
	if err != nil {
		return run, err
	}
	go s.runWatch(farmID, run.ID, req)
	return run, nil
}

// watchRequest gathers what the agent needs: the farm's country, state and district, what it keeps and its
// vaccines. No names, emails or coordinates.
func (s *Server) watchRequest(ctx context.Context, farmID string) (agent.WatchRequest, error) {
	country, region, district, err := s.Farms.FarmPlace(ctx, farmID)
	if err != nil {
		return agent.WatchRequest{}, err
	}
	if country == "" {
		return agent.WatchRequest{}, farm.Invalid("set the farm's country first")
	}
	counts, err := s.Farms.HeadCounts(ctx, farmID)
	if err != nil {
		return agent.WatchRequest{}, err
	}
	req := agent.WatchRequest{Today: time.Now().Format("2006-01-02"), Country: country, State: region, District: district,
		Species: []agent.WatchSpecies{}, Vaccines: []agent.WatchVaccine{}, Known: []string{}}
	for sp, c := range counts {
		if c.Total <= 0 {
			continue
		}
		name := sp
		if cs, ok := catalog.Get(sp); ok {
			name = cs.Name
		}
		req.Species = append(req.Species, agent.WatchSpecies{ID: sp, Name: name, Head: c.Total})
	}
	if len(req.Species) == 0 {
		return req, farm.Invalid("add your animals first: the check looks for diseases of the animals you keep")
	}
	sort.Slice(req.Species, func(i, j int) bool { return req.Species[i].ID < req.Species[j].ID })
	_, vaccines, err := s.Farms.FarmVaccines(ctx, farmID)
	if err != nil {
		return req, err
	}
	for _, v := range vaccines {
		if v.Status == "active" {
			req.Vaccines = append(req.Vaccines, agent.WatchVaccine{ID: v.ID, Disease: v.Disease})
		}
	}
	alerts, err := s.Farms.DiseaseAlerts(ctx, farmID, true)
	if err != nil {
		return req, err
	}
	for _, a := range alerts {
		if a.Origin == "watch" {
			req.Known = append(req.Known, strings.TrimSpace(a.Disease+" in "+a.Place))
		}
	}
	return req, nil
}

func (s *Server) runWatch(farmID, runID string, req agent.WatchRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), s.Agent.Timeout()+2*time.Minute)
	defer cancel()
	select {
	case s.adviceSlots <- struct{}{}:
		defer func() { <-s.adviceSlots }()
	case <-ctx.Done():
		_ = s.Farms.FinishWatch(context.Background(), farmID, runID, "", nil, nil, "the agent was busy for too long; try again")
		return
	}
	res, err := s.Agent.Watch(ctx, req)
	if err != nil {
		s.Log.Warn("disease watch failed", "farm", farmID, "err", err)
		_ = s.Farms.FinishWatch(context.Background(), farmID, runID, "", nil, nil, err.Error())
		return
	}
	found := make([]farm.WatchFinding, 0, len(res.Alerts))
	for _, a := range res.Alerts {
		found = append(found, farm.WatchFinding{Disease: a.Disease, Species: a.Species, Level: a.Level, Place: a.Place, Scope: a.Scope,
			ReportedOn: a.ReportedOn, Summary: a.Summary, Advice: a.Advice, VaccineIDs: a.VaccineIDs, Sources: sources(a.Sources)})
	}
	if err := s.Farms.FinishWatch(context.Background(), farmID, runID, res.Summary, sources(res.Checked), found, ""); err != nil {
		s.Log.Warn("store disease watch", "farm", farmID, "err", err)
	}
}

func sources(in []agent.Source) []farm.AlertSource {
	out := make([]farm.AlertSource, 0, len(in))
	for _, s := range in {
		out = append(out, farm.AlertSource{Title: s.Title, URL: s.URL})
	}
	return out
}

// KeepDiseaseWatch checks official sources for every farm with animals once per `every`, when a local agent
// is set up. Each check is one agent request, billed to the account the agent signs in with.
func (s *Server) KeepDiseaseWatch(ctx context.Context, every time.Duration) {
	if s.Agent == nil || every <= 0 {
		return
	}
	tick := time.NewTicker(30 * time.Minute)
	defer tick.Stop()
	for {
		ids, err := s.Farms.FarmsDueForWatch(ctx, every)
		if err != nil {
			s.Log.Warn("disease watch: list farms", "err", err)
		}
		for _, id := range ids {
			if _, err := s.startWatch(ctx, id, ""); err != nil {
				s.Log.Info("disease watch skipped", "farm", id, "reason", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
