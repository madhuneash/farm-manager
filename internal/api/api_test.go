package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newServer(t *testing.T) *httptest.Server {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	s := &Server{Accounts: account.New(conn), Farms: farm.New(conn)}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func newClient(t *testing.T, ts *httptest.Server) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: ts.URL, http: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any, header bool) (int, map[string]any) {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, c.base+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if header {
		req.Header.Set("X-Requested-With", "farm-manager")
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	var raw any
	json.NewDecoder(res.Body).Decode(&raw)
	if m, ok := raw.(map[string]any); ok {
		out = m
	} else {
		out = map[string]any{"list": raw}
	}
	return res.StatusCode, out
}

func TestSignupFarmAndRoles(t *testing.T) {
	ts := newServer(t)
	owner := newClient(t, ts)

	// Writes without our header are refused (blocks cross-site form posts).
	if code, _ := owner.do("POST", "/api/auth/register", map[string]string{"email": "o@x.com", "name": "Owner", "password": "longpassword"}, false); code != 403 {
		t.Fatalf("missing header: got %d", code)
	}
	if code, body := owner.do("POST", "/api/auth/register", map[string]string{"email": "o@x.com", "name": "Owner", "password": "longpassword"}, true); code != 201 {
		t.Fatalf("register: %d %v", code, body)
	}
	if code, _ := owner.do("POST", "/api/auth/register", map[string]string{"email": "O@X.com", "name": "Again", "password": "longpassword"}, true); code != 409 {
		t.Errorf("duplicate email (any case) should be 409, got %d", code)
	}

	// Farm in India: currency defaults to INR.
	code, f := owner.do("POST", "/api/farms", map[string]any{"name": "Green Acres", "country": "IN", "species": []string{"cow", "chicken"}}, true)
	if code != 201 || f["currency"] != "INR" || f["units"] != "metric" {
		t.Fatalf("create farm: %d %v", code, f)
	}
	fid := f["id"].(string)

	code, a := owner.do("POST", "/api/farms/"+fid+"/animals", map[string]any{"species_id": "cow", "sex": "female", "purchase_price_minor": 6000000}, true)
	if code != 201 || a["tag"] != "COW-26-0001" && a["tag"] == nil {
		t.Fatalf("create animal: %d %v", code, a)
	}

	// A worker joins.
	worker := newClient(t, ts)
	worker.do("POST", "/api/auth/register", map[string]string{"email": "w@x.com", "name": "Worker", "password": "longpassword"}, true)
	if code, body := owner.do("POST", "/api/farms/"+fid+"/members", map[string]string{"email": "w@x.com", "role": "worker"}, true); code != 201 {
		t.Fatalf("add member: %d %v", code, body)
	}
	if code, _ := worker.do("GET", "/api/farms/"+fid+"/animals", nil, false); code != 200 {
		t.Errorf("worker should see animals, got %d", code)
	}
	if code, _ := worker.do("GET", "/api/farms/"+fid+"/reports/profit", nil, false); code != 403 {
		t.Errorf("worker must not see profit, got %d", code)
	}
	if code, _ := worker.do("POST", "/api/farms/"+fid+"/money", map[string]any{"kind": "income", "category": "milk", "amount_minor": 100}, true); code != 403 {
		t.Errorf("worker must not add income, got %d", code)
	}
	if code, _ := worker.do("POST", "/api/farms/"+fid+"/money", map[string]any{"kind": "running", "category": "feed", "amount_minor": 100}, true); code != 201 {
		t.Errorf("worker can add a running expense, got %d", code)
	}
	if code, _ := worker.do("PUT", "/api/farms/"+fid, map[string]any{"name": "Mine", "country": "IN"}, true); code != 403 {
		t.Errorf("worker must not change farm settings, got %d", code)
	}
	_, prof := worker.do("GET", "/api/farms/"+fid+"/animals/"+a["id"].(string), nil, false)
	if _, has := prof["money"]; has {
		t.Error("worker must not see money on the animal profile")
	}

	// Outsiders see nothing.
	stranger := newClient(t, ts)
	stranger.do("POST", "/api/auth/register", map[string]string{"email": "s@x.com", "name": "S", "password": "longpassword"}, true)
	if code, _ := stranger.do("GET", "/api/farms/"+fid+"/animals", nil, false); code != 404 {
		t.Errorf("non-member should get 404, got %d", code)
	}
	// Signed out.
	owner.do("POST", "/api/auth/logout", nil, true)
	if code, body := owner.do("GET", "/api/session", nil, false); code != 200 || body["user"] != nil {
		t.Fatalf("signed out, /api/session should answer 200 with no user: %d %v", code, body)
	}
	if code, _ := owner.do("GET", "/api/me", nil, false); code != 401 {
		t.Errorf("after logout: %d", code)
	}
}
