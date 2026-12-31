package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/farmsync"
	"github.com/madhuneash/farm-manager/internal/plantcare"
	"github.com/madhuneash/farm-manager/internal/plantnet"
)

// houseplantCatalog serves the indoor plant guide. It is public: anyone can read care guides.
func (s *Server) houseplantCatalog(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writeJSON(w, 200, catalog.HousePlants())
}

// ---------- My plants ----------

func (s *Server) listHousePlants(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	hp, err := s.Farms.ListHousePlants(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	props, err := s.Farms.ListPropagations(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if f.Role == "worker" {
		for i := range props {
			props[i].IncomeMinor = 0
		}
	}
	lat, _, _ := s.farmSeason(r.Context(), f)
	writeJSON(w, 200, map[string]any{"plants": hp, "propagations": props, "season": plantcare.Season(time.Now().Format("2006-01-02"), lat, southern(f.Country)),
		"identify_enabled": s.Agent != nil})
}

func (s *Server) farmSeason(ctx context.Context, f account.Farm) (*float64, bool, error) {
	land, err := s.Farms.GetLand(ctx, f.ID)
	if err != nil {
		return nil, false, err
	}
	return land.Latitude, southern(f.Country), nil
}

func southern(country string) bool { return farm.SouthernCountry(country) }

func (s *Server) createHousePlant(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.HousePlant
	if !decode(w, r, &in) {
		return
	}
	h, err := s.Farms.CreateHousePlant(r.Context(), f.ID, u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, h)
}

func (s *Server) updateHousePlant(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.HousePlant
	if !decode(w, r, &in) {
		return
	}
	h, err := s.Farms.UpdateHousePlant(r.Context(), f.ID, u.ID, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, h)
}

func (s *Server) getHousePlant(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	ctx := r.Context()
	id := r.PathValue("id")
	h, err := s.Farms.GetHousePlant(ctx, f.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	logs, err := s.Farms.ListHousePlantLogs(ctx, f.ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := map[string]any{"plant": h, "logs": logs}
	if f.Role != "worker" {
		if out["paid_labour"], err = s.Farms.PaidLabour(ctx, f.ID, "houseplant", id); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if g, ok := catalog.GetHousePlant(h.PlantID); ok {
		out["guide"] = g
	} else if h.Care != nil {
		out["guide"] = h.Care
	}
	writeJSON(w, 200, out)
}

func (s *Server) addHousePlantLog(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.HousePlantLog
	if !decode(w, r, &in) {
		return
	}
	in.HousePlantID = r.PathValue("id")
	if f.Role == "worker" {
		delete(in.Data, "cost_minor")
		delete(in.Data, "price_minor")
	}
	l, err := s.Farms.AddHousePlantLog(r.Context(), f.ID, u.ID, f.Currency, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, l)
}

func (s *Server) voidHousePlantLog(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct{ Reason string }
	if !decode(w, r, &in) {
		return
	}
	if err := s.Farms.VoidHousePlantLog(r.Context(), f.ID, u.ID, r.PathValue("id"), in.Reason); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- Propagation ----------

func (s *Server) createPropagation(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Propagation
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Farms.CreatePropagation(r.Context(), f.ID, u.ID, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) updatePropagation(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Propagation
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Farms.UpdatePropagation(r.Context(), f.ID, u.ID, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) sellPropagation(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Count      int    `json:"count"`
		PriceMinor int64  `json:"price_minor"`
		Date       string `json:"date"`
		Buyer      string `json:"buyer"`
	}
	if !decode(w, r, &in) {
		return
	}
	p, err := s.Farms.SellPropagation(r.Context(), f.ID, u.ID, f.Currency, r.PathValue("id"), in.Count, in.PriceMinor, in.Date, in.Buyer)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}

// ---------- Identification ----------

var imageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

// identifyPlant starts an identification from a photo, or a look-up by name. The photo is passed to the
// agent in memory and never stored.
func (s *Server) identifyPlant(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "the photo is too large (5 MB at most)")
		return
	}
	if s.Agent == nil && s.LinkClient != nil {
		// The laptop answers when its work is done, which can take minutes: hold the reply open for it.
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(farmsync.AskTimeout)); err != nil {
			s.Log.Warn("couldn't hold the reply open for the laptop's answer", "err", err)
		}
		s.askLaptopPlantID(w, r, f, raw)
		return
	}
	code, out := s.startPlantID(r.Context(), f, u.ID, raw)
	writeJSON(w, code, out)
}

// askLaptopPlantID sends a photo from the phone to the paired laptop and waits for the answer, which comes
// back in the reply. Only a look-up slower than plantIDWait arrives later, with a sync.
func (s *Server) askLaptopPlantID(w http.ResponseWriter, r *http.Request, f account.Farm, raw []byte) {
	var in map[string]any
	if err := json.Unmarshal(raw, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "the request is malformed")
		return
	}
	in["farm_id"] = f.ID
	in["wait"] = true
	body, _ := json.Marshal(in)
	code, reply, err := s.LinkClient.Ask(r.Context(), "plant-id", body)
	if err == nil && code == http.StatusOK {
		// The answer came back in the reply; a sync stores it on the phone, so the list shows it at once.
		if _, serr := s.LinkClient.Sync(r.Context()); serr != nil {
			s.Log.Warn("sync after identification", "err", serr)
		}
	}
	if errors.Is(err, farmsync.ErrNotPaired) {
		writeErr(w, http.StatusConflict, "plant identification runs on your laptop's local agent: pair this phone with the laptop first (⚙️ Settings → Sync)")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, "plant identification runs on your laptop, which didn't answer: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write(reply)
}

// LinkAsk answers work a paired phone sends the laptop (see farmsync.Hub.Ask).
func (s *Server) LinkAsk(ctx context.Context, userID, kind string, body []byte) (int, []byte) {
	fail := func(code int, msg string) (int, []byte) {
		b, _ := json.Marshal(map[string]string{"error": msg})
		return code, b
	}
	if kind == "shop" {
		return s.linkShop(ctx, userID, body)
	}
	if kind == "market-check" {
		return s.linkMarketCheck(ctx, userID, body)
	}
	if kind == "feed-check" {
		return s.linkFeedCheck(ctx, userID, body)
	}
	if kind == "feed-shops" {
		return s.linkFeedShops(ctx, userID, body)
	}
	if kind == "crop-details" {
		return s.linkCropDetails(ctx, userID, body)
	}
	if kind == "help" {
		return s.linkHelp(ctx, userID, body)
	}
	if kind == "farm-ask" {
		return s.linkFarmAsk(ctx, userID, body)
	}
	if kind == "geocode" {
		return s.linkGeocode(ctx, body)
	}
	if kind != "plant-id" {
		return fail(http.StatusNotFound, "the laptop can't do this")
	}
	var in struct {
		FarmID string `json:"farm_id"`
		Wait   bool   `json:"wait"`
	}
	if err := json.Unmarshal(body, &in); err != nil || in.FarmID == "" {
		return fail(http.StatusBadRequest, "the request is malformed")
	}
	f, err := s.Accounts.GetFarm(ctx, userID, in.FarmID)
	if err != nil {
		return fail(http.StatusNotFound, "this farm isn't on the laptop yet: sync first")
	}
	code, out, done := s.beginPlantID(ctx, f, userID, body)
	if p, ok := out.(farm.PlantIDRequest); ok && in.Wait && done != nil {
		// The phone waits for the answer: send it back in this reply, not with a later sync. A slow
		// look-up is still pending when the wait ends, and its answer then arrives by sync as before.
		select {
		case <-done:
		case <-time.After(plantIDWait):
		case <-ctx.Done():
		}
		if now, err := s.Farms.GetPlantID(context.Background(), f.ID, p.ID); err == nil {
			out = now
			if now.Status != "pending" {
				code = http.StatusOK
			}
		}
	}
	b, _ := json.Marshal(out)
	return code, b
}

// plantIDWait is how long the laptop holds a phone's identification open for the answer. Pl@ntNet
// answers in seconds; a local model can take minutes.
var plantIDWait = 4 * time.Minute

// startPlantID checks the request and starts an identification; the answer is stored when the agent replies.
func (s *Server) startPlantID(ctx context.Context, f account.Farm, userID string, raw []byte) (int, any) {
	code, out, _ := s.beginPlantID(ctx, f, userID, raw)
	return code, out
}

// beginPlantID is startPlantID that also returns a channel, closed once the answer (or failure) is stored;
// nil when nothing was started.
func (s *Server) beginPlantID(ctx context.Context, f account.Farm, userID string, raw []byte) (int, any, <-chan struct{}) {
	bad := func(code int, msg string) (int, any, <-chan struct{}) {
		return code, map[string]string{"error": msg}, nil
	}
	var in struct {
		ImageBase64 string `json:"image_base64"`
		Name        string `json:"name"`
		Note        string `json:"note"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return bad(http.StatusBadRequest, "the photo is too large or the request is malformed (5 MB at most)")
	}
	in.Name, in.Note = strings.TrimSpace(in.Name), strings.TrimSpace(in.Note)
	if s.Agent == nil && (s.PlantNet == nil || in.ImageBase64 == "") {
		// Pl@ntNet alone can name a plant from a photo; looking one up by name needs the agent.
		if in.ImageBase64 == "" && s.PlantNet != nil {
			return bad(http.StatusConflict, "looking a plant up by name needs an AI agent on the laptop; photos work already, through Pl@ntNet (docs/AGENT.md)")
		}
		return bad(http.StatusConflict, "identifying plants needs a Pl@ntNet key or an AI agent on the laptop: see docs/AGENT.md")
	}
	if len(in.Name) > 100 || len(in.Note) > 300 {
		return bad(http.StatusBadRequest, "the name or note is too long")
	}
	req := agent.PlantRequest{Name: in.Name, Note: in.Note, Country: f.Country, Units: f.Units, Today: time.Now().Format("2006-01-02")}
	lat, south, err := s.farmSeason(ctx, f)
	if err != nil {
		return bad(http.StatusInternalServerError, "couldn't read the farm's place")
	}
	req.Season = plantcare.Season(req.Today, lat, south)
	kind := "name"
	if in.ImageBase64 != "" {
		if i := strings.Index(in.ImageBase64, ","); i >= 0 && strings.HasPrefix(in.ImageBase64, "data:") {
			in.ImageBase64 = in.ImageBase64[i+1:]
		}
		img, err := base64.StdEncoding.DecodeString(in.ImageBase64)
		if err != nil || len(img) == 0 {
			return bad(http.StatusBadRequest, "the photo couldn't be read")
		}
		if len(img) > 5<<20 {
			return bad(http.StatusBadRequest, "the photo is larger than 5 MB")
		}
		ct := http.DetectContentType(img)
		if !imageTypes[ct] {
			return bad(http.StatusBadRequest, "send a JPEG, PNG or WebP photo")
		}
		req.ImageBase64, req.MediaType, kind = in.ImageBase64, ct, "photo"
	} else if in.Name == "" {
		return bad(http.StatusBadRequest, "send a photo or a plant name")
	}
	p, err := s.Farms.CreatePlantID(ctx, f.ID, userID, kind, in.Name)
	if err != nil {
		return bad(http.StatusInternalServerError, "couldn't save the request")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.runPlantID(p.ID, req)
	}()
	return http.StatusAccepted, p, done
}

// plantAnswer is what the app shows: the agent's answer plus the built-in guide when the plant is in the catalog.
type plantAnswer struct {
	agent.PlantResult
	CatalogID string `json:"catalog_id,omitempty"`
}

func (s *Server) runPlantID(id string, req agent.PlantRequest) {
	timeout := 2 * time.Minute
	if s.Agent != nil {
		timeout = s.Agent.Timeout()
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if req.ImageBase64 != "" && s.PlantNet != nil {
		if s.plantNetID(ctx, id, req) {
			return
		}
		if s.Agent == nil {
			return
		}
	}
	select {
	case s.adviceSlots <- struct{}{}:
		defer func() { <-s.adviceSlots }()
	case <-ctx.Done():
		_ = s.Farms.FinishPlantID(context.Background(), id, nil, "the agent was busy for too long; try again")
		return
	}
	res, err := s.Agent.Plant(ctx, req)
	if err != nil {
		s.Log.Warn("plant identification failed", "id", id, "err", err)
		msg := err.Error()
		if req.ImageBase64 != "" && s.Agent.Local() && ctx.Err() == nil {
			// A local model without picture support answers in words ("I can't see images") instead of JSON.
			msg = "Your laptop's AI model couldn't read the photo: it may not be set up to look at pictures. " +
				"Type the plant's name instead, or see docs/AGENT.md for a model that can read photos."
		}
		_ = s.Farms.FinishPlantID(context.Background(), id, nil, msg)
		return
	}
	if req.ImageBase64 != "" && len(res.Matches) == 0 {
		// No name for the photo is a failed identification, not an empty answer: say why, so the person
		// can retry with another photo or type the name.
		_ = s.Farms.FinishPlantID(context.Background(), id, nil, noMatchReason(res, s.Agent.Local()))
		return
	}
	s.finishPlantID(id, res)
}

// noMatchReason explains a photo that came back without any plant name.
func noMatchReason(res agent.PlantResult, local bool) string {
	text := strings.ToLower(res.Health)
	blind := false
	for _, w := range []string{"not supported", "mmproj", "can't see", "cannot see", "could not see", "no visual", "rejected this image", "unable to view"} {
		blind = blind || strings.Contains(text, w)
	}
	if blind || (local && !res.IsPlant && text == "") {
		return "Your laptop's AI model couldn't see the photo: it isn't set up to read pictures. Type the plant's name instead, or add a Pl@ntNet key (docs/AGENT.md)."
	}
	if !res.IsPlant {
		return "No plant was recognised in this photo: try a clear, close photo of the leaves in daylight, or type the plant's name."
	}
	return "The plant couldn't be named from this photo: try a closer photo of the leaves or a flower, or type its name."
}

// minPlantNetScore is the least Pl@ntNet must be sure of its best species for the app to use it.
const minPlantNetScore = 0.15

// plantNetID names the plant with Pl@ntNet, then gets care for that name from the built-in guide and
// the agent. It reports true when it stored an answer; false sends the photo on to the agent instead.
func (s *Server) plantNetID(ctx context.Context, id string, req agent.PlantRequest) bool {
	img, err := base64.StdEncoding.DecodeString(req.ImageBase64)
	if err != nil {
		_ = s.Farms.FinishPlantID(context.Background(), id, nil, "the photo couldn't be read")
		return true
	}
	pn, err := s.PlantNet.Identify(ctx, img, req.MediaType, "en")
	if err != nil {
		s.Log.Warn("Pl@ntNet identification failed", "id", id, "err", err)
		if errors.Is(err, plantnet.ErrNotFound) || s.Agent == nil {
			msg := err.Error()
			if errors.Is(err, plantnet.ErrNotFound) {
				msg += ": try a clear, close photo of the leaves or a flower, or type the plant's name"
			}
			_ = s.Farms.FinishPlantID(context.Background(), id, nil, msg)
			return true
		}
		return false // the key or the service failed: let the agent try the photo
	}
	res := agent.PlantResult{IsPlant: true, Sources: []agent.Source{{Title: "Identified by Pl@ntNet", URL: "https://identify.plantnet.org/"}}}
	for _, m := range pn.Matches {
		name := m.Scientific
		if len(m.Common) > 0 {
			name = m.Common[0]
		}
		why := ""
		if m.Family != "" {
			why = "family " + m.Family
		}
		res.Matches = append(res.Matches, agent.PlantMatch{CommonName: name, ScientificName: m.Scientific, Confidence: m.Score, Why: why})
	}
	best := pn.Matches[0]
	if best.Score < minPlantNetScore {
		// Pl@ntNet always offers its nearest species, even for a blurry photo or no plant at all: a guess
		// this unsure is not an answer.
		guess := best.Scientific
		if len(best.Common) > 0 {
			guess = best.Common[0]
		}
		_ = s.Farms.FinishPlantID(context.Background(), id, nil, fmt.Sprintf("Pl@ntNet isn't sure what this is (best guess %s, only %.0f%% sure): "+
			"try a clear, close photo of one plant's leaves in daylight, or type its name", guess, best.Score*100))
		return true
	}
	if _, inGuide := catalog.MatchHousePlant(append([]string{best.Scientific}, best.Common...)...); !inGuide && s.Agent != nil {
		// Not in the built-in guide: ask the agent for care by name, which works even when its model can't see pictures.
		look := req
		look.ImageBase64, look.MediaType = "", ""
		look.Name = best.Scientific
		if len(best.Common) > 0 {
			look.Name = best.Common[0] + " (" + best.Scientific + ")"
		}
		if care, err := s.Agent.Plant(ctx, look); err == nil {
			res.Care, res.Model = care.Care, care.Model
			res.Sources = append(res.Sources, care.Sources...)
		} else {
			s.Log.Warn("care look-up after Pl@ntNet failed", "id", id, "err", err)
		}
	}
	s.finishPlantID(id, res)
	return true
}

// finishPlantID links the best match to the built-in guide and stores the answer.
func (s *Server) finishPlantID(id string, res agent.PlantResult) {
	ans := plantAnswer{PlantResult: res}
	names := []string{}
	for _, m := range res.Matches {
		names = append(names, m.ScientificName, m.CommonName)
		break // only the best match is linked to the catalog
	}
	if res.Care != nil {
		names = append(names, res.Care.Scientific, res.Care.Name)
	}
	g, inGuide := catalog.MatchHousePlant(names...)
	if inGuide {
		ans.CatalogID = g.ID
	}
	ans.Care = farm.CleanCare(res.Care)
	if ans.Care == nil && inGuide {
		ans.Care = farm.CleanCare(&g) // the built-in guide's care, when no agent wrote any
	}
	raw, err := json.Marshal(ans)
	if err != nil {
		_ = s.Farms.FinishPlantID(context.Background(), id, nil, "couldn't store the answer")
		return
	}
	_ = s.Farms.FinishPlantID(context.Background(), id, raw, "")
}

// deletePlantID clears one finished identification, or all finished ones when no id is given.
func (s *Server) deletePlantID(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	n, err := s.Farms.DeletePlantIDs(r.Context(), f.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": n})
}

func (s *Server) getPlantID(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	p, err := s.Farms.GetPlantID(r.Context(), f.ID, r.PathValue("id"))
	if s.Agent == nil && s.LinkClient != nil && (err != nil || p.Status == "pending") && s.syncDue() {
		// On a phone the laptop identifies the photo: a sync brings the answer across.
		if _, serr := s.LinkClient.Sync(r.Context()); serr == nil {
			p, err = s.Farms.GetPlantID(r.Context(), f.ID, r.PathValue("id"))
		}
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) listPlantIDs(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	list, err := s.Farms.ListPlantIDs(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, list)
}

// syncDue limits the syncs a phone makes while it waits for an identification: one every 8 seconds.
func (s *Server) syncDue() bool {
	s.idSyncMu.Lock()
	defer s.idSyncMu.Unlock()
	if time.Since(s.idSyncAt) < 8*time.Second {
		return false
	}
	s.idSyncAt = time.Now()
	return true
}
