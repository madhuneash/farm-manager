package shop

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Category is a part of the shop.
type Category struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Income string `json:"-"`    // the farm's income category
	Live   bool   `json:"live"` // live animals: collected, unless a delivery area names them
}

// Categories in the order the shop shows them.
var Categories = []Category{
	{"produce", "Vegetables & fruit", "crop_sale", false},
	{"field", "Grain, cane & timber", "crop_sale", false},
	{"dairy", "Milk & dairy", "milk", false},
	{"eggs", "Eggs", "eggs", false},
	{"poultry", "Poultry", "bird_sale", true},
	{"meat", "Dressed meat", "meat_sale", false},
	{"ornamental", "Ornamental fish", "fish_sale", true},
	{"fish", "Fresh fish", "fish_sale", false},
	{"puppies", "Puppies", "animal_sale", true},
	{"livestock", "Livestock", "animal_sale", true},
	{"honey", "Honey", "honey", false},
	{"plants", "Plants", "plant_sale", false},
	{"compost", "Compost & manure", "compost", false},
	{"bundle", "Farm boxes", "crop_sale", false},
	{"other", "Other", "other", false},
}

func category(id string) (Category, bool) {
	for _, c := range Categories {
		if c.ID == id {
			return c, true
		}
	}
	return Category{}, false
}

// Listing is one product on the website.
type Listing struct {
	ID           string `json:"id"`
	Slug         string `json:"slug"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	Care         string `json:"care"`
	Category     string `json:"category"`
	UnitLabel    string `json:"unit_label"`
	PriceMinor   *int64 `json:"price_minor"` // nil = the farm's selling price
	DepositMinor int64  `json:"deposit_minor"`
	TaxBP        int    `json:"tax_bp"`
	HSN          string `json:"hsn"`
	MaxPerCart   int64  `json:"max_per_cart"`
	Status       string `json:"status"`
	PreorderOn   string `json:"preorder_on"`
	SubjectType  string `json:"subject_type"`
	SubjectID    string `json:"subject_id"`
	ReservedNote string `json:"reserved_note"`
	Purpose      string `json:"purpose"` // "" | meat | breeding
	Stage        string `json:"stage"`   // "" | baby | young | adult: how grown it is
	PerKg        bool   `json:"per_kg"`  // price_minor is for a kg of live weight; each order is weighed before it leaves
	UnitG        int64  `json:"unit_g"`  // about what one unit weighs, in grams; 0 = not said
	Parts        []Part `json:"parts"`

	// Worked out.
	Price       int64    `json:"price"` // 0 = no price yet, so not for sale; by weight, what one unit comes to at about its usual weight
	Rate        int64    `json:"rate"`  // by weight: the price of a kg
	Stock       int64    `json:"stock"` // before holds, in this listing's units
	Available   int64    `json:"available"`
	Held        int64    `json:"held"` // units in carts now
	Why         string   `json:"why,omitempty"`
	Photos      []string `json:"photos"`
	Credits     []string `json:"credits,omitempty"` // who made the openly licensed photos: the licence asks for it to be shown
	Waiting     int      `json:"waiting"`           // people who asked to be told
	OnShow      bool     `json:"on_show"`           // customers can see it
	Icon        string   `json:"icon"`              // the sticker shown when there is no photo
	OnFarm      int64    `json:"on_farm"`           // the most the farm's records allow, in this listing's units
	UseBy       string   `json:"use_by,omitempty"`
	Late        int64    `json:"late,omitempty"` // left out: past its best before the next delivery or pickup day
	Soon        int64    `json:"soon,omitempty"`
	Expired     bool     `json:"expired,omitempty"`
	Usual       *Shelf   `json:"usual,omitempty"`        // how long this kind of food usually keeps
	StageName   string   `json:"stage_name,omitempty"`   // in the animal's own word: chicks, kids ...
	Stages      []Stage  `json:"stages,omitempty"`       // the words to choose from, for live animals
	NoNutrition bool     `json:"no_nutrition,omitempty"` // the farmer hid what it contains
	Gone        bool     `json:"gone,omitempty"`         // this one animal or plant left the farm
	Sold        bool     `json:"sold,omitempty"`         // this one animal or plant is sold, and waits to be handed over
	MeatWait    string   `json:"meat_wait,omitempty"`    // sold for meat, and still waiting for a medicine to leave it
	species     string
}

// Part is what one unit of a listing takes from a pool.
type Part struct {
	PoolID  string `json:"pool_id"`
	Qty     int64  `json:"qty"`
	Kind    string `json:"kind"`
	Source  string `json:"source_id"`
	Product string `json:"product,omitempty"` // a further crop of the plot
	Unit    string `json:"unit"`
	Shelf   int    `json:"shelf_days"`
	Limit   *int64 `json:"limit"` // in pool units
}

const listingCols = `l.id,l.slug,l.title,l.description,l.care,l.category,l.unit_label,l.price_minor,l.deposit_minor,l.tax_bp,l.hsn,l.max_per_cart,l.status,l.preorder_on,l.subject_type,l.subject_id,l.reserved_note,l.purpose,l.stage,l.per_kg,l.unit_g,l.no_nutrition`

func scanListing(scan func(...any) error) (*Listing, error) {
	l := &Listing{Parts: []Part{}, Photos: []string{}}
	err := scan(&l.ID, &l.Slug, &l.Title, &l.Description, &l.Care, &l.Category, &l.UnitLabel, &l.PriceMinor, &l.DepositMinor, &l.TaxBP, &l.HSN, &l.MaxPerCart, &l.Status, &l.PreorderOn, &l.SubjectType, &l.SubjectID, &l.ReservedNote, &l.Purpose, &l.Stage, &l.PerKg, &l.UnitG, &l.NoNutrition)
	return l, err
}

// listing reads one listing with its stock. q is the transaction inside one.
func (s *Service) listing(ctx context.Context, q queryer, farmID, id string) (*Listing, error) {
	list, err := s.listings(ctx, q, farmID, `AND (l.id=? OR l.slug=?)`, id, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, farm.ErrNotFound
	}
	return list[0], nil
}

func (s *Service) listings(ctx context.Context, q queryer, farmID, where string, args ...any) ([]*Listing, error) {
	list, at := []*Listing{}, map[string]*Listing{}
	err := each(ctx, q, func(scan func(...any) error) error {
		l, err := scanListing(scan)
		list, at[l.ID] = append(list, l), l
		return err
	}, `SELECT `+listingCols+` FROM shop_listings l WHERE l.farm_id=? AND l.status<>'removed' `+where+` ORDER BY l.title COLLATE NOCASE`, append([]any{farmID}, args...)...)
	if err != nil || len(list) == 0 {
		return list, err
	}
	var need []string
	err = each(ctx, q, func(scan func(...any) error) error {
		var id string
		var p Part
		if err := scan(&id, &p.PoolID, &p.Qty, &p.Kind, &p.Source, &p.Product, &p.Unit, &p.Shelf, &p.Limit); err != nil {
			return err
		}
		if l := at[id]; l != nil {
			l.Parts = append(l.Parts, p)
			need = append(need, p.PoolID)
		}
		return nil
	}, `SELECT x.listing_id,x.pool_id,x.qty_base,p.kind,p.source_id,p.product,p.unit,p.shelf_days,p.limit_base FROM shop_listing_parts x JOIN shop_pools p ON p.id=x.pool_id WHERE p.farm_id=? ORDER BY x.pool_id`, farmID)
	if err != nil {
		return nil, err
	}
	ps := map[string]*Pool{}
	if len(need) > 0 {
		if ps, err = s.pools(ctx, q, farmID, need...); err != nil {
			return nil, err
		}
	}
	for _, l := range list {
		l.stock(ps)
		if forMeat(l.Purpose, l.Category) {
			until, err := s.meatWait(ctx, q, farmID, l.Parts)
			if err != nil {
				return nil, err
			}
			if l.MeatWait = until; until != "" {
				l.Available, l.Why = 0, "It had medicine, so it can't be sold for meat until after "+niceDate(until)
			}
		}
		l.StageName = stageName("", l.Stage)
		if c, _ := category(l.Category); c.Live || l.Category == "fish" {
			l.Stages = stages(catalog.Species{})
		}
		if len(l.Parts) != 1 {
			continue
		}
		p := l.Parts[0]
		if x := ps[p.PoolID]; x != nil && (p.Kind == "animal" || p.Kind == "houseplant") {
			l.Gone = x.OnFarm == 0 && x.Why != statusWhy["sick"] && x.Why != statusWhy["quarantine"]
			l.Sold = x.OnFarm > 0 && x.OnHand == 0 && (x.Limit == nil || *x.Limit > 0)
		}
		query := map[string]string{"animal": `SELECT species_id FROM animals WHERE id=?`, "batch": `SELECT species_id FROM batches WHERE id=?`, "crop": `SELECT crop_id FROM plots WHERE id=?`}[p.Kind]
		usual := UsualShelfIn(s.countryOf(ctx, q, farmID), p.Kind, s.cropID(ctx, q, &Pool{SourceID: p.Source, Product: ps[p.PoolID].Product}), l.Title, l.Category)
		if usual.Days > 0 {
			l.Usual = &usual
		}
		if query == "" {
			continue
		}
		var id string
		if err := q.QueryRowContext(ctx, query, p.Source).Scan(&id); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if sp, ok := catalog.Get(id); ok {
			l.Icon, l.species, l.StageName = sp.Icon, id, stageName(id, l.Stage)
			l.Stages = stages(sp)
		} else if c, ok := catalog.GetCrop(id); ok {
			l.Icon = c.Icon
		}
		if p.Kind == "crop" { // the picture the crop has on the farm's own pages
			icon, err := s.cropIcon(ctx, q, p.Source, ps[p.PoolID].Product)
			if err != nil {
				return nil, err
			}
			l.Icon = icon
		}
	}
	err = each(ctx, q, func(scan func(...any) error) error {
		var id, photo, credit string
		if err := scan(&id, &photo, &credit); err != nil {
			return err
		}
		if l := at[id]; l != nil {
			l.Photos = append(l.Photos, photo)
			if credit != "" && !slices.Contains(l.Credits, credit) {
				l.Credits = append(l.Credits, credit)
			}
		}
		return nil
	}, `SELECT p.listing_id,p.id,p.credit FROM shop_photos p JOIN shop_listings l ON l.id=p.listing_id WHERE l.farm_id=? ORDER BY p.pos,p.created_at`, farmID)
	if err != nil {
		return nil, err
	}
	err = each(ctx, q, func(scan func(...any) error) error {
		var id string
		var n int64
		if err := scan(&id, &n); err != nil {
			return err
		}
		if l := at[id]; l != nil {
			l.Held = n
		}
		return nil
	}, `SELECT i.listing_id,SUM(i.qty) FROM shop_cart_items i JOIN shop_carts c ON c.id=i.cart_id WHERE c.farm_id=? AND i.expires_ms>? GROUP BY i.listing_id`, farmID, s.ms())
	if err != nil {
		return nil, err
	}
	return list, each(ctx, q, func(scan func(...any) error) error {
		var id string
		var n int
		if err := scan(&id, &n); err != nil {
			return err
		}
		if l := at[id]; l != nil {
			l.Waiting = n
		}
		return nil
	}, `SELECT w.listing_id,COUNT(*) FROM shop_waitlist w JOIN shop_listings l ON l.id=w.listing_id WHERE l.farm_id=? AND w.notified_ms IS NULL GROUP BY w.listing_id`, farmID)
}

// stock works out how many of a listing its pools make: a box runs out with the first thing in it.
func (l *Listing) stock(ps map[string]*Pool) {
	l.Stock, l.Available, l.OnFarm, l.Expired, l.UseBy, l.Soon, l.Late = 0, 0, 0, false, "", 0, 0
	for i, part := range l.Parts {
		p := ps[part.PoolID]
		if p == nil {
			l.Stock, l.Available = 0, 0
			return
		}
		st, av := p.OnHand/part.Qty, p.Free()/part.Qty
		if i == 0 || st < l.Stock {
			l.Stock = st
		}
		if i == 0 || av < l.Available {
			l.Available = av
		}
		if p.Why != "" {
			l.Why = p.Why
		}
		if n := p.OnFarm / part.Qty; i == 0 || n < l.OnFarm {
			l.OnFarm = n
		}
		if p.UseBy != "" && (l.UseBy == "" || p.UseBy < l.UseBy) {
			l.UseBy = p.UseBy
		}
		l.Expired = l.Expired || p.Expired
		l.Soon += p.Soon / part.Qty
		l.Late += p.Late / part.Qty
	}
	if l.ReservedNote != "" {
		l.Available, l.Why = 0, "Reserved: "+l.ReservedNote
	}
}

// price fills in what one unit costs: its own price, or the farm's selling price for what is in it.
func (l *Listing) price(market map[string]farm.MarketPrice, crops map[string]string) {
	l.Price, l.Rate = 0, 0
	if l.PerKg {
		if l.PriceMinor != nil {
			l.Rate = *l.PriceMinor
		} else if l.species != "" && l.Purpose != "breeding" { // breeding stock is worth more than its weight
			l.Rate = market["live:"+l.species].PriceMinor
		}
		l.Price = byWeight(l.Rate, l.UnitG)
	} else if l.PriceMinor != nil {
		l.Price = *l.PriceMinor
	} else {
		var sum float64
		for _, p := range l.Parts {
			m, ok := market[marketItem(p, crops)]
			if !ok {
				sum = 0
				break
			}
			per := 1.0
			if p.Unit != "piece" {
				per = 1000 // the farm's prices are for a kg or a litre
			}
			sum += float64(m.PriceMinor) * float64(p.Qty) / per
		}
		l.Price = round(sum)
	}
	l.OnShow = l.Status == "live" && l.Price > 0 && len(l.Parts) > 0 && !l.Expired && !l.Gone
}

// byWeight is what so many grams cost at a price for a kg.
func byWeight(rate, grams int64) int64 { return round(float64(rate) * float64(grams) / 1000) }

func marketItem(p Part, crops map[string]string) string {
	switch p.Kind {
	case "eggs", "milk":
		return p.Kind + ":" + p.Source
	case "crop":
		return crops[p.PoolID]
	}
	return "" // a live animal's price is per kg on the market: see PerKg
}

// prices are the farm's selling prices, and which of them each harvest pool uses. Read outside a transaction.
func (s *Service) prices(ctx context.Context, sh Shop) (map[string]farm.MarketPrice, map[string]string, error) {
	market, err := s.Farms.SellingPrices(ctx, sh.FarmID, sh.Currency)
	if err != nil {
		return nil, nil, err
	}
	crops := map[string]string{}
	err = each(ctx, s.DB, func(scan func(...any) error) error {
		var pool, crop, name string
		if err := scan(&pool, &crop, &name); err != nil {
			return err
		}
		crops[pool] = farm.CropKey(crop, name)
		return nil
	}, `SELECT sp.id, COALESCE(c.crop_id,p.crop_id), COALESCE(c.crop_name,p.crop_name) FROM shop_pools sp JOIN plots p ON p.id=sp.source_id
		LEFT JOIN plot_crops c ON c.id=sp.product WHERE sp.farm_id=? AND sp.kind='crop'`, sh.FarmID)
	return market, crops, err
}

// Listings returns every listing with prices and stock; onShow keeps those customers can see.
func (s *Service) Listings(ctx context.Context, sh Shop, onShow bool) ([]*Listing, error) {
	market, crops, err := s.prices(ctx, sh)
	if err != nil {
		return nil, err
	}
	list, err := s.listings(ctx, s.DB, sh.FarmID, "")
	if err != nil {
		return nil, err
	}
	out := []*Listing{}
	for _, l := range list {
		if l.price(market, crops); l.OnShow || !onShow {
			out = append(out, l)
		}
	}
	return out, nil
}

// Listing returns one listing by id or slug, with its price.
func (s *Service) Listing(ctx context.Context, sh Shop, id string) (*Listing, error) {
	market, crops, err := s.prices(ctx, sh)
	if err != nil {
		return nil, err
	}
	l, err := s.listing(ctx, s.DB, sh.FarmID, id)
	if err != nil {
		return nil, err
	}
	l.price(market, crops)
	return l, nil
}

// Source says what a new listing is stocked from.
type Source struct {
	Kind      string `json:"kind"`
	ID        string `json:"id"`
	Product   string `json:"product"`    // a further crop of the plot
	Qty       int64  `json:"qty"`        // what one unit takes: pieces, grams or millilitres
	Unit      string `json:"unit"`       // for stock entered by hand
	ShelfDays *int   `json:"shelf_days"` // nil = the usual for the kind
	PoolID    string `json:"pool_id"`    // an existing pool, for a box or another size
	Sell      *int64 `json:"sell"`       // how many of the listing to sell; nil = all the farm logs
}

var kindUnit = map[string]string{"animal": "piece", "batch": "piece", "propagation": "piece", "houseplant": "piece", "store": "g", "eggs": "piece", "milk": "ml", "crop": "g", "honey": "g"}

var slugDrop = regexp.MustCompile(`[^a-z0-9]+`)

func (l *Listing) check(sh Shop) error {
	l.Title, l.Description, l.Care = clip(l.Title, 90), clip(l.Description, 3000), clip(l.Care, 2000)
	l.UnitLabel, l.HSN, l.ReservedNote = clip(l.UnitLabel, 30), clip(l.HSN, 12), clip(l.ReservedNote, 80)
	if l.Title == "" {
		return farm.Invalid("give the product a name")
	}
	if _, ok := category(l.Category); !ok {
		return farm.Invalid("choose a category")
	}
	if l.UnitLabel == "" {
		l.UnitLabel = "each"
	}
	if l.PriceMinor != nil && (*l.PriceMinor <= 0 || *l.PriceMinor > 1e12) {
		return farm.Invalid("enter a price above zero, or leave it empty to use the farm's selling price")
	}
	if l.Purpose != "" && l.Purpose != "meat" && l.Purpose != "breeding" {
		return farm.Invalid("choose meat or breeding")
	}
	if l.Stage != "" && l.Stage != "baby" && l.Stage != "young" && l.Stage != "adult" {
		return farm.Invalid("choose how grown they are")
	}
	if l.Purpose == "meat" && (l.Stage == "baby" || l.Stage == "young") {
		return farm.Invalid("only full-grown animals are sold for meat: young ones are sold to grow out")
	}
	if l.Purpose == "meat" && l.Category == "puppies" {
		return farm.Invalid("puppies aren't sold for meat")
	}
	if l.UnitG < 0 || l.UnitG > 5e6 {
		return farm.Invalid("enter about how much one weighs, up to 5,000 kg")
	}
	if l.PerKg && l.UnitG == 0 {
		return farm.Invalid("enter about how much one weighs, so customers see about what it costs")
	}
	if l.PriceMinor != nil {
		one := *l.PriceMinor
		if l.PerKg {
			one = byWeight(one, l.UnitG)
		}
		if l.DepositMinor >= one && l.DepositMinor > 0 {
			return farm.Invalid("the deposit must be less than the price")
		}
	}
	if l.DepositMinor < 0 {
		return farm.Invalid("the deposit can't be below zero")
	}
	if l.DepositMinor > 0 && l.PriceMinor == nil {
		return farm.Invalid("a deposit needs a price of its own")
	}
	if l.TaxBP < 0 || l.TaxBP > 5000 {
		return farm.Invalid("tax must be from 0 to 50%%")
	}
	if l.MaxPerCart == 0 {
		l.MaxPerCart = 10
	}
	if l.MaxPerCart < 1 || l.MaxPerCart > 1000 {
		return farm.Invalid("the most one customer can take must be from 1 to 1000")
	}
	if l.Status == "" {
		l.Status = "live"
	}
	if l.Status != "live" && l.Status != "paused" {
		return farm.Invalid("a listing is live or paused")
	}
	if l.PreorderOn != "" {
		if _, err := farm.ParseDate(l.PreorderOn); err != nil {
			return err
		}
	}
	if l.Category == "puppies" && l.Status == "live" && strings.TrimSpace(sh.Settings.DogBreederReg) == "" {
		if sh.Country != "IN" {
			return farm.Invalid("to sell puppies, first enter your dog breeding licence number in the shop's settings")
		}
		return farm.Invalid("to sell puppies, first enter your State Animal Welfare Board registration number in the shop's settings")
	}
	return nil
}

// fits checks a saved listing against what it is stocked from.
func (s *Service) fits(ctx context.Context, tx *sql.Tx, farmID, id string) error {
	l, err := s.listing(ctx, tx, farmID, id)
	if err != nil {
		return err
	}
	if l.PerKg && (len(l.Parts) != 1 || l.Parts[0].Unit != "piece") {
		return farm.Invalid("only what is counted by the piece can be sold by live weight")
	}
	if l.species == "dog" && l.Purpose == "meat" {
		return farm.Invalid("dogs aren't sold for meat")
	}
	return nil
}

// Create puts something on the website. first is the opening stock of a pool entered by hand.
func (s *Service) Create(ctx context.Context, sh Shop, userID string, l Listing, from []Source, first int64) (*Listing, error) {
	if err := l.check(sh); err != nil {
		return nil, err
	}
	if len(from) == 0 || len(from) > 20 {
		return nil, farm.Invalid("choose what it is stocked from")
	}
	l.ID = farm.NewID()
	err := s.changed(ctx, sh.FarmID, func(tx *sql.Tx) error {
		base := strings.Trim(slugDrop.ReplaceAllString(strings.ToLower(l.Title), "-"), "-")
		if base == "" {
			base = "item"
		}
		l.Slug = base
		for n := 2; ; n++ {
			var used int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_listings WHERE farm_id=? AND slug=?`, sh.FarmID, l.Slug).Scan(&used); err != nil {
				return err
			}
			if used == 0 {
				break
			}
			l.Slug = base + "-" + strconv.Itoa(n)
		}
		now := s.Now().UTC().Format("2006-01-02T15:04:05Z")
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_listings(id,farm_id,slug,title,description,care,category,unit_label,price_minor,deposit_minor,tax_bp,hsn,max_per_cart,status,preorder_on,subject_type,subject_id,reserved_note,purpose,stage,per_kg,unit_g,created_at,updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, l.ID, sh.FarmID, l.Slug, l.Title, l.Description, l.Care, l.Category, l.UnitLabel, l.PriceMinor, l.DepositMinor, l.TaxBP, l.HSN, l.MaxPerCart, l.Status, l.PreorderOn, l.SubjectType, l.SubjectID, l.ReservedNote, l.Purpose, l.Stage, l.PerKg, l.UnitG, now, now); err != nil {
			return err
		}
		for _, f := range from {
			if f.Qty <= 0 || f.Qty > 1e9 {
				return farm.Invalid("say how much one unit is")
			}
			pool, err := s.pool(ctx, tx, sh.FarmID, f, l)
			if err != nil {
				return err
			}
			if f.Sell != nil && f.Kind != "manual" && f.PoolID == "" && len(from) == 1 {
				ps, err := s.pools(ctx, tx, sh.FarmID, pool)
				if err != nil {
					return err
				}
				if *f.Sell < 0 || *f.Sell > 1e7 {
					return farm.Invalid("enter how many are for sale")
				}
				if *f.Sell*f.Qty > ps[pool].OnFarm {
					return over(ps[pool], f.Qty)
				}
				if _, err := tx.ExecContext(ctx, `UPDATE shop_pools SET limit_base=? WHERE id=?`, *f.Sell*f.Qty, pool); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO shop_listing_parts(listing_id,pool_id,qty_base) VALUES (?,?,?) ON CONFLICT DO UPDATE SET qty_base=qty_base+excluded.qty_base`, l.ID, pool, f.Qty); err != nil {
				return err
			}
			if first > 0 && f.Kind == "manual" && f.PoolID == "" {
				if _, err := tx.ExecContext(ctx, `INSERT INTO shop_stock_moves(id,farm_id,pool_id,qty_base,date,note,user_id,at_ms) VALUES (?,?,?,?,?,'opening stock',?,?)`,
					farm.NewID(), sh.FarmID, pool, first*f.Qty, max(s.Farms.Today(sh.FarmID), l.PreorderOn), userID, s.ms()); err != nil {
					return err
				}
			}
		}
		if err := s.fits(ctx, tx, sh.FarmID, l.ID); err != nil {
			return err
		}
		return s.Farms.Audit(ctx, tx, sh.FarmID, userID, "shop.publish", "listing", l.ID, l.Title)
	})
	if err != nil {
		return nil, err
	}
	return s.Listing(ctx, sh, l.ID)
}

// pool finds or makes the pool for a source, checking that it is on this farm.
func (s *Service) pool(ctx context.Context, tx *sql.Tx, farmID string, f Source, l Listing) (string, error) {
	var id string
	if f.PoolID != "" {
		err := tx.QueryRowContext(ctx, `SELECT id FROM shop_pools WHERE id=? AND farm_id=?`, f.PoolID, farmID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return "", farm.Invalid("that stock isn't on this farm")
		}
		return id, err
	}
	unit := kindUnit[f.Kind]
	table := map[string]string{"animal": "animals", "batch": "batches", "propagation": "propagations", "houseplant": "houseplants", "store": "stores", "crop": "plots"}[f.Kind]
	switch {
	case f.Kind == "manual":
		if unit = f.Unit; unit != "piece" && unit != "g" && unit != "ml" {
			return "", farm.Invalid("stock is counted in pieces, grams or millilitres")
		}
		f.ID, f.Product = "", ""
	case f.Kind == "honey":
		f.ID, f.Product = "", ""
	case f.Kind == "eggs" || f.Kind == "milk":
		if _, ok := catalog.Get(f.ID); !ok {
			return "", farm.Invalid("choose which animals the %s are from", f.Kind)
		}
		f.Product = ""
	case table != "":
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE id=? AND farm_id=?`, f.ID, farmID).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return "", farm.ErrNotFound
		}
		if f.Kind != "crop" {
			f.Product = ""
		} else if f.Product != "" {
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM plot_crops WHERE id=? AND plot_id=?`, f.Product, f.ID).Scan(&n); err != nil {
				return "", err
			}
			if n == 0 {
				return "", farm.Invalid("that crop isn't in this plot")
			}
		}
	default:
		return "", farm.Invalid("unknown stock %q", f.Kind)
	}
	shelf := UsualShelfIn(s.countryOf(ctx, tx, farmID), f.Kind, s.cropID(ctx, tx, &Pool{SourceID: f.ID, Product: f.Product}), l.Title, l.Category).Days
	if f.ShelfDays != nil && !(*f.ShelfDays == 0 && goesOff(f.Kind) && shelf > 0) {
		shelf = *f.ShelfDays
	}
	if shelf < 0 || shelf > 3650 {
		return "", farm.Invalid("shelf life must be from 0 to 3650 days")
	}
	if f.Kind != "manual" {
		err := tx.QueryRowContext(ctx, `SELECT id FROM shop_pools WHERE farm_id=? AND kind=? AND source_id=? AND product=?`, farmID, f.Kind, f.ID, f.Product).Scan(&id)
		if err == nil {
			if f.ShelfDays != nil {
				_, err = tx.ExecContext(ctx, `UPDATE shop_pools SET shelf_days=? WHERE id=?`, shelf, id)
			}
			return id, err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	id = farm.NewID()
	since := s.Farms.Today(farmID)
	if goesOff(f.Kind) {
		since = addDays(since, -shelf) // what was logged and is still fresh can be sold too
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO shop_pools(id,farm_id,kind,source_id,product,unit,shelf_days,since,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
		id, farmID, f.Kind, f.ID, f.Product, unit, shelf, since, s.Now().UTC().Format("2006-01-02T15:04:05Z"))
	return id, err
}

// Update changes a listing's words, price and whether it is live. What it is stocked from stays.
func (s *Service) Update(ctx context.Context, sh Shop, userID string, l Listing) (*Listing, error) {
	if err := l.check(sh); err != nil {
		return nil, err
	}
	err := s.changed(ctx, sh.FarmID, func(tx *sql.Tx) error {
		cur, err := s.listing(ctx, tx, sh.FarmID, l.ID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_listings SET title=?,description=?,care=?,category=?,unit_label=?,price_minor=?,deposit_minor=?,tax_bp=?,hsn=?,max_per_cart=?,status=?,preorder_on=?,reserved_note=?,purpose=?,stage=?,per_kg=?,unit_g=?,updated_at=? WHERE id=?`,
			l.Title, l.Description, l.Care, l.Category, l.UnitLabel, l.PriceMinor, l.DepositMinor, l.TaxBP, l.HSN, l.MaxPerCart, l.Status, l.PreorderOn, l.ReservedNote, l.Purpose, l.Stage, l.PerKg, l.UnitG, s.Now().UTC().Format("2006-01-02T15:04:05Z"), cur.ID); err != nil {
			return err
		}
		if err := s.fits(ctx, tx, sh.FarmID, cur.ID); err != nil {
			return err
		}
		what, action := cur.Title, "shop.edit"
		switch {
		case cur.Status != l.Status:
			action = map[string]string{"live": "shop.publish", "paused": "shop.pause"}[l.Status]
		case cur.ReservedNote != l.ReservedNote && l.ReservedNote != "":
			action, what = "shop.reserve", cur.Title+": "+l.ReservedNote
		case cur.ReservedNote != l.ReservedNote:
			action = "shop.unreserve"
		}
		return s.Farms.Audit(ctx, tx, sh.FarmID, userID, action, "listing", cur.ID, what)
	})
	if err != nil {
		return nil, err
	}
	return s.Listing(ctx, sh, l.ID)
}

// Remove takes a listing off the website for good. Past orders keep it.
func (s *Service) Remove(ctx context.Context, farmID, userID, id string) error {
	return s.changed(ctx, farmID, func(tx *sql.Tx) error {
		l, err := s.listing(ctx, tx, farmID, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_cart_items WHERE listing_id=?`, l.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_listings SET status='removed', slug=slug||'-'||substr(id,1,8) WHERE id=?`, l.ID); err != nil {
			return err
		}
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.remove", "listing", l.ID, l.Title)
	})
}

// sortForShop puts what can be bought first.
func sortForShop(list []*Listing) {
	sort.SliceStable(list, func(i, j int) bool { return (list[i].Available > 0) && list[j].Available == 0 })
}

// cropIcon is the picture of the crop on a plot, or of the one grown beside it when plotCrop names that.
func (s *Service) cropIcon(ctx context.Context, q queryer, plot, plotCrop string) (string, error) {
	query, id := `SELECT crop_id, COALESCE(json_extract(NULLIF(crop_info,''),'$.icon'),'') FROM plots WHERE id=?`, plot
	if plotCrop != "" {
		query, id = strings.Replace(query, "FROM plots", "FROM plot_crops", 1), plotCrop
	}
	var crop, icon string
	if err := q.QueryRowContext(ctx, query, id).Scan(&crop, &icon); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if c, ok := catalog.GetCrop(crop); ok {
		return c.Icon, nil
	}
	if icon == "" {
		icon = "🌱"
	}
	return icon, nil
}
