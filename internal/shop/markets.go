package shop

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/markets"
	"github.com/madhuneash/farm-manager/internal/pictures"
)

// Selling on other online markets: which take a product, what is posted there, and whether its pictures are right.

// MarketProduct is something the farm sells, or could make and sell, with every market's answer.
type MarketProduct struct {
	ListingID string            `json:"listing_id,omitempty"` // empty for an idea
	Name      string            `json:"name"`
	Category  string            `json:"category"`
	Icon      string            `json:"icon,omitempty"`
	Made      bool              `json:"made,omitempty"`
	Needs     string            `json:"needs,omitempty"` // the machine it takes
	PlotID    string            `json:"plot_id,omitempty"`
	From      string            `json:"from,omitempty"`      // for an idea: where its stock is counted, such as live, eggs or houseplant
	Stock     []string          `json:"stock_ids,omitempty"` // and which animals, flocks or plants can be sold now
	Offer     *Candidate        `json:"offer,omitempty"`     // for an idea the farmer counts: the form, filled in
	Product   string            `json:"product,omitempty"`
	Kind      string            `json:"kind"`
	What      string            `json:"what,omitempty"`
	Verdicts  []markets.Verdict `json:"verdicts"`
	Status    string            `json:"status"` // of the agent's check: "" | looking | done | failed
	Error     string            `json:"error,omitempty"`
	Papers    []string          `json:"papers"`
	Tips      []string          `json:"tips"`
	Sources   []agent.Source    `json:"sources"`
	Photos    []MarketPhoto     `json:"photos"`
	Posts     []MarketPost      `json:"posts"`
	Price     int64             `json:"price"`
	Unit      string            `json:"unit,omitempty"`
	Available int64             `json:"available"`
	TakeDown  string            `json:"take_down,omitempty"` // why what is posted should come down
}

// MarketPhoto is a listing's photo and what the agent thinks of it.
type MarketPhoto struct {
	ID        string            `json:"id"`
	Credit    string            `json:"credit,omitempty"` // an openly licensed sample, not the farmer's own
	CreditURL string            `json:"credit_url,omitempty"`
	Status    string            `json:"status"`
	Check     *agent.PhotoCheck `json:"check,omitempty"`
	Error     string            `json:"error,omitempty"`
}

// MarketPost is what is prepared for a market, or posted there.
type MarketPost struct {
	Market  string            `json:"market"`
	Status  string            `json:"status"` // draft | posted | down
	Title   string            `json:"title"`
	Body    string            `json:"body"`
	Details map[string]string `json:"details"`
	URL     string            `json:"url"`
	Writing bool              `json:"writing"`
	Error   string            `json:"error,omitempty"`
	Posted  *int64            `json:"posted_ms,omitempty"`
	Remote  Remote            `json:"remote"`
}

// MarketIdeas are the things that can be sold from one crop, kind of animal or house plant.
type MarketIdeas struct {
	Crop  string          `json:"crop"`
	Kind  string          `json:"kind"` // crop | animal | bees | houseplant
	Icon  string          `json:"icon,omitempty"`
	Items []MarketProduct `json:"items"`
}

// MarketsView is the whole page.
type MarketsView struct {
	Markets  []markets.Market    `json:"markets"`
	Done     map[string][]string `json:"done"` // the steps ticked off, for each market
	Products []MarketProduct     `json:"products"`
	Ideas    []MarketIdeas       `json:"ideas"`
	CanAsk   bool                `json:"can_ask"`
	Accounts []MarketAccount     `json:"accounts"`   // connected, for posting from here
	Door     string              `json:"photo_door"` // the public address markets fetch photos through
}

// detailKeys are what a market may ask for besides the words.
var detailKeys = []string{"brand", "mrp", "barcode", "net_weight", "min_order", "price", "offer"}

func marketKey(name, category string) string {
	return category + "|" + strings.ToLower(strings.Join(strings.Fields(name), " "))
}

type marketCheck struct {
	status, raw, problem, started string
}

func (s *Service) marketChecks(ctx context.Context, farmID string) (map[string]marketCheck, error) {
	out := map[string]marketCheck{}
	return out, each(ctx, s.DB, func(scan func(...any) error) error {
		var k string
		var c marketCheck
		if err := scan(&k, &c.status, &c.raw, &c.problem, &c.started); err != nil {
			return err
		}
		out[k] = c
		return nil
	}, `SELECT product_key,status,result,error,started_at FROM shop_market_checks WHERE farm_id=?`, farmID)
}

// judge joins the fixed rules with what the agent found. The agent can only add caution; it may say what an unknown product is.
func (s *Service) judge(p *MarketProduct, days int, c marketCheck, country string) {
	p.Kind = markets.KindOf(markets.Product{Name: p.Name, Category: p.Category, Made: p.Made, Days: days})
	p.Papers, p.Tips, p.Sources = []string{}, []string{}, []agent.Source{}
	p.Status, p.Error = c.status, c.problem
	if c.status == "looking" && s.brokenOff(c.started) {
		p.Status, p.Error = "failed", "the check was broken off; try again"
	}
	var found agent.MarketCheck
	if c.raw == "" || json.Unmarshal([]byte(c.raw), &found) != nil {
		p.Verdicts = markets.Judge(p.Kind, days, country)
		return
	}
	if p.Kind == "unknown" {
		p.Kind = found.Kind
	}
	p.Verdicts = markets.Judge(p.Kind, days, country)
	if found.Kind != "unknown" && found.Kind != p.Kind {
		p.Verdicts = markets.Stricter(p.Verdicts, markets.Judge(found.Kind, days, country))
	}
	p.Verdicts = markets.Stricter(p.Verdicts, found.Markets)
	p.What = found.What
	p.Papers, p.Tips, p.Sources = append(p.Papers, found.Papers...), append(p.Tips, found.Tips...), append(p.Sources, found.Sources...)
}

func keeps(l *Listing) int {
	days := 0
	for _, p := range l.Parts {
		if p.Shelf > 0 && (days == 0 || p.Shelf < days) {
			days = p.Shelf
		}
	}
	if days == 0 && l.Usual != nil {
		days = l.Usual.Days
	}
	return days
}

func (s *Service) marketPhotos(ctx context.Context, farmID string) (map[string][]MarketPhoto, error) {
	out := map[string][]MarketPhoto{}
	return out, each(ctx, s.DB, func(scan func(...any) error) error {
		var listing, title, raw, started, checked string
		var p MarketPhoto
		if err := scan(&listing, &title, &p.ID, &p.Credit, &p.CreditURL, &p.Status, &raw, &started, &checked); err != nil {
			return err
		}
		if p.Status != "" && checked != title { // renamed since: the old answer is about another product
			p.Status, raw = "", ""
		}
		switch {
		case p.Status == "looking" && s.brokenOff(started):
			p.Status, p.Error = "failed", "the check was broken off; try again"
		case p.Status == "failed":
			p.Error = raw
		case p.Status == "done":
			var c agent.PhotoCheck
			if err := json.Unmarshal([]byte(raw), &c); err != nil {
				return err
			}
			p.Check = &c
		}
		out[listing] = append(out[listing], p)
		return nil
	}, `SELECT p.listing_id,l.title,p.id,p.credit,p.credit_url,p.check_status,p.check_result,p.check_started,p.check_title FROM shop_photos p JOIN shop_listings l ON l.id=p.listing_id
		WHERE l.farm_id=? ORDER BY p.pos,p.created_at`, farmID)
}

func (s *Service) marketPosts(ctx context.Context, farmID string) (map[string][]MarketPost, error) {
	out := map[string][]MarketPost{}
	return out, each(ctx, s.DB, func(scan func(...any) error) error {
		var listing, details, writing, info string
		p := MarketPost{Details: map[string]string{}}
		if err := scan(&listing, &p.Market, &p.Status, &p.Title, &p.Body, &details, &p.URL, &writing, &p.Error, &p.Posted,
			&p.Remote.State, &p.Remote.Note, &p.Remote.ID, &p.Remote.Draft, &p.Remote.Offer, &p.Remote.Seen, &info); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(details), &p.Details); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(info), &p.Remote.Amazon); err != nil {
			return err
		}
		p.Writing = writing != "" && !s.brokenOff(writing)
		out[listing] = append(out[listing], p)
		return nil
	}, `SELECT listing_id,market,status,title,body,details,url,writing,error,posted_ms,remote_state,remote_note,remote_id,remote_draft,remote_qty,remote_ms,remote_info FROM shop_market_posts WHERE farm_id=?`, farmID)
}

// MarketProducts lists what is in the shop with every market's answer.
func (s *Service) MarketProducts(ctx context.Context, sh Shop) ([]MarketProduct, error) {
	list, err := s.Listings(ctx, sh, false)
	if err != nil {
		return nil, err
	}
	checks, err := s.marketChecks(ctx, sh.FarmID)
	if err != nil {
		return nil, err
	}
	photos, err := s.marketPhotos(ctx, sh.FarmID)
	if err != nil {
		return nil, err
	}
	posts, err := s.marketPosts(ctx, sh.FarmID)
	if err != nil {
		return nil, err
	}
	out := []MarketProduct{}
	for _, l := range list {
		p := MarketProduct{ListingID: l.ID, Name: l.Title, Category: l.Category, Icon: l.Icon, Photos: photos[l.ID], Posts: posts[l.ID], Price: l.Price, Unit: l.UnitLabel, Available: l.Available}
		if l.PerKg {
			p.Price, p.Unit = l.Rate, "kg"
		}
		if p.Photos == nil {
			p.Photos = []MarketPhoto{}
		}
		if p.Posts == nil {
			p.Posts = []MarketPost{}
		}
		s.judge(&p, keeps(l), checks[marketKey(l.Title, l.Category)], sh.Country)
		if slices.ContainsFunc(p.Posts, func(x MarketPost) bool { return x.Status == "posted" }) {
			switch {
			case l.Expired:
				p.TakeDown = "It has expired."
			case l.Status != "live":
				p.TakeDown = "It is paused in your shop."
			case l.ReservedNote != "":
				p.TakeDown = "It is reserved."
			case l.Available == 0:
				p.TakeDown = "It is sold out."
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// Markets is everything the Sell elsewhere page shows.
func (s *Service) Markets(ctx context.Context, sh Shop) (MarketsView, error) {
	out := MarketsView{Markets: markets.For(sh.Country), Done: map[string][]string{}, Ideas: []MarketIdeas{}}
	var err error
	if out.Products, err = s.MarketProducts(ctx, sh); err != nil {
		return out, err
	}
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var m, step string
		if err := scan(&m, &step); err != nil {
			return err
		}
		out.Done[m] = append(out.Done[m], step)
		return nil
	}, `SELECT market,step FROM shop_market_steps WHERE farm_id=?`, sh.FarmID); err != nil {
		return out, err
	}
	if out.Accounts, err = s.MarketAccounts(ctx, sh.FarmID); err != nil {
		return out, err
	}
	if out.Door, err = s.PhotoDoor(ctx, sh.FarmID); err != nil {
		return out, err
	}
	out.Ideas, err = s.marketIdeas(ctx, sh, out.Products)
	return out, err
}

// marketIdeas lists what each crop, animal and house plant on the farm could be sold as, leaving out what is in the shop already.
func (s *Service) marketIdeas(ctx context.Context, sh Shop, have []MarketProduct) ([]MarketIdeas, error) {
	type plot struct{ id, product, crop, name string }
	var plots []plot
	seen := map[string]bool{}
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var p plot
		if err := scan(&p.id, &p.product, &p.crop, &p.name); err != nil {
			return err
		}
		if k := farm.FindKey(p.crop, p.name); !seen[k] {
			seen[k] = true
			plots = append(plots, p)
		}
		return nil
	}, `SELECT id, '', crop_id, COALESCE(crop_name,'') FROM plots WHERE farm_id=?1 AND status IN ('planned','growing') AND COALESCE(crop_id,'')<>''
		UNION ALL SELECT p.id, c.id, c.crop_id, COALESCE(c.crop_name,'') FROM plot_crops c JOIN plots p ON p.id=c.plot_id WHERE p.farm_id=?1 AND c.status IN ('planned','growing') AND COALESCE(c.crop_id,'')<>''`, sh.FarmID); err != nil {
		return nil, err
	}
	checks, err := s.marketChecks(ctx, sh.FarmID)
	if err != nil {
		return nil, err
	}
	listed := map[string]bool{}
	for _, p := range have {
		listed[strings.ToLower(p.Name)] = true
	}
	out := []MarketIdeas{}
	for _, p := range plots {
		sales, err := s.PlantSales(ctx, sh.FarmID, p.id, p.product)
		if err != nil {
			return nil, err
		}
		g := MarketIdeas{Crop: sales.Crop, Kind: "crop", Items: []MarketProduct{}}
		for _, c := range sales.Choices {
			if listed[strings.ToLower(c.Title)] {
				continue
			}
			i := MarketProduct{Name: c.Title, Category: c.Category, Made: c.Made, Needs: c.Needs, PlotID: p.id, Product: p.product, Photos: []MarketPhoto{}, Posts: []MarketPost{}}
			days := 0
			if c.Usual != nil {
				days = c.Usual.Days
			}
			s.judge(&i, days, checks[marketKey(c.Title, c.Category)], sh.Country)
			g.Items = append(g.Items, i)
		}
		if len(g.Items) > 0 {
			out = append(out, g)
		}
	}
	more, err := s.otherIdeas(ctx, sh, listed, checks)
	return append(more, out...), err
}

// otherIdeas are those from animals, beehives and house plants. What the farm's records count opens the same form as
// in the shop; for the rest the form is filled in and the farmer says how many there are.
func (s *Service) otherIdeas(ctx context.Context, sh Shop, listed map[string]bool, checks map[string]marketCheck) ([]MarketIdeas, error) {
	all, err := s.Candidates(ctx, sh)
	if err != nil {
		return nil, err
	}
	// free has what can be put on sale now, by where its stock comes from.
	free, kept, hives := map[string][]string{}, map[string]bool{}, false
	note := func(key string, c Candidate) {
		kept[key] = true
		if c.ListingID == "" {
			free[key] = append(free[key], c.Source.ID)
		}
	}
	for _, c := range all {
		switch c.Source.Kind {
		case "animal", "batch":
			note("live:"+c.SpeciesID, c)
		case "eggs", "milk":
			note(c.Source.Kind+":"+c.Source.ID, c)
		case "honey":
			hives = true
			note("honey:", c)
		case "houseplant":
			note("houseplant:"+c.Source.ID, c)
		}
	}
	out := []MarketIdeas{}
	group := func(g MarketIdeas, id string, goods []catalog.Good) {
		g.Items = []MarketProduct{}
		for _, x := range goods {
			if listed[strings.ToLower(x.Name)] {
				continue
			}
			i := MarketProduct{Name: x.Name, Category: x.Category, Icon: g.Icon, Made: x.Made, Needs: x.Needs, Photos: []MarketPhoto{}, Posts: []MarketPost{}}
			from := x.From + ":" + id
			switch {
			case x.From == "" || x.From != "live" && x.From != "houseplant" && !kept[from]: // the farmer counts it
				i.Offer = &Candidate{Title: x.Name, Category: x.Category, UnitLabel: x.Label, Icon: g.Icon, Source: Source{Kind: "manual", Unit: x.Unit, Qty: x.Qty}}
				if u := UsualShelf("manual", "", x.Name, x.Category); u.Days > 0 {
					i.Offer.Usual = &u
				}
			case len(free[from]) == 0:
				continue // all of them are on sale, or none is fit to sell now
			default:
				i.From, i.Stock = x.From, free[from]
			}
			days := 0
			if i.Offer != nil && i.Offer.Usual != nil {
				days = i.Offer.Usual.Days
			}
			s.judge(&i, days, checks[marketKey(x.Name, x.Category)], sh.Country)
			g.Items = append(g.Items, i)
		}
		if len(g.Items) > 0 {
			out = append(out, g)
		}
	}
	species := map[string]bool{}
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var id string
		err := scan(&id)
		species[id] = true
		return err
	}, `SELECT species_id FROM animals WHERE farm_id=?1 AND status IN ('active','sick','quarantine') UNION SELECT species_id FROM batches WHERE farm_id=?1 AND status='active'`, sh.FarmID); err != nil {
		return nil, err
	}
	for _, sp := range catalog.All() {
		if species[sp.ID] {
			group(MarketIdeas{Crop: sp.Name, Kind: "animal", Icon: sp.Icon}, sp.ID, catalog.AnimalGoods(sp))
		}
	}
	if hives {
		group(MarketIdeas{Crop: "Beehives", Kind: "bees", Icon: "🐝"}, "", catalog.HiveGoods())
	}
	plants, err := s.Farms.ListHousePlants(ctx, sh.FarmID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, h := range plants {
		name, key := h.Name, "custom:"+strings.ToLower(h.CustomName)
		care := h.Care
		if p, ok := catalog.GetHousePlant(h.PlantID); ok {
			name, key, care = p.Name, h.PlantID, &p
		} else if h.CustomName != "" {
			name = h.CustomName
		}
		if h.Status != "active" || seen[key] {
			continue
		}
		seen[key] = true
		icon := "🪴"
		if care != nil && care.Icon != "" {
			icon = care.Icon
		}
		group(MarketIdeas{Crop: name, Kind: "houseplant", Icon: icon}, h.ID, catalog.HousePlantGoods(name, care))
	}
	return out, nil
}

// StartMarketCheck notes that the agent is checking a product. start is false when it already is or has.
func (s *Service) StartMarketCheck(ctx context.Context, farmID, name, cat string, again bool) (key string, start bool, err error) {
	if name = strings.Join(strings.Fields(name), " "); name == "" || len([]rune(name)) > 120 {
		return "", false, farm.Invalid("say what the product is")
	}
	if _, ok := category(cat); !ok {
		return "", false, farm.Invalid("choose a kind of product")
	}
	key = marketKey(name, cat)
	now := s.Now().UTC()
	res, err := s.DB.ExecContext(ctx, `INSERT INTO shop_market_checks(farm_id,product_key,status,started_at) VALUES (?1,?2,'looking',?3)
		ON CONFLICT DO UPDATE SET status='looking', error='', started_at=excluded.started_at WHERE (status='looking' AND started_at<?4) OR (status<>'looking' AND ?5)`,
		farmID, key, now.Format(time.RFC3339), now.Add(-lookFor).Format(time.RFC3339), again)
	if err != nil {
		return "", false, err
	}
	n, err := res.RowsAffected()
	return key, n > 0, err
}

// FinishMarketCheck keeps the agent's answer. After a failure an earlier answer stays.
func (s *Service) FinishMarketCheck(ctx context.Context, farmID, key string, found agent.MarketCheck, failure string) error {
	now := s.Now().UTC().Format(time.RFC3339)
	if failure == "" && !found.Found {
		failure = "the agent couldn't tell what this product is"
	}
	if failure != "" {
		_, err := s.DB.ExecContext(ctx, `UPDATE shop_market_checks SET status='failed', error=?, finished_at=? WHERE farm_id=? AND product_key=?`, clip(failure, 300), now, farmID, key)
		return err
	}
	raw, err := json.Marshal(found)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE shop_market_checks SET status='done', result=?, error='', finished_at=? WHERE farm_id=? AND product_key=?`, string(raw), now, farmID, key)
	return err
}

// ToCheck is a product in a shop that the agent hasn't checked yet, or one of its photos.
type ToCheck struct{ FarmID, ListingID, Title, Category, PhotoID string }

// NewForMarkets lists, on any farm, the products and then the photos that still have to be checked.
func (s *Service) NewForMarkets(ctx context.Context) ([]ToCheck, error) {
	out := []ToCheck{}
	seen := map[string]bool{}
	wait := s.Now().UTC().Add(-lookAgain).Format(time.RFC3339)
	checked := map[string]bool{}
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var f, k string
		if err := scan(&f, &k); err != nil {
			return err
		}
		checked[f+"|"+k] = true
		return nil
	}, `SELECT farm_id,product_key FROM shop_market_checks WHERE status='done' OR (status='looking' AND started_at<>'') OR (status='failed' AND finished_at>=?)`, wait); err != nil {
		return nil, err
	}
	if err := each(ctx, s.DB, func(scan func(...any) error) error {
		var t ToCheck
		if err := scan(&t.FarmID, &t.ListingID, &t.Title, &t.Category); err != nil {
			return err
		}
		if k := t.FarmID + "|" + marketKey(t.Title, t.Category); !checked[k] && !seen[k] {
			seen[k] = true
			out = append(out, t)
		}
		return nil
	}, `SELECT farm_id,id,title,category FROM shop_listings WHERE status<>'removed'`); err != nil {
		return nil, err
	}
	return out, each(ctx, s.DB, func(scan func(...any) error) error {
		var t ToCheck
		if err := scan(&t.FarmID, &t.ListingID, &t.Title, &t.Category, &t.PhotoID); err != nil {
			return err
		}
		out = append(out, t)
		return nil
	}, `SELECT l.farm_id,l.id,l.title,l.category,p.id FROM shop_photos p JOIN shop_listings l ON l.id=p.listing_id WHERE l.status<>'removed'
		AND (p.check_title<>l.title OR p.check_status='' OR p.check_status='looking' AND p.check_started='' OR p.check_status='failed' AND p.check_started<?)`, wait)
}

// RestartMarketChecks lets checks that were running when the server stopped be done again.
func (s *Service) RestartMarketChecks(ctx context.Context) error {
	for _, q := range []string{`UPDATE shop_market_checks SET started_at='' WHERE status='looking'`, `UPDATE shop_photos SET check_started='' WHERE check_status='looking'`, `UPDATE shop_market_posts SET writing=''`} {
		if _, err := s.DB.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

// StartPhotoCheck notes that the agent is looking at a photo, and returns what to send it.
func (s *Service) StartPhotoCheck(ctx context.Context, farmID, photoID string, again bool) (req agent.PhotoCheckRequest, start bool, err error) {
	var raw []byte
	var status, started, checked string
	err = s.DB.QueryRowContext(ctx, `SELECT p.data,l.title,l.category,l.unit_label,p.check_status,p.check_started,p.check_title FROM shop_photos p JOIN shop_listings l ON l.id=p.listing_id
		WHERE p.id=? AND l.farm_id=? AND l.status<>'removed'`, photoID, farmID).Scan(&raw, &req.Title, &req.Category, &req.Unit, &status, &started, &checked)
	if errors.Is(err, sql.ErrNoRows) {
		return req, false, farm.ErrNotFound
	}
	if err != nil {
		return req, false, err
	}
	if same := checked == req.Title; same && (status == "looking" && !s.brokenOff(started) || (status == "done" || status == "failed") && !again) {
		return req, false, nil
	}
	small, err := pictures.Small(raw, 1024)
	if err != nil {
		return req, false, farm.Invalid("%s", err)
	}
	req.MediaType, req.Base64 = "image/jpeg", base64.StdEncoding.EncodeToString(small)
	_, err = s.DB.ExecContext(ctx, `UPDATE shop_photos SET check_status='looking',check_result='',check_started=?,check_title=? WHERE id=?`, s.Now().UTC().Format(time.RFC3339), req.Title, photoID)
	return req, err == nil, err
}

// FinishPhotoCheck keeps what the agent saw, unless the product was renamed meanwhile.
func (s *Service) FinishPhotoCheck(ctx context.Context, photoID, title string, found agent.PhotoCheck, failure string) error {
	status, text := "failed", clip(failure, 300)
	if failure == "" {
		raw, err := json.Marshal(found)
		if err != nil {
			return err
		}
		status, text = "done", string(raw)
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE shop_photos SET check_status=?,check_result=? WHERE id=? AND check_title=?`, status, text, photoID, title)
	return err
}

// EditPhoto returns a tidied copy. With save it is kept, in front of the one it was made from, which stays.
func (s *Service) EditPhoto(ctx context.Context, farmID, userID, id string, e pictures.Edit, outline func(raw []byte) ([]byte, error), save bool) (out []byte, off bool, err error) {
	raw, err := s.Photo(ctx, farmID, id)
	if err != nil {
		return nil, false, err
	}
	if outline != nil && e.White {
		line, err := outline(raw)
		if err != nil {
			return nil, false, farm.Invalid("%s", err)
		}
		out, off, err = pictures.Cut(raw, line, e)
		if err != nil {
			return nil, false, farm.Invalid("%s", err)
		}
	} else if out, err = pictures.Tidy(raw, e); err != nil {
		return nil, false, farm.Invalid("%s", err)
	}
	if !save {
		return out, off, nil
	}
	return out, off, s.tx(ctx, farmID, func(tx *sql.Tx) error {
		var listing, credit, link string
		var pos int
		if err := tx.QueryRowContext(ctx, `SELECT listing_id,pos,credit,credit_url FROM shop_photos WHERE id=?`, id).Scan(&listing, &pos, &credit, &link); err != nil {
			return err
		}
		if credit != "" && !strings.Contains(credit, "edited") {
			credit += " (edited)" // the licence asks for changes to be named
		}
		return s.keepPhoto(ctx, tx, farmID, userID, listing, out, pos, credit, link)
	})
}

// AddOpenPhoto keeps an openly licensed picture, marked as a sample with its credit.
func (s *Service) AddOpenPhoto(ctx context.Context, farmID, userID, listing string, o pictures.Open, raw []byte) error {
	clean, err := pictures.Small(raw, pictures.Side)
	if err != nil {
		return farm.Invalid("%s", err)
	}
	return s.tx(ctx, farmID, func(tx *sql.Tx) error {
		return s.keepPhoto(ctx, tx, farmID, userID, listing, clean, -1, o.Credit, o.Page)
	})
}

// keepPhoto adds a photo at a place, or last when pos is below 0.
func (s *Service) keepPhoto(ctx context.Context, tx *sql.Tx, farmID, userID, listing string, raw []byte, pos int, credit, link string) error {
	l, err := s.listing(ctx, tx, farmID, listing)
	if err != nil {
		return err
	}
	if len(l.Photos) >= maxPhotos {
		return farm.Invalid("a product can have at most %d photos", maxPhotos)
	}
	if pos < 0 {
		pos = len(l.Photos)
	} else if _, err := tx.ExecContext(ctx, `UPDATE shop_photos SET pos=pos+1 WHERE listing_id=? AND pos>=?`, l.ID, pos); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO shop_photos(id,listing_id,data,pos,created_at,credit,credit_url) VALUES (?,?,?,?,?,?,?)`, farm.NewID(), l.ID, raw, pos, s.Now().UTC().Format("2006-01-02T15:04:05.000Z"), credit, link); err != nil {
		return err
	}
	return s.Farms.Audit(ctx, tx, farmID, userID, "shop.photo", "listing", l.ID, l.Title)
}

// TickStep notes that a step of setting up an account is done, or not.
func (s *Service) TickStep(ctx context.Context, farmID, market, step string, done bool) error {
	m, ok := markets.Get(market)
	if !ok || !slices.ContainsFunc(m.Steps, func(x markets.Step) bool { return x.ID == step }) {
		return farm.ErrNotFound
	}
	q := `INSERT OR IGNORE INTO shop_market_steps(farm_id,market,step) VALUES (?,?,?)`
	if !done {
		q = `DELETE FROM shop_market_steps WHERE farm_id=? AND market=? AND step=?`
	}
	_, err := s.DB.ExecContext(ctx, q, farmID, market, step)
	return err
}

func (s *Service) marketProduct(ctx context.Context, sh Shop, listing, market string) (markets.Market, MarketProduct, error) {
	m, ok := markets.Get(market)
	if !ok {
		return m, MarketProduct{}, farm.ErrNotFound
	}
	all, err := s.MarketProducts(ctx, sh)
	if err != nil {
		return m, MarketProduct{}, err
	}
	for _, p := range all {
		if p.ListingID == listing {
			return m, p, nil
		}
	}
	return m, MarketProduct{}, farm.ErrNotFound
}

func verdictOf(p MarketProduct, market string) markets.Verdict {
	for _, v := range p.Verdicts {
		if v.Market == market {
			return v
		}
	}
	return markets.Verdict{Market: market, Answer: markets.Check}
}

// Prepare makes a draft for a market from the shop's own words, unless there is one.
func (s *Service) Prepare(ctx context.Context, sh Shop, userID, listing, market string) (agent.WordsRequest, error) {
	m, p, err := s.marketProduct(ctx, sh, listing, market)
	if err != nil {
		return agent.WordsRequest{}, err
	}
	if v := verdictOf(p, market); v.Answer == markets.No {
		return agent.WordsRequest{}, farm.Invalid("%s can't be sold on %s. %s", p.Name, m.Name, v.Why)
	}
	l, err := s.Listing(ctx, sh, listing)
	if err != nil {
		return agent.WordsRequest{}, err
	}
	days := keeps(l)
	title, body := markets.Plain(m, l.Title, l.Description, l.Care, l.UnitLabel, days)
	now := s.Now().UnixMilli()
	_, err = s.DB.ExecContext(ctx, `INSERT INTO shop_market_posts(listing_id,farm_id,market,status,title,body,updated_ms) VALUES (?,?,?,'draft',?,?,?)
		ON CONFLICT DO UPDATE SET status='draft', updated_ms=excluded.updated_ms WHERE status='down'`, l.ID, sh.FarmID, market, clip(title, m.TitleN), clip(body, m.BodyN), now)
	return agent.WordsRequest{Market: market, TitleMax: m.TitleN, BodyMax: m.BodyN, Title: l.Title, Description: l.Description, Care: l.Care, Unit: l.UnitLabel, KeepsDays: days}, err
}

// StartWords notes that the agent is writing a draft's words.
func (s *Service) StartWords(ctx context.Context, farmID, listing, market string) (bool, error) {
	now := s.Now().UTC()
	res, err := s.DB.ExecContext(ctx, `UPDATE shop_market_posts SET writing=?,error='' WHERE farm_id=? AND listing_id=? AND market=? AND status='draft' AND (writing='' OR writing<?)`,
		now.Format(time.RFC3339), farmID, listing, market, now.Add(-lookFor).Format(time.RFC3339))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// FinishWords keeps the words the agent wrote, unless the farmer saved their own meanwhile.
func (s *Service) FinishWords(ctx context.Context, farmID, listing, market string, w agent.Words, failure string) error {
	if failure != "" {
		_, err := s.DB.ExecContext(ctx, `UPDATE shop_market_posts SET writing='',error=? WHERE farm_id=? AND listing_id=? AND market=?`, clip(failure, 300), farmID, listing, market)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE shop_market_posts SET writing='',error='',title=?,body=?,updated_ms=? WHERE farm_id=? AND listing_id=? AND market=? AND writing<>'' AND status='draft'`,
		w.Title, w.Body, s.Now().UnixMilli(), farmID, listing, market)
	return err
}

// PostChange is what the farmer saves about a post.
type PostChange struct {
	ListingID string            `json:"listing_id"`
	Market    string            `json:"market"`
	Status    string            `json:"status"`
	Title     string            `json:"title"`
	Body      string            `json:"body"`
	Details   map[string]string `json:"details"`
	URL       string            `json:"url"`
	Sure      bool              `json:"sure"` // the farmer looked at the photo and the rule themself
}

// PhotoStop says why a product can't be posted with its photos, or "" when it can. ask is true when only the farmer can say.
func PhotoStop(p MarketProduct) (stop string, ask bool) {
	if len(p.Photos) == 0 {
		return "Add a photo of the product first.", false
	}
	for _, x := range p.Photos {
		switch {
		case x.Status == "looking":
			return "The agent is still checking the photo. Wait until it has finished.", false
		case x.Check != nil && x.Check.Match == "no":
			why := "A photo doesn't show " + p.Name + ". It shows: " + strings.TrimRight(x.Check.Shows, ". ") + "."
			return why + " Remove it or use another one.", false
		case x.Check == nil || x.Check.Match != "yes":
			ask = true
		}
	}
	return "", ask
}

// SavePost saves the words, and marks a post as posted or taken down. What may not be sold there, or has a wrong photo, is never
// marked ready: the same check guards the laptop and the phone.
func (s *Service) SavePost(ctx context.Context, sh Shop, userID string, in PostChange) error {
	m, p, err := s.marketProduct(ctx, sh, in.ListingID, in.Market)
	if err != nil {
		return err
	}
	if !slices.Contains([]string{"draft", "ready", "posted", "down"}, in.Status) {
		return farm.Invalid("choose what to do with the post")
	}
	in.Title, in.Body, in.URL = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body), strings.TrimSpace(in.URL)
	if in.Title == "" || in.Body == "" {
		return farm.Invalid("write a title and a description")
	}
	if len([]rune(in.Title)) > m.TitleN || len([]rune(in.Body)) > m.BodyN {
		return farm.Invalid("%s takes a title of %d and a description of %d letters at most", m.Name, m.TitleN, m.BodyN)
	}
	if in.URL != "" {
		if u, err := url.Parse(in.URL); err != nil || u.Scheme != "https" || u.Host == "" || len(in.URL) > 500 {
			return farm.Invalid("the link must start with https://")
		}
	}
	if in.Status == "ready" || in.Status == "posted" {
		v := verdictOf(p, in.Market)
		if v.Answer == markets.No {
			return farm.Invalid("%s can't be sold on %s. %s", p.Name, m.Name, v.Why)
		}
		stop, ask := PhotoStop(p)
		if stop != "" {
			return farm.Invalid("%s", stop)
		}
		if (ask || v.Answer == markets.Check) && !in.Sure {
			return farm.Invalid("tick that you have checked the photo and the market's rules")
		}
	}
	details := map[string]string{}
	for _, k := range detailKeys {
		if v := strings.TrimSpace(in.Details[k]); v != "" {
			details[k] = clip(v, 80)
		}
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	status, now := in.Status, s.Now().UnixMilli()
	if status == "ready" {
		status = "draft"
	}
	return s.tx(ctx, sh.FarmID, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_market_posts(listing_id,farm_id,market,status,title,body,details,url,posted_ms,updated_ms) VALUES (?1,?2,?3,?4,?5,?6,?7,?8,CASE WHEN ?4='posted' THEN ?9 END,?9)
			ON CONFLICT DO UPDATE SET status=CASE WHEN ?10='ready' AND status='posted' THEN 'posted' ELSE excluded.status END,title=excluded.title,body=excluded.body,details=excluded.details,url=excluded.url,writing='',error='',posted_ms=COALESCE(posted_ms,excluded.posted_ms),updated_ms=excluded.updated_ms`,
			in.ListingID, sh.FarmID, in.Market, status, in.Title, in.Body, string(raw), in.URL, now, in.Status); err != nil {
			return err
		}
		if in.Status == "draft" || in.Status == "ready" {
			return nil
		}
		if in.Status == "down" { // the farmer took it down, or it was ended there just before this
			if _, err := tx.ExecContext(ctx, `UPDATE shop_market_posts SET remote_state='',remote_note='',remote_id='',remote_draft='',remote_qty=0 WHERE listing_id=? AND market=?`, in.ListingID, in.Market); err != nil {
				return err
			}
		}
		return s.Farms.Audit(ctx, tx, sh.FarmID, userID, "shop.market."+in.Status, "listing", in.ListingID, p.Name+", "+m.Name)
	})
}
