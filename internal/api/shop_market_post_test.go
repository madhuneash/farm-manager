package api

import (
	"encoding/json"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/pictures"
)

// stands in for Instagram and Amazon.
type fakeMarkets struct {
	sync.Mutex
	url                   string
	drafts, shown         int
	publishFails          bool // the post goes up, but the answer is lost
	imageOK               bool
	caption               string
	signedOut             bool
	puts                  []map[string]any
	modes                 []string
	stock                 int64
	patched               []int64
	barcodes              map[string]string
	refuse                string
	renewed               bool
	tokenInSchemaDownload bool
}

func (f *fakeMarkets) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Lock()
	defer f.Unlock()
	say := func(code int, v any) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	type m = map[string]any
	if !strings.HasPrefix(r.URL.Path, "/v27.0") && r.URL.Path != "/refresh_access_token" {
		f.amazon(w, r, say)
		return
	}
	if f.signedOut || !strings.HasPrefix(r.FormValue("access_token"), "ig-secret") {
		say(400, m{"error": m{"message": "Bad token " + r.FormValue("access_token"), "code": 190}})
		return
	}
	switch {
	case r.URL.Path == "/refresh_access_token":
		f.renewed = true
		say(200, m{"access_token": "ig-secret-token-2", "expires_in": 5184000})
	case r.URL.Path == "/v27.0/me":
		say(200, m{"data": []m{{"user_id": "17", "username": "green_acres"}}})
	case r.URL.Path == "/v27.0/17/media":
		f.drafts++
		f.caption = r.FormValue("caption")
		res, err := http.Get(r.FormValue("image_url"))
		if err == nil {
			defer res.Body.Close()
			c, kind, derr := image.DecodeConfig(res.Body)
			f.imageOK = derr == nil && kind == "jpeg" && c.Width >= 320 && res.Header.Get("Content-Type") == "image/jpeg"
		}
		say(200, m{"id": fmt.Sprint("draft", f.drafts)})
	case r.URL.Path == "/v27.0/17/media_publish":
		f.shown++
		if f.publishFails {
			say(500, m{})
			return
		}
		say(200, m{"id": "post1"})
	case r.URL.Path == "/v27.0/post1":
		say(200, m{"permalink": "https://www.instagram.com/p/abc/"})
	case strings.HasPrefix(r.URL.Path, "/v27.0/draft"):
		if f.publishFails && f.shown > 0 {
			say(503, m{})
			return
		}
		state := "FINISHED"
		if f.shown > 0 {
			state = "PUBLISHED"
		}
		say(200, m{"status_code": state})
	default:
		say(404, m{})
	}
}

func (f *fakeMarkets) amazon(w http.ResponseWriter, r *http.Request, say func(int, any)) {
	type m = map[string]any
	if r.URL.Path == "/token" {
		if r.FormValue("client_secret") != "amz-secret" || r.FormValue("grant_type") != "refresh_token" {
			say(400, m{"error": "invalid_client", "error_description": "Wrong secret " + r.FormValue("client_secret")})
			return
		}
		say(200, m{"access_token": "hour-token"})
		return
	}
	if r.URL.Path == "/schema" {
		f.tokenInSchemaDownload = r.Header.Get("x-amz-access-token") != ""
		one := func(title string, v m) m {
			return m{"title": title, "type": "array", "items": m{"type": "object", "required": []string{"value"}, "properties": m{"value": v, "marketplace_id": m{}, "language_tag": m{}}}}
		}
		say(200, m{"required": []string{"item_name", "brand", "flavor", "contains_liquid_contents", "condition_type"}, "properties": m{
			"item_name": one("Title", m{"type": "string"}), "brand": one("Brand", m{"type": "string"}), "product_description": one("Description", m{"type": "string"}),
			"flavor":                   one("Flavour", m{"anyOf": []m{{"type": "string"}, {"enum": []string{"plain", "roast"}, "enumNames": []string{"Plain", "Roasted"}}}}),
			"contains_liquid_contents": one("Is it liquid?", m{"type": "boolean"}), "condition_type": one("Condition", m{"type": "string", "enum": []string{"new_new", "used_good"}}),
			"merchant_suggested_asin": one("ASIN", m{"type": "string"}), "supplier_declared_has_product_identifier_exemption": one("Exemption", m{"type": "boolean"}),
		}})
		return
	}
	if r.Header.Get("x-amz-access-token") != "hour-token" {
		say(403, m{"errors": []m{{"code": "Unauthorized", "message": "no"}}})
		return
	}
	switch {
	case r.URL.Path == "/catalog/2022-04-01/items":
		items := []m{}
		if a := f.barcodes[r.FormValue("identifiers")]; a != "" {
			items = append(items, m{"asin": a, "summaries": []m{{"itemName": "Brand coconut oil 1 L", "brand": "Brand"}}})
		}
		say(200, m{"items": items})
	case r.URL.Path == "/definitions/2020-09-01/productTypes":
		say(200, m{"productTypes": []m{{"name": "EDIBLE_OIL_VEGETABLE", "displayName": "Edible oil"}, {"name": "HAIR_OIL"}}})
	case strings.HasPrefix(r.URL.Path, "/definitions/"):
		say(200, m{"schema": m{"link": m{"resource": f.url + "/schema"}}})
	case r.Method == "PUT":
		var b m
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.puts, f.modes = append(f.puts, b), append(f.modes, r.FormValue("mode"))
		if f.refuse != "" {
			say(200, m{"status": "INVALID", "issues": []m{{"message": f.refuse, "severity": "ERROR"}}})
			return
		}
		if r.FormValue("mode") == "" {
			f.stock = int64(b["attributes"].(m)["fulfillment_availability"].([]any)[0].(m)["quantity"].(float64))
		}
		say(200, m{"status": "ACCEPTED", "issues": []m{}})
	case r.Method == "PATCH":
		var b struct {
			Patches []struct {
				Path  string
				Value []struct{ Quantity int64 }
			}
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.stock = b.Patches[0].Value[0].Quantity
		f.patched = append(f.patched, f.stock)
		say(200, m{"status": "ACCEPTED"})
	case r.Method == "GET":
		say(200, m{"summaries": []m{{"asin": "B0NEW", "productType": "EDIBLE_OIL_VEGETABLE", "status": []string{"BUYABLE"}}}, "fulfillmentAvailability": []m{{"fulfillmentChannelCode": "DEFAULT", "quantity": f.stock}}})
	}
}

type postRig struct {
	t          *testing.T
	s          *Server
	c          *client
	f          *fakeMarkets
	at, id     string
	farmID     string
	door       *httptest.Server
	publicDoor string
}

func newPostRig(t *testing.T) *postRig {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	farms := farm.New(conn)
	f := &fakeMarkets{barcodes: map[string]string{}}
	fs := httptest.NewServer(f)
	t.Cleanup(fs.Close)
	f.url = fs.URL
	s := &Server{Accounts: account.New(conn), Farms: farms, Shop: openShop(t, farms), ShopLocal: true, Pictures: pictures.NewFinder(), marketAt: marketAt{fs.URL, fs.URL, fs.URL + "/token", true, time.Millisecond}}
	door := httptest.NewServer(s.OpenPhotoDoor("8092"))
	t.Cleanup(door.Close)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	c := newClient(t, ts)
	c.do("POST", "/api/auth/register", map[string]string{"email": "o@example.com", "name": "Test", "password": "longpassword"}, true)
	_, fm := c.do("POST", "/api/farms", map[string]any{"name": "Green Acres", "country": "IN", "species": []string{"goat"}}, true)
	g := &postRig{t: t, s: s, c: c, f: f, farmID: fm["id"].(string), door: door}
	g.at = "/api/farms/" + g.farmID + "/shop"
	code, l := c.do("POST", g.at+"/listings", map[string]any{"listing": map[string]any{"title": "Coconut oil", "description": "Pressed from copra", "category": "produce", "unit_label": "1 litre", "price_minor": 30000, "status": "live", "max_per_cart": 5}, "from": []map[string]any{{"kind": "manual", "unit": "piece", "qty": 1}}}, true)
	if code != 200 {
		t.Fatal(code, l)
	}
	g.id = g.product()["listing_id"].(string)
	g.have(8)
	if code, v := c.do("POST", g.at+"/listings/"+g.id+"/photos", map[string]string{"data": "data:image/jpeg;base64," + picture(t)}, true); code >= 300 {
		t.Fatal(code, v)
	}
	return g
}

func (g *postRig) have(n int) {
	g.t.Helper()
	g.ok("PUT", "/listings/"+g.id+"/stock", map[string]any{"units": n})
}

func (g *postRig) product() map[string]any {
	_, v := g.c.do("GET", g.at+"/markets", nil, true)
	return v["products"].([]any)[0].(map[string]any)
}

func (g *postRig) post(market string) map[string]any {
	for _, x := range g.product()["posts"].([]any) {
		if m := x.(map[string]any); m["market"] == market {
			return m
		}
	}
	return nil
}

func (g *postRig) ok(method, path string, body any) map[string]any {
	g.t.Helper()
	code, v := g.c.do(method, g.at+path, body, true)
	if code != 200 {
		g.t.Fatal(method, path, code, v)
	}
	return v
}

func (g *postRig) no(method, path string, body any, want string) {
	g.t.Helper()
	code, v := g.c.do(method, g.at+path, body, true)
	if say, _ := v["error"].(string); code < 400 || !strings.Contains(say, want) {
		g.t.Fatal(method, path, code, v, "want", want)
	}
}

func (g *postRig) sent(market string) map[string]any {
	g.t.Helper()
	for range 300 {
		if x := g.post(market); x["remote"].(map[string]any)["state"] != "sending" {
			return x
		}
		time.Sleep(10 * time.Millisecond)
	}
	g.t.Fatal("still sending")
	return nil
}

func (g *postRig) connect() {
	g.ok("PUT", "/markets/accounts/instagram", map[string]any{"keys": map[string]string{"token": "ig-secret-token"}})
	g.ok("PUT", "/markets/accounts/amazon", map[string]any{"keys": map[string]string{"seller_id": "A1SELLER", "client_id": "amzn1.app", "client_secret": "amz-secret", "refresh_token": "Atzr|refresh"}})
	g.ok("PUT", "/markets/photo-door", map[string]string{"base": g.door.URL})
}

func TestMarketAccounts(t *testing.T) {
	g := newPostRig(t)
	g.no("PUT", "/markets/accounts/instagram", map[string]any{"keys": map[string]string{"token": "wrong-token"}}, "Instagram says: Bad token …")
	g.no("PUT", "/markets/accounts/amazon", map[string]any{"keys": map[string]string{"seller_id": "A1SELLER", "client_id": "amzn1.app", "client_secret": "not-this", "refresh_token": "Atzr|refresh"}}, "Wrong secret …")
	g.no("PUT", "/markets/accounts/amazon", map[string]any{"keys": map[string]string{"seller_id": "A1SELLER"}}, "every box")
	for _, bad := range []string{"http://farm.example.com", "https://192.168.1.4", "https://printer.local", "https://x", "https://user@farm.example.com", "https://[::1]"} {
		g.no("PUT", "/markets/photo-door", map[string]string{"base": bad}, "https://")
	}
	other := httptest.NewServer(http.NotFoundHandler())
	defer other.Close()
	g.no("PUT", "/markets/photo-door", map[string]string{"base": other.URL}, "8092")
	g.connect()
	_, v := g.c.do("GET", g.at+"/markets", nil, true)
	raw, _ := json.Marshal(v)
	for _, secret := range []string{"ig-secret", "amz-secret", "Atzr", "amzn1.app"} {
		if strings.Contains(string(raw), secret) {
			t.Error("the page shows", secret)
		}
	}
	if len(v["accounts"].([]any)) != 2 || v["photo_door"] != g.door.URL {
		t.Fatal(v["accounts"], v["photo_door"])
	}
	rows, err := g.s.Farms.DB.Query(`SELECT secret FROM shop_market_accounts`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var x string
		_ = rows.Scan(&x)
		if strings.Contains(x, "secret") || strings.Contains(x, "token") {
			t.Error("stored in the clear")
		}
	}
	rows.Close()
	// A connection with little time left is renewed by itself.
	if _, err := g.s.Farms.DB.Exec(`UPDATE shop_market_accounts SET saved_ms=1,expires_ms=? WHERE market='instagram'`, time.Now().Add(48*time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	g.s.lookAfterMarkets(t.Context())
	keys, err := g.s.Shop.MarketKeys(t.Context(), g.farmID, "instagram")
	if err != nil || !g.f.renewed || keys["token"] != "ig-secret-token-2" {
		t.Fatal(err, g.f.renewed)
	}
	g.ok("DELETE", "/markets/accounts/instagram", nil)
	g.no("POST", "/markets/publish", map[string]any{"listing_id": g.id, "market": "instagram", "title": "a", "body": "b", "sure": true}, "connect your Instagram account")
	// The public demo connects nothing.
	g.s.Pictures = nil
	g.no("PUT", "/markets/accounts/instagram", map[string]any{"keys": map[string]string{"token": "ig-secret-token"}}, "can't be connected here")
}

func TestPostToInstagram(t *testing.T) {
	g := newPostRig(t)
	in := map[string]any{"listing_id": g.id, "market": "instagram", "title": "Coconut oil", "body": "Pressed from copra", "sure": true}
	g.no("POST", "/markets/publish", in, "connect your Instagram")
	g.ok("PUT", "/markets/accounts/instagram", map[string]any{"keys": map[string]string{"token": "ig-secret-token"}})
	g.no("POST", "/markets/publish", in, "public photo address")
	g.connect()
	in["sure"] = false
	g.no("POST", "/markets/publish", in, "tick that you have checked")
	in["sure"] = true
	g.ok("POST", "/markets/publish", in)
	x := g.sent("instagram")
	if x["status"] != "posted" || x["url"] != "https://www.instagram.com/p/abc/" || !g.f.imageOK || g.f.shown != 1 || g.f.caption != "Coconut oil\n\nPressed from copra" {
		t.Fatal(x, g.f.imageOK, g.f.shown, g.f.caption)
	}
	g.no("POST", "/markets/publish", in, "posted already")
}

// When the answer to a post is lost, trying again looks first instead of posting twice.
func TestInstagramNeverTwice(t *testing.T) {
	g := newPostRig(t)
	g.connect()
	in := map[string]any{"listing_id": g.id, "market": "instagram", "title": "Coconut oil", "body": "Pressed from copra", "sure": true}
	g.f.publishFails = true
	g.ok("POST", "/markets/publish", in)
	if x := g.sent("instagram"); x["status"] == "posted" || x["remote"].(map[string]any)["state"] != "failed" {
		t.Fatal(x)
	}
	g.ok("POST", "/markets/publish", in) // still no clear answer: it waits
	if x := g.sent("instagram"); x["status"] == "posted" || g.f.shown != 1 {
		t.Fatal(x, g.f.shown)
	}
	g.f.Lock()
	g.f.publishFails = false
	g.f.Unlock()
	g.ok("POST", "/markets/publish", in)
	if x := g.sent("instagram"); x["status"] != "posted" || g.f.shown != 1 || g.f.drafts != 1 {
		t.Fatal(x, g.f.shown, g.f.drafts)
	}
}

func TestInstagramSignedOut(t *testing.T) {
	g := newPostRig(t)
	g.connect()
	g.f.signedOut = true
	g.ok("POST", "/markets/publish", map[string]any{"listing_id": g.id, "market": "instagram", "title": "Coconut oil", "body": "Pressed", "sure": true})
	x := g.sent("instagram")
	_, v := g.c.do("GET", g.at+"/markets", nil, true)
	raw, _ := json.Marshal(v)
	if x["status"] == "posted" || !strings.Contains(string(raw), `"error":"Instagram says`) || strings.Contains(string(raw), "ig-secret") {
		t.Fatal(string(raw))
	}
}

func TestPostToAmazon(t *testing.T) {
	g := newPostRig(t)
	g.connect()
	in := map[string]any{"listing_id": g.id, "title": "Coconut oil", "body": "Pressed from copra", "sure": true, "details": map[string]string{"brand": "Generic", "price": "1,250.5", "offer": "9"}}
	g.no("POST", "/markets/amazon/check", in, "8 at most")
	in["details"] = map[string]string{"brand": "Generic", "price": "1,250.5", "offer": "6"}
	g.ok("POST", "/markets/amazon/check", in)
	plan := func() (map[string]any, map[string]any) {
		r := g.post("amazon")["remote"].(map[string]any)
		return r, r["amazon"].(map[string]any)
	}
	r, a := plan()
	var asked []string
	for _, n := range a["needs"].([]any) {
		asked = append(asked, n.(map[string]any)["id"].(string))
	}
	if strings.Join(asked, " ") != "supplier_declared_has_product_identifier_exemption contains_liquid_contents flavor" || a["type"] != "EDIBLE_OIL_VEGETABLE" || r["state"] != nil || len(g.f.puts) != 0 {
		t.Fatal(asked, a, r)
	}
	out := map[string]any{"listing_id": g.id, "market": "amazon", "title": "Coconut oil", "body": "Pressed from copra", "sure": true, "details": in["details"]}
	g.no("POST", "/markets/publish", out, "Check with Amazon")
	in["type"], in["more"] = "EDIBLE_OIL_VEGETABLE", map[string]string{"flavor": "plain", "contains_liquid_contents": "true", "supplier_declared_has_product_identifier_exemption": "true"}
	g.f.refuse = "The brand isn't approved"
	g.ok("POST", "/markets/amazon/check", in)
	if r, a := plan(); r["state"] != nil || !strings.Contains(fmt.Sprint(a["issues"]), "isn't approved") {
		t.Fatal(r, a)
	}
	g.f.refuse = ""
	g.ok("POST", "/markets/amazon/check", in)
	if r, _ := plan(); r["state"] != "checked" || g.f.stock != 0 || g.f.modes[len(g.f.modes)-1] != "VALIDATION_PREVIEW" || g.f.tokenInSchemaDownload {
		t.Fatal(r, g.f.modes)
	}
	out["title"] = "Another oil"
	g.no("POST", "/markets/publish", out, "has changed")
	out["title"] = "Coconut oil"
	g.ok("POST", "/markets/publish", out)
	x := g.sent("amazon")
	attrs, _ := json.Marshal(g.f.puts[len(g.f.puts)-1])
	if x["status"] != "posted" || g.f.stock != 6 || !strings.Contains(string(attrs), `"value_with_tax":1250.50`) && !strings.Contains(string(attrs), `"value_with_tax":1250.5`) || !strings.Contains(string(attrs), g.door.URL+"/p/") || !strings.Contains(string(attrs), `"flavor":[{"language_tag":"en_IN","marketplace_id":"A21TJRUUN4KGV","value":"plain"}]`) {
		t.Fatal(x, g.f.stock, string(attrs))
	}

	// Nothing changes at Amazon while the farm has enough; when it has fewer, the quantity goes down, never up.
	pass := func() {
		if _, err := g.s.Farms.DB.Exec(`UPDATE shop_market_posts SET remote_ms=1`); err != nil {
			t.Fatal(err)
		}
		g.s.lookAfterMarkets(t.Context())
	}
	pass()
	if len(g.f.patched) != 0 || g.post("amazon")["url"] != "https://www.amazon.in/dp/B0NEW" {
		t.Fatal(g.f.patched, g.post("amazon"))
	}
	g.have(3)
	pass()
	g.have(50)
	pass()
	if fmt.Sprint(g.f.patched) != "[3]" || g.f.stock != 3 {
		t.Fatal(g.f.patched, g.f.stock)
	}
	out["status"] = "down"
	g.ok("PUT", "/markets/posts", out)
	if x := g.post("amazon"); g.f.stock != 0 || x["status"] != "down" || x["remote"].(map[string]any)["state"] != nil {
		t.Fatal(g.f.stock, x)
	}
	pass()
	if len(g.f.patched) != 2 {
		t.Error("touched after it was taken down", g.f.patched)
	}
}

// A barcode that is on Amazon already only adds the farm's offer, once the farmer says it is the same product.
func TestAmazonSameProduct(t *testing.T) {
	g := newPostRig(t)
	g.ok("PUT", "/markets/accounts/amazon", map[string]any{"keys": map[string]string{"seller_id": "A1SELLER", "client_id": "amzn1.app", "client_secret": "amz-secret", "refresh_token": "Atzr|refresh"}})
	g.f.barcodes["8901234567890"] = "B0THERE"
	in := map[string]any{"listing_id": g.id, "title": "Coconut oil", "body": "Pressed", "sure": true, "details": map[string]string{"price": "300", "offer": "2", "barcode": "8901234567890"}}
	g.ok("POST", "/markets/amazon/check", in)
	a := g.post("amazon")["remote"].(map[string]any)["amazon"].(map[string]any)
	if a["found"].(map[string]any)["asin"] != "B0THERE" || len(g.f.puts) != 0 {
		t.Fatal(a)
	}
	in["same"], in["more"] = "yes", map[string]string{"item_name": "x", "brand": "y", "flavor": "plain", "contains_liquid_contents": "true"}
	g.ok("POST", "/markets/amazon/check", in)
	last := g.f.puts[len(g.f.puts)-1]
	if last["requirements"] != "LISTING_OFFER_ONLY" || !strings.Contains(fmt.Sprint(last["attributes"]), "B0THERE") {
		t.Fatal(last)
	}
}

func TestPhotoDoorShowsOnlyLinkedPhotos(t *testing.T) {
	g := newPostRig(t)
	get := func(path string) (int, string) {
		res, err := http.Get(g.door.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	photo := g.product()["photos"].([]any)[0].(map[string]any)["id"].(string)
	for _, p := range []string{"/", "/api/me", g.at + "/markets", "/p/", "/p/" + photo + ".jpg", "/p/" + strings.Repeat("a", 48) + ".jpg", "/p/../api/me"} {
		if code, _ := get(p); code != 404 {
			t.Error(p, code)
		}
	}
	link, err := g.s.Shop.PhotoLink(t.Context(), g.farmID, "", photo, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := get(link); code != 200 {
		t.Fatal(code)
	}
	if _, err := g.s.Shop.PhotoLink(t.Context(), "another", "", photo, time.Hour); err == nil {
		t.Error("another farm's photo")
	}
	if _, err := g.s.Farms.DB.Exec(`UPDATE shop_photo_links SET until_ms=1`); err != nil {
		t.Fatal(err)
	}
	if code, _ := get(link); code != 404 {
		t.Error("an old link still works")
	}
}
