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
	"sync/atomic"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/plantnet"
)

func (c *client) waitHelp(t *testing.T, base string, asked map[string]any) map[string]any {
	t.Helper()
	for i := 0; i < 60; i++ {
		_, h := c.do("GET", base+"/help/"+asked["id"].(string), nil, false)
		if h["status"] != "pending" {
			return h
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("no answer")
	return nil
}

func TestHelpForAnimalsAndCrops(t *testing.T) {
	var got map[string]any
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/help" {
			http.NotFound(w, r)
			return
		}
		got = nil
		json.NewDecoder(r.Body).Decode(&got)
		json.NewEncoder(w).Encode(map[string]any{"summary": "Worms are likely.", "urgency": "soon", "causes": []map[string]any{{"name": "Worms", "english": "Worms", "likelihood": "high", "kind": "parasite"}},
			"inorganic": []map[string]any{{"name": "Albendazole", "amount": "by weight", "vet": true}}, "sources": []map[string]any{{"title": "Vet page", "url": "https://example.org"}}})
	}))
	defer fake.Close()
	pn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"results":[{"name":"APHISP","score":0.8,"description":"Aphis sp."},{"name":"Z","score":0.01,"description":"Noise"}]}`))
	}))
	defer pn.Close()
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
	c.do("POST", "/api/auth/register", map[string]string{"email": "a@x.com", "name": "Test Owner", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "Secret Farm", "country": "IN", "region": "Tamil Nadu", "species": []string{"goat"}}, true)
	base := "/api/farms/" + f["id"].(string)
	code, a := c.do("POST", base+"/animals", map[string]any{"species_id": "goat", "sex": "female", "nickname": "Pet Name", "dob": time.Now().AddDate(0, 0, -200).Format("2006-01-02"), "source": "born"}, true)
	if code != 201 {
		t.Fatalf("animal: %d %v", code, a)
	}
	if an, ok := a["animal"].(map[string]any); ok {
		a = an
	}
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	pic := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	animal := map[string]any{"subject_type": "animal", "subject_id": a["id"], "question": "Thin, with loose dung", "language": "ta", "images": []string{pic, pic}}

	// Refused: nothing asked, too many photos, not a photo, an unknown animal, an unknown kind of thing.
	for name, body := range map[string]map[string]any{
		"empty":      {"subject_type": "animal", "subject_id": a["id"]},
		"4 photos":   {"subject_type": "animal", "subject_id": a["id"], "images": []string{pic, pic, pic, pic}},
		"no picture": {"subject_type": "animal", "subject_id": a["id"], "images": []string{"aGVsbG8="}},
		"stranger":   {"subject_type": "animal", "subject_id": "nope", "question": "x"},
		"shed":       {"subject_type": "location", "subject_id": "x", "question": "x"},
	} {
		if code, r := c.do("POST", base+"/help", body, true); code < 400 || code >= 500 || r["error"] == "" {
			t.Errorf("%s: %d %v", name, code, r)
		}
	}

	code, h := c.do("POST", base+"/help", animal, true)
	if code != 202 || h["label"] == "" || len(h["photos"].([]any)) != 2 {
		t.Fatalf("ask: %d %v", code, h)
	}
	h = c.waitHelp(t, base, h)
	if h["status"] != "done" || h["result"].(map[string]any)["causes"].([]any)[0].(map[string]any)["name"] != "Worms" {
		t.Fatalf("answer: %v", h)
	}
	sub := got["subject"].(map[string]any)
	if got["language"] != "Tamil" || sub["age_days"].(float64) < 198 || len(got["images"].([]any)) != 2 || got["plantnet"] != nil {
		t.Errorf("the agent got %v", got)
	}
	raw, _ := json.Marshal(got)
	for _, secret := range []string{"Pet Name", "Secret Farm", "Test Owner", "a@x.com"} {
		if strings.Contains(string(raw), secret) {
			t.Errorf("the agent was sent %q", secret)
		}
	}
	// Its photos can be opened, and don't become the farm's animal pictures.
	if code, _ := c.do("GET", base+"/photos/"+h["photos"].([]any)[0].(string), nil, false); code != 200 {
		t.Errorf("photo: %d", code)
	}
	if _, latest := c.do("GET", base+"/photos/latest", nil, false); len(latest) != 0 {
		t.Errorf("latest photos: %v", latest)
	}

	// Every goat at once, and all crops with Pl@ntNet's hint.
	code, h = c.do("POST", base+"/help", map[string]any{"subject_type": "species", "subject_id": "goat", "question": "When to deworm?"}, true)
	if code != 202 || c.waitHelp(t, base, h)["status"] != "done" || got["subject"].(map[string]any)["count"] != 1.0 || got["language"] != "English" {
		t.Errorf("species: %d %v", code, got)
	}
	// An animal this farm does not keep can be asked about too, as for a friend, and the helper is told so.
	code, h = c.do("POST", base+"/help", map[string]any{"subject_type": "species", "subject_id": "pig", "question": "He does not eat"}, true)
	if h = c.waitHelp(t, base, h); code != 202 || h["label"] != "Pig" || !strings.Contains(got["subject"].(map[string]any)["status"].(string), "asked for someone else") {
		t.Errorf("another's animal: %d %v %v", code, h, got)
	}
	code, h = c.do("POST", base+"/help", map[string]any{"subject_type": "crops", "images": []string{pic}}, true)
	if code != 202 || c.waitHelp(t, base, h)["status"] != "done" {
		t.Fatalf("crops: %d %v", code, h)
	}
	if hints := got["plantnet"].([]any); len(hints) != 1 || hints[0].(map[string]any)["name"] != "Aphis sp." {
		t.Errorf("hints: %v", hints)
	}

	// Removing a question takes its photos along.
	if code, _ := c.do("DELETE", base+"/help/"+h["id"].(string), nil, true); code != 200 {
		t.Errorf("delete: %d", code)
	}
	var left int
	conn.QueryRow(`SELECT COUNT(*) FROM photos`).Scan(&left)
	if left != 2 {
		t.Errorf("%d photos left", left)
	}

	// Without an AI helper: a crop photo still gets Pl@ntNet's names, anything else says what is missing.
	s.Agent = nil
	if code, r := c.do("POST", base+"/help", animal, true); code != 409 {
		t.Errorf("animal without AI: %d %v", code, r)
	}
	code, h = c.do("POST", base+"/help", map[string]any{"subject_type": "crops", "images": []string{pic}}, true)
	h = c.waitHelp(t, base, h)
	if res, _ := h["result"].(map[string]any); code != 202 || h["status"] != "done" || res["causes"].([]any)[0].(map[string]any)["likelihood"] != "high" {
		t.Errorf("Pl@ntNet alone: %d %v", code, h)
	}

	// A paired phone's question, answered in the same reply.
	s.Agent = ag
	var user string
	conn.QueryRow(`SELECT id FROM users`).Scan(&user)
	animal["farm_id"], animal["wait"] = f["id"], true
	body, _ := json.Marshal(animal)
	if code, raw := s.LinkAsk(context.Background(), user, "help", body); code != 200 || !strings.Contains(string(raw), "Worms are likely") {
		t.Errorf("phone: %d %s", code, raw)
	}
}

// A local model works on one thing at a time: two questions take turns, so the first isn't slowed by the second.
func TestQuestionsTakeTurns(t *testing.T) {
	var now, most atomic.Int32
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := now.Add(1)
		defer now.Add(-1)
		if n > most.Load() {
			most.Store(n)
		}
		time.Sleep(60 * time.Millisecond)
		json.NewEncoder(w).Encode(map[string]any{"summary": "Fine."})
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
	c.do("POST", "/api/auth/register", map[string]string{"email": "a@x.com", "name": "Test Owner", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "F", "country": "IN", "species": []string{"goat"}}, true)
	base := "/api/farms/" + f["id"].(string)
	var asked []map[string]any
	for range 2 {
		_, h := c.do("POST", base+"/help", map[string]any{"subject_type": "crops", "question": "Yellow leaves"}, true)
		asked = append(asked, h)
	}
	for _, h := range asked {
		if h = c.waitHelp(t, base, h); h["status"] != "done" {
			t.Errorf("%v", h)
		}
	}
	if most.Load() != 1 {
		t.Errorf("%d questions at once", most.Load())
	}
}
