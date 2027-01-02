package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

// What a product's food contains: common farm foods come with the app, others are looked up once in the US Department of
// Agriculture's FoodData Central. Only the food's name is sent.

// FoodFinder looks foods up.
type FoodFinder interface {
	Find(ctx context.Context, name string) ([]catalog.Food, error)
}

// FoodData is FoodData Central.
type FoodData struct {
	Key  string // "" = the shared demonstration key: about 10 look-ups an hour
	Base string // for tests
	HTTP *http.Client
}

// Find returns the best few matches, best first.
func (f FoodData) Find(ctx context.Context, name string) ([]catalog.Food, error) {
	base, key, client := f.Base, f.Key, f.HTTP
	if base == "" {
		base = "https://api.nal.usda.gov/fdc/v1"
	}
	if key == "" {
		key = "DEMO_KEY"
	}
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}
	q := url.Values{"query": {name}, "dataType": {"Foundation,SR Legacy"}, "pageSize": {"12"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/foods/search?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Api-Key", key) // in a header, so that it is in no log
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("food data: %s", res.Status)
	}
	var in struct {
		Foods []struct {
			ID        int    `json:"fdcId"`
			Name      string `json:"description"`
			Nutrients []struct {
				ID    int      `json:"nutrientId"`
				Value *float64 `json:"value"`
			} `json:"foodNutrients"`
		} `json:"foods"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&in); err != nil {
		return nil, err
	}
	var out []catalog.Food
	for _, x := range in.Foods {
		v := catalog.Food{ID: x.ID, Name: clip(x.Name, 120), N: map[string]float64{}}
		for _, n := range x.Nutrients {
			for _, k := range catalog.Nutrients {
				if k.FDC == n.ID && n.Value != nil && *n.Value >= 0 {
					v.N[k.ID] = *n.Value
				}
			}
		}
		if len(v.N) >= 5 {
			out = append(out, v)
		}
	}
	return out, nil
}

// edible says whether people eat it, so that what it contains means something.
func edible(l *Listing) bool {
	if l.Purpose == "breeding" {
		return false
	}
	switch l.Category {
	case "produce", "dairy", "eggs", "honey", "meat", "fish":
		return true
	case "field": // grain, not cane or timber
		code := usualHSN(l.Category, l.Title, "")
		return strings.HasPrefix(code, "10") || strings.HasPrefix(code, "12") && code != "1212"
	case "poultry", "livestock":
		return l.Purpose == "meat"
	}
	return false
}

// foodKind keeps eggs from being shown as chicken, and a drumstick from being shown as a pod.
func foodKind(category string) string {
	switch category {
	case "eggs", "dairy":
		return category
	case "meat", "fish", "poultry", "livestock":
		return "meat"
	}
	return "plant"
}

// foodName is what to look up: the product's name without what tells nothing about the food.
func foodName(title string) string {
	var out []string
	for _, w := range strings.Fields(catalog.Plain(title)) {
		if strings.ContainsAny(w, "0123456789") {
			continue
		}
		switch w {
		case "fresh", "organic", "farm", "our", "country", "naattu", "nattu", "local", "native", "home", "grown", "ripe", "big", "small", "kg", "g", "of", "the", "a", "each", "bunch", "pack", "box", "dozen", "natural", "pure", "raw", "best", "a2":
			continue
		}
		out = append(out, w)
	}
	return clip(strings.Join(out, " "), 60)
}

const (
	foodAgain = 60 * 24 * time.Hour // look again for what wasn't found
	foodRest  = 20 * time.Minute    // after the service refused
)

// Nutrition is what a listing's food typically has in 100 g, or nil. look also searches online when it isn't known yet.
func (s *Service) Nutrition(ctx context.Context, l *Listing, look bool) *catalog.Food {
	if !edible(l) || l.NoNutrition {
		return nil
	}
	if f, ok := catalog.KnownFood(l.Title, foodKind(l.Category)); ok {
		return &f
	}
	name := foodName(l.Title)
	if name == "" {
		return nil
	}
	name = foodKind(l.Category) + ":" + name
	var raw string
	var at int64
	err := s.DB.QueryRowContext(ctx, `SELECT food,checked_ms FROM shop_foods WHERE name=?`, name).Scan(&raw, &at)
	if err == nil && raw != "" {
		var f catalog.Food
		if json.Unmarshal([]byte(raw), &f) == nil {
			return &f
		}
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) || err == nil && s.ms()-at < foodAgain.Milliseconds() {
		return nil
	}
	if !look || s.Foods == nil || s.ms() < s.foodWait.Load() {
		return nil
	}
	f, err := s.findFood(ctx, l)
	if err != nil {
		s.foodWait.Store(s.ms() + foodRest.Milliseconds())
		s.Log.Warn("food look-up", "err", err)
		return nil
	}
	raw = ""
	if f != nil {
		b, _ := json.Marshal(f)
		raw = string(b)
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO shop_foods(name,food,checked_ms) VALUES (?,?,?) ON CONFLICT(name) DO UPDATE SET food=excluded.food,checked_ms=excluded.checked_ms`, name, raw, s.ms()); err != nil {
		s.Log.Error("food look-up", "err", err)
	}
	return f
}

// findFood searches online and picks the match. The first hit is often another food ("whole milk" finds mozzarella), so the model
// picks from the list; without a model only a plain, unprocessed food of the very same name is taken.
func (s *Service) findFood(ctx context.Context, l *Listing) (*catalog.Food, error) {
	name := foodName(l.Title)
	ask, done := name, catalog.Processed(l.Title)
	if !done && l.Category == "produce" {
		ask += " raw"
	}
	found, err := s.Foods.Find(ctx, ask)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	if s.Chat != nil {
		var lines []string
		for _, f := range found {
			lines = append(lines, f.Name)
		}
		n, err := s.Chat.Choose(ctx, fmt.Sprintf("A farm shop in %s sells %q (kind: %s). The name may be Tamil or Hindi in English letters. Which line of this food table is that same food in the state it is sold, fresh and raw unless the name says otherwise? A related food, a dish made with it or another part of the plant does not fit. Breed, variety, farming method, brand and pack size don't make it another food: country, organic or A2 cow's milk is plain whole milk.", s.country(ctx, l), l.Title, l.Category), lines)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, nil
		}
		return &found[n-1], nil
	}
	for _, f := range found {
		head := catalog.Plain(strings.Split(f.Name, ",")[0])
		if !done && (head == name || head == name+"s" || head == name+"es") && (catalog.HasWord(catalog.Plain(f.Name), "raw") || !strings.Contains(f.Name, ",")) {
			return &f, nil
		}
	}
	return nil, nil
}

func (s *Service) country(ctx context.Context, l *Listing) string {
	var c string
	_ = s.DB.QueryRowContext(ctx, `SELECT f.country FROM farms f JOIN shop_listings l ON l.farm_id=f.id WHERE l.id=?`, l.ID).Scan(&c)
	return c
}

// learnFoods looks up one new product now and then, so that customers don't wait for it.
func (s *Service) learnFoods(ctx context.Context) {
	if s.Foods == nil {
		return
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(90 * time.Second):
		}
		sh, err := s.Current(ctx)
		if err != nil {
			continue
		}
		list, err := s.Listings(ctx, sh, true)
		if err != nil {
			continue
		}
		for _, l := range list {
			if s.Nutrition(ctx, l, false) == nil && s.unseenFood(ctx, l) {
				s.Nutrition(ctx, l, true)
				break
			}
		}
	}
}

func (s *Service) unseenFood(ctx context.Context, l *Listing) bool {
	if !edible(l) || l.NoNutrition || foodName(l.Title) == "" {
		return false
	}
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_foods WHERE name=? AND checked_ms>?`, foodKind(l.Category)+":"+foodName(l.Title), s.ms()-foodAgain.Milliseconds()).Scan(&n)
	return err == nil && n == 0
}

// SetNutrition hides or shows what a product contains, for when the figures don't fit it.
func (s *Service) SetNutrition(ctx context.Context, sh Shop, userID, id string, hide bool) error {
	return s.tx(ctx, sh.FarmID, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE shop_listings SET no_nutrition=? WHERE id=? AND farm_id=?`, hide, id, sh.FarmID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return farm.ErrNotFound
		}
		what := "nutrition shown"
		if hide {
			what = "nutrition hidden"
		}
		return s.Farms.Audit(ctx, tx, sh.FarmID, userID, "shop.nutrition", "listing", id, what)
	})
}

// FoodFacts are the figures as customers see them, for 100 g.
type FoodFacts struct {
	Food  string `json:"food"` // the food in the table, so that a wrong match can be seen
	Facts []Fact `json:"facts"`
}

func foodFacts(f *catalog.Food) *FoodFacts {
	if f == nil {
		return nil
	}
	out := &FoodFacts{Food: f.Name, Facts: []Fact{}}
	for _, n := range catalog.Nutrients {
		if v, ok := f.N[n.ID]; ok && (v > 0 || n.Daily == 0) {
			out.Facts = append(out.Facts, Fact{Label: n.Name, Value: figure(v) + " " + n.Unit})
		}
	}
	return out
}

// figure is a number with no more digits than such figures deserve.
func figure(v float64) string {
	d := 0
	switch {
	case v == 0:
	case v < 1:
		d = 2
	case v < 10:
		d = 1
	}
	s := strconv.FormatFloat(v, 'f', d, 64)
	if d > 0 {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// NutritionRow is one food on sale and the food its figures come from, for the farmer to check.
type NutritionRow struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Food   string `json:"food"` // "" = none found yet
	Hidden bool   `json:"hidden"`
}

// NutritionList is every food customers can see, with what it was matched to.
func (s *Service) NutritionList(ctx context.Context, sh Shop) ([]NutritionRow, error) {
	list, err := s.Listings(ctx, sh, false)
	if err != nil {
		return nil, err
	}
	out := []NutritionRow{}
	for _, l := range list {
		if !edible(l) {
			continue
		}
		row := NutritionRow{ID: l.ID, Title: l.Title, Hidden: l.NoNutrition}
		l.NoNutrition = false
		if f := s.Nutrition(ctx, l, false); f != nil {
			row.Food = f.Name
		}
		out = append(out, row)
	}
	return out, nil
}
