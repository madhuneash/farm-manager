package farm

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/madhuneash/farm-manager/internal/geo"
)

// RunOutDays is how many days before a feed runs out the farm is told to buy more.
const RunOutDays = 3

// FeedRunOut is a feed the farm will run out of within RunOutDays at its logged rate of use, with the best
// suggestion from the price checks for the same animals.
type FeedRunOut struct {
	ItemID      string     `json:"item_id"`
	Name        string     `json:"name"`
	SpeciesID   string     `json:"species_id"`
	Unit        string     `json:"unit"`
	OnHand      float64    `json:"on_hand"`   // probably left today
	Estimated   bool       `json:"estimated"` // worked out partly from typical use, not only from what was logged
	AvgDailyUse float64    `json:"avg_daily_use"`
	KgPerUnit   float64    `json:"kg_per_unit,omitempty"`
	DaysLeft    float64    `json:"days_left"`
	RunsOutOn   string     `json:"runs_out_on"`
	Suggestion  *FeedOffer `json:"suggestion,omitempty"`
}

// Headline is the alert's first line, e.g. "Layer mash runs out in about 2 days (by 22 Dec): buy more".
func (r FeedRunOut) Headline() string {
	maybe := ""
	if r.Estimated {
		maybe = "probably " // use not logged for a while: worked out from what the animals typically eat
	}
	if r.OnHand <= 0 {
		return r.Name + " has " + maybe + "run out: buy more"
	}
	d := int(math.Floor(r.DaysLeft))
	when := "in about " + strconv.Itoa(d) + " days"
	switch {
	case d <= 0:
		when = "today"
	case d == 1:
		when = "tomorrow"
	}
	return fmt.Sprintf("%s %sruns out %s (by %s): buy more", r.Name, maybe, when, shortDate(r.RunsOutOn))
}

// SuggestionLine describes the suggested feed: product, price per kg, seller, place and rating.
func (r FeedRunOut) SuggestionLine() string {
	o := r.Suggestion
	if o == nil {
		return ""
	}
	name := strings.TrimSpace(o.Brand + " " + o.Product)
	if o.Brand != "" && strings.HasPrefix(strings.ToLower(o.Product), strings.ToLower(o.Brand)) {
		name = o.Product
	}
	parts := []string{"Suggested: " + name}
	if o.PerKgMinor > 0 {
		parts[0] += ", " + FormatMoney(o.PerKgMinor, o.Currency) + "/kg"
	} else if o.PriceMinor > 0 {
		parts[0] += ", " + FormatMoney(o.PriceMinor, o.Currency) + " for " + o.Pack
	}
	if !o.PriceSeen && o.PriceMinor > 0 {
		parts[0] += " (price not confirmed)"
	}
	where := strings.Trim(strings.Join(nonEmpty(o.Seller, o.Place), ", "), " ")
	if where != "" {
		parts = append(parts, "at "+where)
	}
	if o.Rating > 0 {
		parts = append(parts, fmt.Sprintf("⭐ %.1f", o.Rating))
	}
	return strings.Join(parts, " · ")
}

func nonEmpty(v ...string) []string {
	out := []string{}
	for _, s := range v {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// FeedRunningOut lists the farm's feeds that run out within RunOutDays, soonest first, each with the best
// suggestion for its animals: the one the farmer chose, else the agent's pick, else the cheapest per kg.
func (s *Store) FeedRunningOut(ctx context.Context, farmID string) ([]FeedRunOut, error) {
	stock, err := s.ListStock(ctx, farmID)
	if err != nil {
		return nil, err
	}
	var offers []FeedOffer
	out := []FeedRunOut{}
	today := s.today(farmID)
	for _, it := range stock {
		if it.Kind != "feed" || it.AvgDailyUse <= 0 {
			continue // no logged use and no typical amount for its animals: no rate to go by
		}
		left := it.Left()
		days := left / it.AvgDailyUse
		if left > 0 && days > RunOutDays {
			continue
		}
		if days < 0 {
			days = 0
		}
		r := FeedRunOut{ItemID: it.ID, Name: it.Name, SpeciesID: it.SpeciesID, Unit: it.Unit, KgPerUnit: it.KgPerUnit, OnHand: left,
			Estimated: it.UseBasis == "estimate" || it.EstimatedOnHand != nil, AvgDailyUse: it.AvgDailyUse, DaysLeft: round1(days), RunsOutOn: addDays(today, int(math.Floor(days)))}
		if it.SpeciesID != "" {
			if offers == nil {
				if offers, err = s.FeedOffers(ctx, farmID, false); err != nil {
					return nil, err
				}
			}
			r.Suggestion = bestOffer(offers, it.SpeciesID)
		}
		out = append(out, r)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].DaysLeft < out[j-1].DaysLeft; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

func bestOffer(offers []FeedOffer, species string) *FeedOffer {
	var chosen, pick, cheapest *FeedOffer
	for i := range offers {
		o := &offers[i]
		match := false
		for _, sp := range o.Species {
			match = match || sp == species
		}
		if !match {
			continue
		}
		if o.ChosenAt != nil && chosen == nil {
			chosen = o
		}
		if o.Pick && pick == nil {
			pick = o
		}
		if o.PerKgMinor > 0 && (cheapest == nil || o.PerKgMinor < cheapest.PerKgMinor) {
			cheapest = o
		}
	}
	for _, o := range []*FeedOffer{chosen, pick, cheapest} {
		if o != nil {
			return o
		}
	}
	return nil
}

// FarmsWithFeedStock lists farms that keep a feed in stock.
func (s *Store) FarmsWithFeedStock(ctx context.Context) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT farm_id FROM stock_items WHERE kind='feed'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

var moneySymbols = map[string]string{"INR": "₹", "GBP": "£", "USD": "$", "EUR": "€", "AUD": "A$", "CAD": "C$", "NGN": "₦", "KES": "KSh ", "BDT": "৳", "PKR": "Rs ", "LKR": "Rs ", "NPR": "Rs ", "PHP": "₱", "JPY": "¥"}

// FormatMoney writes an amount in minor units the way people read it: ₹1,750 or £3.50.
func FormatMoney(minor int64, currency string) string {
	digits := geo.MinorDigits(currency)
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	unit := int64(math.Pow10(digits))
	whole, frac := minor/unit, minor%unit
	s := strconv.FormatInt(whole, 10)
	if currency == "INR" && len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		for len(head) > 2 {
			tail = head[len(head)-2:] + "," + tail
			head = head[:len(head)-2]
		}
		s = head + "," + tail
	} else {
		for i := len(s) - 3; i > 0; i -= 3 {
			s = s[:i] + "," + s[i:]
		}
	}
	if frac > 0 {
		s += fmt.Sprintf(".%0*d", digits, frac)
	}
	sym, ok := moneySymbols[currency]
	if !ok {
		sym = currency + " "
	}
	return sign + sym + s
}

// FarmsToCheckForRunOut lists farms with a feed running out and no price check started since `since`
// (none still running either), so the check that finds where to buy it starts at once.
func (s *Store) FarmsToCheckForRunOut(ctx context.Context, since string) ([]string, error) {
	ids, err := s.FarmsWithFeedStock(ctx)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, id := range ids {
		low, err := s.FeedRunningOut(ctx, id)
		if err != nil {
			return nil, err
		}
		if len(low) == 0 {
			continue
		}
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM feed_runs WHERE farm_id=? AND (status='running' OR started_at>=?)`, id, since).Scan(&n); err != nil {
			return nil, err
		}
		if n == 0 {
			out = append(out, id)
		}
	}
	return out, nil
}
