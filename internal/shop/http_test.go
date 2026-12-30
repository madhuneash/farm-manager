package shop

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

type visitor struct {
	*testing.T
	url string
	c   *http.Client
}

func (v *visitor) do(method, path, body string, want int) map[string]any {
	v.Helper()
	req, _ := http.NewRequest(method, v.url+path, strings.NewReader(body))
	if method != "GET" {
		req.Header.Set("X-Requested-With", "farm-shop")
	}
	res, err := v.c.Do(req)
	if err != nil {
		v.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		v.Fatalf("%s %s: got %d, want %d: %s", method, path, res.StatusCode, want, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

// The website as a browser meets it: browsing and a cart with no account, signing in only to buy.
func TestWebsite(t *testing.T) {
	r := newRig(t)
	price := int64(5000)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Wild honey", Category: "honey", PriceMinor: &price}, []Source{{Kind: "manual", Unit: "piece", Qty: 1}}, 2)
	r.must(err)
	hidden, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Secret jar", Category: "honey", PriceMinor: &price, Status: "paused"}, []Source{{Kind: "manual", Unit: "piece", Qty: 1}}, 2)
	r.must(err)
	pages := fstest.MapFS{"index.html": {Data: []byte("<!DOCTYPE html>shop")}, "shop.js": {Data: []byte("x")}}
	ts := httptest.NewServer((&Web{S: r.s, Pages: pages, Shared: fstest.MapFS{}}).Handler())
	defer ts.Close()
	visit := func() *visitor {
		jar, _ := cookiejar.New(nil)
		return &visitor{t, ts.URL, &http.Client{Jar: jar}}
	}
	a, b := visit(), visit()

	// Every page of the site is the same document, and is protected against being framed or running foreign scripts.
	for _, p := range []string{"/", "/p/wild-honey", "/cart", "/order/x"} {
		res, err := a.c.Get(ts.URL + p)
		r.must(err)
		res.Body.Close()
		if csp := res.Header.Get("Content-Security-Policy"); res.StatusCode != 200 || !strings.Contains(csp, "frame-ancestors 'none'") || strings.Contains(csp, "script-src 'self' 'unsafe") {
			t.Fatal(p, res.StatusCode, csp)
		}
	}
	a.do("GET", "/api/nothing", "", 404)
	a.do("GET", "/nothing.js", "", 404)
	a.do("GET", "/api/products/"+hidden.Slug, "", 404)

	// A form on another website can't fill a cart.
	res, err := a.c.Post(ts.URL+"/api/cart", "application/json", strings.NewReader(`{"listing_id":"`+l.ID+`","qty":1}`))
	r.must(err)
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatal("a write without the shop's header got", res.StatusCode)
	}

	// Both jars go to one guest; the other sees them awaiting payment, and can't take one.
	cart := a.do("POST", "/api/cart", `{"listing_id":"`+l.ID+`","qty":2}`, 200)
	if n := len(cart["items"].([]any)); n != 1 {
		t.Fatal("cart has", n)
	}
	if p := b.do("GET", "/api/products/wild-honey", "", 200); p["available"] != 0.0 || p["awaiting_payment"] != 2.0 {
		t.Fatal(p)
	}
	if p := a.do("GET", "/api/products/wild-honey", "", 200); p["awaiting_payment"] != 0.0 {
		t.Fatal("their own hold counted as someone else's:", p)
	}
	if e := b.do("POST", "/api/cart", `{"listing_id":"`+l.ID+`","qty":1}`, 409); e["code"] != "stock" {
		t.Fatal(e)
	}
	item := cart["items"].([]any)[0].(map[string]any)["id"].(string)
	b.do("DELETE", "/api/cart/"+item, "", 200) // someone else's cart line: nothing happens to it
	if c := a.do("GET", "/api/cart", "", 200); len(c["items"].([]any)) != 1 {
		t.Fatal("another visitor emptied the cart")
	}

	// Checkout asks for a sign-in; the cart survives it.
	if e := a.do("POST", "/api/checkout", `{"name":"Meena"}`, 401); e["code"] != "sign_in" {
		t.Fatal(e)
	}
	a.do("POST", "/api/register", `{"name":"Meena","email":"meena@example.com","password":"sample-pass"}`, 200)
	if c := a.do("GET", "/api/cart", "", 200); len(c["items"].([]any)) != 1 {
		t.Fatal("the cart was lost at sign-in")
	}
	r.now = r.now.Add(21 * time.Minute)
	if e := a.do("POST", "/api/checkout/check", "", 409); e["code"] != "expired" {
		t.Fatal(e)
	}
	a.do("POST", "/api/cart/"+item+"/readd", "", 200)
	a.do("POST", "/api/checkout/check", "", 200)
	order := a.do("POST", "/api/checkout", `{"name":"Meena S","email":"meena@example.com","phone":"98400 00001","address":{"line1":"1 Test St","city":"Testville","postcode":"600001"},"mode":"pickup"}`, 200)["order"].(map[string]any)["id"].(string)
	b.do("GET", "/api/orders/"+order, "", 401)
	b.do("POST", "/api/register", `{"name":"Ravi","email":"ravi@example.com","password":"sample-pass"}`, 200)
	b.do("GET", "/api/orders/"+order, "", 404)
	b.do("GET", "/api/orders/"+order+"/invoice", "", 404)
	if o := a.do("POST", "/api/orders/"+order+"/pay", `{"result":"paid"}`, 200); o["status"] != "paid" {
		t.Fatal(o)
	}

	// The cookies can't be read by scripts, and nothing shows once the farm closes the shop.
	res, err = visit().c.Get(ts.URL + "/api/me")
	r.must(err)
	res.Body.Close()
	for _, c := range res.Cookies() {
		if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
			t.Fatal("cookie", c.Name, "is open to scripts or other sites")
		}
	}
	_, err = r.s.SaveSettings(r.ctx, "f1", "u1", "Green Test Shop", false, r.sh.Settings)
	r.must(err)
	if e := visit().do("GET", "/api/products", "", 503); e["code"] != "closed" {
		t.Fatal(e)
	}
}
