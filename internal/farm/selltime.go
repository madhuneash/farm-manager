package farm

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// SellTime says whether one more day of feed still pays for itself: in weight for animals raised to sell, in eggs or
// milk for the others.
type SellTime struct {
	SubjectType string   `json:"subject_type"`
	SubjectID   string   `json:"subject_id"`
	Label       string   `json:"label"`
	SpeciesID   string   `json:"species_id"`
	Head        int      `json:"head"`
	For         string   `json:"for"` // weight | eggs | milk
	Item        string   `json:"item"`
	Unit        string   `json:"unit"` // kg | egg | litre
	WeightKg    float64  `json:"weight_kg,omitempty"`
	WeighedOn   string   `json:"weighed_on,omitempty"`
	GainPerDay  float64  `json:"gain_per_day,omitempty"` // kg, eggs or litres for one animal
	Needed      float64  `json:"needed_per_day,omitempty"`
	FeedKg      float64  `json:"feed_kg,omitempty"` // for one animal and day
	FeedLogged  bool     `json:"feed_logged,omitempty"`
	FeedPrice   int64    `json:"feed_price,omitempty"` // a kg
	Price       int64    `json:"price,omitempty"`      // a kg, egg or litre
	PriceFrom   string   `json:"price_from,omitempty"` // own | sale | web
	PriceOn     string   `json:"price_on,omitempty"`
	DayValue    int64    `json:"day_value,omitempty"` // for all of them
	DayCost     int64    `json:"day_cost,omitempty"`
	Worth       int64    `json:"worth,omitempty"`
	UsualOn     string   `json:"usual_on,omitempty"` // when animals of its kind are usually sold
	Verdict     string   `json:"verdict"`            // sell | soon | keep | need
	SellBy      string   `json:"sell_by,omitempty"`
	Title       string   `json:"title"`
	Detail      string   `json:"detail"`
	Needs       []string `json:"needs"` // price | feed_price | weight | feed
}

type weighing struct {
	day string
	kg  float64
}

// weighings lists a subject's weights for one animal, oldest first, one for each day.
func (s *Store) weighings(ctx context.Context, farmID string) (map[string][]weighing, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT subject_type||'|'||subject_id, date, COALESCE(json_extract(data,'$.weight_kg'),0), COALESCE(json_extract(data,'$.avg_weight_g'),0), type FROM events
		WHERE farm_id=? AND type IN ('weigh','sample') AND voided_at IS NULL ORDER BY date, created_at`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]weighing{}
	for rows.Next() {
		var k, day, typ string
		var kg, g float64
		if err := rows.Scan(&k, &day, &kg, &g, &typ); err != nil {
			return nil, err
		}
		if g > 0 {
			kg = g / 1000
		}
		if kg <= 0 {
			continue
		}
		if n := len(out[k]); n > 0 && out[k][n-1].day == day {
			out[k][n-1].kg = kg
			continue
		}
		out[k] = append(out[k], weighing{day, kg})
	}
	return out, rows.Err()
}

// Weight is the last weight on record of one animal, or the average of one in a flock.
type Weight struct {
	Kg   float64
	Date string
}

// LastWeights are the last weights on record, by "animal|id" and "batch|id".
func (s *Store) LastWeights(ctx context.Context, farmID string) (map[string]Weight, error) {
	all, err := s.weighings(ctx, farmID)
	out := map[string]Weight{}
	for k, w := range all {
		out[k] = Weight{w[len(w)-1].kg, w[len(w)-1].day}
	}
	return out, err
}

// gainNow is the daily gain between the last two weighings, and how much it changes each day from the ones before.
func gainNow(w []weighing) (gain, slope float64, ok bool) {
	type step struct{ at, gain float64 }
	var steps []step
	for i := 1; i < len(w); i++ {
		if d := daysBetween(w[i-1].day, w[i].day); d >= 3 {
			steps = append(steps, step{float64(daysBetween(w[0].day, w[i-1].day)) + float64(d)/2, (w[i].kg - w[i-1].kg) / float64(d)})
		}
	}
	if len(steps) == 0 {
		return 0, 0, false
	}
	last := steps[len(steps)-1]
	if len(steps) > 1 {
		prev := steps[len(steps)-2]
		if last.at > prev.at {
			slope = (last.gain - prev.gain) / (last.at - prev.at)
		}
	}
	return last.gain, slope, true
}

// feedPrices is what a kg of feed costs now for each species, from the last purchase; "" holds feed for any animal.
func (s *Store) feedPrices(ctx context.Context, farmID, currency string) (map[string]int64, error) {
	tracks, err := s.FeedTracks(ctx, farmID, true)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, t := range tracks {
		per := kgPer(t.StockItem)
		if per <= 0 || t.PricePerUnit <= 0 || t.Currency != currency {
			continue
		}
		p := int64(math.Round(float64(t.PricePerUnit) / per))
		if old := out[t.SpeciesID]; old == 0 || t.OnHand > 0 {
			out[t.SpeciesID] = p
		}
	}
	return out, nil
}

// TimeToSell judges every animal and flock raised to sell, laying or in milk.
func (s *Store) TimeToSell(ctx context.Context, farmID, currency string) ([]SellTime, error) {
	today := s.today(farmID)
	weights, err := s.weighings(ctx, farmID)
	if err != nil {
		return nil, err
	}
	feed, err := s.feedPrices(ctx, farmID, currency)
	if err != nil {
		return nil, err
	}
	prices, err := s.SellingPrices(ctx, farmID, currency)
	if err != nil {
		return nil, err
	}
	growth, err := s.FarmGrowth(ctx, farmID)
	if err != nil {
		return nil, err
	}
	stage := map[string]Growth{}
	for _, g := range growth {
		stage[g.SubjectType+"|"+g.SubjectID] = g
	}
	series, _, err := s.dropSeries(ctx, farmID, addDays(today, -14))
	if err != nil {
		return nil, err
	}
	out := []SellTime{}
	judge := func(t SellTime, born string, broiler bool) {
		id := t.SubjectType + "|" + t.SubjectID
		t.Needs = []string{}
		days := series[dropSubject{t.SubjectType, t.SubjectID}]
		perDay := func(m map[string]float64) float64 {
			sum, n := 0.0, 0
			for d, v := range m {
				if d < today {
					sum, n = sum+v, n+1
				}
			}
			if n < 3 {
				return 0
			}
			return sum / float64(n) / float64(t.Head)
		}
		if t.FeedKg = perDay(days["feed"]); t.FeedKg > 0 {
			t.FeedLogged = true
		} else if g, ok := stage[id]; ok && g.Stage.KgPerDay > 0 {
			t.FeedKg = g.Stage.KgPerDay
		} else {
			t.FeedKg = dailyFeedKg[t.SpeciesID]
		}
		t.FeedKg = math.Round(t.FeedKg*1000) / 1000
		if t.FeedPrice = feed[t.SpeciesID]; t.FeedPrice == 0 {
			t.FeedPrice = feed[""]
		}
		if p, ok := prices[t.Item]; ok {
			t.Price, t.PriceFrom, t.PriceOn = p.PriceMinor, p.Source, p.PriceOn
		}
		slope := 0.0
		switch t.For {
		case "weight":
			w := weights[id]
			if n := len(w); n > 0 {
				t.WeightKg, t.WeighedOn = w[n-1].kg, w[n-1].day
				t.Worth = int64(math.Round(t.WeightKg * float64(t.Price) * float64(t.Head)))
			}
			var ok bool
			if t.GainPerDay, slope, ok = gainNow(w); !ok {
				t.Needs = append(t.Needs, "weight")
			}
			for _, k := range catalog.Breeding().Kinds {
				if !broiler && k.Species == t.SpeciesID && k.SaleDays > 0 && born != "" {
					t.UsualOn = addDays(born, k.SaleDays)
					break
				}
			}
		case "eggs":
			t.GainPerDay = perDay(days["eggs"])
		case "milk":
			t.GainPerDay = perDay(days["milk"])
		}
		if t.Price == 0 {
			t.Needs = append(t.Needs, "price")
		}
		if t.FeedPrice == 0 {
			t.Needs = append(t.Needs, "feed_price")
		}
		if t.FeedKg == 0 {
			t.Needs = append(t.Needs, "feed")
		}
		t.tell(today, slope)
		t.GainPerDay = math.Round(t.GainPerDay*10000) / 10000
		out = append(out, t)
	}
	animals, err := s.ListAnimals(ctx, farmID, AnimalFilter{})
	if err != nil {
		return nil, err
	}
	males := map[string]int{} // grown males of each kind: the only one is kept to breed
	for _, a := range animals {
		if a.Sex == "male" && a.AgeGroup == "adult" && isActiveStatus(a.Status) {
			males[a.SpeciesID]++
		}
	}
	for _, a := range animals {
		sp, err := s.SpeciesFor(ctx, s.DB, farmID, a.SpeciesID)
		if err != nil || !isActiveStatus(a.Status) || a.SpeciesID == "dog" || a.SpeciesID == "horse" {
			continue
		}
		t := SellTime{SubjectType: "animal", SubjectID: a.ID, Label: called(a.Nickname, a.Tag), SpeciesID: sp.ID, Head: 1, For: "weight", Item: "live:" + a.SpeciesID, Unit: "kg"}
		born := ""
		if a.DOB != nil {
			born = *a.DOB
		}
		if len(series[dropSubject{"animal", a.ID}]["milk"]) >= 3 {
			t.For, t.Item, t.Unit = "milk", "milk:"+a.SpeciesID, "litre"
		} else if a.SpeciesID == "cow" || a.SpeciesID == "buffalo" || a.Status == "pregnant" || a.Status == "served" || a.Status == "lactating" || a.Status == "dry" || a.Sex == "male" && a.AgeGroup == "adult" && males[a.SpeciesID] == 1 {
			continue // kept to breed
		} else if len(weights["animal|"+a.ID]) == 0 {
			continue
		}
		judge(t, born, false)
	}
	batches, err := s.ListBatches(ctx, farmID, "", "active", "")
	if err != nil {
		return nil, err
	}
	for _, b := range batches {
		if b.LiveCount <= 0 || b.Stage == "incubating" {
			continue
		}
		t := SellTime{SubjectType: "batch", SubjectID: b.ID, Label: called(b.Name, b.Tag), SpeciesID: b.SpeciesID, Head: b.LiveCount, For: "weight", Item: "live:" + b.SpeciesID, Unit: "kg"}
		if len(series[dropSubject{"batch", b.ID}]["eggs"]) >= 3 {
			t.For, t.Item, t.Unit = "eggs", "eggs:"+b.SpeciesID, "egg"
		} else if b.Purpose == "breeder" || b.Purpose == "layer" {
			continue // kept for eggs or young, and none logged to judge by
		}
		born := b.StartDate
		if b.BornOn != nil && *b.BornOn != "" {
			born = *b.BornOn
		}
		judge(t, born, b.Purpose == "broiler")
	}
	rank := map[string]int{"sell": 0, "soon": 1, "keep": 2, "need": 3}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Verdict] < rank[out[j].Verdict] })
	return out, nil
}

// tell gives the verdict. slope is how the daily gain changes, each day.
func (t *SellTime) tell(today string, slope float64) {
	if len(t.Needs) > 0 {
		t.Verdict, t.Title = "need", "A little more is needed to judge "+t.Label
		if t.UsualOn != "" {
			if left := daysBetween(today, t.UsualOn); left > 0 {
				t.Detail = fmt.Sprintf("Animals like these are usually sold from about %s.", shortDate(t.UsualOn))
			} else {
				t.Detail = "They have passed the age at which such animals are usually sold."
			}
		}
		return
	}
	cost := t.FeedKg * float64(t.FeedPrice)
	value := t.GainPerDay * float64(t.Price)
	t.Needed = math.Round(cost/float64(t.Price)*10000) / 10000
	t.DayCost, t.DayValue = int64(math.Round(cost*float64(t.Head))), int64(math.Round(math.Max(0, value)*float64(t.Head)))
	if t.For != "weight" {
		gives := map[string]string{"eggs": "eggs", "milk": "milk"}[t.For]
		switch {
		case value < cost:
			t.Verdict, t.Title = "sell", fmt.Sprintf("The %s from %s no longer pay for the feed", gives, t.Label)
			if t.For == "milk" {
				t.Title = "The milk from " + t.Label + " no longer pays for the feed"
			}
			t.Detail = "Unless this is a short dip, moulting or the end of a milk cycle, think of selling."
		case value < cost*1.25:
			t.Verdict, t.Title = "soon", fmt.Sprintf("%s only just pays for its feed", t.Label)
			t.Detail = "Look again in two weeks."
		default:
			t.Verdict, t.Title = "keep", fmt.Sprintf("%s pays well for its feed", t.Label)
			t.Detail = "Keep going."
		}
		return
	}
	switch {
	case t.GainPerDay <= 0:
		t.Verdict, t.Title = "sell", t.Label+" stopped gaining weight"
		t.Detail = "Check their health first. If they are well, every more day of feed is a loss: sell now."
	case value < cost:
		t.Verdict, t.Title = "sell", "Sell "+t.Label+" now"
		t.Detail = "A day's feed now costs more than the weight it adds."
	default:
		t.Verdict, t.Title = "keep", "Keep feeding "+t.Label
		t.Detail = "The weight they add is worth more than their feed. Weigh a few again in two weeks."
		if slope < 0 {
			if days := (value - cost) / (-slope * float64(t.Price)); days < 120 {
				t.SellBy = addDays(today, int(math.Max(1, days)))
				t.Detail = fmt.Sprintf("Their growth is slowing. At this pace feed costs more than it adds from about %s.", shortDate(t.SellBy))
				if days <= 14 {
					t.Verdict, t.Title = "soon", "Plan to sell "+t.Label+" soon"
				}
			}
		}
	}
}
