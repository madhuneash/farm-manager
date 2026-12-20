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
	"sort"
	"strconv"
	"strings"
)

// The weekly feed check. Protocol: POST {URL}/v1/feed-prices with a FeedRequest. The agent looks for feed
// brands that suit the farm's animals, their prices from sellers near the farm, and what buyers say about
// them, and answers with a FeedResult. Suggestions only: the farmer chooses.

// FeedRequest is where the farm is, its currency, what it keeps and the feeds it buys now. No names,
// emails or exact location.
type FeedRequest struct {
	Today    string `json:"today"`
	Country  string `json:"country"`
	State    string `json:"state"`
	District string `json:"district"`
	// Near is the farm's rough position ("10.8, 79.2", about 10 km), so local shops can be found. Empty if not set.
	Near     string        `json:"near,omitempty"`
	Currency string        `json:"currency"`
	Animals  []FeedAnimals `json:"animals"`
	Current  []FeedNow     `json:"current_feeds"`
	// RunningOut lists feeds the farm will run out of within a few days: find where to buy them first.
	RunningOut []FeedLow `json:"running_out,omitempty"`
	// Shops are feed and farm shops near the farm from Google Maps, with ratings and phone numbers (empty without a key).
	Shops []FeedShop `json:"nearby_shops,omitempty"`
}

// FeedShop is a shop near the farm as Google Maps lists it.
type FeedShop struct {
	Name       string   `json:"name"`
	Address    string   `json:"address"`
	Phone      string   `json:"phone,omitempty"`
	Rating     float64  `json:"rating,omitempty"`
	Reviews    int      `json:"reviews,omitempty"`
	DistanceKm float64  `json:"distance_km"`
	For        []string `json:"for"`
	Said       []string `json:"customers_said,omitempty"`
}

// FeedLow is a feed about to run out: what it is, for which animals, and how long it lasts.
type FeedLow struct {
	Name     string  `json:"name"`
	Species  string  `json:"species,omitempty"`
	DaysLeft float64 `json:"days_left"`
	PerDay   float64 `json:"use_per_day"`
	Unit     string  `json:"unit"`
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
	DistanceKm    float64  `json:"distance_km"` // rough road distance from the farm, 0 = not known
	Ingredients   string   `json:"ingredients"` // as the product page or bag label lists them
	Nutrition     string   `json:"nutrition"`   // the stated analysis: crude protein, fat, fibre...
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
		out, err := c.chat.feedPrices(ctx, req)
		if err != nil {
			return out, err
		}
		return fitFeed(out, req), nil
	}
	var out FeedResult
	if err := c.post(ctx, "/v1/feed-prices", req, &out); err != nil {
		return FeedResult{}, err
	}
	out = cleanFeed(out)
	for i := range out.Items {
		out.Items[i].PriceSeen = false // a remote agent's word isn't checked here
	}
	return fitFeed(out, req), nil
}

// fitFeed drops broiler feed suggested for poultry with no broilers or meat birds (breeders or layers fed it
// get fat and lay and breed worse), whatever the agent said, and says so in the summary.
func fitFeed(out FeedResult, req FeedRequest) FeedResult {
	meat := map[string]bool{}
	known := map[string]bool{}
	for _, a := range req.Animals {
		known[a.ID] = true
		for _, g := range a.Groups {
			g = strings.ToLower(g)
			// The server words groups as "broilers (raised for meat...)", "dual-purpose", "being grown out".
			if strings.Contains(g, "raised for meat") || strings.Contains(g, "grown out") || strings.Contains(g, "dual") {
				meat[a.ID] = true
			}
		}
		if len(a.Groups) == 0 {
			meat[a.ID] = true // nothing known about the group: don't second-guess
		}
	}
	kept := out.Items[:0]
	dropped := 0
	for _, it := range out.Items {
		// "Broiler breeder" feed is for the parent birds that lay hatching eggs: right for breeders, not meat feed.
		name := strings.ToLower(it.Brand + " " + it.Product + " " + it.Pack)
		broiler := strings.Contains(name, "broiler") && !strings.Contains(name, "breeder")
		wrong := broiler && len(it.Species) > 0
		for _, sp := range it.Species {
			if !known[sp] || meat[sp] {
				wrong = false
			}
		}
		if wrong {
			dropped++
			continue
		}
		kept = append(kept, it)
	}
	out.Items = kept
	saneFeedPrices(out.Items, req.Currency)
	if dropped > 0 {
		out.Summary = strings.TrimSpace(out.Summary + fmt.Sprintf(" %d broiler feed(s) left out: your birds are not broilers.", dropped))
	}
	return out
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
		f.Ingredients, f.Nutrition = clip(f.Ingredients, 800), clip(f.Nutrition, 400)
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

// saneFeedPrices clears a price far above the other feeds for the same animals (a listing that quotes a
// per-kg price as a bag price, or the other way round): more than three times the middle per-kg price of
// the others. The offer stays, marked "ask the seller", with the reason.
// maxFeedPerKg is far above what any bagged animal feed costs a kg in that currency: a listed price over it is a listing error
// (a supplement price, a per-bag price shown per kg). Currencies not listed get no ceiling.
var maxFeedPerKg = map[string]float64{"INR": 150, "USD": 5, "EUR": 5, "GBP": 4, "AUD": 7, "CAD": 6, "NZD": 7, "PKR": 500, "BDT": 250,
	"LKR": 600, "NPR": 250, "KES": 300, "NGN": 3000, "PHP": 250, "IDR": 60000, "ZAR": 60, "MYR": 15, "THB": 120, "VND": 80000}

func saneFeedPrices(items []FeedItem, currency string) {
	perKg := func(it FeedItem) float64 {
		if it.Price <= 0 || it.PackKg <= 0 {
			return 0
		}
		return it.Price / it.PackKg
	}
	for i := range items {
		me := perKg(items[i])
		if me == 0 {
			continue
		}
		if ceil := maxFeedPerKg[strings.ToUpper(currency)]; ceil > 0 && me > ceil && items[i].Kind != "supplement" && items[i].Kind != "mineral" {
			items[i].ReviewSummary = strings.TrimSpace(fmt.Sprintf("The listed price (%.0f for %.0f kg, %.0f a kg) is far above what feed costs: probably a listing error, so ask the seller. %s",
				items[i].Price, items[i].PackKg, me, items[i].ReviewSummary))
			items[i].Price, items[i].PriceSeen, items[i].Pick = 0, false, false
			continue
		}
		var others []float64
		for j, o := range items {
			if j != i && sameAnimals(o.Species, items[i].Species) {
				if k := perKg(o); k > 0 {
					others = append(others, k)
				}
			}
		}
		if len(others) == 0 {
			continue
		}
		sort.Float64s(others)
		mid := others[len(others)/2]
		if len(others)%2 == 0 {
			mid = (others[len(others)/2-1] + others[len(others)/2]) / 2
		}
		if me > 3*mid {
			items[i].ReviewSummary = strings.TrimSpace(fmt.Sprintf("The listed price (%.0f for %.0f kg, %.0f a kg) looks wrong next to the others (about %.0f a kg): ask the seller. %s",
				items[i].Price, items[i].PackKg, me, mid, items[i].ReviewSummary))
			items[i].Price, items[i].PriceSeen, items[i].Pick = 0, false, false
		}
	}
}

func sameAnimals(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}
