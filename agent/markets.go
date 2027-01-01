package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// The prompts match the ones Farm Manager gives a local model (internal/agent/markets.go and photo.go). The app checks and
// cleans every answer.

const marketCheckPrompt = `You help a small farmer find out which online markets let them sell one product.

You get the product's name (it may be a local name, for example Tamil or Hindi in English letters), the kind of goods the farmer filed it under, and the country. First work out what the product really is. Then look up, on each market's own rules and help pages where you can, whether an ordinary small seller in that country may list it on: amazon, indiamart, facebook (Facebook Marketplace) and instagram (an ordinary post by a business).

Answer with ONLY one JSON object, no other text:
{"found": true, "kind": "packed_food", "what": "dried coconut kernel, pressed for oil",
 "markets": [{"market": "amazon", "answer": "yes|check|no", "why": "one short plain sentence", "source": "https://..."}],
 "papers": ["FSSAI registration"], "tips": ["one short plain sentence"],
 "sources": [{"title": "", "url": ""}]}
"kind" is exactly one of: farm_animal, pet, animal_fresh (milk, eggs, meat, fish), animal_packed (honey, ghee), animal_other (wool, wax, hide), fresh (fruit, vegetables), packed_food (dried, pressed, ground or cooked food that keeps), flowers, plant (living), seed (for sowing), craft (fibre, rope, baskets), soil (compost, manure, coir pith), feed (for animals), timber, remedy (medicine, pesticide), unknown.
"answer": "no" only when a page you opened says so, with that page as "source"; "check" when it depends on something or you found no clear rule; otherwise "yes".
"papers": the licences or registrations a small seller in that country needs for this product, at most 5. "tips": how it should be packed or described to sell well there, at most 4. Never invent a rule, a licence or a price. If it isn't something people sell, or selling it is illegal, return {"found": false}.`

const wordsPrompt = `You write one product listing for a small farmer, in simple, friendly English, for the online market named.

Use only the facts given. Never add a claim that isn't there: not organic, pure, natural, certified, chemical-free, healthy, healing, award-winning, a place, a weight, a price or a delivery promise. Don't name the farm or any person. Write no phone number and no link.
amazon: the title is the product and its size; the body is 3 to 5 short lines, each a fact a buyer needs. indiamart: for shops buying in bulk, the product, its form and how it is packed. facebook: short, for people nearby, who collect it. instagram: a warm caption of 2 or 3 sentences, ending with 5 to 8 plain hashtags.
Stay within the given lengths. Answer with ONLY one JSON object, no other text: {"title": "", "body": ""}`

const photoCheckPrompt = `You check the picture a small farmer wants to put on a product for sale online, before buyers see it.

First look at the picture and write in "shows" what is really in it, before you think of the product's name. "photo_seen" is true only when you really saw the picture: when no picture reached you, it is false. Then compare it with the product's name and how it is sold. Then look at how two or three similar products are shown where they are sold online, and say in "compared" how this picture differs, in one or two plain sentences.

Answer with ONLY one JSON object, no other text:
{"photo_seen": true, "shows": "a glass jar of pale yellow ghee on a table", "match": "yes|unsure|no", "why": "one short plain sentence",
 "compared": "", "problems": ["one short plain sentence"], "fixes": ["square", "bright", "white"],
 "sources": [{"title": "", "url": ""}]}
"match": "yes" only when the picture clearly shows this product; "no" when it shows something else, another form of it (whole coconuts for coconut oil, a cow for milk), or another seller's brand or watermark; "unsure" when you can't tell, for example butter and ghee in a closed tin.
"problems": what would put a buyer off or break a market's picture rules: blurred, dark, cluttered, words or prices over it, people's faces, a phone number. At most 5.
"fixes": only those that would help: square (trim it to a square), bright (too dark or dull), white (a plain white background, only when the background is already plain).`

type marketCheckRequest struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Country  string `json:"country"`
	Today    string `json:"today"`
}

type photoCheckRequest struct {
	Title     string `json:"title"`
	Category  string `json:"category"`
	Unit      string `json:"unit"`
	Country   string `json:"country"`
	MediaType string `json:"media_type"`
	Base64    string `json:"base64"`
}

func (a *agent) marketCheck(ctx context.Context, req marketCheckRequest) (map[string]any, error) {
	if strings.TrimSpace(req.Name) == "" {
		return nil, errors.New("send the product's name")
	}
	return a.listing(ctx, marketCheckPrompt, req.Country, 5, anthropic.NewBetaTextBlock(fmt.Sprintf("Use web search. The product: %s. Filed under: %s. Country: %s. Today: %s.", req.Name, req.Category, req.Country, req.Today)))
}

func (a *agent) photoCheck(ctx context.Context, req photoCheckRequest) (map[string]any, error) {
	if req.Base64 == "" {
		return nil, errors.New("send the picture")
	}
	return a.listing(ctx, photoCheckPrompt, req.Country, 3, anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{Data: req.Base64, MediaType: anthropic.BetaBase64ImageSourceMediaType(req.MediaType)}),
		anthropic.NewBetaTextBlock(fmt.Sprintf("The product: %s. Filed under: %s. Sold by: %s. Country: %s.", req.Title, req.Category, req.Unit, req.Country)))
}

func (a *agent) marketWords(ctx context.Context, req json.RawMessage) (map[string]any, error) {
	return a.listing(ctx, wordsPrompt, "", 0, anthropic.NewBetaTextBlock(string(req)))
}

// listing asks one question about a product, with up to that many web searches, and keeps only links a search returned.
func (a *agent) listing(ctx context.Context, prompt, country string, searches int64, parts ...anthropic.BetaContentBlockParamUnion) (map[string]any, error) {
	p := anthropic.BetaMessageNewParams{
		Model:     model,
		MaxTokens: 8000,
		System:    []anthropic.BetaTextBlockParam{{Text: prompt}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(parts...)},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	}
	if searches > 0 {
		search := &anthropic.BetaWebSearchTool20260318Param{MaxUses: anthropic.Int(searches)}
		if len(country) == 2 {
			search.UserLocation = anthropic.BetaUserLocationParam{Country: anthropic.String(country)}
		}
		p.Tools = []anthropic.BetaToolUnionParam{{OfWebSearchTool20260318: search}}
	}
	text, seen, served, err := a.research(ctx, p)
	if err != nil {
		return nil, err
	}
	return parseListing(text, seen, served)
}

func parseListing(text string, seen map[string]string, served string) (map[string]any, error) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, errors.New("the model didn't return an answer in the expected format")
	}
	raw := []byte(text[start : end+1])
	var res map[string]any
	var links struct {
		Sources []source `json:"sources"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("the model's answer wasn't valid JSON: %w", err)
	}
	_ = json.Unmarshal(raw, &links)
	res["sources"] = keepSources(links.Sources, seen)
	if list, ok := res["markets"].([]any); ok {
		for _, m := range list {
			if v, ok := m.(map[string]any); ok {
				link, _ := v["source"].(string)
				if len(keepSources([]source{{URL: link}}, seen)) == 0 {
					v["source"] = ""
				}
			}
		}
	}
	res["model"] = served
	return res, nil
}
