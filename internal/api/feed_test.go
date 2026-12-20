package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
)

func TestFeedPriceCheck(t *testing.T) {
	// A stand-in agent that suggests two feeds and records what it was sent.
	var mu sync.Mutex
	var got map[string]any
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/feed-prices" {
			http.NotFound(w, r)
			return
		}
		mu.Lock()
		json.NewDecoder(r.Body).Decode(&got)
		mu.Unlock()
		src := []map[string]any{{"title": "Dealer", "url": "https://example.com/feed"}}
		json.NewEncoder(w).Encode(map[string]any{"summary": "TEST: two layer feeds",
			"items": []map[string]any{
				{"species": []string{"chicken"}, "brand": "TestBrand", "product": "Layer Mash", "kind": "complete", "pack": "50 kg bag", "pack_kg": 50,
					"price": 1750, "seller": "TEST agro shop", "seller_type": "local_dealer", "place": "Thanjavur", "rating": 4.4, "reviews": 80,
					"review_summary": "TEST: good shell quality", "why": "Calcium for laying hens", "pick": true, "sources": src},
				{"species": []string{"chicken"}, "brand": "OtherBrand", "product": "Layer Pellets", "kind": "complete", "pack": "25 kg", "pack_kg": 25,
					"price": 950, "seller": "TEST online shop", "seller_type": "online", "sources": src}}})
	}))
	defer fake.Close()

	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ag, _ := agent.New(fake.URL, "")
	s := &Server{Accounts: account.New(conn), Farms: farm.New(conn), Agent: ag}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	c := newClient(t, ts)
	c.do("POST", "/api/auth/register", map[string]string{"email": "feed@x.com", "name": "Feed Test", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "Hens", "country": "IN", "region": "Tamil Nadu", "currency": "INR", "species": []string{"chicken"}}, true)
	base := "/api/farms/" + f["id"].(string)
	c.do("PUT", base+"/land", map[string]any{"total_area_m2": 4047, "area_unit": "acre", "district": "Thanjavur"}, true)

	// No animals yet: nothing to look for.
	if code, r := c.do("POST", base+"/feed/check", map[string]any{}, true); code != 400 || !strings.Contains(r["error"].(string), "animals") {
		t.Errorf("no animals: %d %v", code, r)
	}
	if code, b := c.do("POST", base+"/batches", map[string]any{"species_id": "chicken", "live_count": 120, "purpose": "layers", "stage": "laying"}, true); code != 201 {
		t.Fatalf("flock: %d %v", code, b)
	}
	// A feed that runs out tomorrow at the logged rate: the agent is told to look for it first.
	_, mash := c.do("POST", base+"/stock", map[string]any{"name": "Old layer mash", "kind": "feed", "unit": "kg", "species_id": "chicken"}, true)
	day := func(n int) string { return time.Now().AddDate(0, 0, n).Format("2006-01-02") }
	c.do("POST", base+"/stock/"+mash["id"].(string)+"/moves", map[string]any{"direction": "in", "qty": 100, "date": day(-10)}, true)
	for i := -6; i <= 0; i++ {
		c.do("POST", base+"/stock/"+mash["id"].(string)+"/moves", map[string]any{"direction": "out", "qty": 13, "date": day(i)}, true)
	}
	code, run := c.do("POST", base+"/feed/check", map[string]any{}, true)
	if code != 202 {
		t.Fatalf("check: %d %v", code, run)
	}
	var feed map[string]any
	for i := 0; i < 60; i++ {
		_, feed = c.do("GET", base+"/feed", nil, false)
		if lc, ok := feed["last_check"].(map[string]any); ok && lc["status"] != "running" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	mu.Lock()
	raw, _ := json.Marshal(got)
	mu.Unlock()
	body := string(raw)
	for _, bad := range []string{"feed@x.com", "Feed Test", "Hens"} {
		if strings.Contains(body, bad) {
			t.Errorf("request to the agent contains %q: %s", bad, body)
		}
	}
	if !strings.Contains(body, `"running_out":[{"days_left":0.7,"name":"Old layer mash","species":"chicken","unit":"kg","use_per_day":13}]`) {
		t.Errorf("running out missing from the request: %s", body)
	}
	if got["district"] != "Thanjavur" || got["currency"] != "INR" || !strings.Contains(body, `"head":120`) || !strings.Contains(body, "120 layers (kept for eggs), laying") {
		t.Errorf("request: %s", body)
	}
	offers := feed["offers"].([]any)
	if len(offers) != 2 || feed["last_check"].(map[string]any)["summary"] != "TEST: two layer feeds" {
		t.Fatalf("offers: %v", feed)
	}
	first := offers[0].(map[string]any)
	if first["brand"] != "TestBrand" || first["per_kg_minor"].(float64) != 3500 || first["price_seen"] != false {
		t.Errorf("pick first, price from a remote agent not marked as seen: %v", first)
	}
	ro := feed["running_out"].([]any)
	if len(ro) != 1 || ro[0].(map[string]any)["suggestion"] != "Suggested: TestBrand Layer Mash, ₹35/kg (price not confirmed) · at TEST agro shop, Thanjavur · ⭐ 4.4" {
		t.Errorf("running out with the pick suggested: %v", ro)
	}
	needs := feed["needs"].([]any)
	if len(needs) != 1 || needs[0].(map[string]any)["kg_per_day"].(float64) != 13 || needs[0].(map[string]any)["logged"] != true {
		t.Errorf("the logged 13 kg a day, not the typical amount: %v", needs)
	}
	// Add it to stock: it becomes a feed item and is marked chosen.
	key := first["key"].(string)
	if code, it := c.do("POST", base+"/feed/to-stock", map[string]any{"key": key}, true); code != 201 || it["name"] != "TestBrand Layer Mash" || it["unit"] != "kg" || it["species_id"] != "chicken" {
		t.Errorf("to stock: %d %v", code, it)
	}
	if code, _ := c.do("POST", base+"/feed/to-stock", map[string]any{"key": key}, true); code != 409 {
		t.Errorf("already in stock: %d", code)
	}
	_, feed = c.do("GET", base+"/feed", nil, false)
	if feed["offers"].([]any)[0].(map[string]any)["chosen_at"] == nil {
		t.Errorf("chosen: %v", feed["offers"])
	}
	other := feed["offers"].([]any)[1].(map[string]any)["key"]
	if code, _ := c.do("POST", base+"/feed/dismiss", map[string]any{"key": other}, true); code != 200 {
		t.Errorf("dismiss: %d", code)
	}
	if _, feed = c.do("GET", base+"/feed", nil, false); len(feed["offers"].([]any)) != 1 {
		t.Errorf("dismissed: %v", feed["offers"])
	}
	if code, _ := c.do("POST", base+"/feed/choose", map[string]any{"key": key, "chosen": false}, true); code != 200 {
		t.Errorf("unchoose: %d", code)
	}
}
