package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// plantRequest is what the farm app sends to /v1/plant: a photo to identify, or a name to look up.
type plantRequest struct {
	ImageBase64 string `json:"image_base64"`
	MediaType   string `json:"media_type"`
	Name        string `json:"name"`
	Note        string `json:"note"`
	Country     string `json:"country"`
	Season      string `json:"season"`
	Units       string `json:"units"`
	Today       string `json:"today"`
}

type plantMatch struct {
	CommonName     string  `json:"common_name"`
	ScientificName string  `json:"scientific_name"`
	Confidence     float64 `json:"confidence"`
	Why            string  `json:"why,omitempty"`
}

// plantResult mirrors the app's PlantResult; care uses the app's catalog shape, kept as raw JSON here.
type plantResult struct {
	IsPlant bool            `json:"is_plant"`
	Matches []plantMatch    `json:"matches"`
	Health  string          `json:"health,omitempty"`
	Care    json.RawMessage `json:"care,omitempty"`
	Sources []source        `json:"sources,omitempty"`
	Model   string          `json:"model,omitempty"`
}

const plantPrompt = `You identify house plants and ornamental plants and give practical care guides for ordinary people and small nurseries.

You receive either a photo (identify the plant in it) or a plant name (look it up), plus the country and the current season (growing, rest, or tropical = warm all year).

For a photo: say whether it shows a plant at all. List up to 3 likely species, best first, with a confidence from 0 to 1 and a short reason based on what is visible (leaf shape, venation, variegation, growth habit, flowers). Be honest: if the photo is unclear, give low confidences and say what photo would help (e.g. a whole-plant shot, the leaf underside). Describe any visible health problems (yellowing, spots, pests, scorch, overwatering signs) in "health".

Then use web search to check care facts for the best match from reliable sources (botanical gardens, university extension services, horticultural societies). Write the care guide for keeping it indoors, adapted to the country if that matters (e.g. AC, monsoon humidity, cold winters).

Answer with ONLY one JSON object, no other text:
{
 "is_plant": true,
 "matches": [{"common_name": "", "scientific_name": "", "confidence": 0.9, "why": ""}],
 "health": "",
 "care": {
  "name": "", "scientific": "", "aliases": [""], "icon": "one emoji", "group": "foliage|flowering|succulent|cactus|fern|palm|trailing|herb|orchid",
  "difficulty": "easy|medium|hard",
  "light": "low|medium|bright_indirect|direct", "light_note": "",
  "water_days": [days between watering in the growing season, days in the rest season],
  "water_how": "",
  "humidity": "low|medium|high",
  "temp_c": [min, max],
  "fertilizer": {"kind": "balanced|cactus|flowering|orchid|palm", "every_days": 30},
  "soil": "", "repot_years": 2,
  "pet_safe": false, "toxicity": "",
  "propagation": [{"method": "", "how": "", "weeks_to_root": 4, "weeks_to_sale": 10}],
  "problems": [{"sign": "", "cause": "", "fix": ""}],
  "tips": [""],
  "sale_note": "how it sells, if someone wants to multiply and sell it"
 },
 "sources": [{"title": "", "url": ""}]
}
If the photo is not a plant, return {"is_plant": false, "matches": [], "health": "what the photo shows instead"}.`

// plant identifies a plant from a photo, or looks one up by name, and writes its care guide.
func (a *agent) plant(ctx context.Context, req plantRequest) (*plantResult, error) {
	var blocks []anthropic.BetaContentBlockParamUnion
	info := fmt.Sprintf("Country: %s. Season now: %s. Units: %s. Today: %s.", req.Country, req.Season, req.Units, req.Today)
	switch {
	case req.ImageBase64 != "":
		mt := anthropic.BetaBase64ImageSourceMediaType(req.MediaType)
		switch mt {
		case anthropic.BetaBase64ImageSourceMediaTypeImageJPEG, anthropic.BetaBase64ImageSourceMediaTypeImagePNG, anthropic.BetaBase64ImageSourceMediaTypeImageWebP:
		default:
			return nil, errors.New("send a JPEG, PNG or WebP photo")
		}
		blocks = append(blocks, anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{Data: req.ImageBase64, MediaType: mt}))
		info = "Identify the plant in this photo. " + info
		if n := strings.TrimSpace(req.Name); n != "" {
			info += " The owner thinks it may be: " + n + "."
		}
	case strings.TrimSpace(req.Name) != "":
		info = "Look up this plant: " + strings.TrimSpace(req.Name) + ". " + info
	default:
		return nil, errors.New("send a photo or a plant name")
	}
	if n := strings.TrimSpace(req.Note); n != "" {
		info += " The owner adds: " + n
	}
	blocks = append(blocks, anthropic.NewBetaTextBlock(info))

	search := &anthropic.BetaWebSearchTool20260318Param{MaxUses: anthropic.Int(4)}
	if len(req.Country) == 2 {
		search.UserLocation = anthropic.BetaUserLocationParam{Country: anthropic.String(req.Country)}
	}
	params := anthropic.BetaMessageNewParams{
		Model:     model,
		MaxTokens: 16000,
		System:    []anthropic.BetaTextBlockParam{{Text: plantPrompt}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(blocks...)},
		Tools:     []anthropic.BetaToolUnionParam{{OfWebSearchTool20260318: search}},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	}
	text, seen, served, err := a.research(ctx, params)
	if err != nil {
		return nil, err
	}
	res, err := parsePlant(text)
	if err != nil {
		return nil, err
	}
	res.Sources = keepSources(res.Sources, seen)
	res.Model = served
	return res, nil
}

func parsePlant(text string) (*plantResult, error) {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, errors.New("the model didn't return an answer in the expected format")
	}
	var res plantResult
	if err := json.Unmarshal([]byte(text[start:end+1]), &res); err != nil {
		return nil, fmt.Errorf("the model's answer wasn't valid JSON: %w", err)
	}
	if res.IsPlant && len(res.Matches) == 0 {
		return nil, errors.New("the model couldn't name the plant; try a clearer photo")
	}
	return &res, nil
}

// research runs one request with web search, resuming across pause_turn, and returns the final text,
// the URLs the searches returned (url -> title) and the model that served it.
func (a *agent) research(ctx context.Context, params anthropic.BetaMessageNewParams) (string, map[string]string, string, error) {
	seen := map[string]string{}
	var text strings.Builder
	var served string
	for attempt := 0; ; attempt++ {
		resp, err := a.client.Beta.Messages.New(ctx, params)
		if err != nil {
			return "", nil, "", fmt.Errorf("Claude API: %w", err)
		}
		served = string(resp.Model)
		for _, block := range resp.Content {
			switch b := block.AsAny().(type) {
			case anthropic.BetaTextBlock:
				text.WriteString(b.Text)
			case anthropic.BetaWebSearchToolResultBlock:
				for _, r := range b.Content.OfBetaWebSearchResultBlockArray {
					seen[r.URL] = r.Title
				}
			}
		}
		switch resp.StopReason {
		case anthropic.BetaStopReasonRefusal:
			return "", nil, "", errors.New("the model declined this request; try rewording it")
		case anthropic.BetaStopReasonPauseTurn:
			// The server paused a long search turn: send the response back to let it continue.
			if attempt >= 5 {
				return "", nil, "", errors.New("the research took too many steps; try a narrower question")
			}
			params.Messages = append(params.Messages, resp.ToParam())
			if resp.Container.ID != "" {
				params.Container = anthropic.BetaMessageNewParamsContainerUnion{OfString: anthropic.String(resp.Container.ID)}
			}
			text.Reset()
			continue
		case anthropic.BetaStopReasonMaxTokens:
			return "", nil, "", errors.New("the answer was too long and got cut off; try a narrower question")
		}
		return text.String(), seen, served, nil
	}
}

// keepSources keeps only links the searches really returned, so sources can't be made up.
// If the model cited none of them, it falls back to up to six search results.
func keepSources(cited []source, seen map[string]string) []source {
	var kept []source
	for _, s := range cited {
		if title, ok := seen[s.URL]; ok {
			if s.Title == "" {
				s.Title = title
			}
			kept = append(kept, s)
		}
	}
	if len(kept) == 0 {
		for u, t := range seen {
			if len(kept) >= 6 {
				break
			}
			kept = append(kept, source{Title: t, URL: u})
		}
	}
	return kept
}
