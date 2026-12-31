package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// produceResult mirrors the app's ProduceResult. The app checks and cleans the items.
type produceResult struct {
	Found   bool             `json:"found"`
	Items   []map[string]any `json:"items"`
	Harvest []map[string]any `json:"harvest"`
	Sources []source         `json:"sources"`
	Model   string           `json:"model,omitempty"`
}

// producePrompt matches the one Farm Manager gives a local model (internal/agent/produce.go).
const producePrompt = `You tell a small farmer everything that can be sold from one plant they grow, and how each is sold.

You get the plant's name (it may be a local name, for example Tamil or Hindi in English letters), perhaps its scientific name, and the farm's country. Look at what farmers, markets and online shops in that country really sell from it. Think of every part: fruit, seeds, leaves, flowers, stems, roots, the whole plant (spinach is sold as whole plants, orchids as cut flower stems), young plants for others to grow, and what is made from it, such as oil, powder, fibre, coir and coir pith. Most common first, at most 10. Leave out what is illegal to sell and what nobody buys.

Answer with ONLY one JSON object, no other text:
{"found": true,
 "items": [{"name": "short plain name, e.g. Coir pith", "category": "produce|plants|compost|other", "main": false, "made": false, "needs": "",
   "units": [{"label": "each", "grams": 600}, {"label": "1 kg", "grams": 1000}]}],
 "harvest": [{"label": "bunches", "grams": 15000}],
 "sources": [{"title": "", "url": ""}]}
"category": produce for food and flowers, plants for living plants, cuttings and seedlings, compost for what feeds or fills soil, other for the rest.
"main" is true only for what the farmer harvests and weighs, straight from the plant. "made" is true when it is dried, pressed, ground or otherwise worked on after the harvest. "needs" names the machine that takes, e.g. "a coir fibre machine", or is "".
"units": the 1 to 4 units shoppers usually buy it in, the most usual first: "each", "bunch", "dozen", "stem", "bundle", "1 litre", or a weight such as "250 g" or "1 kg". "grams" is about what one such unit weighs, or 0 when you don't know.
'"harvest" is how farmers in that country count this plant's harvest in the field, 1 to 5 units, the most usual first, each a plural word: coconuts are counted in "nuts", bananas in "bunches", timber trees in "tonnes" and "cubic feet", bamboo in "poles", cut flowers in "stems", grain in "quintals" and "bags", most vegetables in "kg". "grams" is about what one weighs as harvested, or 0 when it varies too much or you found no figure. Never guess.
If it isn't a plant that people grow, return {"found": false}.`

// produce looks up what can be sold from a plant.
func (a *agent) produce(ctx context.Context, req cropRequest) (*produceResult, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errors.New("send the plant's name")
	}
	info := "Use web search. The plant: " + name + "."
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
		System:    []anthropic.BetaTextBlockParam{{Text: producePrompt}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(info))},
		Tools:     []anthropic.BetaToolUnionParam{{OfWebSearchTool20260318: search}},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	})
	if err != nil {
		return nil, err
	}
	res, err := parseProduce(text, seen)
	if err != nil {
		return nil, err
	}
	res.Model = served
	return res, nil
}

// parseProduce reads the model's answer, keeping only links its searches really returned.
func parseProduce(text string, seen map[string]string) (*produceResult, error) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, errors.New("the model didn't return an answer in the expected format")
	}
	var res produceResult
	if err := json.Unmarshal([]byte(text[start:end+1]), &res); err != nil {
		return nil, fmt.Errorf("the model's answer wasn't valid JSON: %w", err)
	}
	if !res.Found || len(res.Items) == 0 {
		return &produceResult{}, nil
	}
	res.Sources = keepSources(res.Sources, seen)
	return &res, nil
}
