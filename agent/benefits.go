package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// benefitItem is one free camp, scheme, subsidy or similar help near the farm (see /v1/benefits).
type benefitItem struct {
	Title      string   `json:"title"`
	Kind       string   `json:"kind"`
	Species    []string `json:"species"`
	Crops      []string `json:"crops"`
	Place      string   `json:"place"`
	Scope      string   `json:"scope"`
	StartsOn   string   `json:"starts_on"`
	EndsOn     string   `json:"ends_on"`
	Deadline   string   `json:"deadline"`
	ReportedOn string   `json:"reported_on"`
	Summary    string   `json:"summary"`
	HowTo      string   `json:"how_to"`
	Sources    []source `json:"sources"`
}

type benefitsResult struct {
	Summary string        `json:"summary"`
	Items   []benefitItem `json:"items"`
	Model   string        `json:"model,omitempty"`
}

// benefitsPrompt matches the one Farm Manager gives a local model (internal/agent/chat.go).
const benefitsPrompt = `You find free help that one farm could use: free vaccination or animal health camps, and government schemes, subsidies, insurance, loans, training, and free seed, fodder or fish seed.

You get the farm's country, state and district, today's date, the animals it keeps (with ids and head counts) and the crops it grows.

Search for:
- free vaccination drives and animal health, deworming, fertility or artificial insemination camps in the farm's district, running now or announced for the coming weeks (in India: the state animal husbandry department, the district collector's press releases, NADCP and LHDCP campaigns);
- government schemes that fit THESE animals and crops and are open now: subsidies for sheds, equipment, feed or fodder, livestock or crop insurance, credit (for example Kisan Credit Card for animal husbandry and fisheries), training, and free or subsidised inputs. Check the scheme is still open and say how to apply.
Search in English and, where useful, the local language. Prefer official pages (government departments, district websites, national portals) and established news outlets quoting officials. Ignore ads, agents charging fees, rumours and undated pages. Never invent a scheme or camp: if you find nothing current and credible, return an empty list.

"known_help" lists schemes and camps this farm already has. If one is still open, give it again with exactly the same title and place; never reword it as something new. reported_on is the day the page or notice was published, not today.

Answer with ONLY one JSON object, no other text:
{"summary": "one or two sentences on what you checked and found",
 "items": [{"title": "short name, e.g. Free FMD vaccination camp", "kind": "vaccination_camp|health_camp|scheme|subsidy|insurance|loan|training|input_supply|other",
  "species": ["ids from the farm's list"], "crops": ["crop names from the farm's list"], "place": "", "scope": "village|district|state|country",
  "starts_on": "YYYY-MM-DD or empty", "ends_on": "YYYY-MM-DD or empty", "deadline": "last day to apply, YYYY-MM-DD or empty", "reported_on": "YYYY-MM-DD",
  "summary": "what is offered and to whom", "how_to": "where to go or apply, what to bring, whom to contact",
  "sources": [{"title": "", "url": ""}]}]}`

func (a *agent) benefits(ctx context.Context, req watchRequest) (*benefitsResult, error) {
	if strings.TrimSpace(req.Country) == "" || (len(req.Species) == 0 && len(req.Crops) == 0) {
		return nil, errors.New("send the farm's country and the animals or crops it has")
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	search := &anthropic.BetaWebSearchTool20260318Param{MaxUses: anthropic.Int(8)}
	if len(req.Country) == 2 {
		loc := anthropic.BetaUserLocationParam{Country: anthropic.String(req.Country)}
		if req.State != "" {
			loc.Region = anthropic.String(req.State)
		}
		if req.District != "" {
			loc.City = anthropic.String(req.District)
		}
		search.UserLocation = loc
	}
	params := anthropic.BetaMessageNewParams{
		Model:     model,
		MaxTokens: 16000,
		System:    []anthropic.BetaTextBlockParam{{Text: benefitsPrompt}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock("The farm:\n" + string(body)))},
		Tools:     []anthropic.BetaToolUnionParam{{OfWebSearchTool20260318: search}},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	}
	text, seen, served, err := a.research(ctx, params)
	if err != nil {
		return nil, err
	}
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, errors.New("the model didn't return an answer in the expected format")
	}
	var res benefitsResult
	if err := json.Unmarshal([]byte(text[start:end+1]), &res); err != nil {
		return nil, fmt.Errorf("the model's answer wasn't valid JSON: %w", err)
	}
	// Keep only sources the searches really returned, and drop items left with none.
	kept := []benefitItem{}
	for _, it := range res.Items {
		it.Sources = citedSources(it.Sources, seen)
		if len(it.Sources) > 0 {
			kept = append(kept, it)
		}
	}
	res.Items = kept
	res.Model = served
	return &res, nil
}
