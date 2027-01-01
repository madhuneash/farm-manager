package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/pictures"
	"github.com/madhuneash/farm-manager/internal/shop"
)

func picture(t *testing.T) string {
	img := image.NewRGBA(image.Rect(0, 0, 300, 200))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	for y := 60; y < 150; y++ {
		for x := 100; x < 190; x++ {
			img.SetRGBA(x, y, color.RGBA{150, 90, 10, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

// A product is checked by itself, a wrong picture stops it from going out, and the right one lets it through.
func TestSellElsewhere(t *testing.T) {
	var mu sync.Mutex
	match, sent := "no", map[string]string{}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b bytes.Buffer
		_, _ = b.ReadFrom(r.Body)
		mu.Lock()
		defer mu.Unlock()
		sent[r.URL.Path] = b.String()
		switch r.URL.Path {
		case "/v1/markets":
			_, _ = w.Write([]byte(`{"found":true,"kind":"packed_food","what":"oil from copra","markets":[{"market":"amazon","answer":"yes","why":"fine"},{"market":"facebook","answer":"no","why":"a guess"},{"market":"indiamart","answer":"no","why":"banned","source":"https://example.org/r"}],"papers":["FSSAI"],"tips":[],"sources":[]}`))
		case "/v1/product-photo":
			_, _ = w.Write([]byte(`{"photo_seen":true,"shows":"a whole coconut","match":"` + match + `","why":"","problems":[],"fixes":["square","melt"]}`))
		case "/v1/market-words":
			_, _ = w.Write([]byte(`{"title":"Coconut oil, 1 litre","body":"Pressed from copra. Pure and organic."}`))
		}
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
	farmID := f["id"].(string)
	at := "/api/farms/" + farmID
	c.do("POST", at+"/plots", map[string]any{"name": "East", "area_m2": 100, "crop_id": "custom", "crop_name": "Coconut", "status": "growing"}, true)
	code, l := c.do("POST", at+"/shop/listings", map[string]any{"listing": map[string]any{"title": "Coconut oil", "description": "Pressed from copra", "category": "produce", "unit_label": "1 litre", "price_minor": 30000, "status": "live", "max_per_cart": 5}, "from": []map[string]any{{"kind": "manual", "unit": "piece", "qty": 1}}}, true)
	if code != 200 {
		t.Fatal(code, l)
	}
	page := func() (map[string]any, map[string]any) {
		_, v := c.do("GET", at+"/shop/markets", nil, true)
		return v, v["products"].([]any)[0].(map[string]any)
	}
	answers := func(p map[string]any) string {
		var out []string
		for _, v := range p["verdicts"].([]any) {
			out = append(out, v.(map[string]any)["answer"].(string))
		}
		return strings.Join(out, " ")
	}
	v, p := page()
	if answers(p) != "yes yes yes yes" || len(v["ideas"].([]any)) != 1 {
		t.Fatal(p, v["ideas"])
	}
	for _, i := range v["ideas"].([]any)[0].(map[string]any)["items"].([]any) {
		if i.(map[string]any)["name"] == "Coconut oil" {
			t.Error("already in the shop, so not an idea")
		}
	}
	id := p["listing_id"].(string)
	s.checkNew(t.Context(), false)
	if _, p = page(); p["status"] != "done" || answers(p) != "yes no check yes" { // a ban without a page that says so is only "check"
		t.Fatal(p)
	}
	post := map[string]any{"listing_id": id, "market": "amazon", "status": "ready", "title": "Coconut oil", "body": "Pressed from copra", "details": map[string]string{"brand": "X", "other": "y"}}
	if code, v := c.do("PUT", at+"/shop/markets/posts", post, true); code == 200 || !strings.Contains(v["error"].(string), "photo") {
		t.Fatal("no photo", code, v)
	}
	if code, v := c.do("POST", at+"/shop/listings/"+id+"/photos", map[string]any{"data": picture(t)}, true); code != 200 {
		t.Fatal(code, v)
	}
	s.checkNew(t.Context(), true)
	post["sure"] = true
	if code, v := c.do("PUT", at+"/shop/markets/posts", post, true); code == 200 || !strings.Contains(v["error"].(string), "a whole coconut") {
		t.Fatal("a wrong photo went out", code, v)
	}
	mu.Lock()
	match = "yes"
	mu.Unlock()
	_, p = page()
	photo := p["photos"].([]any)[0].(map[string]any)["id"].(string)
	req, start, err := s.Shop.StartPhotoCheck(t.Context(), farmID, photo, true)
	if err != nil || !start {
		t.Fatal(start, err)
	}
	s.runPhotoCheck(s.Shop, farmID, photo, req)
	post["sure"] = false
	if code, v := c.do("PUT", at+"/shop/markets/posts", post, true); code != 200 {
		t.Fatal(code, v)
	}
	post["market"] = "indiamart"
	post["sure"] = true
	if code, _ := c.do("PUT", at+"/shop/markets/posts", post, true); code == 200 {
		t.Error("the agent found a ban with a page that says so")
	}
	// An edited copy is kept in front of the first, and has to be looked at again.
	if code, v := c.do("POST", at+"/shop/photos/"+photo+"/edit", map[string]any{"square": true, "bright": true, "white": true, "save": true}, true); code != 200 || !strings.HasPrefix(v["photo"].(string), "data:image/jpeg") {
		t.Fatal(code, v)
	}
	if _, p = page(); len(p["photos"].([]any)) != 2 || p["photos"].([]any)[1].(map[string]any)["id"] != photo || p["photos"].([]any)[0].(map[string]any)["status"] != "" {
		t.Fatal(p["photos"])
	}
	// A busy background: cut out by whichever way is set up, once for the preview and the save.
	s.Cutter = &cutter{}
	for _, save := range []bool{false, true} {
		if code, v := c.do("POST", at+"/shop/photos/"+photo+"/edit", map[string]any{"square": true, "white": true, "cut": "local", "save": save}, true); code != 200 || v["cut_off"] != false {
			t.Fatal(code, v)
		}
	}
	if n := s.Cutter.(*cutter).asked; n != 1 {
		t.Error("cut out", n, "times")
	}
	if code, _ := c.do("POST", at+"/shop/photos/"+photo+"/edit", map[string]any{"white": true, "cut": "cloud"}, true); code == 200 {
		t.Error("this agent can't edit pictures")
	}
	// A cloud key only for pictures works beside that same agent, and is asked once for the preview and the save.
	cloud, wantKey := 0, "picture-key"
	art := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/models" { // trying a key is free
			if r.Header.Get("Authorization") != "Bearer "+wantKey {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"id":"some-model"}]}`))
			return
		}
		cloud++
		var in struct {
			Images []struct {
				URL string `json:"image_url"`
			} `json:"images"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if r.URL.Path != "/images/edits" || r.Header.Get("Authorization") != "Bearer "+wantKey || len(in.Images) != 1 {
			t.Error("asked for", r.URL.Path)
			return
		}
		raw, _ := base64.StdEncoding.DecodeString(in.Images[0].URL[strings.Index(in.Images[0].URL, ",")+1:])
		img, err := jpeg.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Error(err)
			return
		}
		out := image.NewNRGBA(img.Bounds())
		for y := range out.Rect.Dy() {
			for x := range out.Rect.Dx() {
				if r, g, b, _ := img.At(x, y).RGBA(); r>>8 > b>>8+60 { // the brown product
					out.SetNRGBA(x, y, color.NRGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255})
				}
			}
		}
		var b bytes.Buffer
		_ = png.Encode(&b, out)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]string{"b64_json": base64.StdEncoding.EncodeToString(b.Bytes())}}})
	}))
	defer art.Close()
	if s.Artist, err = agent.NewCloud(agent.CloudConfig{Provider: "openai", Key: "picture-key", BaseURL: art.URL}); err != nil {
		t.Fatal(err)
	}
	if v, _ := page(); len(v["cutters"].([]any)) != 2 || v["cutters"].([]any)[0] != "local" {
		t.Fatal(v["cutters"])
	}
	for _, save := range []bool{false, true} {
		if code, v := c.do("POST", at+"/shop/photos/"+photo+"/edit", map[string]any{"square": true, "white": true, "cut": "cloud", "save": save}, true); code != 200 {
			t.Fatal(code, v)
		}
	}
	if cloud != 1 {
		t.Error("paid", cloud, "times for one picture")
	}
	// A key saved from the phone or the page goes first. It is tried before it is kept, and never comes back out.
	s.cloudBase, wantKey = art.URL, "a-key-typed-on-the-phone"
	key := func(method, provider, k string, limit int) (int, map[string]any) {
		code, v := c.do(method, at+"/shop/picture-key", map[string]any{"provider": provider, "key": k, "limit": limit}, true)
		if b, _ := json.Marshal(v); strings.Contains(string(b), wantKey) {
			t.Error("the key came back:", string(b))
		}
		return code, v
	}
	s.Pictures = pictures.NewFinder()
	for _, bad := range [][2]string{{"openai", "wrong-but-long-enough"}, {"claude", wantKey}, {"openai", "short"}, {"openai", ""}} {
		if code, _ := key("PUT", bad[0], bad[1], 1); code == 200 {
			t.Error("took", bad)
		}
	}
	if code, v := key("PUT", "openai", wantKey, 1); code != 200 || v["provider"] != "openai" {
		t.Fatal(code, v)
	}
	var kept string
	if err := s.Shop.DB.QueryRow(`SELECT api_key FROM shop_picture_ai`).Scan(&kept); err != nil || strings.Contains(kept, wantKey) {
		t.Error("the key isn't encrypted", err)
	}
	s.Artist, s.lastCut.key, cloud = nil, "", 0
	edit := func() int {
		code, _ := c.do("POST", at+"/shop/photos/"+photo+"/edit", map[string]any{"white": true, "cut": "cloud"}, true)
		return code
	}
	if code := edit(); code != 200 || cloud != 1 {
		t.Error("with the saved key:", code, cloud)
	}
	s.lastCut.key = ""
	if code := edit(); code == 200 || cloud != 1 {
		t.Error("over the month's limit:", code, cloud)
	}
	if code, v := key("PUT", "", "", 5); code != 200 || v["limit"] != 5.0 || v["used"] != 1.0 || v["provider"] != "openai" {
		t.Error("only the limit:", code, v)
	}
	if code := edit(); code != 200 || cloud != 2 {
		t.Error("with a higher limit:", code, cloud)
	}
	if code, v := key("DELETE", "", "", 0); code != 200 || v["provider"] != "" || len(v["cutters"].([]any)) != 1 {
		t.Error("removed:", code, v)
	}
	if code := edit(); code == 200 {
		t.Error("the key is gone")
	}
	// The words: what the farmer never said is left out.
	wreq, err := s.Shop.Prepare(t.Context(), mustShop(t, s, farmID), "", id, "instagram")
	if err != nil {
		t.Fatal(err)
	}
	if w, err := ag.Words(t.Context(), wreq); err != nil || w.Body != "Pressed from copra." {
		t.Error(w, err)
	}
	mu.Lock()
	defer mu.Unlock()
	for path, body := range sent {
		var m map[string]any
		if err := json.Unmarshal([]byte(body), &m); err != nil || strings.Contains(body, "Green Acres") || strings.Contains(body, farmID) {
			t.Error(path, "sent more than the product", err)
		}
	}
}

type cutter struct{ asked int }

func (c *cutter) Outline(context.Context, []byte) ([]byte, error) {
	c.asked++
	m := image.NewGray(image.Rect(0, 0, 300, 200))
	for y := 60; y < 150; y++ {
		for x := 100; x < 190; x++ {
			m.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	var b bytes.Buffer
	err := png.Encode(&b, m)
	return b.Bytes(), err
}

func mustShop(t *testing.T, s *Server, farmID string) shop.Shop {
	sh, err := s.Shop.Load(t.Context(), farmID)
	if err != nil {
		t.Fatal(err)
	}
	return sh
}
