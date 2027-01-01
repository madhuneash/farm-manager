package api

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/pictures"
	"github.com/madhuneash/farm-manager/internal/recognise"
	"github.com/madhuneash/farm-manager/internal/shop"
)

// Selling on other online markets (internal/markets): the agent checks the product and its photos, and writes the words.

// openPictures remembers what the open picture library answered for a day: it allows only a few searches a minute.
type openPictures struct {
	mu   sync.Mutex
	seen map[string]openAnswer
}

type openAnswer struct {
	at   time.Time
	list []pictures.Open
}

func (o *openPictures) find(ctx context.Context, f *pictures.Finder, name string) ([]pictures.Open, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	o.mu.Lock()
	had, ok := o.seen[key]
	o.mu.Unlock()
	if ok && time.Since(had.at) < 24*time.Hour {
		return had.list, nil
	}
	list, err := f.Find(ctx, name)
	if err != nil {
		return nil, farm.Invalid("%s", err)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.seen == nil || len(o.seen) > 500 {
		o.seen = map[string]openAnswer{}
	}
	o.seen[key] = openAnswer{time.Now(), list}
	return list, nil
}

func (s *Server) marketRoutes(on func(pattern, role string, fn shopHandler), at string) {
	ok := map[string]bool{"ok": true}
	view := func(ctx context.Context, sh shop.Shop) (any, error) {
		v, err := s.Shop.Markets(ctx, sh)
		v.CanAsk = s.Agent != nil
		return struct {
			shop.MarketsView
			CanFind bool     `json:"can_find"`
			Cutters []string `json:"cutters"` // who can take a background away: "local" is this computer
		}{v, s.Pictures != nil, s.cutters(ctx, sh.FarmID)}, err
	}
	on("GET"+at+"/markets", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		return view(r.Context(), sh)
	})
	on("POST"+at+"/markets/check", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Name     string `json:"name"`
			Category string `json:"category"`
			Again    bool   `json:"again"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		if s.Agent == nil {
			return nil, farm.Invalid("the AI agent isn't set up on this computer")
		}
		key, start, err := s.Shop.StartMarketCheck(r.Context(), sh.FarmID, in.Name, in.Category, in.Again)
		if err != nil {
			return nil, err
		}
		if start {
			go s.runSellCheck(s.Shop, sh.FarmID, key, in.Name, in.Category)
		}
		return view(r.Context(), sh)
	})
	on("PUT"+at+"/markets/steps", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Market string `json:"market"`
			Step   string `json:"step"`
			Done   bool   `json:"done"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		return ok, s.Shop.TickStep(r.Context(), sh.FarmID, in.Market, in.Step, in.Done)
	})
	on("POST"+at+"/markets/prepare", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			ListingID string `json:"listing_id"`
			Market    string `json:"market"`
			Write     bool   `json:"write"` // have the agent write the words
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		req, err := s.Shop.Prepare(r.Context(), sh, u.ID, in.ListingID, in.Market)
		if err != nil {
			return nil, err
		}
		if in.Write {
			if s.Agent == nil {
				return nil, farm.Invalid("the AI agent isn't set up on this computer")
			}
			start, err := s.Shop.StartWords(r.Context(), sh.FarmID, in.ListingID, in.Market)
			if err != nil {
				return nil, err
			}
			if start {
				go s.withAgent(func(ctx context.Context) {
					words, err := s.Agent.Words(ctx, req)
					s.noteMarket("words", s.Shop.FinishWords(context.Background(), sh.FarmID, in.ListingID, in.Market, words, why(err)))
				}, func(problem string) {
					s.noteMarket("words", s.Shop.FinishWords(context.Background(), sh.FarmID, in.ListingID, in.Market, agent.Words{}, problem))
				})
			}
		}
		return view(r.Context(), sh)
	})
	on("PUT"+at+"/markets/posts", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in shop.PostChange
		if !decode(w, r, &in) {
			return nil, nil
		}
		if in.Status == "down" && in.Market == "amazon" {
			if err := s.endAmazon(r.Context(), sh, in.ListingID); err != nil {
				return nil, err
			}
		}
		if err := s.Shop.SavePost(r.Context(), sh, u.ID, in); err != nil {
			return nil, err
		}
		return view(r.Context(), sh)
	})
	s.postingRoutes(on, at, view)
	on("POST"+at+"/photos/{id}/check", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		if s.Agent == nil {
			return nil, farm.Invalid("the AI agent isn't set up on this computer")
		}
		req, start, err := s.Shop.StartPhotoCheck(r.Context(), sh.FarmID, r.PathValue("id"), true)
		if err != nil {
			return nil, err
		}
		if start {
			go s.runPhotoCheck(s.Shop, sh.FarmID, r.PathValue("id"), req)
		}
		return view(r.Context(), sh)
	})
	on("POST"+at+"/photos/{id}/edit", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			pictures.Edit
			Save bool   `json:"save"`
			Cut  string `json:"cut"` // "" = a plain background only, "local" or "cloud"
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		outline, err := s.outliner(r.Context(), sh.FarmID, r.PathValue("id"), in.Cut)
		if err != nil {
			return nil, err
		}
		raw, off, err := s.Shop.EditPhoto(r.Context(), sh.FarmID, u.ID, r.PathValue("id"), in.Edit, outline, in.Save)
		if err != nil {
			return nil, err
		}
		if in.Save {
			s.photoAdded()
		}
		return map[string]any{"photo": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(raw), "cut_off": off}, nil
	})
	s.pictureKeyRoutes(on, at)
	on("GET"+at+"/pictures", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		if s.Pictures == nil {
			return nil, farm.Invalid("looking for open pictures is off here")
		}
		name := []rune(r.URL.Query().Get("q"))
		return s.found.find(r.Context(), s.Pictures, string(name[:min(len(name), 80)]))
	})
	on("POST"+at+"/listings/{id}/open-photo", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Picture string `json:"picture"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		if s.Pictures == nil {
			return nil, farm.Invalid("looking for open pictures is off here")
		}
		o, raw, err := s.Pictures.Fetch(r.Context(), in.Picture)
		if err != nil {
			return nil, farm.Invalid("%s", err)
		}
		err = s.Shop.AddOpenPhoto(r.Context(), sh.FarmID, u.ID, r.PathValue("id"), o, raw)
		s.photoAdded()
		return ok, err
	})
}

// cutters lists who can cut a product out: "local" is this computer, anything else names the cloud service.
func (s *Server) cutters(ctx context.Context, farmID string) []string {
	out := []string{}
	if s.Cutter != nil {
		out = append(out, "local")
	}
	if p, err := s.Shop.PictureAI(ctx, farmID); err == nil && p.Provider != "" {
		if c, ok := agent.ProviderByID(p.Provider); ok {
			return append(out, c.Name)
		}
	}
	if a := s.artist(); a.CanCutOut() {
		out = append(out, a.Cloud())
	}
	return out
}

// cloudCut asks the cloud with the key saved in the app, or else with the one this computer was started with.
func (s *Server) cloudCut(ctx context.Context, farmID string, ask []byte) ([]byte, error) {
	if p, err := s.Shop.PictureAI(ctx, farmID); err != nil || p.Provider == "" {
		return s.artist().CutOut(ctx, ask)
	}
	provider, key, err := s.Shop.UsePictureAI(ctx, farmID)
	if err != nil {
		return nil, err
	}
	a, err := agent.NewCloud(agent.CloudConfig{Provider: provider, Key: key, BaseURL: s.cloudBase, Timeout: 3 * time.Minute})
	if err != nil {
		return nil, err
	}
	got, err := a.CutOut(ctx, ask)
	if err != nil {
		return nil, errors.New(pictureProblem(err))
	}
	return got, nil
}

// pictureProblem leaves out where the farm's other AI key is set: this one has a place of its own.
func pictureProblem(err error) string {
	return strings.TrimSuffix(err.Error(), ": check it in Settings → AI")
}

// pictureKeyRoutes let the farmer save their own cloud key for cutting products out, from the phone or the page. It is
// tried first, which costs nothing, and is never sent back.
func (s *Server) pictureKeyRoutes(on func(pattern, role string, fn shopHandler), at string) {
	show := func(ctx context.Context, farmID string) (any, error) {
		p, err := s.Shop.PictureAI(ctx, farmID)
		return struct {
			shop.PictureAI
			Cutters []string `json:"cutters"`
		}{p, s.cutters(ctx, farmID)}, err
	}
	on("GET"+at+"/picture-key", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		return show(r.Context(), sh.FarmID)
	})
	on("PUT"+at+"/picture-key", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Provider string `json:"provider"`
			Key      string `json:"key"` // empty: only the limit changes
			Limit    int    `json:"limit"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		if s.Pictures == nil {
			return nil, farm.Invalid("keys can't be saved here")
		}
		if in.Key = strings.TrimSpace(in.Key); in.Key != "" {
			if len(in.Key) < 16 || len(in.Key) > 300 || strings.ContainsAny(in.Key, " \t\r\n") {
				return nil, farm.Invalid("that doesn't look like an API key")
			}
			a, err := agent.NewCloud(agent.CloudConfig{Provider: in.Provider, Key: in.Key})
			if err != nil || !a.CanCutOut() {
				return nil, farm.Invalid("choose OpenAI or Gemini: this service can't edit pictures")
			}
			if _, err := agent.CloudModels(r.Context(), in.Provider, in.Key, s.cloudBase); err != nil {
				return nil, farm.Invalid("the key didn't work: %s", pictureProblem(err))
			}
		}
		if err := s.Shop.SavePictureAI(r.Context(), sh.FarmID, u.ID, in.Provider, in.Key, in.Limit); err != nil {
			return nil, err
		}
		return show(r.Context(), sh.FarmID)
	})
	on("DELETE"+at+"/picture-key", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		if err := s.Shop.RemovePictureAI(r.Context(), sh.FarmID, u.ID); err != nil {
			return nil, err
		}
		return show(r.Context(), sh.FarmID)
	})
}

// artist is the cloud AI that edits pictures: the one set up only for that, or else the farm's own agent.
func (s *Server) artist() *agent.Client {
	if s.Artist.CanCutOut() {
		return s.Artist
	}
	return s.Agent
}

// outliner returns how to find the product in a photo. The last outline is kept, so that trying other ticks and
// pressing Save don't pay for, or wait for, the same one again.
func (s *Server) outliner(ctx context.Context, farmID, photo, how string) (func([]byte) ([]byte, error), error) {
	if how == "" {
		return nil, nil
	}
	local := how == "local"
	ways := s.cutters(ctx, farmID)
	by := ways[max(0, len(ways)-1):] // the cloud's name, when there is one, comes last
	if local && s.Cutter == nil || !local && (how != "cloud" || len(by) == 0 || by[0] == "local") {
		return nil, farm.Invalid("cutting the product out isn't set up this way")
	}
	return func(raw []byte) ([]byte, error) {
		s.cutting.Lock() // one at a time: each needs a lot of memory
		defer s.cutting.Unlock()
		key := how + strings.Join(by, "") + photo
		if s.lastCut.key == key {
			return s.lastCut.outline, nil
		}
		var line []byte
		var err error
		if local {
			line, err = s.Cutter.Outline(ctx, raw)
			if err != nil {
				s.Log.Warn("cut a product out", "err", err)
				if errors.Is(err, recognise.ErrMemory) {
					return nil, errors.New("the laptop is short of memory just now; close some programs and try again")
				}
				return nil, errors.New("this computer couldn't cut the product out just now; try again")
			}
		} else {
			var ask, got []byte
			if ask, err = pictures.Ask(raw); err == nil {
				if got, err = s.cloudCut(ctx, farmID, ask); err == nil {
					line, err = pictures.Outline(raw, got)
				}
			}
			if err != nil {
				return nil, err
			}
		}
		s.lastCut.key, s.lastCut.outline = key, line
		return line, nil
	}, nil
}

func why(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (s *Server) noteMarket(what string, err error) {
	if err != nil {
		s.Log.Error("online markets: save "+what, "err", err)
	}
}

// withAgent runs a job when the agent is free, or says that it never was.
func (s *Server) withAgent(job func(ctx context.Context), busy func(problem string)) {
	ctx, cancel := context.WithTimeout(context.Background(), min(2*s.Agent.Timeout(), 50*time.Minute))
	defer cancel()
	select {
	case s.adviceSlots <- struct{}{}:
		defer func() { <-s.adviceSlots }()
	case <-ctx.Done():
		busy("the agent was busy for too long; try again")
		return
	}
	job(ctx)
}

func (s *Server) runSellCheck(on *shop.Service, farmID, key, name, category string) {
	finish := func(found agent.MarketCheck, problem string) {
		s.noteMarket("check", on.FinishMarketCheck(context.Background(), farmID, key, found, problem))
	}
	s.withAgent(func(ctx context.Context) {
		country, _, _, err := s.Farms.FarmPlace(ctx, farmID)
		var found agent.MarketCheck
		if err == nil {
			found, err = s.Agent.MarketCheck(ctx, agent.MarketCheckRequest{Name: name, Category: category, Country: country, Today: s.Farms.Today(farmID)})
		}
		if err != nil {
			s.Log.Warn("where a product can be sold", "farm", farmID, "err", err)
		}
		finish(found, why(err))
	}, func(problem string) { finish(agent.MarketCheck{}, problem) })
}

func (s *Server) runPhotoCheck(on *shop.Service, farmID, photo string, req agent.PhotoCheckRequest) {
	finish := func(found agent.PhotoCheck, problem string) {
		s.noteMarket("photo", on.FinishPhotoCheck(context.Background(), photo, req.Title, found, problem))
	}
	if s.Agent.Cloud() == "" {
		// A local model looks first, in under a minute or two. How similar products are shown online is added later and never holds the answer up.
		quick, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		req.Country, _, _, _ = s.Farms.FarmPlace(quick, farmID)
		found, ok, err := s.Talker.PhotoCheck(quick, req)
		cancel()
		if err != nil {
			s.Log.Warn("product photo: first look", "farm", farmID, "err", err)
		}
		if ok {
			finish(found, "")
			s.withAgent(func(ctx context.Context) {
				said, from, err := s.Agent.PhotoCompare(ctx, req, found.Shows)
				if err != nil {
					s.Log.Warn("product photo: compared with others", "farm", farmID, "err", err)
				} else if said != "" {
					found.Compared, found.Sources = said, from
					finish(found, "")
				}
			}, func(string) {})
			return
		}
	}
	s.withAgent(func(ctx context.Context) {
		var found agent.PhotoCheck
		var err error
		if req.Country, _, _, err = s.Farms.FarmPlace(ctx, farmID); err == nil {
			found, err = s.Agent.PhotoCheck(ctx, req)
		}
		if err != nil {
			s.Log.Warn("product photo check", "farm", farmID, "err", err)
		}
		finish(found, why(err))
	}, func(problem string) { finish(agent.PhotoCheck{}, problem) })
}

// KeepProductsChecked has the agent check every product put in a shop, and every photo of it, one after the other.
func (s *Server) KeepProductsChecked(ctx context.Context) {
	if s.Agent == nil || s.Shop == nil {
		return
	}
	if s.adviceSlots == nil {
		s.Log.Error("online markets: started before Handler, so nothing is checked")
		return
	}
	if err := s.Shop.RestartMarketChecks(ctx); err != nil {
		s.Log.Warn("online markets: checks cut off by a restart", "err", err)
	}
	// Photos have their own turn: someone is waiting for them, and a product's rules can take minutes.
	go s.keepChecking(ctx, true)
	s.keepChecking(ctx, false)
}

func (s *Server) keepChecking(ctx context.Context, photos bool) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	wake := s.newPhoto
	if !photos {
		wake = nil
	}
	for {
		s.checkNew(ctx, photos)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-wake:
		}
	}
}

// photoAdded has a new photo looked at now instead of within the minute.
func (s *Server) photoAdded() {
	select {
	case s.newPhoto <- struct{}{}:
	default:
	}
}

func (s *Server) checkNew(ctx context.Context, photos bool) {
	list, err := s.Shop.NewForMarkets(ctx)
	if err != nil {
		s.Log.Warn("online markets: list", "err", err)
		return
	}
	for _, n := range list {
		if ctx.Err() != nil {
			return
		}
		if (n.PhotoID != "") != photos {
			continue
		}
		if photos {
			if req, start, err := s.Shop.StartPhotoCheck(ctx, n.FarmID, n.PhotoID, true); err != nil {
				s.Log.Warn("online markets: photo", "err", err)
			} else if start {
				s.runPhotoCheck(s.Shop, n.FarmID, n.PhotoID, req)
			}
		} else if key, start, err := s.Shop.StartMarketCheck(ctx, n.FarmID, n.Title, n.Category, true); err != nil {
			s.Log.Warn("online markets: product", "err", err)
		} else if start {
			s.runSellCheck(s.Shop, n.FarmID, key, n.Title, n.Category)
		}
	}
}
