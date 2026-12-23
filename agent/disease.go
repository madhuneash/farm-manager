package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// watchRequest is what the farm app sends to /v1/disease-watch: where the farm is and what it keeps.
// No names, emails or exact location are included.
type watchRequest struct {
	Today    string `json:"today"`
	Country  string `json:"country"`
	State    string `json:"state"`
	District string `json:"district"`
	Species  []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Head int    `json:"head"`
	} `json:"species"`
	Crops    []string `json:"crops"`
	Vaccines []struct {
		ID      string `json:"id"`
		Disease string `json:"disease"`
	} `json:"vaccines"`
	KnownHelp []string `json:"known_help"` // schemes and camps already reported
	Known     []string `json:"known"`      // outbreaks already reported to this farm, to update rather than repeat
}

type watchAlert struct {
	Disease    string   `json:"disease"`
	Species    []string `json:"species"`
	Level      string   `json:"level"`
	Place      string   `json:"place"`
	Scope      string   `json:"scope"`
	ReportedOn string   `json:"reported_on"`
	Summary    string   `json:"summary"`
	Advice     string   `json:"advice"`
	VaccineIDs []string `json:"vaccine_ids"`
	Sources    []source `json:"sources"`
}

type watchResult struct {
	Summary string       `json:"summary"`
	Alerts  []watchAlert `json:"alerts"`
	Checked []source     `json:"checked"`
	Model   string       `json:"model,omitempty"`
}

const watchPrompt = `You watch for animal disease outbreaks near one farm and warn the farmer early.

You get the farm's country, state and district, today's date, the animals it keeps (with ids), and the vaccines in its schedule (with ids and the disease each prevents).

Use web search to find animal disease outbreaks reported in the last 60 days that could reach this farm: first in its district, then neighbouring districts and the state, then the country for fast-spreading diseases (foot-and-mouth disease, lumpy skin disease, PPR, African swine fever, classical swine fever, bird flu (avian influenza), Ranikhet/Newcastle disease, anthrax, haemorrhagic septicaemia, duck plague, rabies). Only include diseases that affect the animals this farm keeps.

Prefer official and reliable sources, in this order: the national veterinary or animal husbandry department and its press releases, state animal husbandry departments and district administrations, WOAH (World Organisation for Animal Health) WAHIS reports, national disease forecasting bulletins (in India, ICAR-NIVEDI's NADRES district forewarnings), and established news outlets quoting officials. Ignore rumours, social media posts and undated pages. Never invent an outbreak: if you find nothing recent and credible, return an empty alerts list.

For each outbreak give: the disease; the ids of the farm's species it affects; level "alert" (in the farm's district or next to it), "warn" (elsewhere in the state, or a forecast of high risk for the district) or "info" (elsewhere in the country); the place and scope (district, neighbouring, state or country); the date it was reported (YYYY-MM-DD); a short factual summary (cases, deaths, official action such as ring vaccination or movement bans); practical advice for this farm (vaccinate, keep animals in, stop buying animals, disinfect, who to call); the ids of the farm's vaccines that protect against it; and the sources you used.

"known" lists outbreaks this farm already has. If one is still current, give it again with exactly the same disease and place; never reword it as something new.

Answer with ONLY one JSON object, no other text:
{"summary": "one or two sentences on what you checked and found",
 "alerts": [{"disease": "", "species": ["ids"], "level": "alert|warn|info", "place": "", "scope": "district|neighbouring|state|country", "reported_on": "YYYY-MM-DD", "summary": "", "advice": "", "vaccine_ids": ["ids"], "sources": [{"title": "", "url": ""}]}],
 "checked": [{"title": "", "url": ""}]}`

// diseaseWatch searches official sources for outbreaks near the farm.
func (a *agent) diseaseWatch(ctx context.Context, req watchRequest) (*watchResult, error) {
	if strings.TrimSpace(req.Country) == "" || len(req.Species) == 0 {
		return nil, errors.New("send the farm's country and the animals it keeps")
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
		System:    []anthropic.BetaTextBlockParam{{Text: watchPrompt}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock("The farm:\n" + string(body)))},
		Tools:     []anthropic.BetaToolUnionParam{{OfWebSearchTool20260318: search}},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	}
	text, seen, served, err := a.research(ctx, params)
	if err != nil {
		return nil, err
	}
	res, err := parseWatch(text)
	if err != nil {
		return nil, err
	}
	// Keep only sources the searches really returned, and drop alerts left with none.
	kept := res.Alerts[:0]
	for _, al := range res.Alerts {
		al.Sources = citedSources(al.Sources, seen)
		if len(al.Sources) > 0 {
			kept = append(kept, al)
		}
	}
	res.Alerts = kept
	res.Checked = keepSources(res.Checked, seen)
	res.Model = served
	return res, nil
}

func parseWatch(text string) (*watchResult, error) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, errors.New("the model didn't return an answer in the expected format")
	}
	var res watchResult
	if err := json.Unmarshal([]byte(text[start:end+1]), &res); err != nil {
		return nil, fmt.Errorf("the model's answer wasn't valid JSON: %w", err)
	}
	if res.Alerts == nil {
		res.Alerts = []watchAlert{}
	}
	return &res, nil
}

// citedSources keeps only the cited links that the searches really returned. Unlike keepSources it never
// falls back to other search results: an outbreak alert must rest on the pages it names.
func citedSources(cited []source, seen map[string]string) []source {
	var kept []source
	for _, s := range cited {
		if title, ok := seen[s.URL]; ok {
			if s.Title == "" {
				s.Title = title
			}
			kept = append(kept, s)
		}
	}
	return kept
}
