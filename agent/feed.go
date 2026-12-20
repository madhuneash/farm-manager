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
	Near     string `json:"near,omitempty"` // the farm's rough position, about 10 km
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
	RunningOut []struct {
		Name     string  `json:"name"`
		Species  string  `json:"species,omitempty"`
		DaysLeft float64 `json:"days_left"`
		PerDay   float64 `json:"use_per_day"`
		Unit     string  `json:"unit"`
	} `json:"running_out,omitempty"`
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
	DistanceKm    float64  `json:"distance_km"` // rough road distance from the farm, 0 = not known
	Ingredients   string   `json:"ingredients"` // as the product page or bag label lists them
	Nutrition     string   `json:"nutrition"`   // the stated analysis: crude protein, fat, fibre...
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

For each kind of animal, find two to four feeds that fit what its animals are doing and how old they are. Match the feed to the group's purpose and stage exactly; a feed for another purpose is wrong even if it is cheaper:
- poultry kept as layers or breeders: chick starter while brooding (0 to 8 weeks), grower or developer feed while growing (about 8 to 18 weeks), layer or breeder feed once laying. Never suggest broiler starter, broiler finisher or broiler pre-starter for layers or breeders: it makes them fat and lowers laying and fertility;
- broilers: broiler pre-starter, starter or finisher by age;
- native or country chicken (Nattu kozhi, desi): native-chicken feeds are fine for breeders and grow-out;
- cattle and buffalo: cattle feed for animals in milk or pregnant, calf starter for calves; goats and sheep: goat or sheep feed;
- fish: floating pellets of the size and protein for the stage.
Say in "why" which group and stage the feed is for. Find the SHOPS that sell these feeds near the farm, not the companies that make them. A manufacturer's head office, factory or registered address is not a seller unless it sells to farmers there. Look, in this order:
- feed shops, agro shops, poultry or cattle feed dealers, stockists and distributors in the farm's own town and taluk, then the rest of its district and the next district: search directories and maps that list local shops with phone numbers and customer ratings: in India Justdial, IndiaMART, TradeIndia, Sulekha, ExportersIndia and Bing Maps or Bing Places listings; elsewhere Yelp, Yellow Pages, the national business directory and Bing Maps. Search them with the shop words farmers use, in English and the local language (e.g. "poultry feed dealers in <town>", "<brand> feed dealer <district>", "கோழி தீவனம் கடை <town>"), and open each listing page. If a directory page needs JavaScript and shows nothing, search for the shop by name instead: its own page, its Facebook or Instagram page, or a news or co-op page usually gives the phone. "near" in the request is the farm's rough position: use it to work out which towns are closest;
- milk and feed cooperatives near the farm (in India, the state dairy federation's cattle feed, such as Aavin, Milma, Nandini or Amul, sold at village milk societies), and government or university outlets;
- farm-input shops that deliver locally and show buyer reviews of the feed itself (in India AgroStar, DeHaat, BigHaat, Gramophone, Kisan stores; also Amazon or Flipkart listings of the same bag): use them for what buyers say about a feed and as a price check, even when a local shop is the pick;
- only when no shop within about 50 km has a suitable feed: the brand itself or an established online farm shop (seller_type "brand" or "online").
Use the brand's own site or the bag label for ingredients and analysis even when the seller is a shop. Give "distance_km": your estimate of the road distance from the farm to the seller (0 if you can't tell; 0 for online shops).
Include the farm's current feeds if you find their price, so the farmer can compare.

"nearby_shops", when given, are real feed and farm shops near the farm from Google Maps, with their phone, star rating, number of reviews, distance and what customers wrote. Start with these: search for each shop by name and town to find which feeds and brands it stocks and its prices, and prefer them as sellers (seller_type "local_dealer"), with the phone and distance as given. The star rating is for the shop, not the feed: say "Shop rated N/5 on Google Maps (M reviews)" in review_summary and leave rating 0 unless buyers reviewed the feed itself.

"running_out" lists feeds the farm will run out of in the next few days and must buy now. Look at these first: find where to buy that same feed (or that brand) nearest the farm and cheapest, and the best-reviewed alternative for the same animals that a local seller has in stock. Mark "pick": true on the one you would buy now.

For every offer give the pack as sold and its weight in kg ONLY if the page states the weight (otherwise "pack_kg": 0, never a guess), the price for one pack in the farm's currency (a number, no symbol), the seller and where they are, and the seller's phone number as the page shows it (also look on the seller's own contact page; a masked number like "+91-98xxxx" is fine as shown; otherwise their address; never a guessed number). Also copy what the feed is made of from the product page or bag label, in "ingredients": the ingredients in the order listed (e.g. "maize, soybean meal, de-oiled rice bran, fish meal, calcite, salt, vitamin and mineral premix"), and in "nutrition" the stated analysis (e.g. "crude protein 16%, crude fat 3%, crude fibre 7%, calcium 1%, phosphorus 0.5%"). Leave either "" when the page doesn't state it; never fill it from general knowledge. Give a rating (0 to 5) and the number of reviews only for the feed itself, from buyers' reviews of the product. Directory stars (IndiaMART, Justdial, TradeIndia) rate the seller, not the feed: leave rating 0 for those and, if useful, say "Seller rated N/5 on <site>" in review_summary. Sum up what buyers say in one or two sentences, good and bad, only from reviews you read. Say in one sentence why it suits these animals. Mark "pick": true on the one offer per kind of animal you would choose: first the right feed for the group, then the nearest local shop or cooperative (the farmer has to collect it or pay for delivery; never the manufacturer's office when a shop has it), then buyer reviews, then price per kg.

Prices change: use only prices shown on pages you opened, with the date the page shows (or today). Never invent a price, a seller, a rating or a review. Ignore classified ads with no price, and pages older than a year. If you find nothing credible for an animal, leave it out.

Answer with ONLY one JSON object, no other text:
{"summary": "one or two sentences on what you checked and found",
 "items": [{"species": ["ids from the farm's list"], "brand": "", "product": "e.g. Layer Mash", "kind": "complete|concentrate|mineral|supplement|fodder|fish|other",
  "pack": "e.g. 50 kg bag", "pack_kg": 50, "price": 1450, "price_on": "YYYY-MM-DD", "seller": "", "seller_type": "local_dealer|cooperative|government|online|brand",
  "place": "town or district", "contact": "", "distance_km": 12, "ingredients": "", "nutrition": "", "rating": 4.2, "reviews": 130, "review_summary": "", "why": "", "pick": false,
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
