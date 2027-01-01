package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/shop"
)

// What a plant is sold as is looked up once, with nothing but its name and the country, and only for managers.
func TestPlantSalesAskTheAgent(t *testing.T) {
	asked := make(chan map[string]any, 5)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		in["path"] = r.URL.Path
		asked <- in
		_, _ = w.Write([]byte(`{"found":true,"items":[{"name":"Coir mats","category":"other","made":true,"units":[{"label":"each"}]}],"sources":[{"title":"A","url":"https://example.org/coir"}]}`))
	}))
	defer fake.Close()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	farms := farm.New(conn)
	ag, _ := agent.New(fake.URL, "")
	s := &Server{Accounts: account.New(conn), Farms: farms, Shop: openShop(t, farms), ShopLocal: true, Agent: ag}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	c := newClient(t, ts)
	c.do("POST", "/api/auth/register", map[string]string{"email": "o@example.com", "name": "Test", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "Green Acres", "country": "IN", "species": []string{"goat"}}, true)
	at := "/api/farms/" + f["id"].(string)
	code, p := c.do("POST", at+"/plots", map[string]any{"name": "East", "area_m2": 100, "crop_id": "custom", "crop_name": "Coconut"}, true)
	if code != 201 {
		t.Fatal(code, p)
	}
	path := at + "/shop/plants/" + p["id"].(string)
	if _, v := c.do("GET", path, nil, true); v["can_ask"] != true || v["status"] != "" || v["choices"].([]any)[0].(map[string]any)["name"] != "Coconut" {
		t.Fatal(v)
	}
	if code, v := c.do("POST", path, map[string]any{"again": false}, true); code != 200 || v["status"] == "" {
		t.Fatal(code, v)
	}
	var v map[string]any
	for range 100 {
		if _, v = c.do("GET", path, nil, true); v["status"] == "done" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if v["status"] != "done" || v["choices"].([]any)[1].(map[string]any)["name"] != "Coir mats" {
		t.Fatal(v)
	}
	c.do("POST", path, map[string]any{"again": false}, true)
	time.Sleep(50 * time.Millisecond)
	if len(asked) != 1 {
		t.Errorf("asked %d times", len(asked))
	}
	got := <-asked
	if got["path"] != "/v1/produce" || got["name"] != "Coconut" || got["country"] != "IN" || len(got) != 4 {
		t.Errorf("sent %v", got)
	}
}

// A new crop is looked up without anyone asking, once, and with the website shop off; its harvest form follows.
func TestNewCropsAreLookedUp(t *testing.T) {
	asked := make(chan string, 9)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.URL.Path
		_, _ = w.Write([]byte(`{"found":true,"items":[{"name":"Fruit","main":true,"units":[{"label":"1 kg"}]}],"harvest":[{"label":"Clusters","grams":900}]}`))
	}))
	defer fake.Close()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	farms := farm.New(conn)
	ag, _ := agent.New(fake.URL, "")
	s := &Server{Accounts: account.New(conn), Farms: farms, Agent: ag}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	c := newClient(t, ts)
	c.do("POST", "/api/auth/register", map[string]string{"email": "o@example.com", "name": "Test", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "Green Acres", "country": "IN", "species": []string{"goat"}}, true)
	at := "/api/farms/" + f["id"].(string)
	_, p := c.do("POST", at+"/plots", map[string]any{"name": "East", "area_m2": 100, "crop_id": "custom", "crop_name": "Rambutan", "status": "growing", "planted_on": "2024-01-01"}, true)
	c.do("POST", at+"/plots", map[string]any{"name": "West", "area_m2": 100, "crop_id": "custom", "crop_name": "rambutan", "status": "planned"}, true)
	first := func() string {
		_, v := c.do("GET", at+"/plots/"+p["id"].(string), nil, true)
		return v["harvest_units"].(map[string]any)[""].([]any)[0].(map[string]any)["label"].(string)
	}
	if u := first(); u != "kg" {
		t.Fatal(u)
	}
	looks := shop.New(farms)
	s.lookUpNewCrops(t.Context(), looks)
	s.lookUpNewCrops(t.Context(), looks)
	if u := first(); u != "clusters" || len(asked) != 1 {
		t.Fatalf("first unit %q, asked %d times", u, len(asked))
	}
	// One that was cut off by a restart a moment ago is asked again at once.
	<-asked
	if _, err := conn.Exec(`DELETE FROM crop_finds; UPDATE shop_produce SET status='looking', started_at=strftime('%Y-%m-%dT%H:%M:%SZ','now')`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.KeepCropsLookedUp(ctx); close(done) }()
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("a look-up cut off by a restart wasn't asked again")
	}
	cancel()
	<-done
}

// Managers run the shop, workers only see it and move orders along, and other farms can't reach it.
func TestShopRoles(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	farms := farm.New(conn)
	s := &Server{Accounts: account.New(conn), Farms: farms, Shop: openShop(t, farms), ShopLocal: true}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	sign := func(email string) *client {
		c := newClient(t, ts)
		if code, out := c.do("POST", "/api/auth/register", map[string]string{"email": email, "name": "Test", "password": "longpassword"}, true); code != 201 {
			t.Fatal(code, out)
		}
		return c
	}
	owner, worker, other := sign("o@example.com"), sign("w@example.com"), sign("x@example.com")
	_, f := owner.do("POST", "/api/farms", map[string]any{"name": "Green Acres", "country": "IN", "species": []string{"goat"}}, true)
	owner.do("POST", "/api/farms/"+f["id"].(string)+"/members", map[string]string{"email": "w@example.com", "role": "worker"}, true)
	at := "/api/farms/" + f["id"].(string) + "/shop"
	want := func(c *client, method, path string, body any, code int) map[string]any {
		t.Helper()
		got, out := c.do(method, at+path, body, true)
		if got != code {
			t.Fatalf("%s %s: got %d, want %d: %v", method, path, got, code, out)
		}
		return out
	}
	listing := map[string]any{"listing": map[string]any{"title": "Honey", "category": "honey", "unit_label": "jar", "price_minor": 35000}, "from": []any{map[string]any{"kind": "manual", "unit": "piece", "qty": 1}}, "stock": 5}
	want(worker, "POST", "/listings", listing, 403)
	id := want(owner, "POST", "/listings", listing, 200)["id"].(string)
	want(worker, "PUT", "/listings/"+id+"/stock", map[string]any{"units": 9}, 403)
	want(owner, "PUT", "/listings/"+id+"/stock", map[string]any{"units": 9, "note": "restocked"}, 200)
	want(worker, "GET", "/candidates", nil, 403)
	want(worker, "GET", "/orders", nil, 200)
	want(worker, "POST", "/orders/none/refund", map[string]any{"amount_minor": 1, "reason": "x"}, 403)
	want(worker, "POST", "/orders/none/step", map[string]any{"status": "packed"}, 404)
	if out := want(worker, "GET", "", nil, 200); out["listings"].([]any)[0].(map[string]any)["available"] != 9.0 {
		t.Fatal(out)
	}
	want(other, "GET", "", nil, 404)
	want(other, "PUT", "/listings/"+id+"/stock", map[string]any{"units": 0}, 404)

	// A farm of their own doesn't let someone change this one's listings.
	_, g := other.do("POST", "/api/farms", map[string]any{"name": "Next Door", "country": "IN", "species": []string{"goat"}}, true)
	if code, _ := other.do("PUT", "/api/farms/"+g["id"].(string)+"/shop/listings/"+id+"/stock", map[string]any{"units": 0}, true); code != 404 {
		t.Fatal("another farm's listing: got", code)
	}

	// Stock changes are in the farm's activity log, and test payments never open to the internet.
	_, log := owner.do("GET", "/api/farms/"+f["id"].(string)+"/audit", nil, false)
	found := false
	for _, x := range log["list"].([]any) {
		found = found || x.(map[string]any)["Action"] == "shop.stock" && x.(map[string]any)["Detail"] == "Honey: 5 → 9 (restocked)"
	}
	if !found {
		t.Fatal("the stock change isn't in the activity log:", log)
	}
	// The key to customers' details: only the owner, and only with their password.
	want(worker, "POST", "/recovery-key", map[string]any{"password": "longpassword"}, 403)
	want(other, "POST", "/recovery-key", map[string]any{"password": "longpassword"}, 404)
	want(owner, "POST", "/recovery-key", map[string]any{"password": "wrong-password"}, 400)
	key := want(owner, "POST", "/recovery-key", map[string]any{"password": "longpassword"}, 200)["key"].(string)
	if want(owner, "GET", "", nil, 200)["key_saved"] != false {
		t.Fatal("seeing the key isn't saying it was written down")
	}
	want(owner, "POST", "/recovery-key/saved", map[string]any{}, 200)
	if want(owner, "GET", "", nil, 200)["key_saved"] != true {
		t.Fatal("not kept")
	}
	// On a computer without the key everything of the shop is closed until it is entered.
	s.Shop = shop.New(farms)
	if out := want(owner, "GET", "", nil, 200); out["locked"] != true || out["listings"] != nil {
		t.Fatal(out)
	}
	want(worker, "POST", "/unlock", map[string]any{"key": key}, 403)
	want(owner, "POST", "/unlock", map[string]any{"key": "AAAA-BBBB"}, 400)
	want(owner, "POST", "/unlock", map[string]any{"key": key}, 200)
	if out := want(owner, "GET", "", nil, 200); out["locked"] == true {
		t.Fatal("still locked")
	}

	open := map[string]any{"name": "Shop", "open": true, "settings": map[string]any{}}
	want(owner, "PUT", "/settings", open, 200)
	s.ShopLocal = false
	want(owner, "PUT", "/settings", open, 400)
}
