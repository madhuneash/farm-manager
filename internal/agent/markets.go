package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/madhuneash/farm-manager/internal/markets"
)

// ---------- Where a product can be sold ----------
//
// Protocol: POST {URL}/v1/markets with a MarketCheckRequest, answered with a MarketCheck; and POST {URL}/v1/market-words with a
// WordsRequest, answered with Words. Only the product and the country are sent: nothing about the farm.

// MarketCheckRequest names the product.
type MarketCheckRequest struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Country  string `json:"country"`
	Today    string `json:"today"`
}

// MarketCheck is what the agent found.
type MarketCheck struct {
	Found   bool              `json:"found"`
	Kind    string            `json:"kind"` // one of markets.Kinds
	What    string            `json:"what"` // what the product is, in a few words
	Markets []markets.Verdict `json:"markets"`
	Papers  []string          `json:"papers"`
	Tips    []string          `json:"tips"`
	Sources []Source          `json:"sources"`
	Model   string            `json:"model,omitempty"`
}

// MarketCheckPrompt asks where a product may be sold. The reference agent uses it too.
const MarketCheckPrompt = `You help a small farmer find out which online markets let them sell one product.

You get the product's name (it may be a local name, for example Tamil or Hindi in English letters), the kind of goods the farmer filed it under, and the country. First work out what the product really is. Then look up, on each market's own rules and help pages where you can, whether an ordinary small seller in that country may list it on the markets named with the product: amazon is that country's own Amazon, facebook is Facebook Marketplace, and instagram is an ordinary post by a business.

Answer with ONLY one JSON object, no other text:
{"found": true, "kind": "packed_food", "what": "dried coconut kernel, pressed for oil",
 "markets": [{"market": "amazon", "answer": "yes|check|no", "why": "one short plain sentence", "source": "https://..."}],
 "papers": ["FSSAI registration"], "tips": ["one short plain sentence"],
 "sources": [{"title": "", "url": ""}]}
"kind" is exactly one of: farm_animal, pet, animal_fresh (milk, eggs, meat, fish), animal_packed (honey, ghee), animal_other (wool, wax, hide), fresh (fruit, vegetables), packed_food (dried, pressed, ground or cooked food that keeps), flowers, plant (living), seed (for sowing), craft (fibre, rope, baskets), soil (compost, manure, coir pith), feed (for animals), timber, remedy (medicine, pesticide), unknown.
"answer": "no" only when a page you opened says so, with that page as "source"; "check" when it depends on something or you found no clear rule; otherwise "yes".
"papers": the licences or registrations a small seller in that country needs for this product, at most 5. "tips": how it should be packed or described to sell well there, at most 4. Never invent a rule, a licence or a price. If it isn't something people sell, or selling it is illegal, return {"found": false}.`

// MarketCheck asks where a product may be sold.
func (c *Client) MarketCheck(ctx context.Context, req MarketCheckRequest) (MarketCheck, error) {
	var out MarketCheck
	if c.chat == nil {
		if err := c.post(ctx, "/v1/markets", req, &out); err != nil {
			return out, err
		}
		return cleanMarketCheck(out), nil
	}
	text, model, err := c.chat.complete(ctx, localTools+"\n\n"+MarketCheckPrompt, fmt.Sprintf("The product: %s. Filed under: %s. Country: %s. Today: %s. Markets: %s.", strings.TrimSpace(req.Name), req.Category, req.Country, req.Today, strings.Join(marketsIn(req.Country), ", ")), "")
	if err != nil {
		return out, err
	}
	if err := jsonObject(text, &out); err != nil {
		return out, err
	}
	// A page that can't be opened, or doesn't name the market, proves nothing.
	for i, v := range out.Markets {
		if m, ok := markets.Get(v.Market); ok && v.Source != "" && len(c.chat.verify(ctx, []Source{{URL: v.Source}}, keyWords(strings.Fields(m.Name)[0]))) == 0 {
			out.Markets[i].Source = ""
		}
	}
	out = cleanMarketCheck(out)
	here := marketsIn(req.Country)
	out.Markets = slices.DeleteFunc(out.Markets, func(v markets.Verdict) bool { return !slices.Contains(here, v.Market) })
	out.Sources = c.chat.verify(ctx, out.Sources, append(keyWords(req.Name), "amazon", "indiamart", "facebook", "instagram"))
	out.Model = clip(c.chat.label()+model, 60)
	return out, nil
}

func marketsIn(country string) []string {
	var out []string
	for _, m := range markets.For(country) {
		out = append(out, m.ID)
	}
	return out
}

func cleanMarketCheck(out MarketCheck) MarketCheck {
	out.Kind = oneOf(out.Kind, "unknown", markets.Kinds...)
	out.What = clip(out.What, 160)
	kept, seen := []markets.Verdict{}, map[string]bool{}
	for _, v := range out.Markets {
		if _, ok := markets.Get(v.Market); !ok || seen[v.Market] {
			continue
		}
		seen[v.Market] = true
		if src := Clean(Result{Sources: []Source{{Title: v.Market, URL: v.Source}}}).Sources; len(src) == 0 {
			v.Source = ""
		}
		v.Answer = oneOf(v.Answer, markets.Check, markets.Yes, markets.Check, markets.No)
		if v.Answer == markets.No && v.Source == "" { // a ban needs a page that says so
			v.Answer = markets.Check
		}
		v.Why, v.Agent = clip(v.Why, 220), false
		kept = append(kept, v)
	}
	out.Markets = kept
	out.Papers, out.Tips = clipList(out.Papers, 5, 140), clipList(out.Tips, 4, 220)
	out.Sources = Clean(Result{Sources: out.Sources}).Sources
	out.Model = clip(out.Model, 60)
	return out
}

// WordsRequest is what the shop already tells customers about a product.
type WordsRequest struct {
	Market      string `json:"market"`
	TitleMax    int    `json:"title_max"`
	BodyMax     int    `json:"body_max"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Care        string `json:"care"`
	Unit        string `json:"unit"`
	KeepsDays   int    `json:"keeps_days,omitempty"`
}

// Words are a title and a description written for one market.
type Words struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// WordsPrompt asks for a listing's words. The reference agent uses it too.
const WordsPrompt = `You write one product listing for a small farmer, in simple, friendly English, for the online market named.

Use only the facts given. Never add a claim that isn't there: not organic, pure, natural, certified, chemical-free, healthy, healing, award-winning, a place, a weight, a price or a delivery promise. Don't name the farm or any person. Write no phone number and no link.
amazon: the title is the product and its size; the body is 3 to 5 short lines, each a fact a buyer needs. indiamart: for shops buying in bulk, the product, its form and how it is packed. facebook: short, for people nearby, who collect it. instagram: a warm caption of 2 or 3 sentences, ending with 5 to 8 plain hashtags.
Stay within the given lengths. Answer with ONLY one JSON object, no other text: {"title": "", "body": ""}`

// Words has the model write a listing. It needs no web search.
func (c *Client) Words(ctx context.Context, req WordsRequest) (Words, error) {
	var out Words
	if c.chat == nil {
		if err := c.post(ctx, "/v1/market-words", req, &out); err != nil {
			return out, err
		}
	} else {
		body, err := json.Marshal(req)
		if err != nil {
			return out, err
		}
		var text string
		if c.chat.cloud != nil {
			text, _, err = c.chat.ask(ctx, WordsPrompt, string(body), false)
		} else {
			text, _, err = c.chat.complete(ctx, WordsPrompt, string(body))
		}
		if err != nil {
			return out, err
		}
		if err := jsonObject(text, &out); err != nil {
			return out, err
		}
	}
	out.Title, out.Body = markets.Honest(out.Title, out.Body, req.Title+" "+req.Description+" "+req.Care)
	out.Title, out.Body = clip(out.Title, req.TitleMax), clip(out.Body, req.BodyMax)
	if out.Title == "" || out.Body == "" {
		return Words{}, fmt.Errorf("the agent's words made claims you didn't, so they weren't used")
	}
	return out, nil
}
