package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
)

func TestHousePlantsAndIdentify(t *testing.T) {
	// A stand-in agent that names a Monstera and records what it was sent.
	var got map[string]any
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/plant" {
			http.NotFound(w, r)
			return
		}
		json.NewDecoder(r.Body).Decode(&got)
		json.NewEncoder(w).Encode(map[string]any{"is_plant": true, "matches": []map[string]any{{"common_name": "Swiss cheese plant", "scientific_name": "Monstera deliciosa", "confidence": 1.7}},
			"sources": []map[string]any{{"title": "ok", "url": "https://example.org"}, {"title": "bad", "url": "javascript:alert(1)"}}})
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

	// The care guide is public.
	if code, book := c.do("GET", "/api/houseplant-catalog", nil, false); code != 200 || len(book["plants"].([]any)) < 30 {
		t.Fatalf("catalog: %d", code)
	}
	c.do("POST", "/api/auth/register", map[string]string{"email": "home@x.com", "name": "Home", "password": "longpassword"}, true)
	// A home with house plants only: no animals needed.
	code, f := c.do("POST", "/api/farms", map[string]any{"name": "My home", "country": "GB", "species": []string{}}, true)
	if code != 201 {
		t.Fatalf("home farm: %d %v", code, f)
	}
	base := "/api/farms/" + f["id"].(string)
	if code, p := c.do("POST", base+"/houseplants", map[string]any{"plant_id": "peace_lily", "room": "Bedroom", "light": "medium"}, true); code != 201 || p["code"] != "HP-01" || p["schedule"] == nil {
		t.Fatalf("add plant: %d %v", code, p)
	}

	// Photos must be real images.
	if code, _ := c.do("POST", base+"/plant-id", map[string]any{"image_base64": base64.StdEncoding.EncodeToString([]byte("not an image at all"))}, true); code != 400 {
		t.Errorf("non-image accepted: %d", code)
	}
	if code, _ := c.do("POST", base+"/plant-id", map[string]any{}, true); code != 400 {
		t.Errorf("empty request accepted: %d", code)
	}
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	code, req := c.do("POST", base+"/plant-id", map[string]any{"image_base64": "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}, true)
	if code != 202 {
		t.Fatalf("identify: %d %v", code, req)
	}
	var res map[string]any
	for i := 0; i < 50; i++ {
		_, res = c.do("GET", base+"/plant-id/"+req["id"].(string), nil, false)
		if res["status"] != "pending" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	r, _ := res["result"].(map[string]any)
	if res["status"] != "done" || r["catalog_id"] != "monstera" {
		t.Fatalf("result: %v", res)
	}
	if m := r["matches"].([]any)[0].(map[string]any); m["confidence"] != 1.0 {
		t.Errorf("confidence not clamped: %v", m["confidence"])
	}
	if srcs := r["sources"].([]any); len(srcs) != 1 {
		t.Errorf("unsafe source kept: %v", srcs)
	}
	if got["media_type"] != "image/png" || (got["season"] != "rest" && got["season"] != "growing") || got["country"] != "GB" {
		t.Errorf("agent got: %v", got)
	}
	for _, k := range []string{"email", "name_of_user", "farm"} {
		if _, ok := got[k]; ok {
			t.Errorf("agent was sent %q", k)
		}
	}
}
