package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// cropRequest is what the farm app sends to /v1/crop: a plant to find the growing details of.
type cropRequest struct {
	Name       string `json:"name"`
	Scientific string `json:"scientific"`
	Country    string `json:"country"`
	Today      string `json:"today"`
}

// cropResult mirrors the app's CropResult; the crop uses the app's catalog shape, which the app checks and cleans.
type cropResult struct {
	Found bool           `json:"found"`
	Crop  map[string]any `json:"crop"`
	Model string         `json:"model,omitempty"`
}

// cropPrompt matches the one Farm Manager gives a local model (internal/agent/crop.go).
const cropPrompt = `You look up how a plant is grown as a farm crop, for a small farmer. Use web search.

You get a plant's name (it may be a local name, for example Tamil or Hindi in English letters), perhaps its scientific name, and the farm's country. It can be any crop: vegetables, fruit, spices, flowers, medicinal plants, fodder or timber trees. Find the exact species and how it is grown in that country, from agricultural universities, government departments and research institutes where possible. Never guess: leave out (0, "" or []) what you can't find.

Answer with ONLY one JSON object, no other text:
{"found": true, "crop": {"name": "common English name", "aliases": ["local names"], "scientific": "", "family": "botanical family, e.g. Fabaceae", "icon": "one emoji",
 "category": "cereal|pulse|vegetable|fruit|oilseed|cash|spice|fodder|timber|plantation|flower|tuber|medicinal|other",
 "kind": "annual|perennial|timber", "first_harvest_days": 0, "harvest_every_days": 0, "rotation_years": [8, 12],
 "spacing": "row × plant", "temp_c": [15, 35], "water": "low|medium|high|flooded", "sun": "full|part|shade", "height_m": 1.5, "legume": false,
 "holds_back_others": false, "soil": "", "about": "one or two plain sentences", "tips": ["practical growing tip"], "sources": ["https://..."]}}
first_harvest_days counts from planting. harvest_every_days is for perennials after the first harvest. rotation_years is only for timber: the youngest and oldest age it is felled. holds_back_others is true only for plants known to stunt their neighbours.
If it isn't a plant that people grow, return {"found": false}.`

// crop looks up how a plant is grown.
func (a *agent) crop(ctx context.Context, req cropRequest) (*cropResult, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errors.New("send the crop's name")
	}
	info := "Look up this crop: " + name + "."
	if req.Scientific != "" {
		info += " Scientific name: " + req.Scientific + "."
	}
	info += fmt.Sprintf(" Country: %s. Today: %s.", req.Country, req.Today)
	search := &anthropic.BetaWebSearchTool20260318Param{MaxUses: anthropic.Int(4)}
	if len(req.Country) == 2 {
		search.UserLocation = anthropic.BetaUserLocationParam{Country: anthropic.String(req.Country)}
	}
	text, seen, served, err := a.research(ctx, anthropic.BetaMessageNewParams{
		Model:     model,
		MaxTokens: 16000,
		System:    []anthropic.BetaTextBlockParam{{Text: cropPrompt}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(info))},
		Tools:     []anthropic.BetaToolUnionParam{{OfWebSearchTool20260318: search}},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	})
	if err != nil {
		return nil, err
	}
	res, err := parseCrop(text, seen)
	if err != nil {
		return nil, err
	}
	res.Model = served
	return res, nil
}

// parseCrop reads the model's answer, keeping only links its searches really returned.
func parseCrop(text string, seen map[string]string) (*cropResult, error) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, errors.New("the model didn't return an answer in the expected format")
	}
	var res cropResult
	if err := json.Unmarshal([]byte(text[start:end+1]), &res); err != nil {
		return nil, fmt.Errorf("the model's answer wasn't valid JSON: %w", err)
	}
	if !res.Found || res.Crop == nil {
		return &cropResult{Crop: map[string]any{}}, nil
	}
	var cited []source
	if list, ok := res.Crop["sources"].([]any); ok {
		for _, u := range list {
			if s, ok := u.(string); ok {
				cited = append(cited, source{URL: s})
			}
		}
	}
	links := []string{}
	for _, s := range keepSources(cited, seen) {
		links = append(links, s.URL)
	}
	res.Crop["sources"] = links
	return &res, nil
}
