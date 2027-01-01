package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/markets"
	"github.com/madhuneash/farm-manager/internal/pictures"
	"github.com/madhuneash/farm-manager/internal/shop"
)

// Posting to Amazon and Instagram with the farmer's own accounts, after the farmer presses Post.

// marketAt is where the markets are; tests put stand-ins here.
type marketAt struct {
	Instagram, Amazon, AmazonLogin string
	local                          bool          // a stand-in: photo addresses on this computer are fine
	wait                           time.Duration // between looks at whether Instagram has the photo
}

func (s *Server) at() marketAt {
	a := s.marketAt
	if a.Instagram == "" {
		a = marketAt{Instagram: markets.InstagramBase, Amazon: markets.AmazonBase, AmazonLogin: markets.AmazonLogin, wait: 3 * time.Second}
	}
	return a
}

func (s *Server) amazon(keys map[string]string) *markets.Amazon {
	a := s.at()
	return &markets.Amazon{Base: a.Amazon, Login: a.AmazonLogin, ClientID: keys["client_id"], Secret: keys["client_secret"], Refresh: keys["refresh_token"], Seller: keys["seller_id"]}
}

// marketKeys are what each account needs.
var marketKeys = map[string][]string{"instagram": {"token"}, "amazon": {"seller_id", "client_id", "client_secret", "refresh_token"}}

var plainKey = regexp.MustCompile(`^[!-~]{6,}$`)

func (s *Server) postingRoutes(on func(pattern, role string, fn shopHandler), at string, view func(context.Context, shop.Shop) (any, error)) {
	off := func() error {
		if s.Pictures == nil {
			return farm.Invalid("accounts can't be connected here")
		}
		return nil
	}
	on("PUT"+at+"/markets/accounts/{market}", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Keys map[string]string `json:"keys"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		if err := off(); err != nil {
			return nil, err
		}
		market, keys := r.PathValue("market"), map[string]string{}
		if marketKeys[market] == nil {
			return nil, farm.ErrNotFound
		}
		for _, k := range marketKeys[market] {
			if keys[k] = strings.TrimSpace(in.Keys[k]); !plainKey.MatchString(keys[k]) || len(keys[k]) > 2500 {
				return nil, farm.Invalid("fill in every box: one of them is empty or has a space in it")
			}
		}
		name, expires := keys["seller_id"], int64(0)
		ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
		defer cancel()
		if market == "instagram" {
			_, who, err := markets.Instagram{Base: s.at().Instagram, Token: keys["token"]}.Me(ctx)
			if err != nil {
				return nil, farm.Invalid("%s", err)
			}
			name, expires = "@"+who, time.Now().Add(60*24*time.Hour).UnixMilli()
		} else {
			if sh.Country != "IN" {
				return nil, farm.Invalid("Amazon can be connected for farms in India only, for now")
			}
			if err := s.amazon(keys).Check(ctx); err != nil {
				return nil, farm.Invalid("%s", err)
			}
		}
		if err := s.Shop.SaveMarketAccount(r.Context(), sh.FarmID, u.ID, market, name, keys, expires); err != nil {
			return nil, err
		}
		return view(r.Context(), sh)
	})
	on("DELETE"+at+"/markets/accounts/{market}", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		if marketKeys[r.PathValue("market")] == nil {
			return nil, farm.ErrNotFound
		}
		if err := s.Shop.RemoveMarketAccount(r.Context(), sh.FarmID, u.ID, r.PathValue("market")); err != nil {
			return nil, err
		}
		return view(r.Context(), sh)
	})
	on("PUT"+at+"/markets/photo-door", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Base string `json:"base"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		if err := off(); err != nil {
			return nil, err
		}
		base := ""
		if strings.TrimSpace(in.Base) != "" {
			var err error
			if base, err = shop.PublicAddress(in.Base, s.at().local); err != nil {
				return nil, err
			}
			if err := s.tryDoor(r.Context(), base); err != nil {
				return nil, err
			}
		}
		if err := s.Shop.SavePhotoDoor(r.Context(), sh.FarmID, u.ID, base); err != nil {
			return nil, err
		}
		return view(r.Context(), sh)
	})
	on("POST"+at+"/markets/amazon/check", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			shop.PostChange
			Same string            `json:"same"`
			Type string            `json:"type"`
			More map[string]string `json:"more"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		if err := off(); err != nil {
			return nil, err
		}
		in.Market, in.Status = "amazon", "ready"
		if err := s.Shop.SavePost(r.Context(), sh, u.ID, in.PostChange); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
		defer cancel()
		if err := s.checkAmazon(ctx, sh, in.ListingID, in.Same, in.Type, in.More); err != nil {
			return nil, err
		}
		return view(r.Context(), sh)
	})
	on("POST"+at+"/markets/publish", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in shop.PostChange
		if !decode(w, r, &in) {
			return nil, nil
		}
		if err := off(); err != nil {
			return nil, err
		}
		if marketKeys[in.Market] == nil {
			return nil, farm.Invalid("this market can't be posted to from here")
		}
		in.Status = "ready"
		if err := s.Shop.SavePost(r.Context(), sh, u.ID, in); err != nil {
			return nil, err
		}
		p, x, err := s.Shop.PostOf(r.Context(), sh, in.ListingID, in.Market)
		if err != nil {
			return nil, err
		}
		if p.TakeDown != "" || p.Available == 0 {
			return nil, farm.Invalid("there is none left to sell in your shop")
		}
		keys, err := s.Shop.MarketKeys(r.Context(), sh.FarmID, in.Market)
		if err != nil {
			return nil, err
		}
		base, err := s.Shop.PhotoDoor(r.Context(), sh.FarmID)
		if err != nil {
			return nil, err
		}
		if in.Market == "instagram" {
			if base == "" {
				return nil, farm.Invalid("set up the public photo address first: Instagram fetches the photo from there")
			}
			if stop := markets.CaptionStop(markets.Caption(x.Title, x.Body)); stop != "" {
				return nil, farm.Invalid("%s", stop)
			}
		} else if x.Remote.Amazon.Mark == "" || x.Remote.Amazon.Mark != shop.Mark(p, x) {
			return nil, farm.Invalid("something has changed: press Check with Amazon again")
		}
		if err := s.Shop.StartSend(r.Context(), sh.FarmID, in.ListingID, in.Market); err != nil {
			return nil, err
		}
		go func() { // it goes on when the page is closed
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
			defer cancel()
			var err error
			if in.Market == "instagram" {
				err = s.postInstagram(ctx, sh, u.ID, p, x, keys["token"], base)
			} else {
				err = s.postAmazon(ctx, sh, u.ID, p, x, keys, base)
			}
			if err != nil {
				s.sendFailed(sh.FarmID, p, in.Market, err)
			}
		}()
		return view(r.Context(), sh)
	})
}

// sendFailed says on the page why something wasn't posted.
func (s *Server) sendFailed(farmID string, p shop.MarketProduct, market string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sh, lerr := s.Shop.Load(ctx, farmID)
	if lerr == nil {
		var x shop.MarketPost
		if _, x, lerr = s.Shop.PostOf(ctx, sh, p.ListingID, market); lerr == nil {
			x.Remote.State, x.Remote.Note = "failed", s.marketSays(ctx, farmID, market, err)
			lerr = s.Shop.SetRemote(ctx, farmID, p.ListingID, market, x.Remote)
		}
	}
	if lerr != nil {
		s.Log.Error("online markets: note a failure", "err", lerr)
	}
}

// marketSays puts an error in words for the farmer, and marks an account that has to be connected again.
func (s *Server) marketSays(ctx context.Context, farmID, market string, err error) string {
	var p *markets.Problem
	if errors.As(err, &p) {
		if p.Signed {
			if err := s.Shop.MarketTrouble(ctx, farmID, market, p.Say); err != nil {
				s.Log.Warn("online markets: account", "err", err)
			}
		}
		return p.Say
	}
	if say, ok := farm.InvalidMessage(err); ok {
		return say
	}
	s.Log.Error("online markets: post", "market", market, "err", err)
	return "Something went wrong here. Try again."
}

// postInstagram hands over the photo, waits until Instagram has it, and shows the post.
func (s *Server) postInstagram(ctx context.Context, sh shop.Shop, userID string, p shop.MarketProduct, x shop.MarketPost, token, base string) error {
	ig, r := markets.Instagram{Base: s.at().Instagram, Token: token}, x.Remote
	r.State, r.Note = "sending", ""
	done := func(link string) error {
		r.Draft = ""
		return s.Shop.Posted(ctx, sh.FarmID, userID, p.ListingID, "instagram", p.Name, link, r)
	}
	if r.Draft != "" { // an earlier try ended without a clear answer: never post it twice
		state, err := ig.State(ctx, r.Draft)
		var gone *markets.Problem
		switch {
		case err == nil && state == markets.DraftShown:
			r.Note = "It was there already from your last try."
			return done("")
		case markets.Unclear(err) || errors.As(err, &gone) && gone.Signed:
			return err
		case err != nil:
			r.Draft = ""
			if err := s.Shop.SetRemote(ctx, sh.FarmID, p.ListingID, "instagram", r); err != nil {
				return err
			}
			return farm.Invalid("your last try ended without an answer. Look at your Instagram: if the post is there, press I posted it. If not, press Post again")
		}
	}
	account, _, err := ig.Me(ctx)
	if err != nil {
		return err
	}
	photo, err := s.Shop.PhotoLink(ctx, sh.FarmID, base, p.Photos[0].ID, 2*time.Hour)
	if err != nil {
		return err
	}
	if r.Draft, err = ig.Draft(ctx, account, photo, markets.Caption(x.Title, x.Body), p.Name); err != nil {
		return err // nothing shows from a draft, so this can simply be tried again
	}
	if err := s.Shop.SetRemote(ctx, sh.FarmID, p.ListingID, "instagram", r); err != nil { // before it is shown, so a broken-off try can be looked up
		return err
	}
	for tries := 0; ; tries++ {
		state, err := ig.State(ctx, r.Draft)
		if err != nil {
			return err
		}
		if state == markets.DraftReady {
			break
		}
		if state == "ERROR" || state == "EXPIRED" || tries > 40 {
			return &markets.Problem{Code: 400, Say: "Instagram couldn't use the photo. Check that the public photo address still works"}
		}
		select {
		case <-ctx.Done():
			return &markets.Problem{Say: "Instagram took too long with the photo"}
		case <-time.After(s.at().wait):
		}
	}
	if r.ID, err = ig.Publish(ctx, account, r.Draft); err != nil {
		if state, again := ig.State(ctx, r.Draft); again != nil || state != markets.DraftShown {
			return err
		}
	}
	link := ""
	if r.ID != "" {
		link, _ = ig.Link(ctx, r.ID) // the post is up; its address is only a comfort
	}
	return done(link)
}

// amazonItem is the product as it goes to Amazon.
func amazonItem(p shop.MarketProduct, x shop.MarketPost, photo string) (it markets.Item, err error) {
	d, a := x.Details, x.Remote.Amazon
	it = markets.Item{SKU: shop.SKU(p.ListingID), Type: a.Type, Title: x.Title, Body: x.Body, Brand: d["brand"], Barcode: digits(d["barcode"]), Photo: photo, More: a.More}
	if a.Found != nil && a.Same == "yes" {
		it.ASIN = a.Found.ASIN
	}
	if it.Price, err = shop.Rupees(d["price"]); err != nil {
		return it, err
	}
	if d["mrp"] != "" {
		if it.MRP, err = shop.Rupees(d["mrp"]); err != nil {
			return it, farm.Invalid("the MRP must be a price in rupees")
		}
	}
	it.Quantity, err = shop.OfferOf(d["offer"], p.Available)
	return it, err
}

func digits(v string) string { return strings.ReplaceAll(v, " ", "") }

var barcode = regexp.MustCompile(`^\d{12,13}$`)

// checkAmazon works out with Amazon what a product needs, and has it looked over. Nothing is listed.
func (s *Server) checkAmazon(ctx context.Context, sh shop.Shop, listing, same, kind string, more map[string]string) error {
	p, x, err := s.Shop.PostOf(ctx, sh, listing, "amazon")
	if err != nil {
		return err
	}
	if x.Status == "posted" || x.Remote.State == "sending" {
		return farm.Invalid("it is posted already, or being posted now")
	}
	code := digits(x.Details["barcode"])
	if code != "" && !barcode.MatchString(code) {
		return farm.Invalid("a barcode has 12 or 13 digits")
	}
	keys, err := s.Shop.MarketKeys(ctx, sh.FarmID, "amazon")
	if err != nil {
		return err
	}
	am, old := s.amazon(keys), x.Remote.Amazon
	r := shop.Remote{Amazon: shop.AmazonPlan{Same: same, Type: kind, Types: old.Types, More: map[string]string{}}}
	for k, v := range more {
		if v = strings.TrimSpace(v); v != "" && len(r.Amazon.More) < 60 && len(k) < 100 {
			r.Amazon.More[k] = v[:min(len(v), 500)]
		}
	}
	x.Remote = r
	save := func(note string) error {
		x.Remote.Note = note
		return s.Shop.SetRemote(ctx, sh.FarmID, listing, "amazon", x.Remote)
	}
	fail := func(err error) error {
		say := s.marketSays(ctx, sh.FarmID, "amazon", err)
		x.Remote.State = "failed"
		if err := save(say); err != nil {
			return err
		}
		return farm.Invalid("%s", say)
	}
	if _, err := amazonItem(p, x, ""); err != nil {
		return err
	}
	a := &x.Remote.Amazon
	if code != "" {
		if a.Found, err = am.ByBarcode(ctx, code); err != nil {
			return fail(err)
		}
	}
	if a.Found == nil {
		a.Same = ""
	} else if a.Same == "" {
		return save("") // the farmer says whether it is the same product
	} else if a.Same == "no" {
		return save("This barcode belongs to another product on Amazon. Check the number, or leave it empty.")
	}
	needs, kindOfList, photo := "LISTING", "LISTING", ""
	if a.Same == "yes" {
		a.Type, a.Types, kindOfList, needs = "PRODUCT", nil, "LISTING_OFFER_ONLY", "LISTING_OFFER_ONLY"
	} else {
		base, err := s.Shop.PhotoDoor(ctx, sh.FarmID)
		if err != nil {
			return err
		}
		if base == "" {
			return farm.Invalid("set up the public photo address first: Amazon fetches the photo from there")
		}
		if photo, err = s.Shop.PhotoLink(ctx, sh.FarmID, base, p.Photos[0].ID, 2*time.Hour); err != nil {
			return err
		}
		if a.Types, err = am.Types(ctx, x.Title); err != nil {
			return fail(err)
		}
		known := false
		for _, t := range a.Types {
			known = known || t.ID == a.Type
		}
		if !known {
			if len(a.Types) == 0 {
				return save("Amazon has no product type for this name. Try a plainer title, such as Coconut oil.")
			}
			a.Type = a.Types[0].ID
		}
	}
	rules, err := am.Rules(ctx, a.Type, needs)
	if err != nil {
		return fail(err)
	}
	it, err := amazonItem(p, x, photo)
	if err != nil {
		return err
	}
	attrs, ask, hard := rules.Attributes(it)
	a.Needs, a.Hard, a.Issues = ask, hard, nil
	for _, n := range rules.Answered(a.More) {
		a.Needs = append(a.Needs, n)
	}
	missing := len(ask) > 0 || len(hard) > 0
	if !missing {
		ok, issues, err := am.Put(ctx, it.SKU, a.Type, kindOfList, attrs, true)
		if err != nil {
			return fail(err)
		}
		missing = !ok
		for _, i := range issues {
			a.Issues = append(a.Issues, i.Message)
			missing = missing || i.Severity == "ERROR"
		}
	}
	if missing {
		return save("")
	}
	x.Remote.State, a.Mark = "checked", shop.Mark(p, x)
	return save("")
}

// postAmazon lists what was checked.
func (s *Server) postAmazon(ctx context.Context, sh shop.Shop, userID string, p shop.MarketProduct, x shop.MarketPost, keys map[string]string, base string) error {
	am, a, photo, kind := s.amazon(keys), x.Remote.Amazon, "", "LISTING_OFFER_ONLY"
	var err error
	if a.Same != "yes" {
		kind = "LISTING"
		if photo, err = s.Shop.PhotoLink(ctx, sh.FarmID, base, p.Photos[0].ID, 72*time.Hour); err != nil { // it fetches photos in its own time
			return err
		}
	}
	it, err := amazonItem(p, x, photo)
	if err != nil {
		return err
	}
	rules, err := am.Rules(ctx, a.Type, kind)
	if err != nil {
		return err
	}
	attrs, ask, hard := rules.Attributes(it)
	if len(ask)+len(hard) > 0 {
		return farm.Invalid("Amazon now asks for more: press Check with Amazon again")
	}
	ok, issues, err := am.Put(ctx, it.SKU, a.Type, kind, attrs, false) // sending the same again changes nothing, so a retry is safe
	if err != nil {
		return err
	}
	if !ok {
		say := "Amazon didn't accept it"
		if len(issues) > 0 {
			say += ": " + issues[0].Message
		}
		return &markets.Problem{Code: 400, Say: say}
	}
	r := x.Remote
	link := ""
	r.ID, r.Offer, r.Note = it.SKU, it.Quantity, "Amazon has taken it and is looking it over. It can take a while to show."
	if it.ASIN != "" {
		link = amazonPage(it.ASIN)
	}
	return s.Shop.Posted(ctx, sh.FarmID, userID, p.ListingID, "amazon", p.Name, link, r)
}

func amazonPage(asin string) string { return "https://www.amazon.in/dp/" + asin }

// endAmazon stops anyone buying a product there, before it is marked as taken down.
func (s *Server) endAmazon(ctx context.Context, sh shop.Shop, listing string) error {
	_, x, err := s.Shop.PostOf(ctx, sh, listing, "amazon")
	if err != nil || x.Remote.State != "live" {
		return err
	}
	keys, err := s.Shop.MarketKeys(ctx, sh.FarmID, "amazon")
	if err != nil {
		if errors.Is(err, farm.ErrInvalid) { // no longer connected: the farmer did it in Seller Central
			return nil
		}
		return err
	}
	if err := s.amazon(keys).Stock(ctx, x.Remote.ID, x.Remote.Amazon.Type, 0); err != nil {
		return farm.Invalid("it is still on sale. %s", s.marketSays(ctx, sh.FarmID, "amazon", err))
	}
	return nil
}

// KeepMarkets looks after what is posted: it lowers Amazon's quantity when the farm has fewer, and renews Instagram
// connections before they end. It never raises a quantity, and never posts.
func (s *Server) KeepMarkets(ctx context.Context) {
	if s.Shop == nil || s.Pictures == nil {
		return
	}
	if err := s.Shop.RestartPosts(ctx); err != nil {
		s.Log.Warn("online markets: posts cut off by a restart", "err", err)
	}
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		s.lookAfterMarkets(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Server) lookAfterMarkets(ctx context.Context) {
	offers, err := s.Shop.AmazonOffers(ctx)
	if err != nil {
		s.Log.Warn("online markets: offers", "err", err)
	}
	for _, o := range offers {
		since := time.Since(time.UnixMilli(o.Remote.Seen))
		fewer := o.Most < o.Remote.Offer
		if !(fewer && (since > 5*time.Minute || !strings.HasPrefix(o.Remote.Note, stockTrouble)) || since > 30*time.Minute) {
			continue
		}
		if err := s.lowerAmazon(ctx, o); err != nil {
			o.Remote.Note = s.marketSays(ctx, o.FarmID, "amazon", err)
			if fewer {
				o.Remote.Note = stockTrouble + " " + o.Remote.Note
			}
			if err := s.Shop.SetRemote(ctx, o.FarmID, o.Listing, "amazon", o.Remote); err != nil {
				s.Log.Warn("online markets: offer", "err", err)
			}
		}
	}
	renew, err := s.Shop.ToRenew(ctx)
	if err != nil {
		s.Log.Warn("online markets: renewals", "err", err)
	}
	for _, r := range renew {
		keys, err := s.Shop.MarketKeys(ctx, r.FarmID, r.Market)
		if err != nil {
			s.Log.Warn("online markets: renewal", "err", err)
			continue
		}
		token, lasts, err := markets.Instagram{Base: s.at().Instagram, Token: keys["token"]}.Renew(ctx)
		if err != nil {
			if !markets.Unclear(err) {
				_ = s.marketSays(ctx, r.FarmID, r.Market, err)
			}
			s.Log.Warn("online markets: renewal", "err", err)
			continue
		}
		if err := s.Shop.SaveMarketAccount(ctx, r.FarmID, "", r.Market, "", map[string]string{"token": token}, time.Now().Add(lasts).UnixMilli()); err != nil {
			s.Log.Warn("online markets: renewal", "err", err)
		}
	}
}

const stockTrouble = "Amazon may still show more than you have."

// lowerAmazon reads how an offer stands and, when more can be bought than the farm has, lowers it.
func (s *Server) lowerAmazon(ctx context.Context, o shop.Offered) error {
	keys, err := s.Shop.MarketKeys(ctx, o.FarmID, "amazon")
	if err != nil {
		return err
	}
	am, r := s.amazon(keys), o.Remote
	live, err := am.Get(ctx, r.ID)
	if err != nil {
		return err
	}
	if live.Type != "" {
		r.Amazon.Type = live.Type
	}
	// What Amazon shows is a while behind: until it answers with a number, the farm's own counts.
	if now := max(live.Quantity, 0); now > o.Most || live.ASIN == "" && r.Offer > o.Most {
		if err := am.Stock(ctx, r.ID, r.Amazon.Type, o.Most); err != nil {
			return err
		}
	}
	r.Offer, r.Note, r.Amazon.Issues = min(r.Offer, o.Most), "", nil
	for _, i := range live.Issues {
		if i.Severity == "ERROR" {
			r.Amazon.Issues = append(r.Amazon.Issues, i.Message)
		}
	}
	if !live.Buyable && o.Most > 0 && live.ASIN == "" {
		r.Note = "Amazon is still looking it over."
	}
	if live.ASIN != "" {
		if err := s.Shop.SetPostLink(ctx, o.FarmID, o.Listing, "amazon", amazonPage(live.ASIN)); err != nil {
			return err
		}
	}
	return s.Shop.SetRemote(ctx, o.FarmID, o.Listing, "amazon", r)
}

// ------------------------------------------------ the photo door

var photoName = regexp.MustCompile(`^[0-9a-f]{48}\.jpg$`)

// tryDoorPath answers the farm's own question whether an address really leads here.
const tryDoorPath = "/p/hello"

// PhotoDoor is the only thing a public address needs to lead to: photos the farmer chose to post, under addresses that
// can't be guessed and stop working by themselves. It knows nothing else about the farm.
func (s *Server) PhotoDoor() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+tryDoorPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, s.doorWord)
	})
	mux.HandleFunc("GET /p/{name}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if !photoName.MatchString(name) {
			http.NotFound(w, r)
			return
		}
		raw, err := s.Shop.LinkedPhoto(r.Context(), strings.TrimSuffix(name, ".jpg"))
		if err == nil {
			raw, err = pictures.Post(raw)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, max-age=600")
		w.Header().Set("Content-Length", fmt.Sprint(len(raw)))
		_, _ = w.Write(raw)
	})
	return mux
}

var doorClient = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// tryDoor looks whether a public address leads to this computer's photo door.
func (s *Server) tryDoor(ctx context.Context, base string) error {
	no := farm.Invalid("that address doesn't lead to this computer's photo page yet. Check that the tunnel is on and points to port %s", s.doorPort)
	if s.doorWord == "" {
		return farm.Invalid("the photo page isn't running on this computer")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+tryDoorPath, nil)
	if err != nil {
		return no
	}
	res, err := doorClient.Do(req)
	if err != nil {
		return no
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 200))
	if err != nil || res.StatusCode != http.StatusOK || !bytes.Equal(raw, []byte(s.doorWord)) {
		return no
	}
	return nil
}

// OpenPhotoDoor gets the door ready; port is named in messages.
func (s *Server) OpenPhotoDoor(port string) http.Handler {
	s.doorWord, s.doorPort = farm.NewID(), port
	return s.PhotoDoor()
}
