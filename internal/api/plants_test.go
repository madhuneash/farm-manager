package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/plantnet"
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

func TestPlantNetIdentify(t *testing.T) {
	// Stand-ins: Pl@ntNet names the plant in the photo; the agent only gets names, never the photo.
	answer := `{"results":[{"score":0.93,"species":{"scientificNameWithoutAuthor":"Crassula ovata","commonNames":["Jade plant"],"family":{"scientificNameWithoutAuthor":"Crassulaceae"}}}]}`
	pn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if answer == "" {
			http.Error(w, `{"message":"Species not found"}`, http.StatusNotFound)
			return
		}
		w.Write([]byte(answer))
	}))
	defer pn.Close()
	var asked []map[string]any
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got map[string]any
		json.NewDecoder(r.Body).Decode(&got)
		asked = append(asked, got)
		json.NewEncoder(w).Encode(map[string]any{"is_plant": true, "matches": []map[string]any{{"common_name": "wrong", "scientific_name": "wrong", "confidence": 0.9}},
			"care": map[string]any{"name": "Test plant", "scientific": "Testus plantus", "light": "bright", "water_days": []int{7, 10}}})
	}))
	defer fake.Close()

	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ag, _ := agent.New(fake.URL, "")
	s := &Server{Accounts: account.New(conn), Farms: farm.New(conn), Agent: ag, PlantNet: plantnet.New("k", pn.URL)}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	c := newClient(t, ts)
	c.do("POST", "/api/auth/register", map[string]string{"email": "home@x.com", "name": "Home", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "My home", "country": "IN", "species": []string{}}, true)
	base := "/api/farms/" + f["id"].(string)
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	photo := map[string]any{"image_base64": base64.StdEncoding.EncodeToString(buf.Bytes())}
	identify := func() map[string]any {
		code, req := c.do("POST", base+"/plant-id", photo, true)
		if code != 202 {
			t.Fatalf("identify: %d %v", code, req)
		}
		var res map[string]any
		for i := 0; i < 100; i++ {
			_, res = c.do("GET", base+"/plant-id/"+req["id"].(string), nil, false)
			if res["status"] != "pending" {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		return res
	}

	// In the built-in guide: Pl@ntNet's name and the guide's care, with no agent call at all.
	res := identify()
	r, _ := res["result"].(map[string]any)
	if res["status"] != "done" || r["catalog_id"] != "jade_plant" || r["care"] == nil {
		t.Fatalf("jade: %v", res)
	}
	if m := r["matches"].([]any)[0].(map[string]any); m["common_name"] != "Jade plant" || m["scientific_name"] != "Crassula ovata" {
		t.Errorf("match: %v", m)
	}
	if len(asked) != 0 {
		t.Errorf("agent asked for a plant in the guide: %v", asked)
	}

	// Not in the guide: the agent is asked for care by name, and Pl@ntNet's match is kept.
	answer = `{"results":[{"score":0.8,"species":{"scientificNameWithoutAuthor":"Testus plantus","commonNames":["Test plant"]}}]}`
	res = identify()
	r, _ = res["result"].(map[string]any)
	if res["status"] != "done" || r["care"] == nil || r["matches"].([]any)[0].(map[string]any)["common_name"] != "Test plant" {
		t.Fatalf("not in guide: %v", res)
	}
	if len(asked) != 1 || asked[0]["name"] != "Test plant (Testus plantus)" || asked[0]["image_base64"] != nil {
		t.Errorf("agent got: %v", asked)
	}

	// A very unsure guess (a grey square came back as a tomato at 0.1%) is a failure, not an answer.
	answer = `{"results":[{"score":0.001,"species":{"scientificNameWithoutAuthor":"Solanum lycopersicum","commonNames":["Garden tomato"]}}]}`
	if res = identify(); res["status"] != "failed" || !strings.Contains(res["error"].(string), "isn't sure") || len(asked) != 1 {
		t.Errorf("unsure guess: %v, agent calls %d", res, len(asked))
	}

	// No plant found: a clear failure, and the photo is not handed to a model that may guess.
	answer = ""
	if res = identify(); res["status"] != "failed" || len(asked) != 1 {
		t.Errorf("not found: %v, agent calls %d", res, len(asked))
	}
}

func TestPhotoWithoutMatchFails(t *testing.T) {
	// A model that can't see pictures answers with no plant: that is a failure with a reason, not an empty answer.
	reply := map[string]any{"is_plant": false, "matches": []any{}, "health": "The vision server rejected this image (image input is not supported, missing mmproj)."}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { json.NewEncoder(w).Encode(reply) }))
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
	c.do("POST", "/api/auth/register", map[string]string{"email": "home@x.com", "name": "Home", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "My home", "country": "IN", "species": []string{}}, true)
	base := "/api/farms/" + f["id"].(string)
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	photo := map[string]any{"image_base64": base64.StdEncoding.EncodeToString(buf.Bytes())}
	run := func() map[string]any {
		_, req := c.do("POST", base+"/plant-id", photo, true)
		var res map[string]any
		for i := 0; i < 100; i++ {
			_, res = c.do("GET", base+"/plant-id/"+req["id"].(string), nil, false)
			if res["status"] != "pending" {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		return res
	}
	if res := run(); res["status"] != "failed" || !strings.Contains(res["error"].(string), "couldn't see the photo") {
		t.Fatalf("blind model: %v", res)
	}
	reply = map[string]any{"is_plant": false, "matches": []any{}, "health": "This is a photo of a chair."}
	if res := run(); res["status"] != "failed" || !strings.Contains(res["error"].(string), "No plant was recognised") {
		t.Fatalf("not a plant: %v", res)
	}
}

func TestDeletePlantIDs(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := &Server{Accounts: account.New(conn), Farms: farm.New(conn)}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	c := newClient(t, ts)
	c.do("POST", "/api/auth/register", map[string]string{"email": "home@x.com", "name": "Home", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "My home", "country": "IN", "species": []string{}}, true)
	fid := f["id"].(string)
	ctx := context.Background()
	ids := []string{}
	for i := 0; i < 3; i++ {
		p, err := s.Farms.CreatePlantID(ctx, fid, "u", "name", "jade")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
		// Only two may run at once: finish the first two as they are made.
		switch i {
		case 0:
			s.Farms.FinishPlantID(ctx, p.ID, json.RawMessage(`{}`), "")
		case 1:
			s.Farms.FinishPlantID(ctx, p.ID, nil, "no plant")
		}
	}
	base := "/api/farms/" + fid + "/plant-id"
	if _, r := c.do("DELETE", base+"/"+ids[0], nil, true); r["deleted"] != float64(1) {
		t.Fatalf("delete one: %v", r)
	}
	if _, r := c.do("DELETE", base, nil, true); r["deleted"] != float64(1) {
		t.Fatalf("clear finished: %v", r)
	}
	if list, _ := s.Farms.ListPlantIDs(ctx, fid); len(list) != 1 || list[0].ID != ids[2] {
		t.Fatalf("the pending one must stay: %v", list)
	}
}

func TestPhoneWaitsForTheAnswer(t *testing.T) {
	answer := `{"results":[{"score":0.93,"species":{"scientificNameWithoutAuthor":"Crassula ovata","commonNames":["Jade plant"],"family":{"scientificNameWithoutAuthor":"Crassulaceae"}}}]}`
	pn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(answer))
	}))
	defer pn.Close()
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	s := &Server{Accounts: account.New(conn), Farms: farm.New(conn), PlantNet: plantnet.New("k", pn.URL)}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	c := newClient(t, ts)
	c.do("POST", "/api/auth/register", map[string]string{"email": "home@x.com", "name": "Home", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "My home", "country": "IN", "species": []string{}}, true)
	var userID string
	if err := conn.QueryRow(`SELECT id FROM users`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	body, _ := json.Marshal(map[string]any{"farm_id": f["id"], "wait": true, "image_base64": base64.StdEncoding.EncodeToString(buf.Bytes())})

	// The reply carries the finished answer: no polling, no sync.
	code, raw := s.LinkAsk(context.Background(), userID, "plant-id", body)
	var got map[string]any
	json.Unmarshal(raw, &got)
	if code != http.StatusOK || got["status"] != "done" || !strings.Contains(string(raw), "Crassula ovata") {
		t.Fatalf("waiting ask: %d %s", code, raw)
	}

	// An answer slower than the wait comes back pending, to arrive later by sync.
	old := plantIDWait
	plantIDWait = 10 * time.Millisecond
	defer func() { plantIDWait = old }()
	block := make(chan struct{})
	pn.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-block; w.Write([]byte(answer)) })
	code, raw = s.LinkAsk(context.Background(), userID, "plant-id", body)
	close(block)
	json.Unmarshal(raw, &got)
	if code != http.StatusAccepted || got["status"] != "pending" {
		t.Fatalf("slow ask: %d %s", code, raw)
	}
}
