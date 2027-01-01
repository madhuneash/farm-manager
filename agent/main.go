// Command farm-agent is the reference local advice agent for Farm Manager.
//
// It listens for POST /v1/advice from the Farm Manager server, asks Claude to research crop care for the
// farm's area with web search, and answers in the JSON shape the app shows (see ../docs/AGENT.md).
//
// Credentials: sign in once with `ant auth login`, or set ANTHROPIC_API_KEY.
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

const model = "claude-opus-5-5"

// result is the answer shape Farm Manager expects.
type result struct {
	Summary         string `json:"summary"`
	LocalConditions string `json:"local_conditions,omitempty"`
	Watering        *struct {
		Advice       string  `json:"advice"`
		IntervalDays float64 `json:"interval_days,omitempty"`
		LitresPerM2  float64 `json:"litres_per_m2,omitempty"`
	} `json:"watering,omitempty"`
	Fertilizer []struct {
		When   string `json:"when"`
		What   string `json:"what"`
		Amount string `json:"amount,omitempty"`
		Type   string `json:"type,omitempty"`
		How    string `json:"how,omitempty"`
	} `json:"fertilizer,omitempty"`
	FarmMade []struct {
		Name string `json:"name"`
		From string `json:"from,omitempty"`
		How  string `json:"how,omitempty"`
		Use  string `json:"use,omitempty"`
	} `json:"farm_made,omitempty"`
	Care     []string `json:"care,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
	Sources  []source `json:"sources,omitempty"`
	Model    string   `json:"model,omitempty"`
}

type source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// request holds the fields of Farm Manager's request this agent reads directly; the rest is passed through.
type request struct {
	Question string `json:"question"`
	Farm     struct {
		Country string `json:"country"`
		Region  string `json:"region"`
	} `json:"farm"`
}

const systemPrompt = `You are a careful agricultural extension adviser helping a small farmer. You receive one plot's details as JSON: the crop, its stage, area, the farm's country/region and approximate location, soil, irrigation, the local 7-day weather, the farmer's chosen fertilizer approach (organic, inorganic or mixed), the animals on the farm, and the app's built-in textbook plan.

Use web search to find guidance that fits THIS area and season: local agriculture university or government extension recommendations, crop calendars, common pests and diseases for the crop in the region right now, and fertilizer doses used locally. Prefer official and academic sources. Compare with the built-in plan and correct it where local sources differ.

Rules:
- Follow the farmer's approach: organic means no synthetic fertilizers or pesticides; inorganic may use them; mixed combines both.
- Give amounts for the plot's actual area, in kg or litres, and say when (days after sowing or a date).
- Suggest fertilizers the farmer can make from the animals they have (compost, vermicompost, jeevamrutha, panchagavya, fish amino acid, manure tea and similar), with simple steps, only for animals they actually have.
- Include safety: protective gear for chemicals, waiting periods before harvest, never fresh manure on crops eaten raw close to harvest.
- If a specific question is asked, answer it first in the summary.
- Be honest about uncertainty. Do not invent sources.

Reply with ONLY one JSON object, no other text, in this shape:
{"summary": string, "local_conditions": string, "watering": {"advice": string, "interval_days": number, "litres_per_m2": number},
 "fertilizer": [{"when": string, "what": string, "amount": string, "type": "organic"|"inorganic", "how": string}],
 "farm_made": [{"name": string, "from": string, "how": string, "use": string}],
 "care": [string], "warnings": [string], "sources": [{"title": string, "url": string}]}
Use plain words a farmer understands. Keep it practical and short.`

func main() {
	addr := flag.String("addr", envOr("FARM_AGENT_ADDR", "127.0.0.1:8090"), "address to listen on")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	token := os.Getenv("FARM_AGENT_TOKEN")
	if host, _, err := net.SplitHostPort(*addr); err == nil && token == "" && host != "127.0.0.1" && host != "localhost" && host != "::1" {
		log.Error("set FARM_AGENT_TOKEN when listening beyond this computer")
		os.Exit(1)
	}

	client := anthropic.NewClient() // ANTHROPIC_API_KEY, or the profile from `ant auth login`
	a := &agent{client: client, log: log}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/advice", func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong or missing agent token"})
			return
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "couldn't read the request"})
			return
		}
		var req request
		if err := json.Unmarshal(raw, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request is not valid JSON"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
		defer cancel()
		res, err := a.advise(ctx, req, raw)
		if err != nil {
			log.Warn("advice failed", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /v1/plant", func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong or missing agent token"})
			return
		}
		var req plantRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request is not valid JSON or is too large"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
		defer cancel()
		res, err := a.plant(ctx, req)
		if err != nil {
			log.Warn("plant identification failed", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /v1/crop", func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong or missing agent token"})
			return
		}
		var req cropRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request is not valid JSON"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
		defer cancel()
		res, err := a.crop(ctx, req)
		if err != nil {
			log.Warn("crop look-up failed", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /v1/produce", func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong or missing agent token"})
			return
		}
		var req cropRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request is not valid JSON"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
		defer cancel()
		res, err := a.produce(ctx, req)
		if err != nil {
			log.Warn("produce look-up failed", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /v1/markets", func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong or missing agent token"})
			return
		}
		var req marketCheckRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request is not valid JSON"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
		defer cancel()
		res, err := a.marketCheck(ctx, req)
		if err != nil {
			log.Warn("marketCheck failed", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /v1/market-words", func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong or missing agent token"})
			return
		}
		var req json.RawMessage
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request is not valid JSON"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
		defer cancel()
		res, err := a.marketWords(ctx, req)
		if err != nil {
			log.Warn("marketWords failed", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /v1/product-photo", func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong or missing agent token"})
			return
		}
		var req photoCheckRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 6<<20)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request is not valid JSON"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Minute)
		defer cancel()
		res, err := a.photoCheck(ctx, req)
		if err != nil {
			log.Warn("photoCheck failed", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /v1/help", func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong or missing agent token"})
			return
		}
		var req helpRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 6<<20)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request is not valid JSON"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Minute)
		defer cancel()
		res, err := a.help(ctx, req)
		if err != nil {
			log.Warn("a question failed", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /v1/disease-watch", func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong or missing agent token"})
			return
		}
		var req watchRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request is not valid JSON"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		res, err := a.diseaseWatch(ctx, req)
		if err != nil {
			log.Warn("disease watch failed", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /v1/benefits", func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong or missing agent token"})
			return
		}
		var req watchRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request is not valid JSON"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		res, err := a.benefits(ctx, req)
		if err != nil {
			log.Warn("benefits check failed", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /v1/feed-prices", func(w http.ResponseWriter, r *http.Request) {
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "wrong or missing agent token"})
			return
		}
		var req feedRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the request is not valid JSON"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Minute)
		defer cancel()
		res, err := a.feedPrices(ctx, req)
		if err != nil {
			log.Warn("feed price check failed", "err", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok", "model": model})
	})

	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second, WriteTimeout: 6 * time.Minute}
	log.Info("farm agent listening", "addr", *addr, "model", model, "refusal_fallbacks", "default")
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

type agent struct {
	client anthropic.Client
	log    *slog.Logger
}

// advise runs one research request: web search, resumed across pause_turn, then the JSON answer is parsed.
func (a *agent) advise(ctx context.Context, req request, raw []byte) (*result, error) {
	prompt := "Plot details from the farm app:\n" + string(raw)
	if q := strings.TrimSpace(req.Question); q != "" {
		prompt += "\n\nThe farmer asks: " + q
	}
	search := &anthropic.BetaWebSearchTool20260318Param{MaxUses: anthropic.Int(8)}
	if len(req.Farm.Country) == 2 {
		search.UserLocation = anthropic.BetaUserLocationParam{Country: anthropic.String(req.Farm.Country)}
		if req.Farm.Region != "" {
			search.UserLocation.Region = anthropic.String(req.Farm.Region)
		}
	}
	params := anthropic.BetaMessageNewParams{
		Model:     model,
		MaxTokens: 16000,
		System:    []anthropic.BetaTextBlockParam{{Text: systemPrompt}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(prompt))},
		Tools:     []anthropic.BetaToolUnionParam{{OfWebSearchTool20260318: search}},
		// If a safety classifier declines, the API re-serves the request on a suitable model.
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	}

	text, seen, served, err := a.research(ctx, params)
	if err != nil {
		return nil, err
	}
	res, err := parseResult(text)
	if err != nil {
		return nil, err
	}
	res.Sources = keepSources(res.Sources, seen)
	res.Model = served
	return res, nil
}

// parseResult finds the JSON object in the model's text.
func parseResult(text string) (*result, error) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, errors.New("the model didn't return advice in the expected format")
	}
	var res result
	if err := json.Unmarshal([]byte(text[start:end+1]), &res); err != nil {
		return nil, fmt.Errorf("the model's answer wasn't valid JSON: %w", err)
	}
	if strings.TrimSpace(res.Summary) == "" {
		return nil, errors.New("the model's answer had no summary")
	}
	return &res, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
