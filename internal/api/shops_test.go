package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/places"
)

func TestFeedShopsFromMaps(t *testing.T) {
	var calls atomic.Int32
	maps := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		if in["textQuery"] != "poultry feed shop" {
			t.Errorf("query %v", in["textQuery"])
		}
		w.Write([]byte(`{"places":[{"id":"p1","displayName":{"text":"Sri Murugan Feeds"},"nationalPhoneNumber":"04362 111 222",
		  "rating":4.5,"userRatingCount":40,"location":{"latitude":10.86,"longitude":79.22}}]}`))
	}))
	defer maps.Close()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := &Server{Accounts: account.New(conn), Farms: farm.New(conn)}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	c := newClient(t, ts)
	c.do("POST", "/api/auth/register", map[string]string{"email": "shops@x.com", "name": "Shops", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "Hens", "country": "IN", "currency": "INR", "species": []string{"chicken"}}, true)
	base := "/api/farms/" + f["id"].(string)

	// No key: the page says the list isn't available, and nothing breaks.
	if code, r := c.do("GET", base+"/feed/shops", nil, true); code != 200 || r["available"] != false {
		t.Fatalf("no key: %d %v", code, r)
	}
	s.Places = places.New("k", maps.URL)
	if code, b := c.do("POST", base+"/batches", map[string]any{"species_id": "chicken", "live_count": 19, "purpose": "breeding", "stage": "growing"}, true); code != 201 {
		t.Fatalf("flock: %d %v", code, b)
	}
	if code, r := c.do("GET", base+"/feed/shops", nil, true); code != 502 || !strings.Contains(r["error"].(string), "location") {
		t.Fatalf("no location: %d %v", code, r)
	}
	c.do("PUT", base+"/land", map[string]any{"total_area_m2": 4047, "area_unit": "acre", "latitude": 10.85, "longitude": 79.22}, true)
	code, r := c.do("GET", base+"/feed/shops", nil, true)
	shops, _ := r["shops"].([]any)
	if code != 200 || len(shops) != 1 || !strings.Contains(r["attribution"].(string), "Google Maps") {
		t.Fatalf("shops: %d %v", code, r)
	}
	sh := shops[0].(map[string]any)
	if sh["name"] != "Sri Murugan Feeds" || sh["phone"] != "04362 111 222" || !strings.Contains(strings.Join(toStrings(sh["for"]), ","), "chicken") {
		t.Errorf("shop: %v", sh)
	}
	// Opening the page again within the hour doesn't search Google again.
	c.do("GET", base+"/feed/shops", nil, true)
	if calls.Load() != 1 {
		t.Errorf("searched %d times", calls.Load())
	}
	// A paired phone asks the laptop for the list.
	var userID string
	conn.QueryRow(`SELECT id FROM users`).Scan(&userID)
	body, _ := json.Marshal(map[string]string{"farm_id": f["id"].(string)})
	code, raw := s.LinkAsk(context.Background(), userID, "feed-shops", body)
	if code != 200 || !strings.Contains(string(raw), "Sri Murugan Feeds") {
		t.Errorf("phone ask: %d %s", code, raw)
	}
}

func toStrings(v any) []string {
	out := []string{}
	l, _ := v.([]any)
	for _, x := range l {
		out = append(out, x.(string))
	}
	return out
}
