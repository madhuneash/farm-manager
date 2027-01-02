// Package demo runs Farm Manager and its shop as a public showcase on one web address.
//
// Every visitor gets a farm of their own: a copy of a made-up one, in a database that is thrown away when they stop
// using it. So nobody sees what another visitor typed, and there is nothing to clean up. Payments are pretend, no
// email leaves, photos can't be uploaded, and nothing asks an AI or any other outside service.
package demo

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/api"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/geo"
	"github.com/madhuneash/farm-manager/internal/shop"
	"github.com/madhuneash/farm-manager/internal/vault"
	"github.com/madhuneash/farm-manager/internal/weather"
)

//go:embed start.html
var startPage string

const (
	demoCookie = "farm_demo"
	farmCookie = "fm_session"
	busyFor    = 5 * time.Minute // a farm used this recently is never closed to make room
	maxPages   = 3000            // 12 MB of 4 KB pages: far more than a visitor can use by hand
)

// Host serves the demo.
type Host struct {
	keyOnce sync.Once
	key     *vault.Vault
	keyErr  error

	Pages, ShopPages fs.FS
	Base             string // the public address, https://demo.example.com
	Dir              string // where the visitors' databases go
	Max              int    // farms open at once
	Idle             time.Duration
	Log              *slog.Logger
	Now              func() time.Time

	mu     sync.Mutex
	rooms  map[string]*room
	starts []time.Time

	seedMu  sync.Mutex
	seedDay string
	owner   string
}

// room is one visitor's farm.
type room struct {
	farm, shop http.Handler
	accounts   *account.Service
	used       time.Time
	stop       func()
}

func (h *Host) secure() bool { return strings.HasPrefix(h.Base, "https://") }

// Run makes the farm visitors get a copy of, then closes farms nobody uses any more, until ctx ends.
func (h *Host) Run(ctx context.Context) {
	if _, _, err := h.seed(ctx); err != nil {
		h.Log.Error("demo farm", "err", err)
	}
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			h.closeAll()
			return
		case <-t.C:
			h.sweep()
		}
	}
}

func (h *Host) sweep() {
	h.mu.Lock()
	var old []*room
	for id, r := range h.rooms {
		if h.Now().Sub(r.used) > h.Idle {
			old = append(old, r)
			delete(h.rooms, id)
		}
	}
	h.mu.Unlock()
	for _, r := range old {
		r.stop()
	}
}

func (h *Host) closeAll() {
	h.mu.Lock()
	all := h.rooms
	h.rooms = nil
	h.mu.Unlock()
	for _, r := range all {
		r.stop()
	}
}

// now is the time on the made-up farm, which is in India.
func (h *Host) now() time.Time {
	if l, ok := geo.Location(geo.Zone("IN")); ok {
		return h.Now().In(l)
	}
	return h.Now()
}

// seed returns the file to copy and its owner. It is made again each day, so its records always end today.
func (h *Host) seed(ctx context.Context) (string, string, error) {
	h.seedMu.Lock()
	defer h.seedMu.Unlock()
	file, day := filepath.Join(h.Dir, "seed.db"), h.now().Format("2006-01-02")
	if h.seedDay == day {
		return file, h.owner, nil
	}
	began := time.Now()
	owner, err := h.makeSeed(ctx, file)
	if err != nil {
		return "", "", err
	}
	h.seedDay, h.owner = day, owner
	h.Log.Info("demo farm ready", "ms", time.Since(began).Milliseconds())
	return file, owner, nil
}

var errBusy = errors.New("too many visitors at once")

func (h *Host) find(r *http.Request) *room {
	c, err := r.Cookie(demoCookie)
	if err != nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	rm := h.rooms[key(c.Value)]
	if rm != nil {
		rm.used = h.Now()
	}
	return rm
}

func key(token string) string { sum := sha256.Sum256([]byte(token)); return hex.EncodeToString(sum[:]) }

func newToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// mayStart keeps a flood of visits from wearing the computer out, and finds a place for one more farm.
func (h *Host) mayStart() (*room, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now, keep := h.Now(), h.starts[:0]
	for _, t := range h.starts {
		if now.Sub(t) < time.Minute {
			keep = append(keep, t)
		}
	}
	h.starts = keep
	if len(keep) >= 20 {
		return nil, errBusy
	}
	var drop *room
	if len(h.rooms) >= h.Max {
		oldest := ""
		for id, r := range h.rooms {
			if oldest == "" || r.used.Before(h.rooms[oldest].used) {
				oldest = id
			}
		}
		if now.Sub(h.rooms[oldest].used) < busyFor {
			return nil, errBusy
		}
		drop = h.rooms[oldest]
		delete(h.rooms, oldest)
	}
	h.starts = append(h.starts, now)
	return drop, nil
}

// open gives a visitor a farm and returns the two cookies that lead back to it.
func (h *Host) open(ctx context.Context) (token, session string, err error) {
	drop, err := h.mayStart()
	if err != nil {
		return "", "", err
	}
	if drop != nil {
		drop.stop()
	}
	seed, owner, err := h.seed(ctx)
	if err != nil {
		return "", "", err
	}
	token = newToken()
	file := filepath.Join(h.Dir, key(token)[:24]+".db")
	if err := copyFile(seed, file); err != nil {
		return "", "", err
	}
	rm, err := h.build(file)
	if err != nil {
		removeDB(file)
		return "", "", err
	}
	if session, err = rm.accounts.NewSessionFor(ctx, owner); err != nil {
		rm.stop()
		return "", "", err
	}
	h.mu.Lock()
	if h.rooms == nil {
		h.rooms = map[string]*room{}
	}
	h.rooms[key(token)] = rm
	h.mu.Unlock()
	return token, session, nil
}

// build starts Farm Manager and the shop on one database, with everything that reaches outside left out.
func (h *Host) build(file string) (*room, error) {
	conn, err := db.Open(file)
	if err != nil {
		return nil, err
	}
	// A visitor's farm needn't survive a power cut, and it can't fill the disk.
	for _, p := range []string{"synchronous=OFF", "cache_size=-512", fmt.Sprintf("max_page_count=%d", maxPages)} {
		if _, err := conn.Exec("PRAGMA " + p); err != nil {
			conn.Close()
			return nil, err
		}
	}
	quiet := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	farms := farm.New(conn)
	if err := farms.LoadZones(context.Background()); err != nil {
		conn.Close()
		return nil, err
	}
	farms.Weather = &weather.Client{Made: h.sky}
	s := shop.New(farms)
	h.keyOnce.Do(func() { h.key, h.keyErr = vault.New() }) // one for every copy, as they start from the same made-up orders; never stored
	if err = h.keyErr; err == nil {
		err = s.UseVault(context.Background(), h.key)
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	s.Log, s.BaseURL = quiet, h.Base+"/shop"
	acc := account.New(conn)
	srv := &api.Server{Accounts: acc, Farms: farms, SecureCookies: h.secure(), Log: quiet, SingleUser: true,
		Shop: s, ShopRunning: true, ShopLocal: true} // test payments are the point here
	ctx, cancel := context.WithCancel(context.Background())
	var work sync.WaitGroup
	work.Go(func() { s.Run(ctx) })
	work.Go(func() { srv.KeepGrowth(ctx) })
	hops, _ := strconv.Atoi(os.Getenv("FARM_SHOP_PROXY_HOPS"))
	web := &shop.Web{S: s, Pages: h.ShopPages, Shared: h.Pages, Prefix: "/shop",
		TrustProxy: os.Getenv("FARM_SHOP_TRUST_PROXY") == "1", ProxyHops: hops,
		Notice: bar("Demo shop", "/", "🚜 See the farm side")}
	return &room{farm: srv.Handler(), shop: http.StripPrefix("/shop", web.Handler()), accounts: acc, used: h.Now(),
		stop: func() {
			cancel()
			work.Wait()
			conn.Close()
			removeDB(file)
		}}, nil
}

// removeDB deletes a farm's files. Windows refuses while a cancelled query is still letting go of one, so it tries for a moment.
func removeDB(file string) {
	for _, end := range []string{"", "-wal", "-shm"} {
		for range 40 {
			if err := os.Remove(file + end); err == nil || errors.Is(err, os.ErrNotExist) {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// download is where the app itself can be had.
const download = "https://github.com/madhuneash/farm-manager/releases/latest"

// bar is the line above every page that says it's a demo.
func bar(text, href, link string) string {
	return `<div style="position:relative;z-index:5;background:#12261a;color:#fff;font:600 14px/1.4 system-ui,sans-serif;padding:8px 16px;display:flex;flex-wrap:wrap;gap:4px 16px;justify-content:center;text-align:center">` +
		`<span>` + text + `</span><span><a style="color:#ffd76a;white-space:nowrap" href="` + href + `">` + link + `</a> &nbsp; <a style="color:#ffd76a;white-space:nowrap" href="/demo">Start again</a> &nbsp; <a style="color:#ffd76a;white-space:nowrap" href="` + download + `" target="_blank" rel="noopener">Get the app</a></span></div>`
}

// off lists what a visitor can't do: accounts, photos, and whatever would ask an AI or another service.
var off = regexp.MustCompile(`^(POST|PUT|PATCH|DELETE) (/api/(auth/register|auth/login|farms|link/.*|local/.*)` +
	`|/api/farms/[^/]+/(members.*|agent/.*|help|plant-id|photos.*|feed/check|market/check|health/watch|crops/details|farm-plans/photo|plots/[^/]+/advice|shop/(.*photos.*|plants/.*)))$` +
	`|^GET /api/(link/.*|local/.*|farms/[^/]+/feed/shops)$`)

const offMessage = "This is switched off in the demo. It works when you install Farm Manager on your own computer."

// Handler serves everything.
func (h *Host) Handler() http.Handler {
	files := http.FileServerFS(h.Pages)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "ok") })
	mux.HandleFunc("GET /robots.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "User-agent: *\nAllow: /$\nDisallow: /\n")
	})
	mux.HandleFunc("GET /demo", h.start)
	mux.HandleFunc("POST /demo", h.begin)
	mux.HandleFunc("GET /shop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/shop/", http.StatusFound) })
	mux.HandleFunc("/shop/", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/auth/") || strings.Contains(r.URL.Path, "/hooks/") {
			http.NotFound(w, r)
			return
		}
		rm := h.find(r)
		switch {
		case rm != nil:
			rm.shop.ServeHTTP(w, r)
		case strings.HasPrefix(r.URL.Path, "/shop/api/"):
			say(w, http.StatusUnauthorized, "This demo has ended. Reload the page to start a new one.")
		default:
			http.Redirect(w, r, "/demo", http.StatusFound)
		}
	})
	mux.HandleFunc("GET /api/geocode", findPlaces)
	mux.HandleFunc("GET /api/geocode/suggest", findPlaces)
	mux.HandleFunc("GET /api/geocode/place", pickPlace)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if off.MatchString(r.Method + " " + r.URL.Path) {
			say(w, http.StatusForbidden, offMessage)
			return
		}
		rm := h.find(r)
		if rm == nil {
			if r.URL.Path == "/api/session" || r.URL.Path == "/api/meta" { // the app then goes to the start page
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"user":null,"farms":[]}`)
				return
			}
			say(w, http.StatusUnauthorized, "This demo has ended. Reload the page to start a new one.")
			return
		}
		rm.farm.ServeHTTP(w, r)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if name != "" && name != "index.html" && name != "sw.js" {
			if f, err := fs.Stat(h.Pages, name); err == nil && !f.IsDir() {
				w.Header().Set("Cache-Control", "public, max-age=3600")
				files.ServeHTTP(w, r)
				return
			}
			http.NotFound(w, r)
			return
		}
		if rm := h.find(r); rm != nil {
			if c, err := r.Cookie(farmCookie); err == nil {
				if _, err := rm.accounts.SessionUser(r.Context(), c.Value); err == nil {
					h.app(w)
					return
				}
			}
		}
		h.start(w, r)
	})
	return h.guard(mux)
}

func say(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func (h *Host) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "same-origin")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'")
		if h.secure() {
			hd.Set("Strict-Transport-Security", "max-age=31536000")
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		next.ServeHTTP(w, r)
	})
}

// app is Farm Manager's own page, marked as a demo.
func (h *Host) app(w http.ResponseWriter) {
	raw, err := fs.ReadFile(h.Pages, "index.html")
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	page := strings.Replace(string(raw), "<head>", `<head><meta name="farm-demo" content="1">`, 1)
	page = strings.Replace(page, "<body>", "<body>"+bar("Demo with a made-up farm", "/shop/", "🛒 See its shop"), 1)
	html(w, page)
}

func html(w http.ResponseWriter, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, page)
}

func (h *Host) start(w http.ResponseWriter, r *http.Request) {
	note := ""
	if r.URL.Query().Has("ended") {
		note = `<p class="note">Your last demo has ended. Start a fresh one below.</p>`
	}
	html(w, strings.Replace(startPage, "<!--note-->", note, 1))
}

// begin opens a fresh farm and goes to the side the visitor picked.
func (h *Host) begin(w http.ResponseWriter, r *http.Request) {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		http.Error(w, "Please start from the demo's own page.", http.StatusForbidden)
		return
	}
	to := "/"
	if r.PostFormValue("to") == "shop" {
		to = "/shop/"
	}
	token, session, err := h.open(r.Context())
	if err != nil {
		if !errors.Is(err, errBusy) {
			h.Log.Error("start a demo", "err", err)
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		html(w, strings.Replace(startPage, "<!--note-->", `<p class="note">The demo is busy just now. Please try again in a few minutes.</p>`, 1))
		return
	}
	if c, err := r.Cookie(demoCookie); err == nil { // starting again: the old farm isn't needed
		h.mu.Lock()
		old := h.rooms[key(c.Value)]
		delete(h.rooms, key(c.Value))
		h.mu.Unlock()
		if old != nil {
			old.stop()
		}
	}
	set := func(name, value string, age int) {
		http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, Secure: h.secure(), SameSite: http.SameSiteLaxMode, MaxAge: age})
	}
	set(demoCookie, token, 86400)
	set(farmCookie, session, 86400)
	set("shop_cart", "", -1)
	set("shop_session", "", -1)
	http.Redirect(w, r, to, http.StatusSeeOther)
}
