package shop

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
)

// Strangers can type into the shop. None of it may become part of a database command, and none may bring up another customer.
func TestNothingAStrangerTypesReachesTheDatabaseAsACommand(t *testing.T) {
	r := newRig(t)
	var log bytes.Buffer
	r.s.Log = slog.New(slog.NewTextHandler(&log, nil))
	price := int64(5000)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Wild honey", Category: "honey", PriceMinor: &price}, []Source{{Kind: "manual", Unit: "piece", Qty: 1}}, 900)
	r.must(err)
	_, err = r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "TOPSECRET jar", Category: "honey", PriceMinor: &price, Status: "paused"}, []Source{{Kind: "manual", Unit: "piece", Qty: 1}}, 2)
	r.must(err)
	h := (&Web{S: r.s, Pages: fstest.MapFS{"index.html": {Data: []byte("shop")}}, Shared: fstest.MapFS{}, TrustProxy: true, ProxyHops: 1}).Handler()
	ts := httptest.NewServer(h)
	defer ts.Close()
	from := 0
	var victim *http.Client
	ask := func(c *http.Client, method, path string, body any) (int, string) {
		raw, _ := json.Marshal(body)
		req, err := http.NewRequest(method, ts.URL+path, bytes.NewReader(raw))
		r.must(err)
		req.Header.Set("X-Requested-With", "farm-shop")
		from++ // a new address each time, or the limit on tries would answer instead
		req.Header.Set("X-Forwarded-For", "203."+strings.Join([]string{itoa(int64(from / 65025 % 255)), itoa(int64(from / 255 % 255)), itoa(int64(from % 255))}, "."))
		log.Reset()
		res, err := c.Do(req)
		r.must(err)
		defer res.Body.Close()
		said, _ := io.ReadAll(res.Body)
		if res.StatusCode >= 500 || strings.Contains(log.String(), "syntax error") || strings.Contains(log.String(), "unrecognized token") {
			t.Errorf("%s %s %s: %d %s %s", method, path, raw, res.StatusCode, said, log.String())
		}
		if bytes.Contains(said, []byte("TOPSECRET")) || c != victim && bytes.Contains(said, []byte("Kept-private")) {
			t.Errorf("%s %s %s brought up what is hidden", method, path, raw)
		}
		return res.StatusCode, string(said)
	}
	person := func() *http.Client { jar, _ := cookiejar.New(nil); return &http.Client{Jar: jar} }
	victim = person()
	if code, said := ask(victim, "POST", "/api/register", map[string]any{"name": "Kept-private customer", "email": "v@example.com", "password": "sample-pass"}); code != 200 {
		t.Fatal(code, said)
	}

	attacks := []string{`x' OR '1'='1`, `' OR 1=1--`, `x'; DROP TABLE shop_orders;--`, `x') UNION SELECT title,title,title FROM shop_listings--`, `x" OR ""="`}
	took := map[string]int{}
	for _, a := range attacks {
		e := url.PathEscape(a)
		me := person()
		ask(me, "POST", "/api/cart", map[string]any{"listing_id": l.ID, "qty": 1})
		if code, _ := ask(me, "POST", "/api/register", map[string]any{"name": a, "email": "m" + itoa(int64(from)) + "@example.com", "password": a + "-long-enough"}); code == 200 {
			took["register"]++
		}
		for _, p := range []string{"/api/products/" + e, "/api/photos/" + e, "/api/orders/" + e, "/api/orders/" + e + "/invoice", "/api/orders/" + e + "/invoice?pdf=1&credit=" + url.QueryEscape(a), "/api/trace/" + e, "/api/delivery?postcode=" + url.QueryEscape(a), "/auth/" + e, "/api/products?q=" + url.QueryEscape(a)} {
			ask(me, "GET", p, nil)
		}
		for _, p := range []string{"/api/orders/" + e + "/pay", "/api/orders/" + e + "/cancel", "/api/cart/" + e + "/readd", "/hooks/" + e} {
			ask(me, "POST", p, map[string]any{"result": "paid"})
		}
		ask(me, "DELETE", "/api/cart/"+e, nil)
		for path, form := range map[string]map[string]any{
			"/api/login":       {"email": "v@example.com", "password": "nope-nope"},
			"/api/forgot":      {"email": "v@example.com"},
			"/api/reset":       {"token": "t", "password": "sample-pass"},
			"/api/wait":        {"listing_id": l.ID, "email": "w@example.com"},
			"/api/unsubscribe": {"token": "t"},
			"/api/cart":        {"listing_id": l.ID},
			"/api/chat":        {"messages": []any{map[string]any{"role": "user", "text": a}}},
		} {
			for k := range form {
				body := maps.Clone(form)
				if k != "messages" {
					body[k] = a
				}
				if code, said := ask(person(), "POST", path, body); path == "/api/login" && code == 200 {
					t.Errorf("signed in with %v: %s", body, said)
				}
			}
		}
		for _, k := range []string{"name", "phone", "line1", "line2", "city", "postcode", "note", "mode"} {
			ask(me, "POST", "/api/cart", map[string]any{"listing_id": l.ID, "qty": 1})
			addr := map[string]any{"line1": "1 Test St", "city": "Testville", "postcode": "600001"}
			body := map[string]any{"name": "Meena", "email": "meena@example.com", "phone": "98400 00001", "address": addr, "mode": "pickup"}
			if _, ok := body[k]; ok || k == "note" {
				body[k] = a
			} else {
				addr[k] = a
			}
			if code, _ := ask(me, "POST", "/api/checkout", body); code == 200 {
				took["checkout"]++
			}
		}
	}
	if took["register"] < len(attacks) || took["checkout"] < len(attacks) {
		t.Errorf("too few attacks got as far as being stored: %v", took)
	}
	for _, table := range []string{"shop_orders", "shop_customers", "shop_listings"} {
		var n int
		if err := r.s.DB.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n == 0 {
			t.Error(table, n, err)
		}
	}
	t.Logf("%d attempts, stored as plain text: %v", from, took)
}
