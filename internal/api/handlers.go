package api

import (
	"context"
	"encoding/csv"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/geo"
)

// ---------- Auth ----------

func (s *Server) setSession(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		Secure: s.SecureCookies, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("reg:" + clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts, try again in a minute")
		return
	}
	var in struct{ Email, Name, Password string }
	if !decode(w, r, &in) {
		return
	}
	if s.SingleUser {
		var n int
		if err := s.Accounts.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
			s.fail(w, r, err)
			return
		}
		if n > 0 {
			writeErr(w, http.StatusConflict, "this phone already has an account")
			return
		}
	}
	if _, err := s.Accounts.Register(r.Context(), in.Email, in.Name, in.Password); err != nil {
		s.fail(w, r, err)
		return
	}
	u, token, err := s.Accounts.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setSession(w, token, int(account.SessionTTL.Seconds()))
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("login:" + clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "too many attempts, try again in a minute")
		return
	}
	var in struct{ Email, Password string }
	if !decode(w, r, &in) {
		return
	}
	u, token, err := s.Accounts.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setSession(w, token, int(account.SessionTTL.Seconds()))
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		_ = s.Accounts.Logout(r.Context(), c.Value)
	}
	s.setSession(w, "", -1)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, u account.User) {
	farms, err := s.Accounts.Farms(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"user": u, "farms": farms})
}

// meta returns everything the app needs to draw forms: countries, currencies, catalog, categories.
func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	digits := map[string]int{}
	for _, c := range geo.Currencies() {
		digits[c] = geo.MinorDigits(c)
	}
	writeJSON(w, 200, map[string]any{
		"countries":            geo.Countries(),
		"zones":                geo.Zones(),
		"currencies":           geo.Currencies(),
		"currency_digits":      digits,
		"species":              catalog.All(),
		"money_categories":     farm.MoneyCategories,
		"location_kinds":       farm.LocationKinds,
		"active_statuses":      farm.ActiveStatuses,
		"exit_statuses":        farm.ExitStatuses,
		"crops":                catalog.Crops(),
		"cool":                 catalog.Cool(),
		"crop_stages":          catalog.StageNames,
		"manure":               catalog.Manure(),
		"area_units":           farm.AreaUnits,
		"plot_log_types":       farm.PlotLogTypes,
		"houseplant_log_types": farm.HousePlantLogTypes,
		"agent_enabled":        s.Agent != nil,
		"agent_frames":         s.Agent != nil && s.Agent.Local(),
		"agent_name":           agentName(s.Agent),
		"agent_usage":          agentUsage(s.Agent),
		"agent_chat":           s.Talker != nil,
		"agent_providers":      agent.Providers,
		"weather_enabled":      s.Farms.Weather != nil,
	})
}

// ---------- Farms and team ----------

func (s *Server) listFarms(w http.ResponseWriter, r *http.Request, u account.User) {
	farms, err := s.Accounts.Farms(r.Context(), u.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, farms)
}

func (s *Server) createFarm(w http.ResponseWriter, r *http.Request, u account.User) {
	var in account.NewFarm
	if !decode(w, r, &in) {
		return
	}
	f, err := s.Accounts.CreateFarm(r.Context(), u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, f)
}

// joinFarm puts another farm's records into this one: the same farm, set up on two devices before they were paired.
func (s *Server) joinFarm(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		From string `json:"from"`
	}
	if !decode(w, r, &in) {
		return
	}
	other, err := s.Accounts.GetFarm(r.Context(), u.ID, in.From)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if other.Role != "owner" {
		writeErr(w, http.StatusForbidden, "only the owner of both farms can join them")
		return
	}
	s.reply(w, r, map[string]bool{"ok": true}, s.Farms.JoinFarm(r.Context(), u.ID, in.From, f.ID))
}

func (s *Server) getFarm(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	writeJSON(w, 200, f)
}

func (s *Server) updateFarm(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in account.Farm
	if !decode(w, r, &in) {
		return
	}
	in.ID = f.ID
	out, err := s.Accounts.UpdateFarm(r.Context(), u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	m, err := s.Accounts.Members(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, m)
}

func (s *Server) addMember(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct{ Email, Role string }
	if !decode(w, r, &in) {
		return
	}
	m, err := s.Accounts.AddMember(r.Context(), u.ID, f.ID, in.Email, in.Role)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	if err := s.Accounts.RemoveMember(r.Context(), u.ID, f.ID, r.PathValue("user")); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- Species and locations ----------

func (s *Server) listSpecies(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	sp, err := s.Farms.ListSpecies(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, sp)
}

func (s *Server) setSpecies(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Enabled   bool           `json:"enabled"`
		Mode      string         `json:"mode"`
		Overrides map[string]any `json:"overrides"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.SetSpecies(r.Context(), f.ID, u.ID, r.PathValue("species"), in.Enabled, in.Mode, in.Overrides); err != nil {
		s.fail(w, r, err)
		return
	}
	sp, err := s.Farms.SpeciesFor(r.Context(), s.Farms.DB, f.ID, r.PathValue("species"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, sp)
}

func (s *Server) listLocations(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	l, err := s.Farms.ListLocations(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, l)
}

func (s *Server) createLocation(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.NewPlace
	if !decode(w, r, &in) {
		return
	}
	l, err := s.Farms.AddPlace(r.Context(), f.ID, u.ID, f.Currency, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

// ---------- Animals ----------

func (s *Server) listAnimals(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	q := r.URL.Query()
	a, err := s.Farms.ListAnimals(r.Context(), f.ID, farm.AnimalFilter{SpeciesID: q.Get("species"), Status: q.Get("status"), Sex: q.Get("sex"), Query: q.Get("q")})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, a)
}

func (s *Server) createAnimal(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.NewAnimal
	if !decode(w, r, &in) {
		return
	}
	if f.Role == "worker" {
		in.PurchasePriceMinor = 0 // workers don't record money on animals; owners add the price
	}
	a, err := s.Farms.CreateAnimal(r.Context(), f.ID, u.ID, f.Currency, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) getAnimal(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	ctx := r.Context()
	a, err := s.Farms.GetAnimal(ctx, f.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sp, err := s.Farms.SpeciesFor(ctx, s.Farms.DB, f.ID, a.SpeciesID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	events, err := s.Farms.ListEvents(ctx, f.ID, farm.EventFilter{SubjectType: "animal", SubjectID: a.ID})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	withdrawals, err := s.Farms.ActiveWithdrawals(ctx, f.ID, "animal", a.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tree, kids, err := s.Farms.FamilyTree(ctx, f.ID, a.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	perf, err := s.Farms.Performance(ctx, f.ID, a.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	family, err := s.Farms.FamilyOf(ctx, f.ID, "animal", a.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	came := a.CreatedAt
	if len(came) >= 10 {
		came = came[:10]
	}
	fed, err := s.Farms.FeedGiven(ctx, f.ID, "animal", a.ID, a.SpeciesID, came)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := map[string]any{"feed_given": fed, "family": family, "animal": a, "species": sp, "events": events, "withdrawals": withdrawals,
		"tree": tree, "offspring": kids, "performance": perf}
	if f.Role != "worker" {
		heads := 0
		if isActive(a.Status) {
			heads = 1
		}
		m, err := s.Farms.MoneyForSubject(ctx, f.ID, f.Currency, "animal", a.ID, a.SpeciesID, heads)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		out["money"] = m
		if out["paid_labour"], err = s.Farms.PaidLabour(ctx, f.ID, "animal", a.ID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	writeJSON(w, 200, out)
}

func isActive(status string) bool {
	for _, s := range farm.ActiveStatuses {
		if s == status {
			return true
		}
	}
	return false
}

func (s *Server) updateAnimal(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.AnimalPatch
	if !decode(w, r, &in) {
		return
	}
	a, err := s.Farms.UpdateAnimal(r.Context(), f.ID, u.ID, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, a)
}

// ---------- Batches ----------

func (s *Server) listBatches(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	q := r.URL.Query()
	b, err := s.Farms.ListBatches(r.Context(), f.ID, q.Get("species"), q.Get("status"), q.Get("q"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, b)
}

func (s *Server) createBatch(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.NewBatch
	if !decode(w, r, &in) {
		return
	}
	if f.Role == "worker" {
		in.CostMinor = 0
	}
	b, err := s.Farms.CreateBatch(r.Context(), f.ID, u.ID, f.Currency, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

func (s *Server) getBatch(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	ctx := r.Context()
	b, err := s.Farms.GetBatch(ctx, f.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	sp, err := s.Farms.SpeciesFor(ctx, s.Farms.DB, f.ID, b.SpeciesID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	events, err := s.Farms.ListEvents(ctx, f.ID, farm.EventFilter{SubjectType: "batch", SubjectID: b.ID})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	withdrawals, err := s.Farms.ActiveWithdrawals(ctx, f.ID, "batch", b.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	// Survival: opening + added vs current.
	added, lost := 0, 0
	for _, e := range events {
		if e.VoidedAt != nil {
			continue
		}
		c, _ := e.Data["count"].(float64)
		switch e.Type {
		case "stock", "hatch":
			added += int(c)
		case "death", "cull":
			lost += int(c)
		}
	}
	family, err := s.Farms.FamilyOf(ctx, f.ID, "batch", b.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	fed, err := s.Farms.FeedGiven(ctx, f.ID, "batch", b.ID, b.SpeciesID, b.StartDate)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := map[string]any{"feed_given": fed, "family": family, "batch": b, "species": sp, "events": events, "withdrawals": withdrawals,
		"stats": map[string]any{"added": added, "lost": lost}}
	if added > 0 {
		out["stats"].(map[string]any)["survival_pct"] = float64(int(float64(added-lost)*1000/float64(added))) / 10
	}
	if f.Role != "worker" {
		heads := 0
		if b.Status == "active" {
			heads = b.LiveCount
		}
		m, err := s.Farms.MoneyForSubject(ctx, f.ID, f.Currency, "batch", b.ID, b.SpeciesID, heads)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		out["money"] = m
		if out["paid_labour"], err = s.Farms.PaidLabour(ctx, f.ID, "batch", b.ID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) updateBatch(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.BatchPatch
	if !decode(w, r, &in) {
		return
	}
	b, err := s.Farms.UpdateBatch(r.Context(), f.ID, u.ID, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, b)
}

// ---------- Events ----------

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	var types []string
	if t := q.Get("types"); t != "" {
		types = strings.Split(t, ",")
	}
	evs, err := s.Farms.ListEvents(r.Context(), f.ID, farm.EventFilter{SubjectType: q.Get("subject_type"), SubjectID: q.Get("subject_id"),
		Types: types, From: q.Get("from"), To: q.Get("to"), Limit: limit})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, evs)
}

func (s *Server) recordEvent(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Event
	if !decode(w, r, &in) {
		return
	}
	for k := range in.Data { // internal keys can't be set by clients
		if strings.HasPrefix(k, "_") || k == "created" || k == "withdrawal_until" {
			delete(in.Data, k)
		}
	}
	if f.Role == "worker" && (in.Type == "sale" || in.Type == "harvest" || in.Type == "slaughter") {
		delete(in.Data, "price_minor") // workers record the sale; managers add the money
	}
	if f.Role == "worker" {
		delete(in.Data, "cost_minor")
	}
	res, err := s.Farms.RecordEvent(r.Context(), f.ID, u.ID, f.Currency, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) voidEvent(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct{ Reason string }
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.VoidEvent(r.Context(), f.ID, u.ID, r.PathValue("id"), in.Reason); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) lookup(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	res, err := s.Farms.Lookup(r.Context(), f.ID, r.URL.Query().Get("q"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, res)
}

func (s *Server) breeding(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	p, err := s.Farms.Pregnancies(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) checkPairing(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	q := r.URL.Query()
	rel, err := s.Farms.CheckPairing(r.Context(), f.ID, q.Get("dam"), q.Get("sire"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"related": rel != "", "relation": rel})
}

// ---------- Money ----------

func (s *Server) listMoney(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	q := r.URL.Query()
	m, err := s.Farms.ListMoney(r.Context(), f.ID, farm.MoneyFilter{Kind: q.Get("kind"), From: q.Get("from"), To: q.Get("to"),
		LinkType: q.Get("link_type"), LinkID: q.Get("link_id"), IncludeVoided: q.Get("voided") == "1"})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, m)
}

func (s *Server) addMoney(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.MoneyEntry
	if !decode(w, r, &in) {
		return
	}
	in.SourceEventID, in.VoidedAt = nil, nil
	if f.Role == "worker" && in.Kind != "running" {
		writeErr(w, http.StatusForbidden, "workers can record running expenses only")
		return
	}
	m, err := s.Farms.AddMoney(r.Context(), f.ID, u.ID, f.Currency, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) voidMoney(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct{ Reason string }
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.VoidMoney(r.Context(), f.ID, u.ID, r.PathValue("id"), in.Reason); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) profit(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	q := r.URL.Query()
	rep, err := s.Farms.Profit(r.Context(), f.ID, f.Currency, q.Get("from"), q.Get("to"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, rep)
}

// moneyCSV exports entries for Excel or an accountant.
func (s *Server) moneyCSV(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	q := r.URL.Query()
	entries, err := s.Farms.ListMoney(r.Context(), f.ID, farm.MoneyFilter{From: q.Get("from"), To: q.Get("to")})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	digits := geo.MinorDigits(f.Currency)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="farm-money-%s.csv"`, s.Farms.Today(f.ID)))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"Date", "Kind", "Category", "Amount", "Currency", "For", "Description", "Entered by"})
	for _, m := range entries {
		_ = cw.Write([]string{m.Date, m.Kind, csvSafe(m.Category), formatMinor(m.AmountMinor, digits), m.Currency, csvSafe(m.LinkLabel), csvSafe(m.Description), csvSafe(m.CreatedByName)})
	}
	cw.Flush()
}

func formatMinor(v int64, digits int) string {
	if digits == 0 {
		return strconv.FormatInt(v, 10)
	}
	p := int64(1)
	for i := 0; i < digits; i++ {
		p *= 10
	}
	return fmt.Sprintf("%d.%0*d", v/p, digits, v%p)
}

// csvSafe stops spreadsheet apps from running a cell as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsAny(s[:1], "=+-@\t\r") {
		return "'" + s
	}
	return s
}

// ---------- Health, stock, water ----------

func (s *Server) listHealthProducts(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	p, err := s.Farms.ListHealthProducts(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) addHealthProduct(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.HealthProduct
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Farms.AddHealthProduct(r.Context(), f.ID, u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) listStock(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	st, err := s.Farms.ListStock(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, st)
}

func (s *Server) addStockItem(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.StockItem
	if !decode(w, r, &in) {
		return
	}
	it, err := s.Farms.AddStockItem(r.Context(), f.ID, u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, it)
}

func (s *Server) moveStock(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.StockMove
	if !decode(w, r, &in) {
		return
	}
	in.ItemID = r.PathValue("id")
	if f.Role == "worker" && in.Direction == "in" {
		in.CostMinor = 0
	}
	mv, err := s.Farms.MoveStock(r.Context(), f.ID, u.ID, f.Currency, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, mv)
}

func (s *Server) listWater(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	l, err := s.Farms.ListWaterLogs(r.Context(), f.ID, r.URL.Query().Get("location"), 200)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, l)
}

func (s *Server) addWater(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.WaterLog
	if !decode(w, r, &in) {
		return
	}
	l, err := s.Farms.AddWaterLog(r.Context(), f.ID, u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

// ---------- Dashboard, reminders, QR, audit ----------

func (s *Server) reminders(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	rem, err := s.Farms.Reminders(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, rem)
}

func (s *Server) dashboard(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	out, err := s.Farms.Memo(r.Context(), f.ID, "home|"+f.Role, func() (any, error) { return s.home(r.Context(), f) })
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *Server) home(ctx context.Context, f account.Farm) (any, error) {
	counts, err := s.Farms.HeadCounts(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	rem, err := s.Farms.Reminders(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	preg, err := s.Farms.Pregnancies(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	recent, err := s.Farms.ListEvents(ctx, f.ID, farm.EventFilter{Limit: 8})
	if err != nil {
		return nil, err
	}
	out := map[string]any{"farm": f, "counts": counts, "reminders": rem, "pregnancies": len(preg), "recent": recent}
	if f.Role != "worker" {
		now := s.Farms.NowAt(f.ID)
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC) // from the 1st, or 31 March less 11 months lands in May
		rep, err := s.Farms.Profit(ctx, f.ID, f.Currency, first.AddDate(0, -11, 0).Format("2006-01-02"), now.Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		out["money"] = rep
	}
	return out, nil
}

// qr returns a QR code PNG that opens the record in the app when scanned with a phone camera.
// onlyHere says that an address opens only on this computer, so it is no use in a printed code.
func onlyHere(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return strings.EqualFold(host, "localhost") || ip != nil && ip.IsLoopback()
}

func (s *Server) qr(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	tag := r.URL.Query().Get("tag")
	if tag == "" || len(tag) > 40 {
		writeErr(w, http.StatusBadRequest, "tag required")
		return
	}
	scheme := "https"
	if r.TLS == nil && !s.SecureCookies {
		scheme = "http"
	}
	link := fmt.Sprintf("%s://%s/#/find/%s", scheme, r.Host, tag)
	if r.URL.Query().Get("content") == "tag" || onlyHere(r.Host) {
		// For labels made on a phone: its engine's address means nothing to anyone else, so the code holds
		// just the tag. The phone app's scanner reads both kinds.
		link = "farm-manager:" + tag
	}
	png, err := qrcode.Encode(link, qrcode.Medium, 512)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(png)
}

func (s *Server) audit(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	rows, err := s.Farms.DB.QueryContext(r.Context(), `SELECT a.at, COALESCE(u.name, CASE a.user_id WHEN 'shop' THEN 'Website' WHEN 'shop-agent' THEN 'Order agent' ELSE '' END), a.action, a.entity, a.entity_id, a.detail
		FROM audit_log a LEFT JOIN users u ON u.id=a.user_id WHERE a.farm_id=? ORDER BY a.id DESC LIMIT 300`, f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer rows.Close()
	type entry struct {
		At, User, Action, Entity, EntityID, Detail string
	}
	out := []entry{}
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.At, &e.User, &e.Action, &e.Entity, &e.EntityID, &e.Detail); err != nil {
			s.fail(w, r, err)
			return
		}
		out = append(out, e)
	}
	writeJSON(w, 200, out)
}

func (s *Server) listBuyers(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	b, err := s.Farms.Buyers(r.Context(), f.ID, r.URL.Query().Get("q"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, b)
}
