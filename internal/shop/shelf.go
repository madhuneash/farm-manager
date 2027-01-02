package shop

import (
	"context"
	"database/sql"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// How long food keeps. What is past its time comes off the website by itself, and comes back when fresh is logged.
// The farmer can change the days for each product, because a fridge or a hot shed makes all the difference.

// Shelf is the usual keeping time of a kind of food.
type Shelf struct {
	Days   int    `json:"days"` // 0 = doesn't go off
	Where  string `json:"where"`
	Source string `json:"source"` // empty = a typical value, with no published figure found
}

const (
	srcEggs    = "https://en.vikaspedia.in/viewcontent/health/health-campaigns/beware-of-adulteration/egg-quality-and-safety"
	srcMeat    = "https://www.foodsafety.gov/food-safety-charts/cold-food-storage-charts"
	srcProduce = "https://www.engineeringtoolbox.com/fruits-vegetables-storage-conditions-d_710.html"
	cool       = "kept cool"
	fridge     = "in a fridge"
	room       = "at room temperature"
	dry        = "kept dry and airy"
)

// Published ranges are taken at their short end.
var cropShelf = map[string]Shelf{
	"tomato": {4, cool, srcProduce}, "brinjal": {7, cool, srcProduce}, "okra": {7, cool, srcProduce}, "beans": {7, cool, srcProduce},
	"cucumber": {10, cool, srcProduce}, "pumpkin": {60, cool, srcProduce}, "cabbage": {21, fridge, srcProduce}, "cauliflower": {21, fridge, srcProduce},
	"carrot": {14, fridge, srcProduce}, "lettuce": {14, fridge, srcProduce},
	"leafy_greens": {3, cool, ""}, "coriander": {3, cool, ""}, "chilli": {7, cool, ""}, "gourds": {7, cool, ""}, "moringa": {4, cool, ""},
	"watermelon": {14, cool, ""}, "banana": {5, room, ""}, "papaya": {5, room, ""}, "onion": {60, dry, ""}, "potato": {60, dry, ""},
	"ginger": {21, cool, ""}, "turmeric": {21, cool, ""}, "sugarcane": {5, cool, ""}, "groundnut": {180, dry, ""}, "mustard": {365, dry, ""},
	"rice": {365, dry, ""}, "wheat": {365, dry, ""}, "maize": {180, dry, ""}, "sorghum": {180, dry, ""},
	"cotton": {}, "napier": {5, cool, ""}, "lucerne": {3, cool, ""}, "fodder_maize": {5, cool, ""},
}

// namedShelf is for crops outside the built-in list, found by a word in their name.
var namedShelf = []struct {
	words string
	Shelf
}{
	{"tender coconut", Shelf{7, cool, ""}}, {"coconut", Shelf{60, dry, ""}}, {"arecanut|areca|cashew|cocoa", Shelf{180, dry, ""}}, {"pepper|cardamom|clove|coffee", Shelf{365, dry, ""}},
	{"spinach|palak|amaranth|keerai|methi|curry lea", Shelf{3, cool, ""}}, {"orchid|jasmine|marigold| rose| flower", Shelf{3, cool, ""}}, {"jackfruit|mango|guava|sapota", Shelf{5, room, ""}}, {"tapioca|cassava", Shelf{3, cool, ""}},
	{"lemon|lime", Shelf{14, cool, ""}}, {"garlic", Shelf{90, dry, ""}}, {"yam", Shelf{30, dry, ""}},
}

// madeShelf is for what is counted by hand, found by a word in its name.
var madeShelf = []struct {
	words string
	Shelf
}{
	{"ghee", Shelf{365, room, ""}}, {"paneer", Shelf{7, fridge, ""}}, {"buttermilk", Shelf{3, fridge, ""}}, {"curd|dahi|yogurt|yoghurt", Shelf{5, fridge, ""}},
	{"butter", Shelf{30, fridge, ""}}, {"cheese", Shelf{30, fridge, ""}}, {"pickle|jam", Shelf{180, room, ""}}, {"honey", Shelf{730, room, ""}},
	{"dried|powder", Shelf{180, dry, ""}},
	{"oil cake", Shelf{120, dry, ""}}, {" oil", Shelf{270, room, ""}}, {"copra|jaggery", Shelf{120, dry, ""}}, {"flour|atta|chips|roasted", Shelf{90, dry, ""}}, {"kernel|dry |groundnut|peanut", Shelf{180, dry, ""}},
	{"rice|dal|millet|grain|pulse", Shelf{180, dry, ""}},
}

var categoryShelf = map[string]Shelf{
	"eggs": {12, room, srcEggs}, "dairy": {2, fridge, ""}, "meat": {2, fridge, srcMeat}, "fish": {2, fridge, srcMeat},
	"produce": {5, cool, ""}, "field": {365, dry, ""}, "honey": {730, room, ""},
}

// UsualShelf is how long something keeps. crop is the plot's crop, title and category are the listing's.
func UsualShelf(kind, crop, title, category string) Shelf {
	switch kind {
	case "eggs", "honey":
		return categoryShelf[kind]
	case "milk":
		return categoryShelf["dairy"]
	case "crop":
		if s, ok := cropShelf[crop]; ok {
			return s
		}
		if c, ok := catalog.GetCrop(crop); ok && (c.Category == "cereal" || c.Category == "oilseed") {
			return Shelf{180, dry, ""}
		}
		if category == "field" { // timber and dry crops
			return categoryShelf[category]
		}
		if category == "other" { // timber, fodder, fibre
			return Shelf{}
		}
		title = strings.ToLower(title)
		for _, m := range namedShelf {
			for _, w := range strings.Split(m.words, "|") {
				if strings.Contains(title, w) {
					return m.Shelf
				}
			}
		}
		return categoryShelf["produce"]
	case "manual":
		if _, food := categoryShelf[category]; !food && category != "other" && category != "bundle" {
			return Shelf{}
		}
		title = strings.ToLower(title)
		for _, m := range madeShelf {
			for _, w := range strings.Split(m.words, "|") {
				if strings.Contains(title, w) {
					return m.Shelf
				}
			}
		}
		return categoryShelf[category]
	}
	return Shelf{}
}

// UsualShelfIn is UsualShelf for one country. British and European rules give eggs 28 days from the day they are laid.
func UsualShelfIn(country, kind, crop, title, category string) Shelf {
	s := UsualShelf(kind, crop, title, category)
	if kind == "eggs" && eggs28[strings.ToUpper(country)] {
		return Shelf{28, cool, ""}
	}
	return s
}

var eggs28 = map[string]bool{}

func init() {
	for _, c := range strings.Fields("GB IE FR DE ES IT PT NL BE LU DK SE FI AT PL CZ SK HU SI HR RO BG GR CY MT EE LV LT") {
		eggs28[c] = true
	}
}

// countryOf is where the farm is.
func (s *Service) countryOf(ctx context.Context, q queryer, farmID string) (code string) {
	_ = q.QueryRowContext(ctx, `SELECT country FROM farms WHERE id=?`, farmID).Scan(&code)
	return code
}

// goesOff says that a pool holds something that must have a keeping time.
func goesOff(kind string) bool {
	return kind == "eggs" || kind == "milk" || kind == "crop" || kind == "honey"
}

// soonDays is how long before the end the farmer is warned: longer for what keeps longer.
func soonDays(shelf int) int { return min(30, shelf/6) }

// SetShelf changes how many days a product keeps.
func (s *Service) SetShelf(ctx context.Context, farmID, userID, listingID string, days int) error {
	return s.changed(ctx, farmID, func(tx *sql.Tx) error {
		l, p, err := s.onePool(ctx, tx, farmID, listingID)
		if err != nil {
			return err
		}
		if p.counted() {
			return farm.Invalid("this is counted live from the farm's records, so it has no expiry")
		}
		if days < 0 || days > 3650 || days == 0 && goesOff(p.Kind) && !(p.Kind == "crop" && s.cropID(ctx, tx, p) == "cotton") {
			return farm.Invalid("enter how many days it keeps, from 1 to 3650")
		}
		since := p.Since
		if back := addDays(s.Farms.Today(farmID), -days); goesOff(p.Kind) && back < since {
			since = back
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_pools SET shelf_days=?, since=? WHERE id=?`, days, since, p.ID); err != nil {
			return err
		}
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.shelf", "listing", l.ID, l.Title+": keeps "+itoa(int64(p.ShelfDays))+" → "+itoa(int64(days))+" days")
	})
}

func (s *Service) cropID(ctx context.Context, q queryer, p *Pool) (id string) {
	if p.Product != "" {
		_ = q.QueryRowContext(ctx, `SELECT crop_id FROM plot_crops WHERE id=?`, p.Product).Scan(&id)
		return id
	}
	_ = q.QueryRowContext(ctx, `SELECT crop_id FROM plots WHERE id=?`, p.SourceID).Scan(&id)
	return id
}

// onePool reads a listing that is stocked from one thing.
func (s *Service) onePool(ctx context.Context, tx *sql.Tx, farmID, listingID string) (*Listing, *Pool, error) {
	l, err := s.listing(ctx, tx, farmID, listingID)
	if err != nil {
		return nil, nil, err
	}
	if len(l.Parts) != 1 {
		return nil, nil, farm.Invalid("a bundle's stock follows what is in it: change those instead")
	}
	ps, err := s.pools(ctx, tx, farmID, l.Parts[0].PoolID)
	if err != nil {
		return nil, nil, err
	}
	return l, ps[l.Parts[0].PoolID], nil
}

// TakeOut writes down what didn't go to a customer: used at home, sold elsewhere, broken. It comes off the oldest
// first. With expired, it clears away everything past its time instead.
func (s *Service) TakeOut(ctx context.Context, farmID, userID, listingID string, qty int64, why string, expired bool) error {
	why = clip(why, 200)
	return s.changed(ctx, farmID, func(tx *sql.Tx) error {
		l, p, err := s.onePool(ctx, tx, farmID, listingID)
		if err != nil {
			return err
		}
		if p.counted() {
			return farm.Invalid("change the count on the farm's own page: the shop follows it")
		}
		move := func(n int64, day string) error {
			_, err := tx.ExecContext(ctx, `INSERT INTO shop_stock_moves(id,farm_id,pool_id,qty_base,date,note,user_id,at_ms) VALUES (?,?,?,?,?,?,?,?)`, farm.NewID(), farmID, p.ID, -n, day, why, userID, s.ms())
			return err
		}
		if expired {
			if len(p.gone) == 0 {
				return farm.Invalid("nothing here has expired")
			}
			for _, g := range p.gone {
				if err := move(g.qty, addDays(g.date, p.ShelfDays)); err != nil { // dated its last good day, so it isn't taken off fresh stock
					return err
				}
				qty += g.qty
			}
		} else {
			if qty < 1 {
				return farm.Invalid("enter how much")
			}
			if qty > p.OnFarm {
				return over(p, 1)
			}
			if err := move(qty, s.Farms.Today(farmID)); err != nil {
				return err
			}
		}
		detail := l.Title + ": " + amount(qty, p.Unit) + " taken out"
		if expired {
			detail = l.Title + ": " + amount(qty, p.Unit) + " expired, cleared away"
		}
		if why != "" {
			detail += " (" + why + ")"
		}
		return s.Farms.Audit(ctx, tx, farmID, userID, "shop.stock", "listing", l.ID, detail)
	})
}

// OverLogged refuses to sell more than the farm's records have. Most is the largest number that would be accepted.
type OverLogged struct {
	Most int64
	msg  string
}

func (e OverLogged) Error() string { return e.msg }
func (e OverLogged) Unwrap() error { return farm.ErrInvalid }

func over(p *Pool, per int64) error {
	most := p.OnFarm / per
	msg := "your records have only " + strings.TrimSuffix(amount(p.OnFarm, p.Unit), " ×")
	if goesOff(p.Kind) || p.Kind == "manual" {
		msg += " still fresh"
	}
	if per > 1 {
		msg += ", enough to sell " + itoa(most)
	}
	return OverLogged{most, msg + ". Log more on the farm first, or sell fewer"}
}
