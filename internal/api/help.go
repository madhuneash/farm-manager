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
	"github.com/madhuneash/farm-manager/internal/plantnet"
	"github.com/madhuneash/farm-manager/internal/recognise"
)

// Help with a sick animal, a pest or a crop disease: a question with up to three photos about one animal,
// a flock, every animal of a kind, a plot, all crops, a hive or a house plant. Pl@ntNet looks at crop
// photos first when there is a key; the AI helper finds the causes and remedies, with its sources.

type helpAsk struct {
	FarmID      string   `json:"farm_id,omitempty"`
	Wait        bool     `json:"wait,omitempty"`
	SubjectType string   `json:"subject_type"`
	SubjectID   string   `json:"subject_id"`
	Question    string   `json:"question"`
	Language    string   `json:"language"` // en | ta | hi; the farm's own when empty
	Images      []string `json:"images"`
}

var helpLanguages = map[string]string{"en": "English", "ta": "Tamil", "hi": "Hindi"}

func helpError(code int, msg string) (int, any, <-chan struct{}) {
	return code, map[string]string{"error": msg}, nil
}

// askHelp: POST /help. A phone without its own AI key hands the question to the paired laptop.
func (s *Server) askHelp(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 6<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "the photos are too large")
		return
	}
	var in helpAsk
	if err := json.Unmarshal(raw, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "the request is malformed")
		return
	}
	if s.Agent == nil && s.LinkClient != nil {
		s.askLaptopHelp(w, r, f, in)
		return
	}
	code, out, _ := s.beginHelp(r.Context(), f, u.ID, in)
	writeJSON(w, code, out)
}

func (s *Server) askLaptopHelp(w http.ResponseWriter, r *http.Request, f account.Farm, in helpAsk) {
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(farmsync.AskTimeout)); err != nil {
		s.Log.Warn("couldn't hold the reply open for the laptop's answer", "err", err)
	}
	// The laptop must know the animal or plot, and its latest records, before it can answer about it.
	if _, err := s.LinkClient.Sync(r.Context()); err != nil && !errors.Is(err, farmsync.ErrNotPaired) {
		s.Log.Warn("sync before a question", "err", err)
	}
	in.FarmID, in.Wait = f.ID, true
	body, _ := json.Marshal(in)
	code, reply, err := s.LinkClient.Ask(r.Context(), "help", body)
	if errors.Is(err, farmsync.ErrNotPaired) {
		writeErr(w, http.StatusConflict, "answers come from the AI helper: add an AI key in Settings, or pair this phone with your laptop")
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, "answers come from your laptop, which didn't answer: "+err.Error())
		return
	}
	if code == http.StatusOK || code == http.StatusAccepted {
		if _, err := s.LinkClient.Sync(r.Context()); err != nil { // brings the question, its photos and the answer over
			s.Log.Warn("sync after a question", "err", err)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(reply)
}

// linkHelp answers a paired phone's question.
func (s *Server) linkHelp(ctx context.Context, userID string, body []byte) (int, []byte) {
	reply := func(code int, v any) (int, []byte) {
		b, _ := json.Marshal(v)
		return code, b
	}
	var in helpAsk
	if err := json.Unmarshal(body, &in); err != nil || in.FarmID == "" {
		return reply(http.StatusBadRequest, map[string]string{"error": "the request is malformed"})
	}
	f, err := s.Accounts.GetFarm(ctx, userID, in.FarmID)
	if err != nil {
		return reply(http.StatusNotFound, map[string]string{"error": "this farm isn't on the laptop yet: sync first"})
	}
	code, out, done := s.beginHelp(ctx, f, userID, in)
	if h, ok := out.(farm.HelpRequest); ok && in.Wait && done != nil {
		select {
		case <-done:
		case <-time.After(plantIDWait): // a slower answer arrives with a sync
		case <-ctx.Done():
		}
		if now, err := s.Farms.GetHelp(context.Background(), f.ID, h.ID); err == nil {
			out = now
			if now.Status != "pending" {
				code = http.StatusOK
			}
		}
	}
	return reply(code, out)
}

// beginHelp checks and saves a question and starts finding the answer. The channel closes once it is stored.
func (s *Server) beginHelp(ctx context.Context, f account.Farm, userID string, in helpAsk) (int, any, <-chan struct{}) {
	plant := in.SubjectType == "plot" || in.SubjectType == "crops" || in.SubjectType == "houseplant"
	if s.Agent == nil && (s.PlantNet == nil || !plant || len(in.Images) == 0) {
		if s.PlantNet != nil && plant {
			return helpError(http.StatusConflict, "without an AI helper only a crop photo can be checked, through Pl@ntNet: add a photo, or see docs/AGENT.md")
		}
		return helpError(http.StatusConflict, "answers come from the AI helper, which isn't set up on the laptop: see docs/AGENT.md")
	}
	subject, label, err := s.helpSubject(ctx, f, in.SubjectType, in.SubjectID)
	if err != nil {
		return s.helpFail(err)
	}
	lang := in.Language
	if helpLanguages[lang] == "" {
		lang = f.Language
	}
	if helpLanguages[lang] == "" {
		lang = "en"
	}
	h, err := s.Farms.CreateHelp(ctx, f.ID, userID, farm.HelpRequest{SubjectType: in.SubjectType, SubjectID: in.SubjectID, Label: label, Question: in.Question}, in.Images)
	if err != nil {
		return s.helpFail(err)
	}
	req := agent.HelpRequest{Question: h.Question, Language: helpLanguages[lang], Today: time.Now().Format("2006-01-02"), Country: f.Country, Region: f.Region, Subject: subject}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.runHelp(f.ID, h, req, plant)
	}()
	return http.StatusAccepted, h, done
}

func (s *Server) helpFail(err error) (int, any, <-chan struct{}) {
	if msg, ok := farm.InvalidMessage(err); ok {
		return helpError(http.StatusBadRequest, msg)
	}
	switch {
	case errors.Is(err, farm.ErrNotFound):
		return helpError(http.StatusNotFound, "this record isn't on the laptop yet: sync first")
	case errors.Is(err, farm.ErrConflict):
		return helpError(http.StatusConflict, strings.TrimPrefix(err.Error(), farm.ErrConflict.Error()+": "))
	}
	s.Log.Error("saving a question", "err", err)
	return helpError(http.StatusInternalServerError, "couldn't save the question")
}

func ageDays(date *string) int {
	if date == nil {
		return 0
	}
	d, err := time.Parse("2006-01-02", *date)
	if err != nil {
		return 0
	}
	return max(0, int(time.Since(d).Hours()/24))
}

// helpKeys are the parts of a record the AI helper may see: what was done and what was seen, never a price,
// a person or a place.
var helpKeys = map[string]bool{"product": true, "product_name": true, "disease": true, "vaccine": true, "dose": true, "route": true, "reason": true,
	"cause": true, "status": true, "result": true, "count": true, "qty": true, "unit": true, "weight_kg": true, "avg_weight_g": true, "stage": true,
	"withdrawal_until": true, "note": true, "notes": true, "strength": true, "queen_seen": true, "eggs_seen": true, "pests": true, "pest": true,
	"material": true, "kg": true, "litres": true, "sample_count": true, "honey_kg": true}

func helpEvent(date, typ, notes string, data map[string]any) agent.HelpEvent {
	e := agent.HelpEvent{Date: date, Type: typ, Data: map[string]any{}}
	for k, v := range data {
		if helpKeys[k] && v != nil && v != "" {
			e.Data[k] = v
		}
	}
	if notes != "" {
		e.Data["notes"] = notes
	}
	return e
}

const helpRecent = 15 // how many recent records go with a question

func (s *Server) helpEvents(ctx context.Context, farmID, typ, id string) ([]agent.HelpEvent, error) {
	list, err := s.Farms.ListEvents(ctx, farmID, farm.EventFilter{SubjectType: typ, SubjectID: id, From: time.Now().AddDate(0, -3, 0).Format("2006-01-02"),
		Types: []string{"treatment", "vaccination", "deworming", "weigh", "sample", "production", "status", "stage", "death", "cull", "birth", "abortion", "note"}, Limit: 60})
	if err != nil {
		return nil, err
	}
	var out []agent.HelpEvent
	for _, e := range list {
		if e.VoidedAt == nil && len(out) < helpRecent {
			out = append(out, helpEvent(e.Date, e.Type, "", e.Data))
		}
	}
	return out, nil
}

// helpSubject gathers what the farm knows about the thing asked about, and its label for the app.
func (s *Server) helpSubject(ctx context.Context, f account.Farm, typ, id string) (agent.HelpSubject, string, error) {
	var out agent.HelpSubject
	species := func(id string) string {
		sp, ok := catalog.Get(id)
		if !ok {
			return id
		}
		out.Scientific = sp.ScientificName
		return sp.Name
	}
	switch typ {
	case "animal":
		a, err := s.Farms.GetAnimal(ctx, f.ID, id)
		if err != nil {
			return out, "", err
		}
		out = agent.HelpSubject{Kind: "one animal", Breed: a.Breed, Sex: a.Sex, AgeDays: ageDays(a.DOB), Status: a.Status}
		out.Name = species(a.SpeciesID)
		out.Recent, err = s.helpEvents(ctx, f.ID, typ, id)
		return out, a.Tag, err
	case "batch":
		b, err := s.Farms.GetBatch(ctx, f.ID, id)
		if err != nil {
			return out, "", err
		}
		born := b.BornOn
		if born == nil {
			born = &b.StartDate
		}
		out = agent.HelpSubject{Kind: "a flock or batch", AgeDays: ageDays(born), Count: b.LiveCount, Purpose: b.Purpose, Status: b.Stage}
		out.Name = species(b.SpeciesID)
		out.Recent, err = s.helpEvents(ctx, f.ID, typ, id)
		return out, b.Tag, err
	case "species":
		if id == "bees" {
			hives, err := s.Farms.ListHives(ctx, f.ID)
			return agent.HelpSubject{Kind: "all beehives", Name: "Honey bees", Count: len(hives)}, "Bees", err
		}
		sp, ok := catalog.Get(id)
		if !ok {
			return out, "", farm.Invalid("choose which animals the question is about")
		}
		counts, err := s.Farms.HeadCounts(ctx, f.ID)
		if err != nil {
			return out, "", err
		}
		out = agent.HelpSubject{Kind: "all animals of a kind", Name: sp.Name, Scientific: sp.ScientificName}
		if c := counts[id]; c != nil && c.Total > 0 {
			out.Count = c.Total
		} else {
			out.Status = "not kept on this farm: asked for someone else, whose animals and care are not known here"
		}
		return out, sp.Name, nil
	case "plot":
		p, err := s.Farms.GetPlot(ctx, f.ID, id)
		if err != nil {
			return out, "", err
		}
		out = agent.HelpSubject{Kind: "a crop plot", Name: p.CropName, Status: p.Status, Approach: p.Method, Soil: p.Soil, Irrigation: p.Irrigation, Crops: plotHelpCrops(p)}
		if p.CropInfo != nil {
			out.Scientific = p.CropInfo.Scientific
		}
		logs, err := s.Farms.ListPlotLogs(ctx, f.ID, id, 60)
		if err != nil {
			return out, "", err
		}
		for _, l := range logs {
			if l.VoidedAt == nil && len(out.Recent) < helpRecent {
				out.Recent = append(out.Recent, helpEvent(l.Date, l.Type, l.Notes, l.Data))
			}
		}
		return out, p.Code, nil
	case "crops":
		if id != "" {
			return out, "", farm.Invalid("a question about all crops has no id")
		}
		plots, err := s.Farms.ListPlots(ctx, f.ID)
		if err != nil {
			return out, "", err
		}
		out = agent.HelpSubject{Kind: "all crops", Name: "Crops"}
		for _, p := range plots {
			if p.Status == "growing" && len(out.Crops) < 20 {
				out.Crops = append(out.Crops, plotHelpCrops(p)...)
			}
		}
		return out, "Crops", nil
	case "hive":
		h, err := s.Farms.GetHive(ctx, f.ID, id)
		if err != nil {
			return out, "", err
		}
		out = agent.HelpSubject{Kind: "a beehive", Name: h.BeeName, Status: h.Status, AgeDays: ageDays(h.ColonyStartedOn)}
		logs, err := s.Farms.ListHiveLogs(ctx, f.ID, id)
		if err != nil {
			return out, "", err
		}
		for _, l := range logs {
			if l.VoidedAt == nil && len(out.Recent) < helpRecent {
				out.Recent = append(out.Recent, helpEvent(l.Date, l.Type, l.Notes, l.Data))
			}
		}
		return out, h.Code, nil
	case "houseplant":
		p, err := s.Farms.GetHousePlant(ctx, f.ID, id)
		if err != nil {
			return out, "", err
		}
		return agent.HelpSubject{Kind: "a house plant", Name: p.Name, Scientific: p.Scientific, AgeDays: ageDays(p.AcquiredOn), Status: p.Light + " light"}, p.Code, nil
	}
	return out, "", farm.Invalid("choose the animal, crop, hive or plant the question is about")
}

func plotHelpCrops(p farm.Plot) []agent.HelpCrop {
	trees := func(n *int) int {
		if n == nil {
			return 0
		}
		return *n
	}
	out := []agent.HelpCrop{}
	if p.CropName != "" {
		out = append(out, agent.HelpCrop{Name: p.CropName, Variety: p.Variety, AgeDays: ageDays(p.PlantedOn), Trees: trees(p.Trees)})
	}
	for _, c := range p.Crops {
		if c.Status != "harvested" {
			out = append(out, agent.HelpCrop{Name: c.CropName, Variety: c.Variety, AgeDays: ageDays(c.PlantedOn), Trees: trees(c.Trees)})
		}
	}
	return out
}

// minDiseaseScore is the least Pl@ntNet must be sure of a disease for it to be mentioned at all.
const minDiseaseScore = 0.2

func (s *Server) runHelp(farmID string, h farm.HelpRequest, req agent.HelpRequest, plant bool) {
	timeout := 2 * time.Minute
	if s.Agent != nil {
		timeout = s.Agent.Timeout()
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	fail := func(msg string) {
		if err := s.Farms.FinishHelp(context.Background(), h.ID, nil, msg); err != nil {
			s.Log.Error("storing a failed question", "id", h.ID, "err", err)
		}
	}
	var pics []plantnet.Photo
	for _, id := range h.Photos {
		mime, raw, err := s.Farms.PhotoData(ctx, farmID, id)
		if err != nil {
			fail("the photos couldn't be read; ask again")
			return
		}
		req.Images = append(req.Images, agent.HelpImage{MediaType: mime, Base64: base64.StdEncoding.EncodeToString(raw)})
		if mime != "image/webp" { // Pl@ntNet takes JPEG and PNG
			pics = append(pics, plantnet.Photo{Data: raw, Mime: mime})
		}
	}
	var seenErr error
	if plant && s.PlantNet != nil && len(pics) > 0 {
		var list []plantnet.Disease
		if list, seenErr = s.PlantNet.Diseases(ctx, pics); seenErr != nil {
			s.Log.Warn("Pl@ntNet disease look-up failed", "id", h.ID, "err", seenErr)
		}
		for _, d := range list {
			if d.Score >= minDiseaseScore {
				req.Hints = append(req.Hints, agent.HelpHint{Name: d.Name, Score: d.Score})
			}
		}
	}
	if s.Recogniser != nil && s.Agent != nil && len(req.Images) > 0 {
		names := []string{req.Subject.Name}
		for _, c := range req.Subject.Crops {
			names = append(names, c.Name)
		}
		photos := []string{}
		for _, i := range req.Images {
			photos = append(photos, i.Base64)
		}
		seen, err := s.Recogniser.Look(ctx, recognise.Kinds(names...), photos)
		if err != nil {
			s.Log.Warn("the photo recogniser failed", "id", h.ID, "err", err)
		}
		for _, m := range seen {
			req.PhotoModel = append(req.PhotoModel, agent.HelpHint{Name: m.Name, Score: m.Score})
		}
	}
	var res agent.HelpResult
	if s.Agent == nil {
		if len(req.Hints) == 0 {
			msg := "Pl@ntNet didn't recognise a disease or pest in this photo: try a clear, close photo of the damaged part in daylight"
			if seenErr != nil && !errors.Is(seenErr, plantnet.ErrNotFound) {
				msg = seenErr.Error()
			}
			fail(msg)
			return
		}
		res = plantNetOnly(req.Hints)
	} else {
		for _, slot := range []chan struct{}{s.helpTurn, s.adviceSlots} {
			select {
			case slot <- struct{}{}:
				defer func() { <-slot }()
			case <-ctx.Done():
				fail("the AI helper was busy for too long; ask again")
				return
			}
		}
		var err error
		if res, err = s.Agent.Help(ctx, req); err != nil {
			s.Log.Warn("a question failed", "id", h.ID, "err", err)
			fail(err.Error())
			return
		}
	}
	raw, err := json.Marshal(struct {
		agent.HelpResult
		PlantNet   []agent.HelpHint `json:"plantnet"`
		PhotoModel []agent.HelpHint `json:"photo_model,omitempty"`
	}{res, req.Hints, req.PhotoModel})
	if err != nil {
		fail("couldn't store the answer")
		return
	}
	if err := s.Farms.FinishHelp(context.Background(), h.ID, raw, ""); err != nil {
		s.Log.Error("storing an answer", "id", h.ID, "err", err)
	}
}

// plantNetOnly is the answer without an AI helper: what Pl@ntNet saw, and that remedies need more.
func plantNetOnly(hints []agent.HelpHint) agent.HelpResult {
	res := agent.HelpResult{Summary: "This is what Pl@ntNet sees in the photo. It names problems but gives no remedies: for those, set up the AI helper in Settings, or show the photo to an agriculture officer.",
		Urgency: "watch", Model: "Pl@ntNet", DoNow: []string{}, Organic: []agent.Remedy{}, Inorganic: []agent.Remedy{}, Avoid: []string{}, Prevention: []string{}, Ask: []string{},
		Sources: []agent.Source{{Title: "Pl@ntNet", URL: "https://identify.plantnet.org/"}}}
	for _, h := range hints {
		like := "low"
		if h.Score >= 0.6 {
			like = "high"
		} else if h.Score >= 0.3 {
			like = "medium"
		}
		res.Causes = append(res.Causes, agent.HelpCause{Name: h.Name, English: h.Name, Kind: "other", Likelihood: like, Why: fmt.Sprintf("Pl@ntNet is %.0f%% sure.", h.Score*100), Check: []string{}})
	}
	return res
}

func (s *Server) listHelp(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	list, err := s.Farms.ListHelp(r.Context(), f.ID, r.URL.Query().Get("subject_type"), r.URL.Query().Get("subject_id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) getHelp(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	h, err := s.Farms.GetHelp(r.Context(), f.ID, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, h)
}

func (s *Server) deleteHelp(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	s.done(w, r, s.Farms.DeleteHelp(r.Context(), f.ID, u.ID, r.PathValue("id")))
}
