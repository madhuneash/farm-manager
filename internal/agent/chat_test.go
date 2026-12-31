package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The page check refuses private addresses, so the tests use a fetcher that may reach the test server.
func testChat(t *testing.T, model http.HandlerFunc) (*Client, *httptest.Server) {
	t.Helper()
	pages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lsd-news":
			fmt.Fprint(w, "<html>Lumpy skin disease cases confirmed in Coimbatore district by the animal husbandry department</html>")
		case "/unrelated":
			fmt.Fprint(w, "<html>Weather is sunny</html>")
		case "/circular.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			fmt.Fprint(w, "%PDF-1.4")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(pages.Close)
	srv := httptest.NewServer(model)
	t.Cleanup(srv.Close)
	c, err := NewChat(srv.URL+"/v1", "k3y", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	c.chat.fetch = &http.Client{}
	return c, pages
}

func modelReplying(t *testing.T, seen *map[string]any, reply func(user string) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k3y" {
			http.Error(w, `{"error":{"message":"bad key"}}`, 401)
			return
		}
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"hermes-agent"}]}`)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		if seen != nil {
			*seen = req
		}
		msgs := req["messages"].([]any)
		user := msgs[1].(map[string]any)["content"]
		text, _ := user.(string)
		if parts, ok := user.([]any); ok {
			text = parts[0].(map[string]any)["text"].(string)
		}
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": reply(text)}}}})
		w.Write(out)
	}
}

func TestLocalWatchChecksSources(t *testing.T) {
	var seen map[string]any
	var pagesURL string
	c, pages := testChat(t, modelReplying(t, &seen, func(user string) string {
		if !strings.Contains(user, `"district":"Coimbatore"`) {
			t.Errorf("farm details missing from the prompt: %s", user)
		}
		return "<think>searching…</think>Here it is:\n```json\n" + fmt.Sprintf(`{"summary":"Checked TN news.","alerts":[
 {"disease":"Lumpy skin disease (LSD)","species":["cattle"],"level":"alert","place":"Coimbatore","scope":"district","reported_on":"2026-12-10","summary":"12 cases","advice":"Vaccinate","vaccine_ids":["lsd"],"sources":[{"title":"News","url":"%[1]s/lsd-news"},{"title":"Made up","url":"%[1]s/missing"}]},
 {"disease":"African swine fever","species":["pig"],"level":"warn","place":"Kerala","scope":"state","reported_on":"2026-12-01","summary":"x","advice":"y","sources":[{"title":"Wrong page","url":"%[1]s/unrelated"}]},
 {"disease":"Haemorrhagic septicaemia","species":["cattle"],"level":"warn","place":"Thanjavur","scope":"neighbouring","reported_on":"2026-12-05","summary":"x","advice":"y","sources":[{"title":"Circular","url":"%[1]s/circular.pdf"}]}],
 "checked":[{"title":"Dept","url":"%[1]s/lsd-news"},{"title":"Gone","url":"%[1]s/missing"}]}`, pagesURL) + "\n```"
	}))
	pagesURL = pages.URL
	res, err := c.Watch(context.Background(), WatchRequest{Country: "IN", State: "Tamil Nadu", District: "Coimbatore", Today: "2026-12-19"})
	if err != nil {
		t.Fatal(err)
	}
	if seen["model"] != "hermes-agent" || seen["stream"] != false {
		t.Errorf("request: %v", seen)
	}
	if len(res.Alerts) != 2 {
		t.Fatalf("want LSD and HS kept, ASF dropped: %+v", res.Alerts)
	}
	if a := res.Alerts[0]; a.Disease != "Lumpy skin disease (LSD)" || len(a.Sources) != 1 || !strings.HasSuffix(a.Sources[0].URL, "/lsd-news") {
		t.Errorf("LSD sources: %+v", a.Sources)
	}
	if len(res.Checked) != 1 {
		t.Errorf("checked: %+v", res.Checked)
	}
	if !strings.Contains(res.Summary, "1 report(s) left out") || res.Model != "local: hermes-agent" {
		t.Errorf("summary %q model %q", res.Summary, res.Model)
	}
}

func TestLocalAdviceAndPlant(t *testing.T) {
	var pagesURL string
	var seen map[string]any
	c, pages := testChat(t, modelReplying(t, &seen, func(user string) string {
		if strings.Contains(user, "photo") {
			return `{"is_plant":true,"matches":[{"common_name":"Snake plant","scientific_name":"Dracaena trifasciata","confidence":1.4,"why":"stiff upright leaves"}],"health":"fine",
			 "care":{"name":"Snake plant","water_days":[14,21]},"sources":[{"title":"x","url":"` + pagesURL + `/missing"}]}`
		}
		return `{"summary":"Water less.","watering":{"advice":"every 3 days","interval_days":3,"litres_per_m2":4},"sources":[{"title":"x","url":"` + pagesURL + `/missing"}]}`
	}))
	pagesURL = pages.URL
	adv, err := c.Ask(context.Background(), Request{Plot: PlotInfo{Crop: "tomato"}})
	if err != nil {
		t.Fatal(err)
	}
	if adv.Summary != "Water less." || adv.Watering.IntervalDays != 3 || len(adv.Sources) != 0 {
		t.Errorf("advice: %+v", adv)
	}
	pl, err := c.Plant(context.Background(), PlantRequest{ImageBase64: "aGk=", MediaType: "image/jpeg", Country: "IN", Season: "tropical"})
	if err != nil {
		t.Fatal(err)
	}
	if !pl.IsPlant || pl.Matches[0].Confidence != 1 || pl.Care == nil || pl.Care.Name != "Snake plant" {
		t.Errorf("plant: %+v", pl)
	}
	content := seen["messages"].([]any)[1].(map[string]any)["content"].([]any)
	if img := content[1].(map[string]any)["image_url"].(map[string]any)["url"].(string); img != "data:image/jpeg;base64,aGk=" {
		t.Errorf("image sent as %q", img)
	}
}

func TestLocalModelErrors(t *testing.T) {
	c, _ := testChat(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"m"}]}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"Sorry, I can't search right now."}}]}`)
	})
	if _, err := c.Watch(context.Background(), WatchRequest{}); err == nil || !strings.Contains(err.Error(), "expected format") {
		t.Errorf("want a format error, got %v", err)
	}
	c.chat.key = "wrong"
	bad, _ := testChat(t, modelReplying(t, nil, func(string) string { return "{}" }))
	bad.chat.key = "wrong"
	if _, err := bad.Ask(context.Background(), Request{}); err == nil || !strings.Contains(err.Error(), "check the key") {
		t.Errorf("want a key error, got %v", err)
	}
	if _, err := NewChat("ftp://x", "", "", 0); err == nil {
		t.Error("bad URL accepted")
	}
}

func TestPublicFetcherRefusesHomeNetwork(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "secret") }))
	defer srv.Close()
	if _, err := publicFetcher().Get(srv.URL); err == nil {
		t.Fatal("fetched a loopback address")
	}
	for _, ip := range []string{"10.0.0.5", "192.168.1.1", "169.254.169.254", "127.0.0.1"} {
		c := &chat{fetch: publicFetcher()}
		if c.pageMentions(context.Background(), "http://"+net.JoinHostPort(ip, "80")+"/", nil) {
			t.Errorf("%s allowed", ip)
		}
	}
}

func TestKeyWords(t *testing.T) {
	got := strings.Join(keyWords("Lumpy skin disease (LSD)", "Haemorrhagic septicaemia"), ",")
	if got != "LSD,Lumpy,Haemorrhagic,septicaemia" {
		t.Errorf("got %s", got)
	}
}

func TestLocalBenefitsChecksSources(t *testing.T) {
	var pagesURL string
	c, pages := testChat(t, modelReplying(t, nil, func(user string) string {
		if !strings.Contains(user, `"crops":["Tomato"]`) {
			t.Errorf("crops missing from the prompt: %s", user)
		}
		return fmt.Sprintf(`{"summary":"Checked the district site.","items":[
		 {"title":"Free lumpy skin disease vaccination camp","kind":"vaccination_camp","species":["cow"],"place":"Coimbatore","ends_on":"2026-12-30","sources":[{"title":"News","url":"%[1]s/lsd-news"}]},
		 {"title":"Made-up tractor subsidy","kind":"subsidy","sources":[{"title":"x","url":"%[1]s/unrelated"}]}]}`, pagesURL)
	}))
	pagesURL = pages.URL
	res, err := c.Benefits(context.Background(), WatchRequest{Country: "IN", District: "Coimbatore", Crops: []string{"Tomato"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || res.Items[0].Kind != "vaccination_camp" || !strings.Contains(res.Summary, "1 item(s) left out") {
		t.Errorf("benefits: %+v", res)
	}
}

func TestLocalFeedChecksSourcesAndPrices(t *testing.T) {
	pages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/aavin":
			fmt.Fprint(w, "<html>Aavin Cattle Feed 50 kg bag: Rs. 1,450/- at our Thanjavur outlet</html>")
		case "/brandx":
			fmt.Fprint(w, "<html>BrandX Dairy Pellets, call for price. Pack 11450 grams.</html>")
		case "/unrelated":
			fmt.Fprint(w, "<html>Weather is sunny</html>")
		default:
			http.NotFound(w, r)
		}
	}))
	defer pages.Close()
	c, _ := testChat(t, modelReplying(t, nil, func(user string) string {
		if !strings.Contains(user, `"currency":"INR"`) || !strings.Contains(user, `"groups":["2 lactating"]`) {
			t.Errorf("farm details missing from the prompt: %s", user)
		}
		return fmt.Sprintf(`{"summary":"Checked dealers.","items":[
		 {"species":["cow"],"brand":"Aavin","product":"Cattle Feed","pack":"50 kg bag","pack_kg":50,"price":1450,"pick":true,"sources":[{"title":"Aavin","url":"%[1]s/aavin"}]},
		 {"species":["cow"],"brand":"BrandX","product":"Dairy Pellets","pack":"70 kg","pack_kg":70,"price":1450,"sources":[{"title":"X","url":"%[1]s/brandx"}]},
		 {"species":["cow"],"brand":"Fake","product":"Made-up Mash","price":999,"sources":[{"title":"x","url":"%[1]s/unrelated"}]}]}`, pages.URL)
	}))
	res, err := c.FeedPrices(context.Background(), FeedRequest{Country: "IN", District: "Thanjavur", Currency: "INR",
		Animals: []FeedAnimals{{ID: "cow", Name: "Cow", Head: 2, Groups: []string{"2 lactating"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 2 {
		t.Fatalf("the offer whose page doesn't name it is dropped: %+v", res.Items)
	}
	if !res.Items[0].PriceSeen || res.Items[1].PriceSeen {
		t.Errorf("price seen only where the page shows it as a number of its own: %+v", res.Items)
	}
	if !strings.Contains(res.Summary, "1 offer(s) left out") || !strings.Contains(res.Summary, "1 price(s) not found") {
		t.Errorf("summary: %q", res.Summary)
	}
}

func TestHasPrice(t *testing.T) {
	cases := []struct {
		text  string
		price float64
		want  bool
	}{
		{"Rs. 1,450/-", 1450, true},
		{"₹1450 per bag", 1450, true},
		{"price 11450", 1450, false},
		{"1450.5 kg", 1450, false},
		{"MRP ₹1,00,000.", 100000, true},
		{"Price: 95.", 95, true},
		{"195 rupees", 95, false},
		{"₹ 1,450.00", 1450, true},
	}
	for _, c := range cases {
		if got := hasPrice(c.text, c.price); got != c.want {
			t.Errorf("hasPrice(%q, %v) = %v", c.text, c.price, got)
		}
	}
}

func TestFitFeedDropsBroilerFeedForBreeders(t *testing.T) {
	req := FeedRequest{Animals: []FeedAnimals{{ID: "chicken", Groups: []string{"19 breeders (kept to breed from, not broilers or layers), growing, 9 weeks old"}}}}
	out := fitFeed(FeedResult{Summary: "Found three.", Items: []FeedItem{
		{Species: []string{"chicken"}, Brand: "Suguna", Product: "Broiler Finisher Delite"},
		{Species: []string{"chicken"}, Brand: "Krishi", Product: "Nattukozhi Grower"},
		{Species: []string{"chicken"}, Product: "Broiler Pre Starter"},
		{Species: []string{"chicken"}, Seller: "Local shop", Product: "Broiler Breeder Grower Mash"},
	}}, req)
	if len(out.Items) != 2 || out.Items[0].Brand != "Krishi" || out.Items[1].Seller != "Local shop" || !strings.Contains(out.Summary, "2 broiler feed(s) left out") {
		t.Errorf("breeders: %+v", out)
	}
	req.Animals[0].Groups = append(req.Animals[0].Groups, "200 broilers (raised for meat, sold young), growing")
	out = fitFeed(FeedResult{Items: []FeedItem{{Species: []string{"chicken"}, Product: "Broiler Finisher"}}}, req)
	if len(out.Items) != 1 {
		t.Errorf("a farm with broilers keeps broiler feed: %+v", out)
	}
}

func TestFeedPriceCeiling(t *testing.T) {
	req := FeedRequest{Currency: "INR"}
	out := fitFeed(FeedResult{Items: []FeedItem{{Species: []string{"chicken"}, Kind: "complete", PackKg: 50, Price: 17500, PriceSeen: true, Pick: true}}}, req)
	if it := out.Items[0]; it.Price != 0 || it.Pick || !strings.Contains(it.ReviewSummary, "listing error") {
		t.Errorf("a lone 350 a kg feed price is kept: %+v", it)
	}
	out = fitFeed(FeedResult{Items: []FeedItem{{Species: []string{"chicken"}, Kind: "complete", PackKg: 50, Price: 2350}}}, req)
	if out.Items[0].Price != 2350 {
		t.Errorf("a normal price is dropped: %+v", out.Items[0])
	}
}

func TestSaneFeedPrices(t *testing.T) {
	out := fitFeed(FeedResult{Items: []FeedItem{
		{Species: []string{"chicken"}, Brand: "Krishi", PackKg: 50, Price: 2350, Pick: true},
		{Species: []string{"chicken"}, Brand: "Shresta", PackKg: 50, Price: 2150},
		{Species: []string{"chicken"}, Brand: "RGS", PackKg: 50, Price: 17500, PriceSeen: true, Pick: true},
	}}, FeedRequest{Animals: []FeedAnimals{{ID: "chicken"}}})
	r := out.Items[2]
	if r.Price != 0 || r.PriceSeen || r.Pick || !strings.Contains(r.ReviewSummary, "looks wrong") || out.Items[0].Price != 2350 {
		t.Errorf("%+v", out.Items)
	}
}

// Links come from a model, so they must never reach the farmer's own computers.
func TestOnlyPublicAddressesAreOpened(t *testing.T) {
	for _, a := range []string{"127.0.0.1", "10.0.0.4", "192.168.1.1", "172.20.0.1", "169.254.1.1", "100.64.0.1", "100.101.102.103", "::1", "fd7a:115c:a1e0::1", "0.0.0.0", "::ffff:100.64.0.1", ""} {
		if publicIP(net.ParseIP(a)) {
			t.Errorf("%q would be opened", a)
		}
	}
	for _, a := range []string{"8.8.8.8", "100.63.0.1", "100.128.0.1", "2606:4700::1111"} {
		if !publicIP(net.ParseIP(a)) {
			t.Errorf("%q would be refused", a)
		}
	}
}

func TestThinkingIsNotShown(t *testing.T) {
	for in, want := range map[string]string{
		"Paid.":                            "Paid.",
		"<think>hm</think>Paid.":           "Paid.",
		"Paid.\n</think>\n\nPaid.":         "Paid.", // no opening mark, and the answer said twice
		"<think>a</think>b</think> Paid. ": "Paid.",
		"Paid.\n</think>":                  "Paid.", // nothing after it: better than no answer
		"<think>only thinking</think>":     "",
	} {
		if got := answerOf(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}
