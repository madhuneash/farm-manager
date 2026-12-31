package api

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/farmsync"
	"github.com/madhuneash/farm-manager/internal/shop"
)

// A paired phone runs the laptop's shop: what it logs can be sold at once, and the laptop's rules apply.
func TestPhoneRunsTheShop(t *testing.T) {
	ctx := context.Background()
	device := func() (*Server, *farmsync.Store) {
		conn, err := db.Open(filepath.Join(t.TempDir(), "farm.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		st, err := farmsync.Open(ctx, conn)
		if err != nil {
			t.Fatal(err)
		}
		return &Server{Accounts: account.New(conn), Farms: farm.New(conn)}, st
	}
	laptop, lst := device()
	laptop.Shop, laptop.ShopLocal = shop.New(laptop.Farms), true
	_ = laptop.Handler()
	u, err := laptop.Accounts.Register(ctx, "ann@example.test", "Ann", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	f, err := laptop.Accounts.CreateFarm(ctx, u.ID, account.NewFarm{Name: "Green Valley", Country: "IN", Currency: "INR", Species: []string{"chicken"}})
	if err != nil {
		t.Fatal(err)
	}
	cert, err := farmsync.LoadOrCreateCert(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	hub := &farmsync.Hub{Store: lst, Cert: cert, Ask: laptop.LinkAsk}
	link := httptest.NewUnstartedServer(hub.Handler())
	link.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	link.StartTLS()
	defer link.Close()

	phone, pst := device()
	phone.LinkClient = &farmsync.Client{Store: pst, Name: "Test phone"}
	addr, fp, err := phone.LinkClient.Probe(ctx, link.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := phone.LinkClient.Pair(ctx, addr, fp, hub.NewPairCode(u.ID, 8445).Code); err != nil {
		t.Fatal(err)
	}
	if _, err := phone.LinkClient.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(phone.Handler())
	defer ts.Close()
	token, err := phone.Accounts.NewSessionFor(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, path string, body any, want int) map[string]any {
		t.Helper()
		c := &client{t: t, base: ts.URL, http: &http.Client{Transport: withCookie(token)}}
		code, out := c.do(method, "/api/farms/"+f.ID+path, body, true)
		if code != want {
			t.Fatalf("%s %s: got %d, want %d: %v", method, path, code, want, out)
		}
		return out
	}
	hen := do("POST", "/animals", map[string]any{"species_id": "chicken", "sex": "female"}, 201)["id"]
	do("POST", "/events", map[string]any{"subject_type": "animal", "subject_id": hen, "type": "production", "data": map[string]any{"product": "eggs", "qty": 20}}, 201)
	if out := do("GET", "/shop/candidates", nil, 200); len(out["list"].([]any)) < 2 {
		t.Fatal("the phone's hen and eggs aren't offered:", out)
	}
	sell := func(n int) map[string]any {
		return map[string]any{"listing": map[string]any{"title": "Country eggs", "category": "eggs", "unit_label": "6 eggs", "price_minor": 6000}, "from": []any{map[string]any{"kind": "eggs", "id": "chicken", "qty": 6, "sell": n}}, "stock": 0}
	}
	if out := do("POST", "/shop/listings", sell(4), 409); out["code"] != "over_logged" || out["most"] != 3.0 {
		t.Fatal(out)
	}
	id := do("POST", "/shop/listings", sell(2), 200)["id"].(string)
	if out := do("GET", "/shop", nil, 200); out["listings"].([]any)[0].(map[string]any)["available"] != 2.0 || out["sales"] == nil {
		t.Fatal(out)
	}
	do("GET", "/shop/orders?status=open", nil, 200)
	do("PUT", "/shop/listings/"+id+"/shelf", map[string]any{"days": 20}, 200)

	// A question about the farm: the laptop's AI answers it, and a reminder it adds comes back to the phone.
	ask := map[string]any{"turns": []any{map[string]any{"role": "user", "text": "Remind me to check the pump tomorrow"}}}
	do("POST", "/ask", ask, 409) // the laptop has no AI yet
	replies := []string{`{"role":"assistant","tool_calls":[{"id":"c","type":"function","function":{"name":"add_reminder","arguments":"{\"title\":\"Check the pump\",\"day\":\"tomorrow\"}"}}]}`, `{"role":"assistant","content":"Done."}`}
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"choices":[{"message":`+replies[0]+`}]}`)
		replies = replies[1:]
	}))
	defer ai.Close()
	cloud, err := agent.NewCloud(agent.CloudConfig{Provider: "gemini", Key: "secret-test-key-123", BaseURL: ai.URL})
	if err != nil {
		t.Fatal(err)
	}
	laptop.Talker = cloud.Bare("", 0)
	if out := do("POST", "/ask", ask, 200); out["text"] != "Done." || len(out["reminders"].([]any)) != 1 {
		t.Fatal(out)
	}
	if notes, err := phone.Farms.ListNotes(ctx, f.ID, farm.NoteFilter{}); err != nil || len(notes) != 1 || notes[0].Title != "Check the pump" {
		t.Fatal("the reminder isn't on the phone:", notes, err)
	}

	// The link reaches the shop and nothing else, and only for someone who may.
	for _, p := range []string{"/../money", "/../../../auth/logout"} {
		if code, _ := laptop.LinkAsk(ctx, u.ID, "shop", []byte(`{"farm_id":"`+f.ID+`","method":"GET","path":"`+p+`"}`)); code < 300 {
			t.Fatal(p, "was reached through the shop:", code)
		}
	}
	x, err := laptop.Accounts.Register(ctx, "x@example.test", "X", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := laptop.LinkAsk(ctx, x.ID, "farm-ask", []byte(`{"farm_id":"`+f.ID+`","turns":[{"role":"user","text":"hi"}]}`)); code != 404 {
		t.Fatal("a stranger's phone asked about the farm:", code)
	}
	if code, _ := laptop.LinkAsk(ctx, x.ID, "shop", []byte(`{"farm_id":"`+f.ID+`","method":"GET","path":""}`)); code != 404 {
		t.Fatal("a stranger's phone saw the shop:", code)
	}
	link.Close()
	if out := do("GET", "/shop", nil, 502); out["code"] != "laptop_away" {
		t.Fatal(out)
	}
}

type withCookie string

func (c withCookie) RoundTrip(r *http.Request) (*http.Response, error) {
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: string(c)})
	return http.DefaultTransport.RoundTrip(r)
}
