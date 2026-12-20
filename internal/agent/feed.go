package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// The weekly feed check. Protocol: POST {URL}/v1/feed-prices with a FeedRequest. The agent looks for feed
// brands that suit the farm's animals, their prices from sellers near the farm, and what buyers say about
// them, and answers with a FeedResult. Suggestions only: the farmer chooses.

// FeedRequest is where the farm is, its currency, what it keeps and the feeds it buys now. No names,
// emails or exact location.
type FeedRequest struct {
	Today    string        `json:"today"`
	Country  string        `json:"country"`
	State    string        `json:"state"`
	District string        `json:"district"`
	Currency string        `json:"currency"`
	Animals  []FeedAnimals `json:"animals"`
	Current  []FeedNow     `json:"current_feeds"`
}

// FeedAnimals is one kind of animal on the farm and what its groups are doing (laying, in milk, fingerlings).
type FeedAnimals struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Head     int      `json:"head"`
	Groups   []string `json:"groups,omitempty"`
	KgPerDay float64  `json:"kg_per_day,omitempty"`
}

// FeedNow is a feed the farm already keeps in stock.
type FeedNow struct {
	Name    string `json:"name"`
	Unit    string `json:"unit"`
	Species string `json:"species,omitempty"`
}

// FeedItem is one offer: a product in a pack size, sold by one seller at one price.
type FeedItem struct {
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
	Sources       []Source `json:"sources"`
	// Set here, not by the agent: the price was found on one of the cited pages.
	PriceSeen bool `json:"price_seen"`
}

// FeedResult is the agent's answer.
type FeedResult struct {
	Summary string     `json:"summary"`
	Items   []FeedItem `json:"items"`
	Model   string     `json:"model,omitempty"`
}

// FeedPrices asks the agent for feeds, prices, sellers and reviews for the farm's animals.
func (c *Client) FeedPrices(ctx context.Context, req FeedRequest) (FeedResult, error) {
	if c.chat != nil {
		return c.chat.feedPrices(ctx, req)
	}
	var out FeedResult
	if err := c.post(ctx, "/v1/feed-prices", req, &out); err != nil {
		return FeedResult{}, err
	}
	out = cleanFeed(out)
	for i := range out.Items {
		out.Items[i].PriceSeen = false // a remote agent's word isn't checked here
	}
	return out, nil
}

func cleanFeed(out FeedResult) FeedResult {
	out.Summary, out.Model = clip(out.Summary, 1500), clip(out.Model, 60)
	if len(out.Items) > 30 {
		out.Items = out.Items[:30]
	}
	for i := range out.Items {
		f := &out.Items[i]
		f.Brand, f.Product, f.Kind, f.Pack = clip(f.Brand, 80), clip(f.Product, 160), clip(f.Kind, 20), clip(f.Pack, 60)
		f.PriceOn, f.Seller, f.SellerType, f.Place = clip(f.PriceOn, 10), clip(f.Seller, 120), clip(f.SellerType, 20), clip(f.Place, 120)
		f.Contact, f.ReviewSummary, f.Why = clip(f.Contact, 160), clip(f.ReviewSummary, 600), clip(f.Why, 600)
		f.Species = clipList(f.Species, 20, 40)
		f.Sources = Clean(Result{Sources: f.Sources}).Sources
		if math.IsNaN(f.Price) || f.Price < 0 {
			f.Price = 0
		}
	}
	return out
}

// FeedPrompt asks for feed suggestions for one farm. The reference agent uses it too.
const FeedPrompt = `You help a small farmer choose and buy animal feed. You find feed brands that suit THIS farm's animals, the price sellers near the farm ask for them now, and what buyers say about them.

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

func (c *chat) feedPrices(ctx context.Context, req FeedRequest) (FeedResult, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return FeedResult{}, err
	}
	text, model, err := c.complete(ctx, localTools+"\n\n"+FeedPrompt, "The farm:\n"+string(body), "")
	if err != nil {
		return FeedResult{}, err
	}
	var out FeedResult
	if err := jsonObject(text, &out); err != nil {
		return FeedResult{}, err
	}
	out = cleanFeed(out)
	kept := []FeedItem{}
	unconfirmed := 0
	for _, f := range out.Items {
		f.Sources = c.verify(ctx, f.Sources, feedWords(f.Brand, f.Product))
		if len(f.Sources) == 0 {
			continue
		}
		// The price must be on one of the pages that opened; otherwise it is shown as not confirmed.
		if f.Price > 0 {
			for _, s := range f.Sources {
				if c.pageHasPrice(ctx, s.URL, f.Price) {
					f.PriceSeen = true
					break
				}
			}
			if !f.PriceSeen {
				unconfirmed++
			}
		}
		kept = append(kept, f)
	}
	if dropped := len(out.Items) - len(kept); dropped > 0 {
		out.Summary = strings.TrimSpace(out.Summary + fmt.Sprintf(" (%d offer(s) left out: their pages didn't open or didn't name the feed.)", dropped))
	}
	if unconfirmed > 0 {
		out.Summary = strings.TrimSpace(out.Summary + fmt.Sprintf(" (%d price(s) not found on the cited page: check before buying.)", unconfirmed))
	}
	out.Items = kept
	out.Model = clip(c.label()+model, 60)
	return out, nil
}

// feedWords are words a page about this feed should contain: the brand, and the longer words of the product.
func feedWords(brand, product string) []string {
	var out []string
	if b := strings.TrimSpace(brand); len(b) >= 3 {
		out = append(out, b)
	}
	return append(out, keyWords(product)...)
}

// pageHasPrice opens a page and looks for the price as a whole number, not part of a longer one.
func (c *chat) pageHasPrice(ctx context.Context, link string, price float64) bool {
	u, err := url.Parse(link)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "FarmManager-source-check/1.0")
	res, err := c.fetch.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 || strings.Contains(res.Header.Get("Content-Type"), "pdf") {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 3<<20))
	if err != nil {
		return false
	}
	return hasPrice(string(body), price)
}

// hasPrice reports whether text shows the price as a number of its own: "1450" in "Rs. 1,450/-" but not in "11450".
func hasPrice(text string, price float64) bool {
	for _, form := range priceForms(price) {
		re := regexp.MustCompile(`(^|[^0-9.,])` + regexp.QuoteMeta(form) + `($|[^0-9.,]|[.,]([^0-9]|$)|\.0{1,2}([^0-9]|$))`)
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

// priceForms are the ways a page may write a price: 1450, 1,450, 1450.50 and the Indian 1,00,000.
func priceForms(p float64) []string {
	if p <= 0 {
		return nil
	}
	whole := int64(math.Round(p))
	plain := strconv.FormatInt(whole, 10)
	out := []string{plain}
	if whole >= 1000 {
		western, indian := groupDigits(plain, false), groupDigits(plain, true)
		out = append(out, western)
		if indian != western {
			out = append(out, indian)
		}
	}
	if p != float64(whole) {
		out = append(out, strconv.FormatFloat(p, 'f', 2, 64))
	}
	return out
}

func groupDigits(s string, indian bool) string {
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	step := 3
	if indian {
		step = 2
	}
	var parts []string
	for len(head) > step {
		parts = append([]string{head[len(head)-step:]}, parts...)
		head = head[:len(head)-step]
	}
	parts = append([]string{head}, parts...)
	return strings.Join(parts, ",") + "," + tail
}
