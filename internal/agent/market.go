package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The weekly look at selling prices. Protocol: POST {URL}/v1/market-prices with a MarketRequest. The agent looks up what
// the farm's eggs, milk, animals and crops sell for at markets near it, and answers with a MarketResult.

// MarketRequest says where the farm is and what it sells. No names, emails or exact location.
type MarketRequest struct {
	Today    string        `json:"today"`
	Country  string        `json:"country"`
	State    string        `json:"state"`
	District string        `json:"district"`
	Currency string        `json:"currency"`
	Items    []MarketThing `json:"items"`
}

// MarketThing is one thing the farm sells.
type MarketThing struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Unit string `json:"unit"` // egg | litre | kg
}

// MarketPrice is one price as a page shows it. Per is how many of the item's unit the price is for: 100 for a quintal
// of tomatoes or 100 eggs.
type MarketPrice struct {
	Item    string   `json:"item"`
	Price   float64  `json:"price"`
	Low     float64  `json:"low"`
	High    float64  `json:"high"`
	Per     float64  `json:"per"`
	Unit    string   `json:"quantity,omitempty"` // the page's own word for what the price is for: bushel, quintal, tonne
	Market  string   `json:"market"`
	PriceOn string   `json:"price_on"`
	Sources []Source `json:"sources"`
}

// MarketResult is the agent's answer.
type MarketResult struct {
	Summary string        `json:"summary"`
	Prices  []MarketPrice `json:"prices"`
}

// MarketPrices asks the agent what the farm's products sell for nearby.
func (c *Client) MarketPrices(ctx context.Context, req MarketRequest) (MarketResult, error) {
	var out MarketResult
	var err error
	if c.chat != nil {
		out, err = c.chat.marketPrices(ctx, req)
	} else {
		err = c.post(ctx, "/v1/market-prices", req, &out)
	}
	if err != nil {
		return MarketResult{}, err
	}
	return cleanMarket(out, req), nil
}

// cleanMarket keeps well-formed prices for things that were asked about, each with a page and a date.
func cleanMarket(out MarketResult, req MarketRequest) MarketResult {
	asked, country, units, names := map[string]bool{}, map[string]bool{}, map[string]string{}, map[string]string{}
	for _, i := range req.Items {
		asked[i.ID], units[i.ID], names[i.ID] = true, i.Unit, i.Name
		country[i.ID] = strings.HasPrefix(i.Name, "Country ")
	}
	out.Summary = clip(out.Summary, 1000)
	kept := []MarketPrice{}
	for _, p := range out.Prices {
		p.Market, p.PriceOn = clip(p.Market, 80), clip(p.PriceOn, 10)
		p.Sources = Clean(Result{Sources: p.Sources}).Sources
		if p.Per <= 0 || math.IsNaN(p.Per) {
			p.Per = 1
		}
		if units[p.Item] == "kg" {
			per, known := kilosIn(p, names[p.Item])
			if !known {
				continue // a price for a box or a bunch says nothing about a kilo
			}
			p.Per = per
		}
		if !asked[p.Item] || p.Price <= 0 || math.IsNaN(p.Price) || p.Per > 1000 || len(p.PriceOn) != 10 || len(p.Sources) == 0 || len(kept) >= 60 {
			continue
		}
		// A broiler sells for far less than a country bird: its price would mislead.
		if country[p.Item] && strings.Contains(strings.ToLower(p.Market+" "+p.Sources[0].Title+" "+p.Sources[0].URL), "broiler") {
			continue
		}
		kept = append(kept, p)
	}
	out.Prices = kept
	return out
}

var (
	quantityWords = regexp.MustCompile(`(?i)\b(bushels?|bu|cwt|hundredweight|quintals?|short tons?|metric tons?|tonnes?|tons?|t|mt|lbs?|pounds?|kgs?|kilos?|kilograms?)\b`)
	quantityCount = regexp.MustCompile(`^\D{0,4}(\d+(?:\.\d+)?)`)
)

// bushels are the kilos in a bushel, which differ by crop.
var bushels = []struct {
	crop  string
	kilos float64
}{{"maize", 25.4}, {"corn", 25.4}, {"sorghum", 25.4}, {"rye", 25.4}, {"wheat", 27.216}, {"soy", 27.216}, {"potato", 27.216}, {"barley", 21.772}, {"oat", 14.515}}

// kilosIn is how many kilos a price is for, worked out from the page's own word, since a model easily leaves a bushel as
// one. Without a word its own number stands.
func kilosIn(p MarketPrice, crop string) (float64, bool) {
	said := strings.ToLower(strings.TrimSpace(p.Unit))
	if said == "" {
		if !strings.Contains(strings.ToLower(p.Market+" "+p.page()), "bushel") {
			return p.Per, true
		}
		said = "bushel"
	}
	word := strings.ToLower(quantityWords.FindString(said))
	count := 1.0
	if m := quantityCount.FindStringSubmatch(said); m != nil {
		if n, err := strconv.ParseFloat(m[1], 64); err == nil && n > 0 {
			count = n
		}
	}
	switch strings.TrimSuffix(word, "s") {
	case "":
		return 0, false
	case "kg", "kilo", "kilogram":
		if count == 1 {
			return p.Per, true // "kg" with 100 for a quintal
		}
		return count, true
	case "quintal":
		return 100 * count, true
	case "tonne", "metric ton", "t", "mt":
		return 1000 * count, true
	case "short ton":
		return 907.185 * count, true
	case "ton":
		if p.Per > 1 {
			return p.Per, true
		}
		return 1000 * count, true
	case "cwt", "hundredweight":
		return 45.359 * count, true
	case "lb", "pound":
		return 0.4536 * count, true
	}
	for _, b := range bushels { // a bushel
		if strings.Contains(strings.ToLower(crop), b.crop) {
			return b.kilos * count, true
		}
	}
	return 0, false
}

// page is the first page's name and address.
func (p MarketPrice) page() string {
	if len(p.Sources) == 0 {
		return ""
	}
	return p.Sources[0].Title + " " + p.Sources[0].URL
}

// MarketPrompt asks for selling prices. The reference agent uses it too.
const MarketPrompt = `You help a small farmer get a fair price. You find what the farm's products SELL for now at markets near the farm: what a farmer or trader gets, not what a shop charges for packed goods.

You get the farm's country, state and district, today's date, its currency and the items it sells. Each item has an id, a name and its unit (egg, litre or kg).

For each item find one to three recent prices, nearest the farm first:
- crops: the daily market (mandi) price at the farm's own district or the next one. In India use the modal price from Agmarknet (agmarknet.gov.in), eNAM, the state's agricultural marketing site, or sites that republish them such as commodityonline.com, napanta.com and kisandeals.com, and the farmers' markets (Uzhavar Sandhai) in Tamil Nadu;
- eggs: in India the NECC daily price for the nearest zone (Namakkal, Chennai, Hyderabad, Bengaluru). It is for ordinary white eggs: use it for chicken eggs only when the item doesn't say country eggs, and say so in the summary;
- live birds, goats, sheep, pigs and rabbits: the live weight price for a kg at the farm, from a local market report or recent news. Country chicken and broiler are different prices: never give one for the other;
- milk: what the nearest dairy cooperative (Aavin, Milma, Nandini, Amul and others) pays the farmer for a litre;
- fish: the wholesale price for a kg at the nearest fish market.

Give the price exactly as the page shows it in "price", and in "per" how many units it is for: 100 when a page gives rupees for a quintal of a crop or for 100 eggs, 20 for a maund of 20 kg, 1000 for a tonne, otherwise 1. In "quantity" copy the page's own word for what the price is for: kg, quintal, tonne, bushel, cwt, lb, 100 eggs, litre. Give the lowest and highest price for the same quantity in "low" and "high" when the page has them, otherwise 0. "price_on" is the date the page gives for the price. Use only prices from pages you opened, not older than 30 days, and never guess or work out a price. Leave out an item when you find nothing.

Answer with ONLY one JSON object, no other text:
{"summary": "one or two sentences on what you found",
 "prices": [{"item": "the item's id", "price": 2400, "low": 2000, "high": 2800, "per": 100, "quantity": "quintal", "market": "market and town", "price_on": "YYYY-MM-DD", "sources": [{"title": "", "url": ""}]}]}`

func (c *chat) marketPrices(ctx context.Context, req MarketRequest) (MarketResult, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return MarketResult{}, err
	}
	text, _, err := c.complete(ctx, localTools+"\n\n"+MarketPrompt, "The farm:\n"+string(body))
	if err != nil {
		return MarketResult{}, err
	}
	var out MarketResult
	if err := jsonObject(text, &out); err != nil {
		return MarketResult{}, err
	}
	// The price must be on one of the pages named, or it isn't shown to the farmer at all.
	kept := []MarketPrice{}
	for _, p := range cleanMarket(out, req).Prices {
		for _, s := range p.Sources {
			if c.pageHasPrice(ctx, s.URL, p.Price) {
				p.Sources = []Source{s}
				kept = append(kept, p)
				break
			}
		}
	}
	if n := len(out.Prices) - len(kept); n > 0 {
		out.Summary = strings.TrimSpace(out.Summary + fmt.Sprintf(" (%d price(s) left out: not found on the page named.)", n))
	}
	out.Prices = kept
	return out, nil
}
