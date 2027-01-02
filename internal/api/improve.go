package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/farmsync"
)

// What the records say about how to do better: early warnings, what earns its keep, when to sell, deaths, the week's
// report, weather for the animals, the next crop and selling prices. Also wages, customer orders and spoken entries.

func days(r *http.Request, usual int) int {
	n, err := strconv.Atoi(r.URL.Query().Get("days"))
	if err != nil || n < 7 || n > 1100 {
		return usual
	}
	return n
}

// reply writes a result, or the error.
func (s *Server) reply(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) warnings(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	drops, watched, err := s.Farms.EarlyWarnings(r.Context(), f.ID)
	s.reply(w, r, map[string]any{"warnings": drops, "watched": watched}, err)
}

func (s *Server) earners(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	rep, err := s.Farms.Earners(r.Context(), f.ID, f.Currency, days(r, 90))
	s.reply(w, r, rep, err)
}

func (s *Server) sellTime(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	list, err := s.Farms.TimeToSell(r.Context(), f.ID, f.Currency)
	s.reply(w, r, map[string]any{"items": list, "currency": f.Currency}, err)
}

func (s *Server) deaths(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	rep, err := s.Farms.Deaths(r.Context(), f.ID, r.URL.Query().Get("species"), days(r, 365))
	s.reply(w, r, rep, err)
}

func (s *Server) weekly(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	rep, err := s.Farms.WeeklyReport(r.Context(), f.ID, f.Currency, r.URL.Query().Get("week"), f.Role != "worker")
	s.reply(w, r, rep, err)
}

func (s *Server) animalWeather(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	// ?lat, lon and name look at another place, without changing where the farm is.
	var at *farm.Spot
	if q := r.URL.Query(); q.Get("lat") != "" || q.Get("lon") != "" {
		lat, err1 := strconv.ParseFloat(q.Get("lat"), 64)
		lon, err2 := strconv.ParseFloat(q.Get("lon"), 64)
		if err1 != nil || err2 != nil {
			s.reply(w, r, nil, farm.Invalid("that place has no usable position; choose another"))
			return
		}
		name := []rune(strings.TrimSpace(q.Get("name")))
		at = &farm.Spot{Name: string(name[:min(len(name), 80)]), Latitude: lat, Longitude: lon}
	}
	rep, err := s.Farms.AnimalWeather(r.Context(), f.ID, at, true)
	s.reply(w, r, rep, err)
}

// ---------- Next crop ----------

func (s *Server) rotations(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	list, err := s.Farms.Rotations(r.Context(), f.ID, r.URL.Query().Get("plot"))
	s.reply(w, r, list, err)
}

func (s *Server) addPastCrop(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.PastCrop
	if !decode(w, r, &in) {
		return
	}
	in.PlotID = r.PathValue("id")
	c, err := s.Farms.AddPastCrop(r.Context(), f.ID, u.ID, in)
	s.reply(w, r, c, err)
}

func (s *Server) removePastCrop(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	s.reply(w, r, map[string]bool{"ok": true}, s.Farms.RemovePastCrop(r.Context(), f.ID, u.ID, r.PathValue("id")))
}

// ---------- Workers ----------

func (s *Server) workers(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	list, err := s.Farms.Workers(r.Context(), f.ID, r.URL.Query().Get("month"))
	s.reply(w, r, map[string]any{"workers": list, "currency": f.Currency}, err)
}

func (s *Server) saveWorker(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Worker
	if !decode(w, r, &in) {
		return
	}
	in.ID = r.PathValue("id")
	x, err := s.Farms.SaveWorker(r.Context(), f.ID, u.ID, in)
	s.reply(w, r, x, err)
}

func (s *Server) markWork(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Days []farm.WorkDay `json:"days"`
	}
	if !decode(w, r, &in) {
		return
	}
	s.reply(w, r, map[string]bool{"ok": true}, s.Farms.MarkWork(r.Context(), f.ID, u.ID, in.Days))
}

func (s *Server) payWorker(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.WorkerPayment
	if !decode(w, r, &in) {
		return
	}
	in.WorkerID = r.PathValue("id")
	p, err := s.Farms.PayWorker(r.Context(), f.ID, u.ID, f.Currency, in)
	s.reply(w, r, p, err)
}

func (s *Server) voidWorkerPayment(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	s.reply(w, r, map[string]bool{"ok": true}, s.Farms.VoidWorkerPayment(r.Context(), f.ID, u.ID, r.PathValue("id")))
}

// ---------- Orders ----------

func (s *Server) orders(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	book, err := s.Farms.Orders(r.Context(), f.ID)
	s.reply(w, r, map[string]any{"orders": book.Orders, "dues": book.Dues, "total_owed": book.TotalOwed, "currency": f.Currency}, err)
}

// stockLeft is what a sale can be taken from.
func (s *Server) stockLeft(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	list, err := s.Farms.StockLeft(r.Context(), s.Farms.DB, f.ID, r.URL.Query().Get("except"))
	s.reply(w, r, list, err)
}

func (s *Server) saveOrder(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Order
	if !decode(w, r, &in) {
		return
	}
	in.ID = r.PathValue("id")
	o, err := s.Farms.SaveOrder(r.Context(), f.ID, u.ID, in)
	s.reply(w, r, o, err)
}

func (s *Server) orderStatus(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Status string `json:"status"`
		Date   string `json:"date"`
	}
	if !decode(w, r, &in) {
		return
	}
	o, err := s.Farms.SetOrderStatus(r.Context(), f.ID, u.ID, r.PathValue("id"), in.Status, in.Date)
	s.reply(w, r, o, err)
}

func (s *Server) payOrder(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.OrderPayment
	if !decode(w, r, &in) {
		return
	}
	in.OrderID = r.PathValue("id")
	o, err := s.Farms.PayOrder(r.Context(), f.ID, u.ID, f.Currency, in)
	s.reply(w, r, o, err)
}

func (s *Server) voidOrderPayment(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	s.reply(w, r, map[string]bool{"ok": true}, s.Farms.VoidOrderPayment(r.Context(), f.ID, u.ID, r.PathValue("id")))
}

// ---------- Spoken entries ----------

func (s *Server) say(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Text string `json:"text"`
	}
	if !decode(w, r, &in) {
		return
	}
	d, err := s.Farms.Understand(r.Context(), f.ID, in.Text)
	s.reply(w, r, d, err)
}

// sayOptions is what an entry can be about, so its form can be put right.
func (s *Server) sayOptions(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	o, err := s.Farms.SaidOptions(r.Context(), f.ID)
	s.reply(w, r, o, err)
}

func (s *Server) saveSaid(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Said
	if !decode(w, r, &in) {
		return
	}
	if f.Role == "worker" { // the same limits as the other forms: running costs only, and no selling prices
		in.Title = strings.Replace(in.Title, "Wages: ", "Paid to ", 1) // the wage book is the manager's
		if in.Kind == "income" || in.Kind == "credit" {
			writeErr(w, http.StatusForbidden, "workers can record running expenses only")
			return
		}
		if in.Kind == "sale" || in.Kind == "harvest" || in.Kind == "feed_bought" {
			in.AmountMinor = 0
		}
	}
	s.reply(w, r, map[string]bool{"ok": true}, s.Farms.SaveSaid(r.Context(), f.ID, u.ID, f.Currency, in))
}

// ---------- Selling prices ----------

func (s *Server) market(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	last, err := s.Farms.LastMarketRun(r.Context(), f.ID) // before the prices, so "done" never comes with old ones
	if err != nil {
		s.fail(w, r, err)
		return
	}
	items, err := s.Farms.Market(r.Context(), f.ID, f.Currency)
	s.reply(w, r, map[string]any{"items": items, "last_check": last, "currency": f.Currency, "can_check": s.Agent != nil || s.linkPaired(r.Context()),
		"scheduled": s.Agent != nil && s.WatchAt != ""}, err)
}

func (s *Server) setPrice(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.MarketPrice
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Farms.SetOwnPrice(r.Context(), f.ID, u.ID, f.Currency, in)
	s.reply(w, r, p, err)
}

func (s *Server) checkMarket(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	if s.Agent == nil && s.linkPaired(r.Context()) { // the laptop's agent looks, and its findings arrive by sync
		body, _ := json.Marshal(map[string]string{"farm_id": f.ID})
		code, reply, err := s.LinkClient.Ask(r.Context(), "market-check", body)
		if errors.Is(err, farmsync.ErrNotPaired) {
			writeErr(w, http.StatusConflict, "price checks run on your laptop: pair this phone with it first, in Settings, Sync")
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
	run, err := s.startMarketCheck(r.Context(), f.ID, u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, run)
}

func (s *Server) startMarketCheck(ctx context.Context, farmID, userID string) (farm.MarketRun, error) {
	country, region, district, err := s.Farms.FarmPlace(ctx, farmID)
	if err != nil {
		return farm.MarketRun{}, err
	}
	if country == "" {
		return farm.MarketRun{}, farm.Invalid("set the farm's country first")
	}
	currency, err := s.Farms.FarmCurrency(ctx, farmID)
	if err != nil {
		return farm.MarketRun{}, err
	}
	items, err := s.Farms.Market(ctx, farmID, currency)
	if err != nil {
		return farm.MarketRun{}, err
	}
	if len(items) == 0 {
		return farm.MarketRun{}, farm.Invalid("add your animals or crops first: the check looks up what they sell for")
	}
	req := agent.MarketRequest{Today: s.Farms.Today(farmID), Country: country, State: region, District: district, Currency: currency}
	for _, it := range items {
		if len(req.Items) < 20 {
			req.Items = append(req.Items, agent.MarketThing{ID: it.Item, Name: it.Name, Unit: it.Unit})
		}
	}
	run, err := s.Farms.StartMarketRun(ctx, farmID, userID)
	if err != nil {
		return run, err
	}
	go s.runMarketCheck(farmID, run.ID, currency, req)
	return run, nil
}

func (s *Server) runMarketCheck(farmID, runID, currency string, req agent.MarketRequest) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*s.Agent.Timeout()+5*time.Minute)
	defer cancel()
	finish := func(summary string, found []farm.MarketFound, failure string) {
		if err := s.Farms.FinishMarketRun(context.Background(), farmID, runID, currency, summary, found, failure); err != nil {
			s.Log.Error("price check: save", "farm", farmID, "err", err)
		}
	}
	select {
	case s.adviceSlots <- struct{}{}:
		defer func() { <-s.adviceSlots }()
	case <-ctx.Done():
		finish("", nil, "the agent was busy for too long; try again")
		return
	}
	res, err := s.Agent.MarketPrices(ctx, req)
	if err != nil {
		s.Log.Warn("price check", "farm", farmID, "err", err)
		finish("", nil, err.Error())
		return
	}
	found := []farm.MarketFound{}
	for _, p := range res.Prices {
		found = append(found, farm.MarketFound{Item: p.Item, Market: p.Market, PriceOn: p.PriceOn, URL: p.Sources[0].URL, Price: p.Price / p.Per, Low: p.Low / p.Per, High: p.High / p.Per})
	}
	finish(res.Summary, found, "")
}

// keepWeeklyMarketCheck looks up selling prices once a week, at the nightly time.
func (s *Server) keepWeeklyMarketCheck(ctx context.Context, since time.Time) {
	ids, err := s.Farms.FarmsDueForMarketCheck(ctx, since.Add(-farm.FeedEvery+12*time.Hour))
	if err != nil {
		s.Log.Warn("weekly price check: list farms", "err", err)
		return
	}
	for _, id := range ids {
		if _, err := s.startMarketCheck(ctx, id, ""); err != nil {
			s.Log.Info("weekly price check skipped", "farm", id, "reason", err)
		}
	}
}

// linkMarketCheck starts the check a paired phone asked for.
func (s *Server) linkMarketCheck(ctx context.Context, userID string, body []byte) (int, []byte) {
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
	run, err := s.startMarketCheck(ctx, f.ID, userID)
	if err != nil {
		if errors.Is(err, farm.ErrInvalid) {
			return fail(http.StatusBadRequest, err.Error())
		}
		return fail(http.StatusInternalServerError, "the check couldn't start")
	}
	b, _ := json.Marshal(run)
	return http.StatusAccepted, b
}
