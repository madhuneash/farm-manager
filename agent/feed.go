package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// feedRequest is the farm and its animals (see /v1/feed-prices).
type feedRequest struct {
	Today    string `json:"today"`
	Country  string `json:"country"`
	State    string `json:"state"`
	District string `json:"district"`
	Currency string `json:"currency"`
	Animals  []struct {
		ID       string   `json:"id"`
		Name     string   `json:"name"`
		Head     int      `json:"head"`
		Groups   []string `json:"groups,omitempty"`
		KgPerDay float64  `json:"kg_per_day,omitempty"`
	} `json:"animals"`
	Current []struct {
		Name    string `json:"name"`
		Unit    string `json:"unit"`
		Species string `json:"species,omitempty"`
	} `json:"current_feeds"`
}

// feedItem is one feed offer: a product in a pack, from one seller, at one price.
type feedItem struct {
	Species       []string `json:"species"`
	Brand         string   `json:"brand"`
	Product       string   `json:"product"`
	Kind          string   `json:"kind"`
	Pack          string   `json:"pack"`
	PackKg        float64  `json:"pack_kg"`
	Price         float64  `json:"price"`
	PriceOn       string   `json:"price_on"`
	Seller        string   `json:"seller"`
	SellerType    string   `json:"seller_type"`
	Place         string   `json:"place"`
	Contact       string   `json:"contact"`
	Rating        float64  `json:"rating"`
	Reviews       int      `json:"reviews"`
	ReviewSummary string   `json:"review_summary"`
	Why           string   `json:"why"`
	Pick          bool     `json:"pick"`
	Sources       []source `json:"sources"`
}

type feedResult struct {
	Summary string     `json:"summary"`
	Items   []feedItem `json:"items"`
	Model   string     `json:"model,omitempty"`
}

// feedPrompt matches the one Farm Manager gives a local model (internal/agent/feed.go).
const feedPrompt = `You help a small farmer choose and buy animal feed. You find feed brands that suit THIS farm's animals, the price sellers near the farm ask for them now, and what buyers say about them.

You get the farm's country, state and district, today's date, its currency, its animals (ids, head counts, what the groups are doing, such as laying hens, broilers, cows in milk or fingerlings, and roughly how many kg of bought feed they eat a day) and the feeds it already keeps.

For each kind of animal, find two to four feeds that fit what its animals are doing (layer feed for laying hens, not broiler feed; cattle feed for cows in milk; floating pellets of the right size for fish), from:
- sellers near the farm: local feed dealers and agro shops listed on directories (in India, IndiaMART, TradeIndia, Justdial), milk and feed cooperatives (in India, the state dairy federation's cattle feed, such as Aavin, Milma, Nandini or Amul), and government or university outlets;
- the brand's own site and established online farm shops, for the current price and buyer ratings.
Include the farm's current feeds if you find their price, so the farmer can compare.

For every offer give the pack as sold and its weight in kg, the price for one pack in the farm's currency (a number, no symbol), the seller and where they are, and a public phone or address only if the seller's page shows it. Give a rating (0 to 5) and the number of reviews only if a page shows them; otherwise 0. Sum up what buyers say in one or two sentences, good and bad, only from reviews you read. Say in one sentence why it suits these animals. Mark "pick": true on the one offer per kind of animal you would choose, weighing suitability, buyer reviews and price per kg.

Prices change: use only prices shown on pages you opened, with the date the page shows (or today). Never invent a price, a seller, a rating or a review. Ignore classified ads with no price, and pages older than a year. If you find nothing credible for an animal, leave it out.

Answer with ONLY one JSON object, no other text:
{"summary": "one or two sentences on what you checked and found",
 "items": [{"species": ["ids from the farm's list"], "brand": "", "product": "e.g. Layer Mash", "kind": "complete|concentrate|mineral|supplement|fodder|fish|other",
  "pack": "e.g. 50 kg bag", "pack_kg": 50, "price": 1450, "price_on": "YYYY-MM-DD", "seller": "", "seller_type": "local_dealer|cooperative|government|online|brand",
  "place": "town or district", "contact": "", "rating": 4.2, "reviews": 130, "review_summary": "", "why": "", "pick": false,
  "sources": [{"title": "", "url": ""}]}]}`

func (a *agent) feedPrices(ctx context.Context, req feedRequest) (*feedResult, error) {
	if strings.TrimSpace(req.Country) == "" || len(req.Animals) == 0 {
		return nil, errors.New("send the farm's country and its animals")
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	search := &anthropic.BetaWebSearchTool20260318Param{MaxUses: anthropic.Int(10)}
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
		System:    []anthropic.BetaTextBlockParam{{Text: feedPrompt}},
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
	var res feedResult
	if err := json.Unmarshal([]byte(text[start:end+1]), &res); err != nil {
		return nil, fmt.Errorf("the model's answer wasn't valid JSON: %w", err)
	}
	// Keep only sources the searches really returned, and drop offers left with none.
	kept := []feedItem{}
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
