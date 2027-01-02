package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// Text typed into the app, its addresses or its searches must never become part of a database command. Another farm's secret is the
// bait: none of these may bring it up, change it, or upset the database.
func TestNothingTypedReachesTheDatabaseAsACommand(t *testing.T) {
	attacks := []string{
		`x' OR '1'='1`,
		`x" OR "1"="1`,
		`x') UNION SELECT name,name,name,name,name,name,name FROM animals--`,
		`x'; UPDATE farms SET name='HACKED'; DROP TABLE money_entries;--`,
		`%' OR nickname LIKE '%`,
	}
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var log bytes.Buffer
	farms := farm.New(conn)
	s := &Server{Accounts: account.New(conn), Farms: farms, Shop: openShop(t, farms), ShopLocal: true, Log: slog.New(slog.NewTextHandler(&log, nil))}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	victim := newClient(t, ts)
	victim.do("POST", "/api/auth/register", map[string]string{"email": "v@example.com", "name": "TOPSECRET owner", "password": "longpassword"}, true)
	_, vf := victim.do("POST", "/api/farms", map[string]any{"name": "TOPSECRET farm", "country": "IN", "species": []string{"cow"}}, true)
	victim.do("POST", "/api/farms/"+vf["id"].(string)+"/animals", map[string]any{"species_id": "cow", "sex": "female", "nickname": "TOPSECRET cow"}, true)

	c := newClient(t, ts)
	c.do("POST", "/api/auth/register", map[string]string{"email": "o@example.com", "name": "Test", "password": "longpassword"}, true)
	_, f := c.do("POST", "/api/farms", map[string]any{"name": "Own", "country": "IN", "species": []string{"cow", "chicken"}}, true)
	at := "/api/farms/" + f["id"].(string)
	id := func(path string, body map[string]any) string {
		code, v := c.do("POST", at+path, body, true)
		got, _ := v["id"].(string)
		if code != 201 || got == "" {
			t.Fatalf("POST %s: %d %v", path, code, v)
		}
		return got
	}
	cow := id("/animals", map[string]any{"species_id": "cow", "sex": "female"})
	plot := id("/plots", map[string]any{"name": "East", "area_m2": 100, "crop_id": "custom", "crop_name": "Coconut"})

	tables := func() (n int) {
		_ = conn.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table'`).Scan(&n)
		return
	}
	before, tried := tables(), 0
	stored, took := 0, map[string]int{}
	try := func(method, path string, body any) {
		t.Helper()
		tried++
		log.Reset()
		code, v := c.do(method, path, body, true)
		said, _ := json.Marshal(v)
		if method == "POST" && code < 300 {
			stored++
			took[path]++
		}
		if code == 500 || regexp.MustCompile(`(?i)syntax error|unrecognized token|no such column|SQL logic`).MatchString(log.String()+string(said)) {
			t.Errorf("%s %s %v: %d %s\n%s", method, path, body, code, said, log.String())
		}
		if bytes.Contains(said, []byte("TOPSECRET")) {
			t.Errorf("%s %s %v brought up the other farm", method, path, body)
		}
	}

	// Every address, with the attack in place of an id and in every search word the app reads.
	src := ""
	for _, file := range []string{"server.go", "shop.go", "shop_markets.go", "shop_market_post.go"} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		src += string(b)
	}
	words := url.Values{}
	for _, m := range regexp.MustCompile(`\.Get\("([a-z_]+)"\)`).FindAllStringSubmatch(src+readAll(t), -1) {
		words.Set(m[1], "")
	}
	routes := regexp.MustCompile(`"(GET|POST|PUT|DELETE) ?"? ?\+? ?(at|")?([^"`+"`"+`]*/[^"]*)"`).FindAllStringSubmatch(src, -1)
	hole := regexp.MustCompile(`\{[a-z]+\}`)
	seen := 0
	for _, r := range routes {
		path := strings.Replace(r[3], "/api/farms/{farm}", at, 1)
		if !strings.HasPrefix(path, "/api/") {
			path = at + "/shop" + path
		}
		if strings.Contains(path, "/auth/log") || strings.Contains(path, "geocode") || strings.Contains(path, "/link") {
			continue // signs out, or asks the internet
		}
		seen++
		for _, a := range attacks {
			p := hole.ReplaceAllString(path, url.PathEscape(a))
			if r[1] != "GET" {
				if p != path {
					try(r[1], p, map[string]any{})
				}
				continue
			}
			if p != path {
				try("GET", p, nil)
			}
			for w := range words {
				try("GET", hole.ReplaceAllString(path, cow)+"?"+url.Values{w: {a}}.Encode(), nil)
			}
		}
	}
	if seen < 150 || len(words) < 20 {
		t.Fatalf("found only %d addresses and %d search words: the pattern above no longer fits the code", seen, len(words))
	}

	// Every box of the main forms, one at a time.
	forms := map[string]map[string]any{
		"/animals":                 {"species_id": "cow", "sex": "female", "breed": "Jersey", "nickname": "A", "own_tag": "T1", "dob": "2025-01-01", "source": "bought", "notes": "n"},
		"/batches":                 {"species_id": "chicken", "name": "B", "live_count": 10, "purpose": "eggs"},
		"/plots":                   {"name": "P", "area_m2": 50, "crop_id": "custom", "crop_name": "Okra", "variety": "v", "notes": "n"},
		"/houseplants":             {"plant_id": "", "custom_name": "Fern", "nickname": "F", "room": "Hall", "notes": "n"},
		"/locations":               {"kind": "shed", "name": "S", "notes": "n"},
		"/hives":                   {"name": "H", "site": "s", "notes": "n"},
		"/stores":                  {"kind": "compost", "name": "C", "crop": "", "notes": "n"},
		"/money":                   {"kind": "running", "category": "feed", "amount_minor": 100, "description": "d", "date": "2027-01-01", "link_type": "animal", "link_id": cow},
		"/events":                  {"subject_type": "animal", "subject_id": cow, "type": "note", "date": "2027-01-01", "data": map[string]any{"text": "n"}},
		"/notes":                   {"subject_type": "animal", "subject_id": cow, "title": "t", "note": "d", "due_on": "2027-02-01", "repeats": "none"},
		"/written-notes":           {"subject_type": "plot", "subject_id": plot, "text": "t"},
		"/orders":                  {"customer": "Ann", "phone": "1", "item": "eggs", "category": "eggs", "qty": 1, "unit": "box", "amount_minor": 100, "due_on": "2027-02-01", "notes": "n"},
		"/workers":                 {"name": "W", "phone": "1", "notes": "n"},
		"/say":                     {"text": "sold 3 eggs"},
		"/members":                 {"email": "v@example.com", "role": "worker"},
		"/stock":                   {"name": "Bran", "unit": "kg", "kind": "feed", "species_id": "cow"},
		"/plots/" + plot + "/logs": {"type": "weeding", "date": "2027-01-01", "notes": "n"},
	}
	for path, form := range forms {
		if code, v := c.do("POST", at+path, form, true); code >= 300 {
			t.Errorf("the plain form for %s is refused, so its attacks prove nothing: %d %v", path, code, v)
		}
		for k, v := range form {
			if _, ok := v.(string); !ok {
				continue
			}
			for _, a := range attacks {
				body := maps.Clone(form)
				body[k] = a
				try("POST", at+path, body)
			}
		}
	}
	for path := range forms {
		if took[at+path] == 0 {
			t.Logf("nothing stored through %s", path)
		}
	}
	// What was stored is then read back and searched for.
	for _, p := range []string{"/animals?q=UNION", "/batches", "/plots", "/search?q=DROP", "/today", "/money", "/orders", "/notes"} {
		try("GET", at+p, nil)
	}
	for _, a := range attacks {
		for _, k := range []string{"email", "password"} {
			in := map[string]string{"email": "v@example.com", "password": "wrong-password"}
			in[k] = a
			if code, _ := newClient(t, ts).do("POST", "/api/auth/login", in, true); code == 200 {
				t.Errorf("signed in with %q as the %s", a, k)
			}
		}
	}

	if n := tables(); n != before {
		t.Errorf("%d tables, were %d", n, before)
	}
	var name, sound string
	_ = conn.QueryRow(`SELECT name FROM farms WHERE id=?`, vf["id"]).Scan(&name)
	_ = conn.QueryRow(`PRAGMA integrity_check`).Scan(&sound)
	if name != "TOPSECRET farm" || sound != "ok" {
		t.Errorf("the other farm is %q, the database %q", name, sound)
	}
	t.Log(fmt.Sprintf("%d addresses, %d search words, %d attempts, %d attacks stored as plain text", seen, len(words), tried, stored))
}

// readAll is the code of this package, to find every search word it reads.
func readAll(t *testing.T) string {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	out := ""
	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".go") && !strings.HasSuffix(f.Name(), "_test.go") {
			b, _ := os.ReadFile(f.Name())
			out += string(b)
		}
	}
	return out
}
