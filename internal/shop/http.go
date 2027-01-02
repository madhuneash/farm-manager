package shop

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// Web is the customers' website: its pages and the API they use. It has an address of its own and none of the
// farm's pages or API.
type Web struct {
	S          *Service
	Pages      fs.FS
	Shared     fs.FS  // the farm app's stickers and icons, which the website uses too
	TrustProxy bool   // take the visitor's address from X-Forwarded-For
	ProxyHops  int    // how many trusted proxies sit in front (1 if unset): the real visitor is that many from the end
	Prefix     string // "/shop" when the website shares its address with something else; "" at its own
	Notice     string // HTML shown above every page
	limits     limits
}

const (
	cartCookie    = "shop_cart"
	sessionCookie = "shop_session"
	oauthCookie   = "shop_oauth"
)

// limits counts requests from one address, so that nobody can guess passwords or hold all the stock.
type limits struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (l *limits) ok(key string, n int, per time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.hits == nil || len(l.hits) > 20000 {
		l.hits = map[string][]time.Time{}
	}
	now := time.Now()
	keep := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < per {
			keep = append(keep, t)
		}
	}
	if len(keep) >= n {
		l.hits[key] = keep
		return false
	}
	l.hits[key] = append(keep, now)
	return true
}

func (h *Web) ip(r *http.Request) string {
	if h.TrustProxy {
		all := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		hops := h.ProxyHops // each trusted proxy appends one address; the real visitor sits that many from the end
		if hops < 1 {
			hops = 1
		}
		if i := len(all) - hops; i >= 0 {
			if v := strings.TrimSpace(all[i]); v != "" { // entries nearer the start than the real visitor can be made up
				return v
			}
		}
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

type call struct {
	w  http.ResponseWriter
	r  *http.Request
	sh Shop
}

func (h *Web) secure() bool { return strings.HasPrefix(h.S.BaseURL, "https://") }

func (h *Web) cookie(w http.ResponseWriter, name, value string, age time.Duration) {
	c := &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, Secure: h.secure(), SameSite: http.SameSiteLaxMode, MaxAge: int(age.Seconds())}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

func readCookie(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (h *Web) fail(w http.ResponseWriter, r *http.Request, err error) {
	var out errStock
	var late ErrExpired
	msg, invalid := farm.InvalidMessage(err)
	say := func(status int, msg string) { send(w, status, map[string]any{"error": msg}) }
	switch {
	case errors.As(err, &out):
		send(w, 409, map[string]any{"error": out.Msg, "code": "stock", "left": out.Left})
	case errors.As(err, &late):
		send(w, 409, map[string]any{"error": "Some items in your cart ran out of time", "code": "expired", "items": late.Items})
	case invalid:
		say(400, strings.ToUpper(msg[:1])+msg[1:])
	case errors.Is(err, farm.ErrNotFound):
		say(404, "Not found")
	case errors.Is(err, farm.ErrForbidden):
		say(403, "Not allowed")
	case errors.Is(err, ErrSignIn):
		send(w, 401, map[string]any{"error": "Please sign in", "code": "sign_in"})
	case errors.Is(err, ErrLogin):
		say(401, "Wrong email or password")
	case errors.Is(err, ErrTaken):
		say(409, "An account with this email already exists. Sign in instead.")
	case errors.Is(err, ErrPending):
		send(w, 202, map[string]any{"pending": true})
	case errors.Is(err, errSignature):
		say(400, "The payment could not be verified")
	default:
		h.S.Log.Error("shop request", "path", r.URL.Path, "err", err)
		say(500, "Something went wrong. Please try again.")
	}
}

func read(c call, v any) error {
	c.r.Body = http.MaxBytesReader(c.w, c.r.Body, 1<<16)
	if err := json.NewDecoder(c.r.Body).Decode(v); err != nil {
		return farm.Invalid("the request could not be read")
	}
	return nil
}

// Handler serves the website.
func (h *Web) Handler() http.Handler {
	mux := http.NewServeMux()
	on := func(pattern string, fn func(call) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			sh, err := h.S.Current(r.Context())
			if errors.Is(err, farm.ErrNotFound) || err == nil && h.S.Locked() {
				send(w, 503, map[string]any{"error": "The shop is closed at the moment", "code": "closed"})
				return
			}
			var v any
			if err == nil {
				v, err = fn(call{w, r, sh})
			}
			if err != nil {
				h.fail(w, r, err)
			} else if v != nil {
				send(w, 200, v)
			}
		})
	}
	ok := map[string]bool{"ok": true}
	slow := func(c call, what string, n int, per time.Duration) error {
		if !h.limits.ok(what+"|"+h.ip(c.r), n, per) {
			return farm.Invalid("too many tries: wait a few minutes and try again")
		}
		return nil
	}

	on("GET /api/shop", h.shop)
	on("GET /api/products", func(c call) (any, error) {
		list, err := h.S.Listings(c.r.Context(), c.sh, true)
		if err != nil {
			return nil, err
		}
		sortForShop(list)
		out := []Product{}
		for _, l := range list {
			p, err := h.product(c, l)
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		}
		return out, nil
	})
	on("GET /api/products/{slug}", func(c call) (any, error) {
		l, err := h.S.Listing(c.r.Context(), c.sh, c.r.PathValue("slug"))
		if err != nil {
			return nil, err
		}
		if !l.OnShow {
			return nil, farm.ErrNotFound
		}
		p, err := h.product(c, l)
		if err == nil {
			p.Facts, err = h.S.Facts(c.r.Context(), c.sh, l)
			p.Nutrition = foodFacts(h.S.Nutrition(c.r.Context(), l, false))
		}
		return p, err
	})
	on("GET /api/photos/{id}", func(c call) (any, error) {
		raw, err := h.S.Photo(c.r.Context(), c.sh.FarmID, c.r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		c.w.Header().Set("Content-Type", "image/jpeg")
		c.w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		_, _ = c.w.Write(raw)
		return nil, nil
	})

	// The cart.
	on("GET /api/cart", h.showCart)
	on("POST /api/cart", func(c call) (any, error) {
		var in struct {
			Listing string `json:"listing_id"`
			Qty     int64  `json:"qty"`
		}
		if err := read(c, &in); err != nil {
			return nil, err
		}
		if err := slow(c, "add", 120, time.Minute); err != nil {
			return nil, err
		}
		id, err := h.myCart(c, true)
		if err != nil {
			return nil, err
		}
		if err := h.S.Add(c.r.Context(), c.sh, id, in.Listing, in.Qty); err != nil {
			return nil, err
		}
		return h.S.view(c.r.Context(), c.sh, id)
	})
	item := func(fn func(c call, cart, item string) error) func(call) (any, error) {
		return func(c call) (any, error) {
			id, err := h.myCart(c, false)
			if err != nil {
				return nil, err
			}
			if id == "" {
				return nil, farm.ErrNotFound
			}
			if err := fn(c, id, c.r.PathValue("item")); err != nil {
				return nil, err
			}
			return h.S.view(c.r.Context(), c.sh, id)
		}
	}
	on("PUT /api/cart/{item}", item(func(c call, cart, id string) error {
		var in struct {
			Qty int64 `json:"qty"`
		}
		if err := read(c, &in); err != nil {
			return err
		}
		return h.S.SetQty(c.r.Context(), c.sh, cart, id, in.Qty)
	}))
	on("POST /api/cart/{item}/readd", item(func(c call, cart, id string) error { return h.S.Readd(c.r.Context(), c.sh, cart, id) }))
	on("DELETE /api/cart/{item}", item(func(c call, cart, id string) error {
		return h.S.RemoveItem(c.r.Context(), c.sh.FarmID, cart, id)
	}))
	on("POST /api/checkout/check", func(c call) (any, error) {
		id, err := h.myCart(c, false)
		if err != nil {
			return nil, err
		}
		_, err = h.S.Guard(c.r.Context(), c.sh, id)
		return ok, err
	})
	on("POST /api/wait", func(c call) (any, error) {
		var in struct {
			Listing string `json:"listing_id"`
			Email   string `json:"email"`
		}
		if err := read(c, &in); err != nil {
			return nil, err
		}
		if err := slow(c, "wait", 20, time.Hour); err != nil {
			return nil, err
		}
		return ok, h.S.Wait(c.r.Context(), c.sh, in.Listing, in.Email)
	})
	on("POST /api/unsubscribe", func(c call) (any, error) {
		var in struct {
			Token string `json:"token"`
		}
		if err := read(c, &in); err != nil {
			return nil, err
		}
		return ok, h.S.Unwait(c.r.Context(), in.Token)
	})

	// The assistant.
	on("POST /api/chat", func(c call) (any, error) {
		var in struct {
			Turns []agent.Turn `json:"turns"`
		}
		if err := read(c, &in); err != nil {
			return nil, err
		}
		if err := slow(c, "chat", 25, 10*time.Minute); err != nil {
			return nil, err
		}
		if !h.limits.ok("chat|all", 400, time.Hour) { // one model answers everyone, and the farmer needs it too
			return nil, farm.Invalid("the assistant is very busy: please try again later")
		}
		var who *Customer
		me, err := h.me(c)
		if err == nil {
			who = &me
		} else if !errors.Is(err, ErrSignIn) {
			return nil, err
		}
		v, err := h.S.Ask(c.r.Context(), c.sh, who, in.Turns)
		if errors.Is(err, ErrChatOff) {
			return nil, farm.ErrNotFound
		}
		return v, err
	})

	// Accounts.
	on("GET /api/me", func(c call) (any, error) {
		me, err := h.me(c)
		if errors.Is(err, ErrSignIn) {
			return map[string]any{"customer": nil}, nil
		}
		return map[string]any{"customer": me}, err
	})
	enter := func(c call, me Customer, err error) (any, error) {
		if err == nil {
			err = h.signIn(c, me)
		}
		return map[string]any{"customer": me}, err
	}
	type creds struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
		Token    string `json:"token"`
	}
	with := func(what string, n int, per time.Duration, fn func(call, creds) (any, error)) func(call) (any, error) {
		return func(c call) (any, error) {
			var in creds
			if err := read(c, &in); err != nil {
				return nil, err
			}
			if err := slow(c, what, n, per); err != nil {
				return nil, err
			}
			return fn(c, in)
		}
	}
	on("POST /api/register", with("register", 10, time.Hour, func(c call, in creds) (any, error) {
		me, err := h.S.Register(c.r.Context(), c.sh.FarmID, in.Email, in.Name, in.Password)
		return enter(c, me, err)
	}))
	on("POST /api/login", with("login", 10, 5*time.Minute, func(c call, in creds) (any, error) {
		me, err := h.S.Login(c.r.Context(), c.sh.FarmID, in.Email, in.Password)
		return enter(c, me, err)
	}))
	on("POST /api/forgot", with("forgot", 5, time.Hour, func(c call, in creds) (any, error) {
		return ok, h.S.AskReset(c.r.Context(), c.sh, in.Email)
	}))
	on("POST /api/reset", with("reset", 10, time.Hour, func(c call, in creds) (any, error) {
		me, err := h.S.Reset(c.r.Context(), in.Token, in.Password)
		return enter(c, me, err)
	}))
	on("POST /api/logout", func(c call) (any, error) {
		err := h.S.SignOut(c.r.Context(), readCookie(c.r, sessionCookie))
		h.cookie(c.w, sessionCookie, "", 0)
		h.cookie(c.w, cartCookie, "", 0) // the cart is in their account; the next person here starts afresh
		return ok, err
	})
	// Their own details.
	own := func(what string, fn func(c call, me Customer) error) func(call) (any, error) {
		return func(c call) (any, error) {
			me, err := h.me(c)
			if err != nil {
				return nil, err
			}
			if err := slow(c, what, 20, 10*time.Minute); err != nil {
				return nil, err
			}
			if err := fn(c, me); err != nil {
				return nil, err
			}
			if me, err = h.me(c); errors.Is(err, ErrSignIn) {
				return map[string]any{"customer": nil}, nil
			}
			return map[string]any{"customer": me}, err
		}
	}
	on("PUT /api/me/details", own("details", func(c call, me Customer) error {
		var in MyDetails
		if err := read(c, &in); err != nil {
			return err
		}
		return h.S.SaveMine(c.r.Context(), c.sh, me, in)
	}))
	on("DELETE /api/me/details", own("details", func(c call, me Customer) error { return h.S.ForgetDetails(c.r.Context(), me) }))
	on("POST /api/me/delete", own("delete", func(c call, me Customer) error {
		var in creds
		if err := read(c, &in); err != nil {
			return err
		}
		if err := h.S.DeleteAccount(c.r.Context(), c.sh, me, in.Password); err != nil {
			return err
		}
		h.cookie(c.w, sessionCookie, "", 0)
		h.cookie(c.w, cartCookie, "", 0)
		return nil
	}))
	mux.HandleFunc("GET /auth/{provider}", h.oauthBegin)
	mux.HandleFunc("GET /auth/{provider}/callback", h.oauthEnd)

	// Checkout and orders.
	on("GET /api/delivery", func(c call) (any, error) {
		slots, err := h.S.Slots(c.r.Context(), c.sh.FarmID)
		if err != nil {
			return nil, err
		}
		out := map[string]any{"slots": slots}
		if pin := c.r.URL.Query().Get("postcode"); pin != "" {
			if out["delivers"], err = h.S.CanDeliver(c.r.Context(), c.sh, pin); err != nil {
				return nil, err
			}
		}
		return out, nil
	})
	on("POST /api/checkout", func(c call) (any, error) {
		var in Details
		if err := read(c, &in); err != nil {
			return nil, err
		}
		me, err := h.me(c)
		if err != nil {
			return nil, err
		}
		if err := slow(c, "checkout", 30, 10*time.Minute); err != nil {
			return nil, err
		}
		id, err := h.myCart(c, false)
		if err != nil {
			return nil, err
		}
		o, page, err := h.S.Checkout(c.r.Context(), c.sh, me, id, in)
		return map[string]any{"order": o, "payment": page}, err
	})
	mine := func(fn func(call, *Order) (any, error)) func(call) (any, error) {
		return func(c call) (any, error) {
			me, err := h.me(c)
			if err != nil {
				return nil, err
			}
			o, err := h.S.MyOrder(c.r.Context(), me, c.r.PathValue("id"))
			if err != nil {
				return nil, err
			}
			return fn(c, o)
		}
	}
	on("GET /api/orders", func(c call) (any, error) {
		me, err := h.me(c)
		if err != nil {
			return nil, err
		}
		list, err := h.S.MyOrders(c.r.Context(), me)
		for _, o := range list {
			o.Next, o.CheckedBy = nil, ""
		}
		return list, err
	})
	on("GET /api/orders/{id}", mine(func(c call, o *Order) (any, error) { return o, nil }))
	on("POST /api/orders/{id}/pay", mine(func(c call, o *Order) (any, error) {
		form := map[string]string{}
		if err := read(c, &form); err != nil {
			return nil, err
		}
		if form["result"] == "paid" || form["razorpay_payment_id"] != "" {
			if err := h.S.PayReturn(c.r.Context(), o, form); err != nil {
				return nil, err
			}
		} else if err := h.S.PayReturn(c.r.Context(), o, form); err != nil && !errors.Is(err, errSignature) {
			return nil, err
		}
		me, err := h.me(c)
		if err != nil {
			return nil, err
		}
		return h.S.MyOrder(c.r.Context(), me, o.ID)
	}))
	on("POST /api/orders/{id}/cancel", mine(func(c call, o *Order) (any, error) {
		me, err := h.me(c)
		if err != nil {
			return nil, err
		}
		return h.S.Cancel(c.r.Context(), c.sh, me, o.ID)
	}))
	on("GET /api/orders/{id}/invoice", mine(func(c call, o *Order) (any, error) { return nil, h.S.WriteInvoice(c.w, c.r, c.sh, o) }))
	on("GET /api/trace/{code}", func(c call) (any, error) { return h.S.Trace(c.r.Context(), c.sh, c.r.PathValue("code")) })

	mux.HandleFunc("POST /hooks/{provider}", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err == nil {
			err = h.S.Hook(r.Context(), r.PathValue("provider"), r.Header, body)
		}
		if err != nil {
			h.fail(w, r, err)
			return
		}
		send(w, 200, ok)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { send(w, 404, map[string]any{"error": "Not found"}) })
	mux.HandleFunc("/", h.page)
	return h.guard(mux)
}

// guard adds security headers, and refuses writes that don't come from the shop's own pages.
func (h *Web) guard(next http.Handler) http.Handler {
	script, frame, connect := "'self'", "'none'", "'self'"
	if h.S.Pay.Name() == "razorpay" {
		script += " https://checkout.razorpay.com"
		frame = "https://api.razorpay.com https://checkout.razorpay.com"
		connect += " https://api.razorpay.com https://lumberjack.razorpay.com"
	}
	csp := "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src " + script + "; connect-src " + connect + "; frame-src " + frame +
		"; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "same-origin")
		hd.Set("X-Frame-Options", "DENY")
		hd.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=()")
		hd.Set("Content-Security-Policy", csp)
		if h.secure() {
			hd.Set("Strict-Transport-Security", "max-age=31536000")
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !strings.HasPrefix(r.URL.Path, "/hooks/") && r.Header.Get("X-Requested-With") != "farm-shop" {
			send(w, 403, map[string]any{"error": "Missing request header"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// page serves a file of the website, or the app itself for one of its own addresses.
func (h *Web) page(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name != "" && name != "index.html" {
		if f, err := fs.Stat(h.Pages, name); err == nil && !f.IsDir() {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, h.Pages, name)
			return
		}
		if strings.Contains(name, ".") && name != "stickers.ttf" && name != "icon-192.png" {
			http.NotFound(w, r)
			return
		}
	}
	if name == "stickers.ttf" || name == "icon-192.png" {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		http.ServeFileFS(w, r, h.Shared, name)
		return
	}
	raw, err := fs.ReadFile(h.Pages, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	page := strings.ReplaceAll(string(raw), `="/`, `="`+h.Prefix+"/")
	_, _ = io.WriteString(w, strings.Replace(page, "<body>", "<body>"+h.Notice, 1))
}

func (h *Web) me(c call) (Customer, error) {
	return h.S.SignedIn(c.r.Context(), c.sh.FarmID, readCookie(c.r, sessionCookie))
}

// myCart finds the visitor's cart: a signed-in customer's own on any device, else the one in this browser.
func (h *Web) myCart(c call, make bool) (string, error) {
	ctx := c.r.Context()
	me, err := h.me(c)
	if err != nil && !errors.Is(err, ErrSignIn) {
		return "", err
	}
	id, err := h.S.cartOf(ctx, c.sh.FarmID, me.ID, readCookie(c.r, cartCookie))
	if err != nil || id != "" || !make {
		return id, err
	}
	// One home or phone network can hold only so many carts, so nobody can lock up all the stock.
	if !h.limits.ok("cart|"+h.ip(c.r), 60, time.Hour) {
		return "", farm.Invalid("too many carts from this connection: try again later")
	}
	id, token, err := h.S.NewCart(ctx, c.sh.FarmID, me.ID)
	if err == nil {
		h.cookie(c.w, cartCookie, token, 30*24*time.Hour)
	}
	return id, err
}

func (h *Web) showCart(c call) (any, error) {
	id, err := h.myCart(c, false)
	if err != nil {
		return nil, err
	}
	return h.S.view(c.r.Context(), c.sh, id)
}

// signIn starts a session and brings the guest's cart along.
func (h *Web) signIn(c call, me Customer) error {
	ctx := c.r.Context()
	id, err := h.S.cartOf(ctx, c.sh.FarmID, "", readCookie(c.r, cartCookie))
	if err != nil {
		return err
	}
	if id != "" {
		if err := h.S.JoinCart(ctx, c.sh.FarmID, id, me.ID); err != nil {
			return err
		}
	}
	token, err := h.S.NewSession(ctx, me.ID)
	if err == nil {
		h.cookie(c.w, sessionCookie, token, sessionFor)
	}
	return err
}

func (h *Web) oauth(name string) *OAuth {
	for _, o := range []*OAuth{h.S.Google, h.S.Instagram} {
		if o != nil && o.Provider == name {
			return o
		}
	}
	return nil
}

func (h *Web) oauthBegin(w http.ResponseWriter, r *http.Request) {
	o := h.oauth(r.PathValue("provider"))
	if o == nil {
		http.NotFound(w, r)
		return
	}
	state, verifier := newToken(), newToken()
	h.cookie(w, oauthCookie, state+"."+verifier, 10*time.Minute)
	sum := sha256.Sum256([]byte(verifier))
	http.Redirect(w, r, o.Begin(h.S.BaseURL+"/auth/"+o.Provider+"/callback", state, base64.RawURLEncoding.EncodeToString(sum[:])), http.StatusFound)
}

func (h *Web) oauthEnd(w http.ResponseWriter, r *http.Request) {
	o := h.oauth(r.PathValue("provider"))
	if o == nil {
		http.NotFound(w, r)
		return
	}
	state, verifier, _ := strings.Cut(readCookie(r, oauthCookie), ".")
	h.cookie(w, oauthCookie, "", 0)
	back := func(result string) {
		http.Redirect(w, r, h.Prefix+"/cart?signin="+url.QueryEscape(result), http.StatusSeeOther)
	}
	q := r.URL.Query()
	if q.Get("error") != "" {
		back("cancelled")
		return
	}
	if state == "" || !same(state, q.Get("state")) || q.Get("code") == "" {
		back("failed")
		return
	}
	err := func() error {
		sh, err := h.S.Current(r.Context())
		if err != nil {
			return err
		}
		p, err := o.Finish(r.Context(), h.S.BaseURL+"/auth/"+o.Provider+"/callback", q.Get("code"), verifier)
		if err != nil {
			return err
		}
		me, err := h.S.SignInWith(r.Context(), sh.FarmID, o.Provider, p)
		if err != nil {
			return err
		}
		return h.signIn(call{w, r, sh}, me)
	}()
	if err != nil {
		h.S.Log.Error("sign in", "provider", o.Provider, "err", err)
		back("failed")
		return
	}
	back("ok")
}

func (h *Web) shop(c call) (any, error) {
	st := c.sh.Settings
	return map[string]any{"name": c.sh.Name, "country": c.sh.Country, "currency": c.sh.Currency, "tagline": st.Tagline, "about": st.About, "phone": st.Phone, "email": st.Email, "address": st.Address,
		"food_licence": st.FoodLicence, "dog_breeder_reg": st.DogBreederReg, "live_fish_policy": st.LiveFish, "live_animal_policy": st.LiveAnimals, "refund_policy": st.Refunds, "categories": Categories,
		"google": h.S.Google != nil, "instagram": h.S.Instagram != nil, "test": h.S.Pay.Name() == "sandbox", "hold_minutes": int(HoldFor.Minutes()), "chat": !st.ChatOff}, nil
}

// Product is a listing as customers see it: nothing about pools, limits or who reserved it.
type Product struct {
	ID          string     `json:"id"`
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Care        string     `json:"care"`
	Category    string     `json:"category"`
	UnitLabel   string     `json:"unit_label"`
	Price       int64      `json:"price"`
	Rate        int64      `json:"rate,omitempty"`   // sold by weight: the price of a kg, and price is about what one comes to
	UnitG       int64      `json:"unit_g,omitempty"` // about what one weighs
	Purpose     string     `json:"purpose,omitempty"`
	Stage       string     `json:"stage,omitempty"` // chicks, kids, adults ...
	GrowOut     bool       `json:"grow_out,omitempty"`
	Deposit     int64      `json:"deposit"`
	MaxPerCart  int64      `json:"max_per_cart"`
	PreorderOn  string     `json:"preorder_on"`
	Available   int64      `json:"available"`
	Reserved    bool       `json:"reserved"`
	Sold        bool       `json:"sold,omitempty"`   // the one animal there was
	Awaiting    int64      `json:"awaiting_payment"` // only when none is left
	Photos      []string   `json:"photos"`
	Credits     []string   `json:"credits,omitempty"`
	Icon        string     `json:"icon"`             // the sticker shown when there is no photo
	UseBy       string     `json:"use_by,omitempty"` // best before, of the oldest in stock
	Facts       []Fact     `json:"facts,omitempty"`
	Nutrition   *FoodFacts `json:"nutrition,omitempty"`
}

func asProduct(l *Listing) Product {
	p := Product{ID: l.ID, Slug: l.Slug, Title: l.Title, Description: l.Description, Care: l.Care, Category: l.Category, UnitLabel: l.UnitLabel, Price: l.Price, Rate: l.Rate, UnitG: l.UnitG, Purpose: l.Purpose, Stage: l.StageName, GrowOut: l.Purpose == "" && (l.Stage == "baby" || l.Stage == "young"), Deposit: l.DepositMinor,
		MaxPerCart: l.MaxPerCart, PreorderOn: l.PreorderOn, Available: l.Available, Reserved: l.ReservedNote != "", Sold: l.Sold, Photos: l.Photos, Credits: l.Credits, Icon: l.Icon, UseBy: l.UseBy}
	return p
}

func (h *Web) product(c call, l *Listing) (Product, error) {
	p := asProduct(l)
	id, err := h.myCart(c, false)
	if err == nil {
		p.Awaiting, err = h.S.AwaitingPayment(c.r.Context(), l, id)
	}
	return p, err
}

type cartView struct {
	NowMS int64      `json:"now_ms"`
	Items []cartLine `json:"items"`
	Total int64      `json:"total"`
	Due   int64      `json:"due_now"`
}

type cartLine struct {
	ID        string  `json:"id"`
	Product   Product `json:"product"`
	Qty       int64   `json:"qty"`
	ExpiresMS int64   `json:"expires_ms"`
	Expired   bool    `json:"expired"`
	Gone      bool    `json:"gone"`
}

func (s *Service) view(ctx context.Context, sh Shop, cartID string) (cartView, error) {
	v := cartView{NowMS: s.ms(), Items: []cartLine{}}
	c, err := s.Cart(ctx, sh, cartID)
	if err != nil {
		return v, err
	}
	for _, i := range c.Items {
		v.Items = append(v.Items, cartLine{i.ID, asProduct(i.Listing), i.Qty, i.ExpiresMS, i.Expired, i.Gone})
		if !i.Expired && !i.Gone {
			v.Due += OrderItem{Price: i.Listing.Price, Deposit: i.Listing.DepositMinor, Qty: i.Qty}.dueNow()
		}
	}
	v.NowMS, v.Total = c.NowMS, c.Total
	return v, nil
}

// WriteInvoice sends an invoice as a page, or as a PDF with ?pdf=1; with ?credit=, that credit note.
func (s *Service) WriteInvoice(w http.ResponseWriter, r *http.Request, sh Shop, o *Order) error {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Query().Get("pdf") != "" {
		raw, err := s.InvoicePDF(r.Context(), sh, o, r.URL.Query().Get("credit"))
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="`+cmp.Or(r.URL.Query().Get("credit"), o.Invoice)+`.pdf"`)
		_, _ = w.Write(raw)
		return nil
	}
	raw, err := s.InvoiceHTML(r.Context(), sh, o, r.URL.Query().Get("credit"))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(raw)
	return nil
}
