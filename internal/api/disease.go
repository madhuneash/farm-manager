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

// One batch's or animal's own schedule.

func (s *Server) addOwnVaccine(typ string) farmHandler {
	return func(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
		var in catalog.Vaccine
		if !decode(w, r, &in) {
			return
		}
		v, err := s.Farms.AddOwnVaccine(r.Context(), f.ID, u.ID, typ, r.PathValue("id"), in)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, v)
	}
}

func (s *Server) setOwnVaccine(typ string) farmHandler {
	return func(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
		var in struct {
			Enabled bool `json:"enabled"`
		}
		if !decode(w, r, &in) {
			return
		}
		s.done(w, r, s.Farms.SetOwnVaccine(r.Context(), f.ID, u.ID, typ, r.PathValue("id"), r.PathValue("vaccine"), in.Enabled))
	}
}

func (s *Server) editOwnVaccine(typ string) farmHandler {
	return func(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
		var in catalog.Vaccine
		if !decode(w, r, &in) {
			return
		}
		s.done(w, r, s.Farms.UpdateOwnVaccine(r.Context(), f.ID, u.ID, typ, r.PathValue("id"), r.PathValue("vaccine"), in))
	}
}

func (s *Server) resetOwnVaccine(typ string) farmHandler {
	return func(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
		s.done(w, r, s.Farms.ResetOwnVaccine(r.Context(), f.ID, u.ID, typ, r.PathValue("id"), r.PathValue("vaccine")))
	}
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
	// The check's status is read before its results, so "done" never comes with results read just before the check saved them.
	last, err := s.Farms.LastWatch(ctx, f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	alerts, err := s.Farms.DiseaseAlerts(ctx, f.ID, r.URL.Query().Get("all") == "1")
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
		"place": map[string]string{"country": country, "state": region, "district": district}, "watch_at": s.WatchAt})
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

func (s *Server) benefits(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	// The check's status is read before its results, so "done" never comes with results read just before the check saved them.
	last, err := s.Farms.LastWatch(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	items, err := s.Farms.Benefits(r.Context(), f.ID, r.URL.Query().Get("all") == "1")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"benefits": items, "last_check": last, "agent_enabled": s.Agent != nil, "watch_at": s.WatchAt})
}

func (s *Server) dismissBenefit(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Key string `json:"key"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.DismissBenefit(r.Context(), f.ID, u.ID, in.Key); err != nil {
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
		Species: []agent.WatchSpecies{}, Vaccines: []agent.WatchVaccine{}, Known: []string{}, KnownHelp: []string{}}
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
	plots, err := s.Farms.ListPlots(ctx, farmID)
	if err != nil {
		return req, err
	}
	req.Crops = []string{}
	seen := map[string]bool{}
	for _, p := range plots {
		if (p.Status == "growing" || p.Status == "planned") && p.CropName != "" && !seen[p.CropName] {
			seen[p.CropName] = true
			req.Crops = append(req.Crops, p.CropName)
		}
	}
	if len(req.Species) == 0 && len(req.Crops) == 0 {
		return req, farm.Invalid("add your animals or crops first: the check looks for diseases and help that fit them")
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
	help, err := s.Farms.Benefits(ctx, farmID, true)
	if err != nil {
		return req, err
	}
	for _, b := range help {
		req.KnownHelp = append(req.KnownHelp, strings.TrimSuffix(b.Title+" in "+b.Place, " in "))
	}
	return req, nil
}

func (s *Server) runWatch(farmID, runID string, req agent.WatchRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*s.Agent.Timeout()+5*time.Minute)
	defer cancel()
	select {
	case s.adviceSlots <- struct{}{}:
		defer func() { <-s.adviceSlots }()
	case <-ctx.Done():
		_ = s.Farms.FinishWatch(context.Background(), farmID, runID, "", nil, nil, "the agent was busy for too long; try again")
		return
	}
	// Free camps and schemes first, so the run shows as finished only when both parts are done.
	if b, err := s.Agent.Benefits(ctx, req); err != nil {
		s.Log.Warn("benefits check failed", "farm", farmID, "err", err)
		_ = s.Farms.SaveBenefits(context.Background(), farmID, runID, "", nil, err.Error())
	} else {
		found := make([]farm.BenefitFinding, 0, len(b.Items))
		for _, it := range b.Items {
			found = append(found, farm.BenefitFinding{Title: it.Title, Kind: it.Kind, Species: it.Species, Crops: it.Crops, Place: it.Place,
				Scope: it.Scope, StartsOn: it.StartsOn, EndsOn: it.EndsOn, Deadline: it.Deadline, ReportedOn: it.ReportedOn,
				Summary: it.Summary, HowTo: it.HowTo, Sources: sources(it.Sources)})
		}
		if err := s.Farms.SaveBenefits(context.Background(), farmID, runID, b.Summary, found, ""); err != nil {
			s.Log.Warn("store benefits", "farm", farmID, "err", err)
		}
	}
	if len(req.Species) == 0 {
		_ = s.Farms.FinishWatch(context.Background(), farmID, runID, "No animals on the farm, so no outbreak check.", nil, nil, "")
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

// KeepNightlyCheck runs each farm's check every night at WatchAt (the computer's time): outbreaks near the
// farm, then free camps and government schemes. A computer that was asleep catches up when it wakes, so the
// findings are there in the morning.
func (s *Server) KeepNightlyCheck(ctx context.Context) {
	if s.Agent == nil || s.WatchAt == "" {
		return
	}
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	for {
		if since, err := farm.LastScheduled(time.Now(), s.WatchAt); err == nil {
			ids, err := s.Farms.FarmsDueForCheck(ctx, since)
			if err != nil {
				s.Log.Warn("nightly check: list farms", "err", err)
			}
			for _, id := range ids {
				run, err := s.startWatch(ctx, id, "")
				if err != nil {
					s.Log.Info("nightly check skipped", "farm", id, "reason", err)
					continue
				}
				s.Log.Info("nightly check started", "farm", id, "run", run.ID)
			}
			s.keepWeeklyFeedCheck(ctx, since)
			s.keepRunOutFeedCheck(ctx)
			s.keepWeeklyMarketCheck(ctx, since)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
