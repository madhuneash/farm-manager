package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/croplookup"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/farmsync"
)

// Several crops in a plot, whether they suit each other, and finding any crop by name.

func (s *Server) addPlotCrop(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.PlotCrop
	if !decode(w, r, &in) {
		return
	}
	c, err := s.Farms.AddPlotCrop(r.Context(), f.ID, u.ID, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) updatePlotCrop(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.PlotCrop
	if !decode(w, r, &in) {
		return
	}
	s.done(w, r, s.Farms.UpdatePlotCrop(r.Context(), f.ID, u.ID, r.PathValue("id"), in))
}

func (s *Server) removePlotCrop(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	s.done(w, r, s.Farms.RemovePlotCrop(r.Context(), f.ID, u.ID, r.PathValue("id")))
}

func (s *Server) done(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// checkPlotCrop says how a crop would get on with what already grows in the plot.
func (s *Server) checkPlotCrop(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		CropID   string            `json:"crop_id"`
		CropName string            `json:"crop_name"`
		CropInfo *catalog.CropInfo `json:"crop_info"`
	}
	if !decode(w, r, &in) {
		return
	}
	mix, err := s.Farms.CheckCropFor(r.Context(), f.ID, r.PathValue("id"), in.CropID, in.CropName, in.CropInfo)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mix": mix})
}

// findCrops looks a typed name up in the built-in list and, unless that has the exact plant, on the web.
func (s *Server) findCrops(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) < 2 || len(q) > 100 {
		writeErr(w, http.StatusBadRequest, "type the crop's name")
		return
	}
	list, problem := catalog.FindCrops(q), ""
	if list == nil {
		list = []catalog.CropInfo{}
	}
	if r.URL.Query().Get("web") == "1" {
		look := s.CropLookup
		if look == nil {
			look = croplookup.New()
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		web, err := look.Find(ctx, q)
		if err != nil {
			problem = err.Error()
		}
		for _, c := range web {
			known := false
			for _, have := range list {
				known = known || strings.EqualFold(have.Scientific, c.Scientific)
			}
			if !known {
				list = append(list, c)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"crops": list, "problem": problem, "can_ask": s.Agent != nil || s.linkPaired(r.Context())})
}

type cropAsk struct {
	FarmID     string `json:"farm_id,omitempty"`
	Name       string `json:"name"`
	Scientific string `json:"scientific"`
}

// cropDetails asks the AI helper how a crop is grown, on this device or on the paired laptop, and waits.
func (s *Server) cropDetails(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in cropAsk
	if !decode(w, r, &in) {
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(farmsync.AskTimeout)); err != nil {
		s.Log.Warn("couldn't hold the reply open for the crop's details", "err", err)
	}
	if s.Agent == nil && s.LinkClient != nil {
		in.FarmID = f.ID
		body, _ := json.Marshal(in)
		code, reply, err := s.LinkClient.Ask(r.Context(), "crop-details", body)
		if errors.Is(err, farmsync.ErrNotPaired) {
			writeErr(w, http.StatusConflict, "growing details come from the AI helper: add an AI key in Settings, or pair this phone with your laptop")
			return
		}
		if err != nil {
			writeErr(w, http.StatusBadGateway, "growing details come from your laptop, which didn't answer: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		w.Write(reply)
		return
	}
	code, out := s.askCrop(r.Context(), f, in)
	writeJSON(w, code, out)
}

func (s *Server) askCrop(ctx context.Context, f account.Farm, in cropAsk) (int, any) {
	bad := func(code int, msg string) (int, any) { return code, map[string]string{"error": msg} }
	in.Name, in.Scientific = strings.TrimSpace(in.Name), strings.TrimSpace(in.Scientific)
	if in.Name == "" || len(in.Name) > 100 || len(in.Scientific) > 120 {
		return bad(http.StatusBadRequest, "type the crop's name")
	}
	if s.Agent == nil {
		return bad(http.StatusConflict, "growing details come from the AI helper, which isn't set up on the laptop: see docs/AGENT.md")
	}
	ctx, cancel := context.WithTimeout(ctx, min(s.Agent.Timeout(), plantIDWait))
	defer cancel()
	select {
	case s.adviceSlots <- struct{}{}:
		defer func() { <-s.adviceSlots }()
	case <-ctx.Done():
		return bad(http.StatusServiceUnavailable, "the AI helper is busy; try again in a few minutes")
	}
	res, err := s.Agent.Crop(ctx, agent.CropRequest{Name: in.Name, Scientific: in.Scientific, Country: f.Country, Today: time.Now().Format("2006-01-02")})
	if err != nil {
		s.Log.Warn("crop look-up failed", "err", err)
		return bad(http.StatusBadGateway, err.Error())
	}
	if !res.Found {
		return bad(http.StatusNotFound, agent.ErrNotACrop.Error())
	}
	if s.PlantNet != nil && res.Crop.Scientific != "" {
		// Pl@ntNet's species list confirms the name and adds what else the plant is called.
		if list, err := s.PlantNet.ByName(ctx, res.Crop.Scientific); err == nil && len(list) > 0 && strings.EqualFold(list[0].Scientific, res.Crop.Scientific) {
			res.Crop.Aliases = append(res.Crop.Aliases, list[0].Common...)
			res.Crop.Sources = append(res.Crop.Sources, "https://identify.plantnet.org/")
			res.Crop = catalog.CleanCropInfo(res.Crop)
		}
	}
	return http.StatusOK, map[string]any{"crop": res.Crop, "model": res.Model}
}

// linkCropDetails answers a paired phone.
func (s *Server) linkCropDetails(ctx context.Context, userID string, body []byte) (int, []byte) {
	var in cropAsk
	reply := func(code int, v any) (int, []byte) {
		b, _ := json.Marshal(v)
		return code, b
	}
	if err := json.Unmarshal(body, &in); err != nil || in.FarmID == "" {
		return reply(http.StatusBadRequest, map[string]string{"error": "the request is malformed"})
	}
	f, err := s.Accounts.GetFarm(ctx, userID, in.FarmID)
	if err != nil {
		return reply(http.StatusNotFound, map[string]string{"error": "this farm isn't on the laptop yet: sync first"})
	}
	return reply(s.askCrop(ctx, f, in))
}

// ---------- Corrections ----------

func (s *Server) editEvent(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.Edit
	if !decode(w, r, &in) {
		return
	}
	e, err := s.Farms.EditEvent(r.Context(), f.ID, u.ID, f.Currency, r.PathValue("id"), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *Server) editLog(kind string) farmHandler {
	return func(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
		var in farm.Edit
		if !decode(w, r, &in) {
			return
		}
		s.done(w, r, s.Farms.EditLog(r.Context(), f.ID, u.ID, f.Currency, kind, r.PathValue("id"), in))
	}
}

func (s *Server) updateStockItem(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.StockItem
	if !decode(w, r, &in) {
		return
	}
	s.done(w, r, s.Farms.UpdateStockItem(r.Context(), f.ID, u.ID, r.PathValue("id"), in))
}

func (s *Server) editStockMove(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farm.MoveEdit
	if !decode(w, r, &in) {
		return
	}
	s.done(w, r, s.Farms.EditStockMove(r.Context(), f.ID, u.ID, f.Currency, r.PathValue("id"), in, false))
}

func (s *Server) deleteStockMove(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	s.done(w, r, s.Farms.EditStockMove(r.Context(), f.ID, u.ID, f.Currency, r.PathValue("id"), farm.MoveEdit{}, true))
}

func (s *Server) editVaccine(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in catalog.Vaccine
	if !decode(w, r, &in) {
		return
	}
	s.done(w, r, s.Farms.UpdateFarmVaccine(r.Context(), f.ID, u.ID, r.PathValue("id"), in))
}

// setTreeAge says when a group of trees was planted, and its stage if the farmer chose one.
func (s *Server) setTreeAge(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in struct {
		Crop      string  `json:"plot_crop_id"`
		PlantedOn *string `json:"planted_on"`
		Stage     string  `json:"tree_stage"`
	}
	if !decode(w, r, &in) {
		return
	}
	s.done(w, r, s.Farms.SetTreeAge(r.Context(), f.ID, u.ID, r.PathValue("id"), in.Crop, in.PlantedOn, in.Stage))
}
