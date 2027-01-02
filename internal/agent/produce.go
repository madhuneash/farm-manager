package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// ---------- What a plant is sold as ----------
//
// Protocol: POST {URL}/v1/produce with a ProduceRequest. The agent finds everything a farmer can sell from one plant and the
// units each is sold in, and answers with a ProduceResult.

// ProduceRequest names the plant. Nothing about the farm but its country is sent.
type ProduceRequest struct {
	Name       string `json:"name"`
	Scientific string `json:"scientific,omitempty"`
	Country    string `json:"country"`
	Today      string `json:"today"`
}

// ProduceResult is the agent's answer.
type ProduceResult struct {
	Found   bool                  `json:"found"`
	Items   []catalog.Produce     `json:"items"`
	Harvest []catalog.HarvestUnit `json:"harvest"` // how the farmer counts what is picked or felled
	Sources []Source              `json:"sources"`
	Model   string                `json:"model,omitempty"`
}

// ProducePrompt asks what can be sold from a plant. The reference agent uses it too.
const ProducePrompt = `You tell a small farmer everything that can be sold from one plant they grow, and how each is sold.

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
Leave out what needs a special licence to make or sell, such as toddy and any other alcohol, or is banned there.
If it isn't a plant that people grow, return {"found": false}.`

// Produce asks what can be sold from a plant.
func (c *Client) Produce(ctx context.Context, req ProduceRequest) (ProduceResult, error) {
	var out ProduceResult
	if c.chat == nil {
		if err := c.post(ctx, "/v1/produce", req, &out); err != nil {
			return out, err
		}
		return cleanProduce(out), nil
	}
	info := "The plant: " + strings.TrimSpace(req.Name) + "."
	if req.Scientific != "" {
		info += " Scientific name: " + req.Scientific + "."
	}
	text, model, err := c.chat.complete(ctx, localTools+"\n\n"+ProducePrompt, info+fmt.Sprintf(" Country: %s. Today: %s.", req.Country, req.Today), "")
	if err != nil {
		return out, err
	}
	if err := jsonObject(text, &out); err != nil {
		return out, err
	}
	out = cleanProduce(out)
	out.Sources = c.chat.verify(ctx, out.Sources, keyWords(req.Scientific, req.Name))
	out.Model = clip(c.chat.label()+model, 60)
	return out, nil
}

var drinks = []string{"toddy", "arrack", "cider", "perry", "wine", "mead", "beer", "ale", "gin", "rum", "brandy", "vodka", "whisky", "whiskey", "liqueur", "feni", "spirit", "spirits"}

// alcohol says whether a product is an alcoholic drink, which needs a licence nearly everywhere. Cider vinegar, apples
// for cider and wine grapes are not.
func alcohol(name string) bool {
	name, _, _ = strings.Cut(strings.ToLower(name), "(")
	name, _, _ = strings.Cut(name, ",")
	words := strings.Fields(name)
	return len(words) > 0 && !slices.Contains(words, "for") && slices.Contains(drinks, words[len(words)-1])
}

func cleanProduce(out ProduceResult) ProduceResult {
	out.Items = slices.DeleteFunc(catalog.CleanProduce(out.Items), func(p catalog.Produce) bool { return alcohol(p.Name) })
	out.Harvest = catalog.CleanHarvest(out.Harvest)
	out.Sources = Clean(Result{Sources: out.Sources}).Sources
	out.Model = clip(out.Model, 60)
	out.Found = out.Found && len(out.Items) > 0
	return out
}
