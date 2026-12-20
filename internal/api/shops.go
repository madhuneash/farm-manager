package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farmsync"
	"github.com/madhuneash/farm-manager/internal/places"
)

// shopWords turns a kind of animal into what a farmer would type into Maps to find its feed.
var shopWords = map[string]string{
	"chicken": "poultry feed shop", "duck": "poultry feed shop", "quail": "poultry feed shop",
	"cow": "cattle feed shop", "buffalo": "cattle feed shop", "goat": "goat and sheep feed shop", "sheep": "goat and sheep feed shop",
	"pig": "pig feed shop", "rabbit": "rabbit feed shop", "horse": "horse feed shop", "dog": "pet food shop",
	"fish_edible": "fish feed shop", "fish_ornamental": "aquarium fish food shop", "bees": "beekeeping supplies shop",
}

// shopsRadiusKm is how far from the farm the search looks.
const shopsRadiusKm = 30

// shopsKeep is how long one farm's results are reused, so opening the page again doesn't search again.
// Google's terms allow no lasting copy, so they live only in memory.
const shopsKeep = time.Hour

type shopCache struct {
	mu   sync.Mutex
	byID map[string]shopResult
}

type shopResult struct {
	at    time.Time
	shops []nearbyShop
}

// nearbyShop is a Maps result and which of the farm's animals it was found for.
type nearbyShop struct {
	places.Shop
	For []string `json:"for"`
}

// farmShops searches Google Maps for feed shops near the farm, for each kind of animal it keeps.
func (s *Server) farmShops(ctx context.Context, farmID string) ([]nearbyShop, error) {
	if s.Places == nil {
		return nil, errors.New("no Google Maps key: see docs/GOOGLE-MAPS.md")
	}
	s.shops.mu.Lock()
	if s.shops.byID == nil {
		s.shops.byID = map[string]shopResult{}
	}
	if r, ok := s.shops.byID[farmID]; ok && time.Since(r.at) < shopsKeep {
		s.shops.mu.Unlock()
		return r.shops, nil
	}
	s.shops.mu.Unlock()
	land, err := s.Farms.GetLand(ctx, farmID)
	if err != nil {
		return nil, err
	}
	if land.Latitude == nil || land.Longitude == nil {
		return nil, errors.New("set the farm's location first (Crops & land › Land settings): the search looks around it")
	}
	needs, err := s.Farms.FeedNeeds(ctx, farmID)
	if err != nil {
		return nil, err
	}
	queries, order := map[string][]string{}, []string{}
	for _, n := range needs {
		q := shopWords[n.SpeciesID]
		if q == "" {
			q = "animal feed shop"
		}
		if _, ok := queries[q]; !ok {
			order = append(order, q)
		}
		queries[q] = append(queries[q], n.SpeciesID)
	}
	if len(order) == 0 {
		order, queries["animal feed shop"] = []string{"animal feed shop"}, nil
	}
	if len(order) > 4 {
		order = order[:4] // a few searches per check keeps it inside Google's free allowance
	}
	found := map[string][]string{}
	lists := [][]places.Shop{}
	for _, q := range order {
		l, err := s.Places.Search(ctx, q, *land.Latitude, *land.Longitude, shopsRadiusKm)
		if err != nil {
			return nil, err
		}
		for _, sh := range l {
			found[sh.ID] = append(found[sh.ID], queries[q]...)
		}
		lists = append(lists, l)
	}
	out := []nearbyShop{}
	for _, sh := range places.Merge(lists...) {
		if sh.DistanceKm > 2*shopsRadiusKm {
			continue
		}
		out = append(out, nearbyShop{Shop: sh, For: uniq(found[sh.ID])})
	}
	s.shops.mu.Lock()
	s.shops.byID[farmID] = shopResult{at: time.Now(), shops: out}
	s.shops.mu.Unlock()
	return out, nil
}

func uniq(l []string) []string {
	seen, out := map[string]bool{}, []string{}
	for _, x := range l {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// feedShops lists feed shops near the farm from Google Maps. A phone asks its laptop, which holds the key.
func (s *Server) feedShops(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	if s.Places == nil && s.linkPaired(r.Context()) {
		body, _ := json.Marshal(map[string]string{"farm_id": f.ID})
		code, reply, err := s.LinkClient.Ask(r.Context(), "feed-shops", body)
		if errors.Is(err, farmsync.ErrNotPaired) {
			writeJSON(w, http.StatusOK, map[string]any{"available": false, "shops": []any{}})
			return
		}
		if err != nil {
			writeErr(w, http.StatusBadGateway, "the shop list comes from your laptop, which didn't answer: "+err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		w.Write(reply)
		return
	}
	code, out := s.shopsReply(r.Context(), f.ID)
	writeJSON(w, code, out)
}

func (s *Server) shopsReply(ctx context.Context, farmID string) (int, map[string]any) {
	if s.Places == nil {
		return http.StatusOK, map[string]any{"available": false, "shops": []any{}}
	}
	shops, err := s.farmShops(ctx, farmID)
	if err != nil {
		return http.StatusBadGateway, map[string]any{"error": err.Error()}
	}
	return http.StatusOK, map[string]any{"available": true, "shops": shops, "radius_km": shopsRadiusKm,
		"attribution": "Shops, ratings and reviews from Google Maps"}
}

// linkFeedShops answers a paired phone's request for the shop list.
func (s *Server) linkFeedShops(ctx context.Context, userID string, body []byte) (int, []byte) {
	var in struct {
		FarmID string `json:"farm_id"`
	}
	if err := json.Unmarshal(body, &in); err != nil || in.FarmID == "" {
		b, _ := json.Marshal(map[string]string{"error": "the request is malformed"})
		return http.StatusBadRequest, b
	}
	if _, err := s.Accounts.GetFarm(ctx, userID, in.FarmID); err != nil {
		b, _ := json.Marshal(map[string]string{"error": "this farm isn't on the laptop yet: sync first"})
		return http.StatusNotFound, b
	}
	code, out := s.shopsReply(ctx, in.FarmID)
	b, _ := json.Marshal(out)
	return code, b
}
