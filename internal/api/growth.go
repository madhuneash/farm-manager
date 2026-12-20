package api

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/catalog"
)

// growth lists where each animal, flock and fish batch is in its growth, with the feed for now and next.
func (s *Server) growth(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	list, err := s.Farms.FarmGrowth(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"growth": list, "note": catalog.GrowthNote(), "switch_days": 7})
}

// diyFeedItem is a home-grown feed with how to give it to each kind of animal on the farm.
type diyFeedItem struct {
	catalog.DIYFeed
	ForFarm      []diyUse `json:"for_farm"`
	SavesKgMonth float64  `json:"saves_kg_month,omitempty"` // bought feed it could replace in a month, roughly
}

type diyUse struct {
	Species string `json:"species"`
	Name    string `json:"name"`
	Icon    string `json:"icon"`
	How     string `json:"how"`
}

// diyFeeds suggests feeds the farm can grow itself for the animals it keeps. With no animals yet it lists
// them all, so a backyard keeper can plan; feeds that need farm land say so.
func (s *Server) diyFeeds(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	counts, err := s.Farms.HeadCounts(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	needs, err := s.Farms.FeedNeeds(r.Context(), f.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	kg := map[string]float64{}
	for _, n := range needs {
		kg[n.SpeciesID] = n.KgPerDay
	}
	species := []string{}
	for sp, c := range counts {
		if c.Total > 0 {
			species = append(species, sp)
		}
	}
	sort.Strings(species)
	all := len(species) == 0
	feeds := catalog.DIYFeeds(species)
	if all {
		feeds = catalog.DIYFeeds([]string{"chicken", "duck", "quail", "cow", "buffalo", "goat", "sheep", "pig", "rabbit", "nile_tilapia"})
	}
	land, _ := s.Farms.GetLand(r.Context(), f.ID)
	out := []diyFeedItem{}
	for _, d := range feeds {
		item := diyFeedItem{DIYFeed: d, ForFarm: []diyUse{}}
		for _, sp := range species {
			how := d.FeedingFor(sp)
			if how == "" {
				continue
			}
			name, icon := sp, ""
			if cs, ok := catalog.Get(sp); ok {
				name, icon = cs.Name, cs.Icon
			}
			item.ForFarm = append(item.ForFarm, diyUse{Species: sp, Name: name, Icon: icon, How: how})
			item.SavesKgMonth += d.ReplaceShare * kg[sp] * 30
		}
		item.SavesKgMonth = float64(int(item.SavesKgMonth*10+0.5)) / 10
		out = append(out, item)
	}
	// Backyard feeds first: they need no land.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Space == "backyard" && out[j].Space != "backyard" })
	writeJSON(w, 200, map[string]any{"feeds": out, "note": catalog.DIYNote(), "all": all, "has_land": land.TotalAreaM2 > 0})
}

// KeepGrowth moves flocks and fish batches on to the stage their age has reached, once an hour. A phone paired
// with a laptop leaves it to the laptop, so the same move isn't recorded twice.
func (s *Server) KeepGrowth(ctx context.Context) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		s.advanceGrowth(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Server) advanceGrowth(ctx context.Context) {
	if s.LinkClient != nil {
		if l, err := s.LinkClient.Status(ctx); err == nil && l.URL != "" {
			return
		}
	}
	ids, err := s.Farms.FarmsWithGrowing(ctx)
	if err != nil {
		s.Log.Warn("growth: list farms", "err", err)
		return
	}
	for _, id := range ids {
		moved, err := s.Farms.AdvanceStages(ctx, id)
		if err != nil {
			s.Log.Warn("growth: move stages", "farm", id, "err", err)
		}
		if len(moved) > 0 {
			s.Log.Info("moved on by age", "farm", id, "batches", moved)
		}
	}
}
