package demo

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/web"
)

func host(t *testing.T) (*Host, *httptest.Server) {
	t.Helper()
	h := &Host{Pages: web.Files(), ShopPages: web.Shop(), Dir: t.TempDir(), Max: 3, Idle: time.Hour, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: time.Now}
	s := httptest.NewServer(h.Handler())
	h.Base = s.URL
	if _, _, err := h.seed(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close(); h.closeAll() })
	return h, s
}

type visitor struct {
	t *testing.T
	c *http.Client
	u string
}

func visit(t *testing.T, s *httptest.Server) visitor {
	jar, _ := cookiejar.New(nil)
	return visitor{t, &http.Client{Jar: jar}, s.URL}
}

func (v visitor) do(method, path, with, body string) (int, string) {
	v.t.Helper()
	r, _ := http.NewRequest(method, v.u+path, strings.NewReader(body))
	r.Header.Set("X-Requested-With", with)
	res, err := v.c.Do(r)
	if err != nil {
		v.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func (v visitor) begin(to string) (int, string) {
	v.t.Helper()
	res, err := v.c.PostForm(v.u+"/demo", url.Values{"to": {to}})
	if err != nil {
		v.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func farmOf(t *testing.T, v visitor) string {
	t.Helper()
	_, s := v.do("GET", "/api/session", "", "")
	_, s, _ = strings.Cut(s, `"farms":[{"id":"`)
	id, _, ok := strings.Cut(s, `"`)
	if !ok {
		t.Fatal("no farm")
	}
	return "/api/farms/" + id
}

func TestVisitorsHaveTheirOwnFarm(t *testing.T) {
	t.Parallel()
	_, s := host(t)
	a, b := visit(t, s), visit(t, s)
	if _, page := a.do("GET", "/", "", ""); !strings.Contains(page, "Try Farm Manager") {
		t.Fatal("a new visitor should see the start page")
	} else if !strings.Contains(page, download) || !strings.Contains(page, "you add your own animals") {
		t.Fatal("the start page should say where to get the app")
	}
	if _, page := a.do("GET", "/shop/p/anything", "", ""); !strings.Contains(page, "Try Farm Manager") {
		t.Fatal("the shop needs a demo first")
	}
	if code, page := a.begin("farm"); code != 200 || !strings.Contains(page, `name="farm-demo"`) || !strings.Contains(page, "made-up farm") || !strings.Contains(page, download) {
		t.Fatal(code, page)
	}
	if code, page := b.begin("shop"); code != 200 || !strings.Contains(page, `src="/shop/shop.js"`) || !strings.Contains(page, "Demo shop") {
		t.Fatal(code, page)
	}
	f := farmOf(t, a)
	if code, out := a.do("POST", f+"/written-notes", "farm-manager", `{"subject_type":"species","subject_id":"cow","text":"x"}`); code < 400 {
		t.Log(out)
	}
	if code, out := a.do("POST", f+"/animals", "farm-manager", `{"species_id":"cow","nickname":"Only mine","sex":"female"}`); code != 201 && code != 200 {
		t.Fatal(code, out)
	}
	if _, out := a.do("GET", f+"/animals", "", ""); !strings.Contains(out, "Only mine") {
		t.Fatal("the visitor's own animal is missing")
	}
	if _, out := b.do("GET", f+"/animals", "", ""); strings.Contains(out, "Only mine") || !strings.Contains(out, "Lakshmi") {
		t.Fatal("one visitor sees another's farm", out)
	}
	for _, p := range []string{"/dashboard", "/shop", "/shop/orders", "/stock", "/plots", "/money", "/help", "/breeding"} {
		if code, out := a.do("GET", f+p, "", ""); code != 200 {
			t.Fatal(p, code, out)
		}
	}
	if _, out := a.do("GET", f+"/shop/orders", "", ""); !strings.Contains(out, "Meena") || !strings.Contains(out, "Ravi") {
		t.Fatal("the shop's orders are missing", out)
	}
	if code, out := b.do("GET", "/shop/api/products", "", ""); code != 200 || !strings.Contains(out, "honey") {
		t.Fatal(code, out)
	}
}

func TestSwitchedOff(t *testing.T) {
	t.Parallel()
	_, s := host(t)
	v := visit(t, s)
	v.begin("farm")
	f := farmOf(t, v)
	for _, c := range [][2]string{{"POST", "/api/auth/register"}, {"POST", "/api/auth/login"}, {"POST", "/api/farms"}, {"POST", "/api/link/pair-code"}, {"POST", f + "/members"}, {"POST", f + "/help"},
		{"POST", f + "/plant-id"}, {"POST", f + "/photos"}, {"POST", f + "/feed/check"}, {"POST", f + "/market/check"}, {"POST", f + "/health/watch"}, {"POST", f + "/crops/details"}, {"POST", f + "/agent/test"},
		{"POST", f + "/plots/x/advice"}, {"POST", f + "/farm-plans/photo"}, {"POST", f + "/shop/listings/x/photos"}, {"POST", f + "/shop/plants/x"}, {"GET", f + "/feed/shops"}} {
		if code, out := v.do(c[0], c[1], "farm-manager", "{}"); code != 403 || !strings.Contains(out, "switched off") {
			t.Error(c, code, out)
		}
	}
	if code, _ := v.do("GET", "/shop/auth/google", "", ""); code != 404 {
		t.Error("sign-in with Google should be off", code)
	}
}

// The newest parts have something to show, and the weather and its places are made up.
func TestWhatIsNewIsThere(t *testing.T) {
	t.Parallel()
	_, s := host(t)
	v := visit(t, s)
	v.begin("farm")
	f := farmOf(t, v)
	see := func(path string, words ...string) string {
		t.Helper()
		code, out := v.do("GET", path, "", "")
		for _, w := range words {
			if code != 200 || !strings.Contains(out, w) {
				t.Fatalf("%s: %d, no %s in %.900s", path, code, w, out)
			}
		}
		return out
	}
	see(f+"/animal-weather", `"place_name":"Exampleville"`, `"elsewhere":false`, `"kind":"heat"`, "made up for this demo")
	see("/api/geocode/suggest?q=sample", "Sample Hills")
	see("/api/geocode/suggest?q=anywhere", "Exampleville", "Port Example")
	see("/api/geocode/place?id=Port+Example", `"latitude":13`)
	see(f+"/animal-weather?lat=13&lon=80&name=Port+Example", `"elsewhere":true`, `"kind":"rain"`)
	see(f+"/events", "vet_visit", "illness", "labour")
	see(f+"/houseplants", `"age_stage":"`)
	plots := see(f+"/plots", "Coconut")
	id := ""
	for _, p := range strings.Split(plots, `"id":"`)[1:] {
		if head, _, _ := strings.Cut(p, `"area_m2"`); strings.Contains(head, "Coconut grove") {
			id, _, _ = strings.Cut(p, `"`)
		}
	}
	see(f+"/plots/"+id, `"yielding"`, `"growing"`, "made up for this demo")
}

// A demo that runs past midnight makes its farm again, so that its records end on the new day.
func TestANewDay(t *testing.T) {
	t.Parallel()
	h, s := host(t)
	h.Now = func() time.Time { return time.Now().AddDate(0, 0, -1) }
	visit(t, s).begin("farm")
	h.Now = time.Now
	if code, _ := visit(t, s).begin("farm"); code != 200 {
		t.Fatal("no farm on the next day", code)
	}
}

func TestFarmsAreClosedAndLimited(t *testing.T) {
	t.Parallel()
	h, s := host(t)
	y, mo, d := time.Now().Date()
	now := time.Date(y, mo, d, 12, 0, 0, 0, time.Local) // noon, so that the ten minutes below never reach tomorrow
	h.Now = func() time.Time { return now }
	first := visit(t, s)
	first.begin("farm")
	for range 2 {
		visit(t, s).begin("farm")
	}
	if code, page := visit(t, s).begin("farm"); code != 503 || !strings.Contains(page, "busy") {
		t.Fatal("a farm in use must not be closed for a new visitor", code)
	}
	now = now.Add(10 * time.Minute)
	if code, _ := visit(t, s).begin("farm"); code != 200 {
		t.Fatal("a farm left alone makes room", code)
	}
	if len(h.rooms) != 3 {
		t.Fatal(len(h.rooms))
	}
	now = now.Add(2 * time.Hour)
	h.sweep()
	if len(h.rooms) != 0 {
		t.Fatal("old farms stay open")
	}
	left, _ := os.ReadDir(h.Dir)
	for _, f := range left {
		if !strings.HasPrefix(f.Name(), "seed.db") {
			t.Error("left behind:", f.Name())
		}
	}
	if _, page := first.do("GET", "/", "", ""); !strings.Contains(page, "Try Farm Manager") {
		t.Fatal("an ended demo should lead to the start page")
	}
	if code, _ := first.do("GET", "/api/farms", "", ""); code != 401 {
		t.Fatal(code)
	}
}

func TestStartingAgainClosesTheOldFarm(t *testing.T) {
	t.Parallel()
	h, s := host(t)
	v := visit(t, s)
	v.begin("farm")
	v.begin("shop")
	if len(h.rooms) != 1 {
		t.Fatal(len(h.rooms))
	}
}
