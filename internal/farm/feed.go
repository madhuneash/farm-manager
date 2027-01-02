package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/geo"
)

// FeedOffer is a feed the weekly check found for sale near the farm: the brand and product, the pack, its price,
// who sells it, what buyers say, and why it suits the animals. Suggestions only: the farmer decides.
type FeedOffer struct {
	ID             string        `json:"id"`
	Key            string        `json:"key"`
	Species        []string      `json:"species"`
	Brand          string        `json:"brand"`
	Product        string        `json:"product"`
	Kind           string        `json:"kind"`
	Pack           string        `json:"pack"`
	PackKg         float64       `json:"pack_kg"`
	PriceMinor     int64         `json:"price_minor"`
	PrevPriceMinor int64         `json:"prev_price_minor"`
	Currency       string        `json:"currency"`
	PriceSeen      bool          `json:"price_seen"`
	PriceOn        string        `json:"price_on"`
	PerKgMinor     int64         `json:"per_kg_minor"` // price for one kg, when the pack weight is known
	Seller         string        `json:"seller"`
	SellerType     string        `json:"seller_type"`
	Place          string        `json:"place"`
	Contact        string        `json:"contact"`
	DistanceKm     float64       `json:"distance_km"`
	Ingredients    string        `json:"ingredients"`
	Nutrition      string        `json:"nutrition"`
	Rating         float64       `json:"rating"`
	Reviews        int           `json:"reviews"`
	ReviewSummary  string        `json:"review_summary"`
	Why            string        `json:"why"`
	Pick           bool          `json:"pick"`
	Sources        []AlertSource `json:"sources"`
	ChosenAt       *string       `json:"chosen_at"`
	FoundAt        string        `json:"found_at"`
	UpdatedAt      string        `json:"updated_at"`
	SeenAt         string        `json:"seen_at"`
	DismissedAt    *string       `json:"dismissed_at"`
}

// FeedFinding is one offer the agent reported, before it is stored. Price is in whole currency units.
type FeedFinding struct {
	Species       []string
	Brand         string
	Product       string
	Kind          string
	Pack          string
	PackKg        float64
	Price         float64
	PriceSeen     bool
	PriceOn       string
	Seller        string
	SellerType    string
	Place         string
	Contact       string
	DistanceKm    float64
	Ingredients   string
	Nutrition     string
	Rating        float64
	Reviews       int
	ReviewSummary string
	Why           string
	Pick          bool
	Sources       []AlertSource
}

// FeedRun is one look for feed prices.
type FeedRun struct {
	ID         string  `json:"id"`
	Status     string  `json:"status"` // running | done | failed
	Summary    string  `json:"summary"`
	Error      string  `json:"error,omitempty"`
	StartedBy  string  `json:"started_by"`
	StartedAt  string  `json:"started_at"`
	FinishedAt *string `json:"finished_at"`
}

var feedKinds = map[string]bool{"complete": true, "concentrate": true, "mineral": true, "supplement": true, "fodder": true, "fish": true, "other": true}
var sellerTypes = map[string]bool{"local_dealer": true, "cooperative": true, "government": true, "online": true, "brand": true}

// km keeps a distance sensible: 0 when unknown, negative or absurd, else to one decimal.
func km(d float64) float64 {
	if math.IsNaN(d) || d <= 0 || d > 5000 {
		return 0
	}
	return math.Round(d*10) / 10
}

// feedAge is how long an offer stays up after the last check that found it: prices move, so not long.
const feedAge = 21

// FeedEvery is how often the scheduled feed check runs.
const FeedEvery = 7 * 24 * time.Hour

// dailyFeedKg is a typical amount of bought feed (concentrate, complete feed or pellets) one animal eats a
// day, used for a monthly cost when the farm hasn't logged its own use. Typical textbook values: please verify.
var dailyFeedKg = map[string]float64{
	"cow": 3, "buffalo": 3.5, "goat": 0.3, "sheep": 0.3, "pig": 2.5, "horse": 2.5, "dog": 0.35,
	"chicken": 0.11, "duck": 0.15, "quail": 0.025, "turkey": 0.25, "rabbit": 0.12,
}

const feedCols = `id, key, species, brand, product, kind, pack, pack_kg, price_minor, prev_price_minor, currency, price_seen, price_on,
	seller, seller_type, place, contact, distance_km, ingredients, nutrition, rating, reviews, review_summary, why, pick, sources, chosen_at, found_at, updated_at, seen_at, dismissed_at`

// FeedOffers returns the offers found in the last three weeks, or chosen by the farmer, cheapest per kg first
// within each animal. Dismissed ones are left out unless asked for.
func (s *Store) FeedOffers(ctx context.Context, farmID string, withDismissed bool) ([]FeedOffer, error) {
	cutoff := s.Now().AddDate(0, 0, -feedAge).UTC().Format(time.RFC3339)
	rows, err := s.DB.QueryContext(ctx, `SELECT `+feedCols+` FROM feed_offers WHERE farm_id=? AND (seen_at>=? OR chosen_at IS NOT NULL) ORDER BY seen_at DESC LIMIT 300`, farmID, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FeedOffer{}
	for rows.Next() {
		var o FeedOffer
		var sp, src string
		var seen, pick int
		if err := rows.Scan(&o.ID, &o.Key, &sp, &o.Brand, &o.Product, &o.Kind, &o.Pack, &o.PackKg, &o.PriceMinor, &o.PrevPriceMinor, &o.Currency,
			&seen, &o.PriceOn, &o.Seller, &o.SellerType, &o.Place, &o.Contact, &o.DistanceKm, &o.Ingredients, &o.Nutrition, &o.Rating, &o.Reviews, &o.ReviewSummary, &o.Why, &pick, &src,
			&o.ChosenAt, &o.FoundAt, &o.UpdatedAt, &o.SeenAt, &o.DismissedAt); err != nil {
			return nil, err
		}
		if o.DismissedAt != nil && !withDismissed {
			continue
		}
		_ = json.Unmarshal([]byte(sp), &o.Species)
		_ = json.Unmarshal([]byte(src), &o.Sources)
		o.Species, o.Sources = nonNil(o.Species), nonNilSources(o.Sources)
		o.PriceSeen, o.Pick = seen == 1, pick == 1
		if o.PackKg > 0 && o.PriceMinor > 0 {
			o.PerKgMinor = int64(math.Round(float64(o.PriceMinor) / o.PackKg))
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if (a.ChosenAt != nil) != (b.ChosenAt != nil) {
			return a.ChosenAt != nil
		}
		if a.Pick != b.Pick {
			return a.Pick
		}
		if (a.PerKgMinor > 0) != (b.PerKgMinor > 0) {
			return a.PerKgMinor > 0
		}
		return a.PerKgMinor < b.PerKgMinor
	})
	return out, nil
}

// ChooseFeed marks an offer as the one the farmer means to buy, or clears that.
func (s *Store) ChooseFeed(ctx context.Context, farmID, userID, key string, chosen bool) error {
	var res sql.Result
	var err error
	if chosen {
		res, err = s.DB.ExecContext(ctx, `UPDATE feed_offers SET chosen_at=?, chosen_by=?, dismissed_at=NULL, updated_at=? WHERE farm_id=? AND key=?`, s.stamp(), userID, s.stamp(), farmID, key)
	} else {
		res, err = s.DB.ExecContext(ctx, `UPDATE feed_offers SET chosen_at=NULL, chosen_by='', updated_at=? WHERE farm_id=? AND key=?`, s.stamp(), farmID, key)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DismissFeed hides an offer until a later check finds it at a different price.
func (s *Store) DismissFeed(ctx context.Context, farmID, key string) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE feed_offers SET dismissed_at=?, chosen_at=NULL, updated_at=? WHERE farm_id=? AND key=?`, s.stamp(), s.stamp(), farmID, key)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// feedKey names an offer: the same product in the same pack from the same seller is the same offer.
func feedKey(f FeedFinding) string {
	norm := func(s string) string {
		var b strings.Builder
		for _, r := range strings.ToLower(s) {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r > 127 {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	pack := norm(f.Pack)
	if f.PackKg > 0 {
		pack = strconvFloat(f.PackKg) + "kg" // 50 stays 50, 2.5 stays 2.5
	}
	return "feed|" + norm(f.Brand) + "|" + norm(f.Product) + "|" + pack + "|" + norm(f.Seller)
}

func strconvFloat(v float64) string {
	b, _ := json.Marshal(math.Round(v*1000) / 1000)
	return string(b)
}

// StartFeedRun records that a look for feed prices has begun. Only one runs at a time.
func (s *Store) StartFeedRun(ctx context.Context, farmID, userID string) (FeedRun, error) {
	var running int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM feed_runs WHERE farm_id=? AND status='running'`, farmID).Scan(&running); err != nil {
		return FeedRun{}, err
	}
	if running > 0 {
		return FeedRun{}, Invalid("a price check is already running; it takes a few minutes")
	}
	r := FeedRun{ID: NewID(), Status: "running", StartedBy: userID, StartedAt: s.stamp()}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO feed_runs(id,farm_id,status,started_by,started_at) VALUES (?,?,?,?,?)`, r.ID, farmID, r.Status, userID, r.StartedAt)
	return r, err
}

// FinishFeedRun stores what the check found: new offers, and new prices for ones seen before (keeping the
// old price to show the change). A failure is kept on the run.
func (s *Store) FinishFeedRun(ctx context.Context, farmID, runID, currency, summary string, found []FeedFinding, failure string) error {
	now := s.stamp()
	if failure != "" {
		_, err := s.DB.ExecContext(ctx, `UPDATE feed_runs SET status='failed', error=?, finished_at=? WHERE id=? AND farm_id=?`, clipRunes(failure, 500), now, runID, farmID)
		return err
	}
	scale := math.Pow10(geo.MinorDigits(currency))
	return s.withTx(ctx, func(tx *sql.Tx) error {
		saved := 0
		for _, f := range found {
			f.Product = clipRunes(strings.TrimSpace(f.Product), 160)
			if f.Product == "" || len(f.Sources) == 0 {
				continue
			}
			if !feedKinds[f.Kind] {
				f.Kind = "other"
			}
			if !sellerTypes[f.SellerType] {
				f.SellerType = ""
			}
			var sp []string
			for _, id := range f.Species {
				if _, ok := catalog.Get(id); ok && len(sp) < 20 {
					sp = append(sp, id)
				}
			}
			if f.PackKg < 0 || f.PackKg > 2000 || math.IsNaN(f.PackKg) {
				f.PackKg = 0
			}
			price := int64(0)
			if f.Price > 0 && f.Price < 1e9 && !math.IsNaN(f.Price) {
				price = int64(math.Round(f.Price * scale))
			}
			if f.Rating < 0 || f.Rating > 5 || math.IsNaN(f.Rating) {
				f.Rating = 0
			}
			if f.Reviews < 0 {
				f.Reviews = 0
			}
			spJSON, _ := json.Marshal(nonNil(sp))
			srcJSON, _ := json.Marshal(nonNilSources(f.Sources))
			key := clipRunes(feedKey(f), 300)
			seen, pick := 0, 0
			if f.PriceSeen {
				seen = 1
			}
			if f.Pick {
				pick = 1
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO feed_offers(id,farm_id,key,species,brand,product,kind,pack,pack_kg,price_minor,currency,price_seen,price_on,
				  seller,seller_type,place,contact,distance_km,ingredients,nutrition,rating,reviews,review_summary,why,pick,sources,found_at,updated_at,seen_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
				ON CONFLICT(farm_id,key) DO UPDATE SET species=excluded.species, kind=excluded.kind, pack=excluded.pack,
				  prev_price_minor=CASE WHEN excluded.price_minor>0 AND excluded.price_minor<>feed_offers.price_minor THEN feed_offers.price_minor ELSE feed_offers.prev_price_minor END,
				  price_minor=CASE WHEN excluded.price_minor>0 THEN excluded.price_minor ELSE feed_offers.price_minor END,
				  currency=excluded.currency, price_seen=excluded.price_seen, price_on=excluded.price_on, seller_type=excluded.seller_type,
				  place=excluded.place, contact=excluded.contact, distance_km=excluded.distance_km, ingredients=excluded.ingredients, nutrition=excluded.nutrition, rating=excluded.rating, reviews=excluded.reviews, review_summary=excluded.review_summary,
				  why=excluded.why, pick=excluded.pick, sources=excluded.sources, updated_at=excluded.updated_at, seen_at=excluded.seen_at,
				  dismissed_at=CASE WHEN excluded.price_minor>0 AND excluded.price_minor<>feed_offers.price_minor THEN NULL ELSE feed_offers.dismissed_at END`,
				NewID(), farmID, key, string(spJSON), clipRunes(strings.TrimSpace(f.Brand), 80), f.Product, f.Kind, clipRunes(strings.TrimSpace(f.Pack), 60),
				f.PackKg, price, currency, seen, cleanDate(f.PriceOn), clipRunes(strings.TrimSpace(f.Seller), 120), f.SellerType,
				clipRunes(strings.TrimSpace(f.Place), 120), clipRunes(strings.TrimSpace(f.Contact), 160), km(f.DistanceKm),
				clipRunes(strings.TrimSpace(f.Ingredients), 800), clipRunes(strings.TrimSpace(f.Nutrition), 400), math.Round(f.Rating*10)/10, f.Reviews,
				clipRunes(strings.TrimSpace(f.ReviewSummary), 600), clipRunes(strings.TrimSpace(f.Why), 600), pick, string(srcJSON), now, now, now)
			if err != nil {
				return err
			}
			saved++
		}
		// This check replaces the last one: offers it didn't find again go, unless the farmer chose them (those stay, no
		// longer the pick). A check that found nothing leaves the list as it was.
		if saved > 0 {
			if _, err := tx.ExecContext(ctx, `DELETE FROM feed_offers WHERE farm_id=? AND seen_at<>? AND chosen_at IS NULL`, farmID, now); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE feed_offers SET pick=0 WHERE farm_id=? AND seen_at<>? AND pick<>0`, farmID, now); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE feed_runs SET status='done', summary=?, error='', finished_at=? WHERE id=? AND farm_id=?`, clipRunes(summary, 1500), now, runID, farmID)
		return err
	})
}

// LastFeedRun is the most recent price check, or nil.
func (s *Store) LastFeedRun(ctx context.Context, farmID string) (*FeedRun, error) {
	var r FeedRun
	err := s.DB.QueryRowContext(ctx, `SELECT id, status, summary, error, started_by, started_at, finished_at FROM feed_runs WHERE farm_id=? ORDER BY started_at DESC LIMIT 1`, farmID).
		Scan(&r.ID, &r.Status, &r.Summary, &r.Error, &r.StartedBy, &r.StartedAt, &r.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// FailStaleFeedRuns marks checks left running by a restart as failed.
func (s *Store) FailStaleFeedRuns(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE feed_runs SET status='failed', error='the server restarted during the check', finished_at=? WHERE status='running'`, s.stamp())
	return err
}

// FarmsDueForFeedCheck lists farms with a country and animals whose last price check began before
// `before` (a week before the latest scheduled time), or that never had one.
func (s *Store) FarmsDueForFeedCheck(ctx context.Context, before time.Time) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT f.id FROM farms f
		WHERE f.country<>'' AND (EXISTS (SELECT 1 FROM animals a WHERE a.farm_id=f.id AND a.status IN (`+activeStatusesSQL+`))
		    OR EXISTS (SELECT 1 FROM batches b WHERE b.farm_id=f.id AND b.status='active' AND b.live_count>0))
		AND NOT EXISTS (SELECT 1 FROM feed_runs r WHERE r.farm_id=f.id AND r.started_at >= ?)`, before.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// FeedNeed is how much bought feed one kind of animal on the farm goes through, for a monthly cost.
type FeedNeed struct {
	SpeciesID string   `json:"species_id"`
	Head      int      `json:"head"`
	KgPerDay  float64  `json:"kg_per_day"` // for the whole group
	Logged    bool     `json:"logged"`     // from the farm's own feed use in the last 30 days, not a typical value
	Groups    []string `json:"groups"`     // e.g. "120 laying hens", "3 cows in milk"
}

// FeedNeeds works out each kind of animal's daily feed: from the feed used in the last 30 days where a stock
// item is marked for that animal, else a typical amount per head times the head count.
func (s *Store) FeedNeeds(ctx context.Context, farmID string) ([]FeedNeed, error) {
	counts, err := s.HeadCounts(ctx, farmID)
	if err != nil {
		return nil, err
	}
	stock, err := s.ListStock(ctx, farmID)
	if err != nil {
		return nil, err
	}
	used := map[string]float64{}
	for _, it := range stock {
		if it.Kind == "feed" && it.SpeciesID != "" && it.UseBasis == "logs" && (it.Unit == "kg" || it.Unit == "kgs") {
			if len(it.kinds()) == 1 { // of a shared feed nobody knows how much each kind ate
				used[it.SpeciesID] += it.AvgDailyUse
			}
		}
	}
	groups, err := s.feedGroups(ctx, farmID)
	if err != nil {
		return nil, err
	}
	typical, err := s.typicalFeedKg(ctx, farmID)
	if err != nil {
		return nil, err
	}
	// Animals about to move on need the next stage's feed: say so, so the price check looks for it too.
	if growth, err := s.FarmGrowth(ctx, farmID); err == nil {
		for _, g := range growth {
			if g.Next != nil && g.DaysToNext >= 0 && g.DaysToNext <= 14 && g.Next.Feed != g.Stage.Feed {
				groups[g.SpeciesID] = append(groups[g.SpeciesID], fmt.Sprintf("%d move to the %s stage in %d days and will need: %s",
					g.Head, strings.ToLower(g.Next.Name), g.DaysToNext, g.Next.Feed))
			}
		}
	}
	out := []FeedNeed{}
	for sp, c := range counts {
		if c.Total <= 0 {
			continue
		}
		n := FeedNeed{SpeciesID: sp, Head: c.Total, Groups: nonNil(groups[sp])}
		if u := used[sp]; u > 0 {
			n.KgPerDay, n.Logged = math.Round(u*100)/100, true
		} else if per := typical[sp]; per > 0 {
			n.KgPerDay = math.Round(per*100) / 100
		}
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SpeciesID < out[j].SpeciesID })
	return out, nil
}

// feedGroups describes what each species' animals are doing, since that decides the right feed: hens laying,
// broilers growing, cows in milk, fish fingerlings.
func (s *Store) feedGroups(ctx context.Context, farmID string) (map[string][]string, error) {
	out := map[string][]string{}
	rows, err := s.DB.QueryContext(ctx, `SELECT species_id, status, COUNT(*) FROM animals WHERE farm_id=? AND status IN (`+activeStatusesSQL+`) GROUP BY species_id, status`, farmID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var sp, st string
		var n int
		if err := rows.Scan(&sp, &st, &n); err != nil {
			rows.Close()
			return nil, err
		}
		if st != "" && st != "active" {
			out[sp] = append(out[sp], strconv.Itoa(n)+" "+strings.ReplaceAll(st, "_", " "))
		}
	}
	rows.Close()
	rows, err = s.DB.QueryContext(ctx, `SELECT species_id, purpose, stage, SUM(live_count), COALESCE(MIN(born_on),'') FROM batches WHERE farm_id=? AND status='active' AND live_count>0 GROUP BY species_id, purpose, stage`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sp, purpose, stage, born string
		var n int
		if err := rows.Scan(&sp, &purpose, &stage, &n, &born); err != nil {
			return nil, err
		}
		if what := groupText(n, purpose, stage, born, s.today(farmID)); what != "" {
			out[sp] = append(out[sp], what)
		}
	}
	return out, rows.Err()
}

// FarmCurrency is the farm's currency code, for prices.
func (s *Store) FarmCurrency(ctx context.Context, farmID string) (string, error) {
	var c string
	err := s.DB.QueryRowContext(ctx, `SELECT currency FROM farms WHERE id=?`, farmID).Scan(&c)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return c, err
}

// purposeText says plainly what a group is kept for, so the agent doesn't take breeders for broilers.
var purposeText = map[string]string{
	"layer": "layers (kept for eggs)", "broiler": "broilers (raised for meat, sold young)",
	"breeder": "breeders (kept to breed from, not broilers or layers)", "dual": "dual-purpose birds (eggs and meat)",
	"meat": "raised for meat", "grow_out": "being grown out for sale", "sale": "kept for sale",
}

// groupText describes a group for the feed check: "19 breeders (kept to breed from, ...), growing, 9 weeks old".
func groupText(n int, purpose, stage, born, today string) string {
	parts := []string{}
	if p := strings.TrimSpace(purpose); p != "" {
		if t, ok := purposeText[strings.TrimSuffix(strings.ToLower(p), "s")]; ok {
			p = t
		}
		parts = append(parts, strings.ReplaceAll(p, "_", " "))
	}
	if st := strings.TrimSpace(strings.ReplaceAll(stage, "_", " ")); st != "" {
		parts = append(parts, st)
	}
	if born != "" {
		if d := daysBetween(born, today); d >= 0 {
			switch {
			case d < 14:
				parts = append(parts, strconv.Itoa(d)+" days old")
			case d < 120:
				parts = append(parts, strconv.Itoa(d/7)+" weeks old")
			default:
				parts = append(parts, strconv.Itoa(d/30)+" months old")
			}
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strconv.Itoa(n) + " " + strings.Join(parts, ", ")
}
