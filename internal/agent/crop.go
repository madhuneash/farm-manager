package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// ---------- Crop look-up ----------
//
// Protocol: POST {URL}/v1/crop with a CropRequest. The agent finds how the plant is grown as a crop and
// answers with a CropResult.

// CropRequest asks how one plant is grown.
type CropRequest struct {
	Name       string `json:"name"`
	Scientific string `json:"scientific,omitempty"`
	Country    string `json:"country"`
	Today      string `json:"today"`
}

// CropResult is the agent's answer. Found is false when it isn't a plant that is grown.
type CropResult struct {
	Found bool             `json:"found"`
	Crop  catalog.CropInfo `json:"crop"`
	Model string           `json:"model,omitempty"`
}

const localCropPrompt = `You look up how a plant is grown as a farm crop, for a small farmer. ` + localTools + `

You get a plant's name (it may be a local name, for example Tamil or Hindi in English letters), perhaps its scientific name, and the farm's country. It can be any crop: vegetables, fruit, spices, flowers, medicinal plants, fodder or timber trees. Find the exact species and how it is grown in that country, from agricultural universities, government departments and research institutes where possible. Never guess: leave out (0, "" or []) what you can't find.

Answer with ONLY one JSON object, no other text:
{"found": true, "crop": {"name": "common English name", "aliases": ["local names"], "scientific": "", "family": "botanical family, e.g. Fabaceae", "icon": "one emoji",
 "category": "cereal|pulse|vegetable|fruit|oilseed|cash|spice|fodder|timber|plantation|flower|tuber|medicinal|other",
 "kind": "annual|perennial|timber", "first_harvest_days": 0, "harvest_every_days": 0, "rotation_years": [8, 12],
 "spacing": "row × plant", "temp_c": [15, 35], "water": "low|medium|high|flooded", "sun": "full|part|shade", "height_m": 1.5, "legume": false,
 "holds_back_others": false, "soil": "", "about": "one or two plain sentences", "tips": ["practical growing tip"], "sources": ["https://..."]}}
first_harvest_days counts from planting. harvest_every_days is for perennials after the first harvest. rotation_years is only for timber: the youngest and oldest age it is felled. holds_back_others is true only for plants known to stunt their neighbours.
If it isn't a plant that people grow, return {"found": false}.`

// Crop looks up how a plant is grown.
func (c *Client) Crop(ctx context.Context, req CropRequest) (CropResult, error) {
	var out CropResult
	if c.chat == nil {
		if err := c.post(ctx, "/v1/crop", req, &out); err != nil {
			return out, err
		}
		return cleanCrop(out, req), nil
	}
	info := "Look up this crop: " + strings.TrimSpace(req.Name) + "."
	if req.Scientific != "" {
		info += " Scientific name: " + req.Scientific + "."
	}
	text, model, err := c.chat.complete(ctx, localCropPrompt, info+fmt.Sprintf(" Country: %s. Today: %s.", req.Country, req.Today), "")
	if err != nil {
		return out, err
	}
	if err := jsonObject(text, &out); err != nil {
		return out, err
	}
	out = cleanCrop(out, req)
	var src []Source
	for _, u := range out.Crop.Sources {
		src = append(src, Source{URL: u})
	}
	out.Crop.Sources = nil
	for _, s := range c.chat.verify(ctx, src, keyWords(out.Crop.Scientific, out.Crop.Name, req.Name)) {
		out.Crop.Sources = append(out.Crop.Sources, s.URL)
	}
	out.Model = clip(c.chat.label()+model, 60)
	return out, nil
}

func cleanCrop(out CropResult, req CropRequest) CropResult {
	out.Crop.ID, out.Crop.Origin = "", "ai"
	out.Crop = catalog.CleanCropInfo(out.Crop)
	if out.Crop.Name == "" {
		out.Crop.Name = req.Name
	}
	out.Model = clip(out.Model, 60)
	return out
}

// ErrNotACrop says the name isn't a plant that is grown.
var ErrNotACrop = errors.New("no plant with that name was found; check the spelling or try another name")
