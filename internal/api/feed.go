package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/farmsync"
)

// Feed suggestions: the weekly check looks for feed brands that suit the farm's animals, with prices from
// sellers near the farm and buyers' ratings. The farmer chooses one, or adds it to their stock.

func (s *Server) feedOffers(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	// The check's status is read before its results, so "done" never comes with results read just before the check saved them.
	last, err := s.Farms.LastFeedRun(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	offers, err := s.Farms.FeedOffers(r.Context(), f.ID, r.URL.Query().Get("all") == "1")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	needs, err := s.Farms.FeedNeeds(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	low, err := s.Farms.FeedRunningOut(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	runningOut := []map[string]any{}
	for _, r := range low {
		runningOut = append(runningOut, map[string]any{"item_id": r.ItemID, "name": r.Name, "species_id": r.SpeciesID, "on_hand": r.OnHand,
			"unit": r.Unit, "kg_per_unit": r.KgPerUnit, "avg_daily_use": r.AvgDailyUse, "days_left": r.DaysLeft, "runs_out_on": r.RunsOutOn, "headline": r.Headline(), "suggestion": r.SuggestionLine(),
			"suggestion_key": suggestionKey(r)})
	}
	canCheck := s.Agent != nil || s.linkPaired(r.Context())

	writeJSON(w, 200, map[string]any{"offers": offers, "needs": needs, "running_out": runningOut, "last_check": last, "can_check": canCheck,
		"scheduled": s.Agent != nil && s.WatchAt != "", "check_at": s.WatchAt, "currency": f.Currency})
}

func (s *Server) chooseFeed(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Key    string `json:"key"`
		Chosen bool   `json:"chosen"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.ChooseFeed(r.Context(), f.ID, u.ID, in.Key, in.Chosen); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) dismissFeed(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Key string `json:"key"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.DismissFeed(r.Context(), f.ID, in.Key); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// feedToStock adds an offer to the farm's stock as a feed item (in kg), so its use and days left are tracked.
func (s *Server) feedToStock(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Key string `json:"key"`
	}
	if !decode(w, r, &in) {
		return
	}
	offers, err := s.Farms.FeedOffers(r.Context(), f.ID, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, o := range offers {
		if o.Key != in.Key {
			continue
		}
		name := strings.TrimSpace(o.Brand + " " + o.Product)
		if o.Brand != "" && strings.HasPrefix(strings.ToLower(o.Product), strings.ToLower(o.Brand)) {
			name = o.Product
		}
		stock, err := s.Farms.ListStock(r.Context(), f.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, it := range stock {
			if strings.EqualFold(it.Name, name) {
				writeErr(w, http.StatusConflict, "\""+name+"\" is already in your stock")
				return
			}
		}
		sp := ""
		if len(o.Species) == 1 {
			sp = o.Species[0]
		}
		it, err := s.Farms.AddStockItem(r.Context(), f.ID, u.ID, farm.StockItem{Name: name, Kind: "feed", Unit: "kg", SpeciesID: sp, LowDaysThreshold: 7})
		if err != nil {
			s.fail(w, r, err)
			return
		}
		_ = s.Farms.ChooseFeed(r.Context(), f.ID, u.ID, o.Key, true)
		writeJSON(w, http.StatusCreated, it)
		return
	}
	writeErr(w, http.StatusNotFound, "that suggestion is no longer there")
}

func (s *Server) checkFeed(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	if s.Agent == nil && s.linkPaired(r.Context()) {
		// The phone has no agent of its own: the laptop's runs the check, and its findings arrive by sync.
		body, _ := json.Marshal(map[string]string{"farm_id": f.ID})
		code, reply, err := s.LinkClient.Ask(r.Context(), "feed-check", body)
		if errors.Is(err, farmsync.ErrNotPaired) {
			writeErr(w, http.StatusConflict, "price checks run on your laptop's local agent: pair this phone with the laptop first (⚙️ Settings › Sync)")
			return
		}
		if err != nil {
			writeErr(w, http.StatusBadGateway, "price checks run on your laptop, which didn't answer: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		w.Write(reply)
		return
	}
	if s.Agent == nil {
		writeErr(w, http.StatusConflict, "price checks need a local agent or an AI key: see docs/AGENT.md")
		return
	}
	run, err := s.startFeedCheck(r.Context(), f.ID, u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, run)
}

// startFeedCheck builds the request and runs the check in the background.
func (s *Server) startFeedCheck(ctx context.Context, farmID, userID string) (farm.FeedRun, error) {
	req, currency, err := s.feedRequest(ctx, farmID)
	if err != nil {
		return farm.FeedRun{}, err
	}
	run, err := s.Farms.StartFeedRun(ctx, farmID, userID)
	if err != nil {
		return run, err
	}
	go s.runFeedCheck(farmID, run.ID, currency, req)
	return run, nil
}

// feedRequest gathers what the agent needs: where the farm is, its currency, its animals and what they are
// doing, and the feeds it keeps. No names, emails or coordinates.
func (s *Server) feedRequest(ctx context.Context, farmID string) (agent.FeedRequest, string, error) {
	country, region, district, err := s.Farms.FarmPlace(ctx, farmID)
	if err != nil {
		return agent.FeedRequest{}, "", err
	}
	if country == "" {
		return agent.FeedRequest{}, "", farm.Invalid("set the farm's country first")
	}
	currency, err := s.Farms.FarmCurrency(ctx, farmID)
	if err != nil {
		return agent.FeedRequest{}, "", err
	}
	needs, err := s.Farms.FeedNeeds(ctx, farmID)
	if err != nil {
		return agent.FeedRequest{}, "", err
	}
	if len(needs) == 0 {
		return agent.FeedRequest{}, "", farm.Invalid("add your animals first: the check looks for feeds that suit them")
	}
	req := agent.FeedRequest{Today: time.Now().Format("2006-01-02"), Country: country, State: region, District: district, Currency: currency,
		Animals: []agent.FeedAnimals{}, Current: []agent.FeedNow{}}
	// The farm's rough position (about 10 km) helps find the closest shops; never the exact spot.
	if land, err := s.Farms.GetLand(ctx, farmID); err == nil && land.Latitude != nil && land.Longitude != nil {
		req.Near = fmt.Sprintf("%.1f, %.1f", *land.Latitude, *land.Longitude)
	}
	for _, n := range needs {
		name := n.SpeciesID
		if cs, ok := catalog.Get(n.SpeciesID); ok {
			name = cs.Name
		}
		req.Animals = append(req.Animals, agent.FeedAnimals{ID: n.SpeciesID, Name: name, Head: n.Head, Groups: n.Groups, KgPerDay: n.KgPerDay})
	}
	stock, err := s.Farms.ListStock(ctx, farmID)
	if err != nil {
		return req, currency, err
	}
	for _, it := range stock {
		if it.Kind == "feed" && len(req.Current) < 20 {
			req.Current = append(req.Current, agent.FeedNow{Name: it.Name, Unit: it.Unit, Species: it.SpeciesID})
		}
	}
	low, err := s.Farms.FeedRunningOut(ctx, farmID)
	if err != nil {
		return req, currency, err
	}
	for _, r := range low {
		req.RunningOut = append(req.RunningOut, agent.FeedLow{Name: r.Name, Species: r.SpeciesID, DaysLeft: r.DaysLeft, PerDay: r.AvgDailyUse, Unit: r.Unit})
	}
	sort.Slice(req.Animals, func(i, j int) bool { return req.Animals[i].ID < req.Animals[j].ID })
	return req, currency, nil
}

func (s *Server) runFeedCheck(farmID, runID, currency string, req agent.FeedRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*s.Agent.Timeout()+5*time.Minute)
	defer cancel()
	select {
	case s.adviceSlots <- struct{}{}:
		defer func() { <-s.adviceSlots }()
	case <-ctx.Done():
		_ = s.Farms.FinishFeedRun(context.Background(), farmID, runID, currency, "", nil, "the agent was busy for too long; try again")
		return
	}
	if s.Places != nil {
		// Shops on Google Maps near the farm: Hermes looks up what each stocks. A failed search only means none are given.
		if shops, err := s.farmShops(ctx, farmID); err != nil {
			s.Log.Warn("feed check: Google Maps shops", "farm", farmID, "err", err)
		} else {
			for _, sh := range shops {
				if sh.Closed || len(req.Shops) >= 15 {
					continue
				}
				said := []string{}
				for _, r := range sh.Said {
					said = append(said, r.Text)
				}
				req.Shops = append(req.Shops, agent.FeedShop{Name: sh.Name, Address: sh.Address, Phone: sh.Phone, Rating: sh.Rating,
					Reviews: sh.Reviews, DistanceKm: sh.DistanceKm, For: sh.For, Said: said})
			}
		}
	}
	res, err := s.Agent.FeedPrices(ctx, req)
	if err != nil {
		s.Log.Warn("feed price check failed", "farm", farmID, "err", err)
		_ = s.Farms.FinishFeedRun(context.Background(), farmID, runID, currency, "", nil, err.Error())
		return
	}
	found := make([]farm.FeedFinding, 0, len(res.Items))
	for _, it := range res.Items {
		found = append(found, farm.FeedFinding{Species: it.Species, Brand: it.Brand, Product: it.Product, Kind: it.Kind, Pack: it.Pack,
			PackKg: it.PackKg, Price: it.Price, PriceSeen: it.PriceSeen, PriceOn: it.PriceOn, Seller: it.Seller, SellerType: it.SellerType,
			Place: it.Place, Contact: it.Contact, DistanceKm: it.DistanceKm, Ingredients: it.Ingredients, Nutrition: it.Nutrition, Rating: it.Rating, Reviews: it.Reviews, ReviewSummary: it.ReviewSummary, Why: it.Why,
			Pick: it.Pick, Sources: sources(it.Sources)})
	}
	if err := s.Farms.FinishFeedRun(context.Background(), farmID, runID, currency, res.Summary, found, ""); err != nil {
		s.Log.Warn("store feed prices", "farm", farmID, "err", err)
	}
}

// keepWeeklyFeedCheck starts the price check for farms whose last one began more than a week before the
// latest nightly time, so prices are fresh each week and the run lands at night with the other checks.
func (s *Server) keepWeeklyFeedCheck(ctx context.Context, since time.Time) {
	ids, err := s.Farms.FarmsDueForFeedCheck(ctx, since.Add(-farm.FeedEvery+12*time.Hour))
	if err != nil {
		s.Log.Warn("weekly feed check: list farms", "err", err)
		return
	}
	for _, id := range ids {
		run, err := s.startFeedCheck(ctx, id, "")
		if err != nil {
			s.Log.Info("weekly feed check skipped", "farm", id, "reason", err)
			continue
		}
		s.Log.Info("weekly feed check started", "farm", id, "run", run.ID)
	}
}

// keepRunOutFeedCheck starts a price check at once for a farm whose feed runs out within a few days, so the
// alert can say which feed to buy and where; at most once every few days per farm.
func (s *Server) keepRunOutFeedCheck(ctx context.Context) {
	since := time.Now().UTC().Add(-farm.RunOutDays * 24 * time.Hour).Format(time.RFC3339)
	ids, err := s.Farms.FarmsToCheckForRunOut(ctx, since)
	if err != nil {
		s.Log.Warn("feed running out: list farms", "err", err)
		return
	}
	for _, id := range ids {
		run, err := s.startFeedCheck(ctx, id, "")
		if err != nil {
			s.Log.Info("feed running out: check skipped", "farm", id, "reason", err)
			continue
		}
		s.Log.Info("feed running out: price check started", "farm", id, "run", run.ID)
	}
}

// linkFeedCheck starts a price check a paired phone asked for; the findings reach the phone by sync.
func (s *Server) linkFeedCheck(ctx context.Context, userID string, body []byte) (int, []byte) {
	fail := func(code int, msg string) (int, []byte) {
		b, _ := json.Marshal(map[string]string{"error": msg})
		return code, b
	}
	var in struct {
		FarmID string `json:"farm_id"`
	}
	if err := json.Unmarshal(body, &in); err != nil || in.FarmID == "" {
		return fail(http.StatusBadRequest, "the request is malformed")
	}
	f, err := s.Accounts.GetFarm(ctx, userID, in.FarmID)
	if err != nil {
		return fail(http.StatusNotFound, "this farm isn't on the laptop yet: sync first")
	}
	if f.Role == "worker" {
		return fail(http.StatusForbidden, "only an owner or manager can start a price check")
	}
	if s.Agent == nil {
		return fail(http.StatusConflict, "the laptop has no local agent set up")
	}
	run, err := s.startFeedCheck(ctx, f.ID, userID)
	if err != nil {
		if errors.Is(err, farm.ErrInvalid) {
			return fail(http.StatusBadRequest, err.Error())
		}
		return fail(http.StatusInternalServerError, "the check couldn't start")
	}
	b, _ := json.Marshal(run)
	return http.StatusAccepted, b
}

// linkPaired reports whether this is a phone paired with a laptop.
func (s *Server) linkPaired(ctx context.Context) bool {
	if s.LinkClient == nil {
		return false
	}
	_, err := s.LinkClient.Status(ctx)
	return err == nil
}

func suggestionKey(r farm.FeedRunOut) string {
	if r.Suggestion == nil {
		return ""
	}
	return r.Suggestion.Key
}

// feedTrack lists each feed with its stock over the last 30 days, the forecast to when it runs out, how much
// each animal eats against the usual amount, and (for owners and managers) what it costs a month.
func (s *Server) feedTrack(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	tracks, err := s.Farms.FeedTracks(r.Context(), f.ID, f.Role != "worker")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"feeds": tracks, "today": s.Farms.Today()})
}
