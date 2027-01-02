package farm

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"
)

// WeekNumber is one figure of the week, with the week before.
type WeekNumber struct {
	Key    string  `json:"key"` // eggs | milk | feed | harvest | born | died | sold | income | spent
	Icon   string  `json:"icon"`
	Value  float64 `json:"value"` // money in minor units
	Before float64 `json:"before"`
	Unit   string  `json:"unit"`
	Money  bool    `json:"money"`
	Better string  `json:"better"` // up | down | "" when neither is good or bad
}

// WeekReport is one week, Monday to Sunday, in short.
type WeekReport struct {
	From    string       `json:"from"`
	To      string       `json:"to"`
	Running bool         `json:"running"` // the week isn't over
	Empty   bool         `json:"empty"`
	Numbers []WeekNumber `json:"numbers"`
	Good    []Insight    `json:"good"`
	Bad     []Insight    `json:"bad"`
	Next    []Reminder   `json:"next"` // up to three things to do
}

// monday is the first day of the week a date is in.
func monday(day string) string {
	t, err := time.Parse(dateLayout, day)
	if err != nil {
		return day
	}
	return addDays(day, -(int(t.Weekday())+6)%7)
}

// WeeklyReport sums up the week that begins on or before day; "" is the last whole week. Money is left out for workers.
func (s *Store) WeeklyReport(ctx context.Context, farmID, currency, day string, withMoney bool) (WeekReport, error) {
	today := s.today(farmID)
	if day == "" {
		day = addDays(monday(today), -7)
	}
	if _, err := ParseDate(day); err != nil {
		return WeekReport{}, err
	}
	from := monday(day)
	if from > today {
		return WeekReport{}, Invalid("that week hasn't begun")
	}
	r := WeekReport{From: from, To: addDays(from, 6), Numbers: []WeekNumber{}, Good: []Insight{}, Bad: []Insight{}, Next: []Reminder{}}
	r.Running = r.To >= today
	// A week that isn't over is compared with the same days of the week before.
	end := min(r.To, today)
	n := daysBetween(from, end) + 1
	spans := [2][2]string{{from, end}, {addDays(from, -7), addDays(from, -7+n-1)}}
	nums := map[string]*WeekNumber{}
	order := []string{}
	put := func(key, icon, unit, better string, money bool, i int, v float64) {
		if nums[key] == nil {
			nums[key] = &WeekNumber{Key: key, Icon: icon, Unit: unit, Better: better, Money: money}
			order = append(order, key)
		}
		if i == 0 {
			nums[key].Value += v
		} else {
			nums[key].Before += v
		}
	}
	logged := [2]map[string]int{{}, {}} // on how many days each product was written down
	for i, sp := range spans {
		rows, err := s.DB.QueryContext(ctx, `SELECT type, COALESCE(json_extract(data,'$.product'),''), SUM(COALESCE(json_extract(data,'$.qty'),0)),
				SUM(CASE WHEN subject_type='batch' THEN COALESCE(json_extract(data,'$.count'),0) ELSE 1 END), SUM(COALESCE(json_extract(data,'$.alive'),0)), COUNT(DISTINCT date)
			FROM events WHERE farm_id=? AND voided_at IS NULL AND date>=? AND date<=? AND type IN ('production','death','cull','sale','harvest','birth','hatch') GROUP BY 1,2`, farmID, sp[0], sp[1])
		if err != nil {
			return r, err
		}
		for rows.Next() {
			var typ, product string
			var qty, count, alive float64
			var days int
			if err := rows.Scan(&typ, &product, &qty, &count, &alive, &days); err != nil {
				rows.Close()
				return r, err
			}
			switch typ {
			case "production":
				logged[i][product] = days
				if product == "eggs" {
					put("eggs", "🥚", "eggs", "up", false, i, qty)
				} else if product == "milk" {
					put("milk", "🥛", "litres", "up", false, i, qty)
				}
			case "death", "cull":
				put("died", "🕊️", "", "down", false, i, count)
			case "sale", "harvest":
				put("sold", "💰", "", "", false, i, count)
			case "birth", "hatch":
				put("born", "🐣", "", "up", false, i, alive)
			}
		}
		rows.Close()
		var kg float64
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(m.qty*CASE WHEN LOWER(i.unit) IN ('kg','kgs') THEN 1 ELSE i.kg_per_unit END),0) FROM stock_moves m JOIN stock_items i ON i.id=m.item_id
			WHERE m.farm_id=? AND i.kind='feed' AND m.direction='out' AND m.date>=? AND m.date<=?`, farmID, sp[0], sp[1]).Scan(&kg); err != nil {
			return r, err
		}
		if kg > 0 {
			put("feed", "🌾", "kg", "", false, i, kg)
		}
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(json_extract(data,'$.qty_kg')),0) FROM plot_logs WHERE farm_id=? AND type='harvest' AND voided_at IS NULL AND date>=? AND date<=?`, farmID, sp[0], sp[1]).Scan(&kg); err != nil {
			return r, err
		}
		if kg > 0 {
			put("harvest", "🧺", "kg", "up", false, i, kg)
		}
		if withMoney {
			var in, out float64
			if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN kind='income' THEN amount_minor END),0), COALESCE(SUM(CASE WHEN kind<>'income' THEN amount_minor END),0) FROM money_entries
				WHERE farm_id=? AND currency=? AND voided_at IS NULL AND date>=? AND date<=?`, farmID, currency, sp[0], sp[1]).Scan(&in, &out); err != nil {
				return r, err
			}
			if in > 0 {
				put("income", "💚", "", "up", true, i, in)
			}
			if out > 0 {
				put("spent", "🧾", "", "down", true, i, out)
			}
		}
	}
	want := []string{"eggs", "milk", "harvest", "born", "died", "sold", "feed", "income", "spent"}
	sort.Slice(order, func(i, j int) bool { return at(want, order[i]) < at(want, order[j]) })
	for _, k := range order {
		x := nums[k]
		x.Value, x.Before = round1(x.Value), round1(x.Before)
		if a, b := logged[0][k], logged[1][k]; a != b && a+b > 0 && min(a, b)*5 < max(a, b)*4 {
			x.Before = 0 // a week with fewer days of entries says nothing about more or less
		}
		r.Numbers = append(r.Numbers, *x)
		s.weigh(&r, *x, currency)
	}
	r.Empty = len(r.Numbers) == 0
	if len(r.Good) == 0 && !r.Empty && nums["died"] == nil {
		r.Good = append(r.Good, Insight{"✅", "good", "No animal died", ""})
	}

	// What to do next: what is wrong now, then what is due. Only for the newest report.
	if r.To >= addDays(monday(today), -1) {
		seen := map[string]bool{}
		take := func(x Reminder) {
			if len(r.Next) < 3 && !seen[x.Title] {
				seen[x.Title] = true
				r.Next = append(r.Next, x)
			}
		}
		now, err := s.Reminders(ctx, farmID)
		if err != nil {
			return r, err
		}
		for _, x := range now {
			if x.Level != "info" && x.Group != GroupDisease && x.Group != GroupScheme || x.Kind == "note" {
				take(x)
			}
		}
		soon, err := s.ComingUp(ctx, farmID, 7)
		if err != nil {
			return r, err
		}
		for _, x := range soon {
			take(x)
		}
	}
	return r, nil
}

func at(list []string, v string) int {
	for i, x := range list {
		if x == v {
			return i
		}
	}
	return len(list)
}

// weigh puts a figure that changed much into words.
func (s *Store) weigh(r *WeekReport, x WeekNumber, currency string) {
	good := func(t string, a ...any) { r.Good = append(r.Good, Insight{x.Icon, "good", fmt.Sprintf(t, a...), ""}) }
	bad := func(d, t string, a ...any) { r.Bad = append(r.Bad, Insight{x.Icon, "warn", fmt.Sprintf(t, a...), d}) }
	pct := 0
	if x.Before > 0 {
		pct = int(math.Round((x.Value/x.Before - 1) * 100))
	}
	amount := strconvFloat(x.Value) + " " + x.Unit
	if x.Money {
		amount = FormatMoney(int64(x.Value), currency)
	}
	switch x.Key {
	case "eggs", "milk", "harvest":
		name := map[string]string{"eggs": "Eggs", "milk": "Milk", "harvest": "Harvest"}[x.Key]
		if x.Before > 0 && pct >= 5 {
			good("%s went up %d%%, to %s", name, pct, amount)
		} else if x.Before > 0 && pct <= -10 && x.Key != "harvest" {
			bad("See Early warnings for which animals it is.", "%s went down %d%%, to %s", name, -pct, amount)
		}
	case "born":
		if x.Value > 0 {
			good("%.0f young were born or hatched", x.Value)
		}
	case "died":
		if x.Value > 0 {
			bad("See Deaths for what they have in common.", "%.0f died or were culled", x.Value)
		} else {
			good("No animal died, after %.0f the week before", x.Before)
		}
	case "feed":
		if x.Before > 0 && pct >= 20 {
			bad("Check for waste, or for more animals to feed.", "Feed use went up %d%%, to %s", pct, amount)
		}
	case "income":
		if x.Before > 0 && pct >= 10 {
			good("Income went up %d%%, to %s", pct, amount)
		} else if x.Before > 0 && pct <= -20 {
			bad("", "Income went down %d%%, to %s", -pct, amount)
		}
	case "spent":
		if x.Before > 0 && pct >= 25 {
			bad("Open Money to see on what.", "You spent %d%% more, %s", pct, amount)
		} else if x.Before > 0 && x.Value > 0 && pct <= -10 {
			good("You spent %d%% less, %s", -pct, amount)
		}
	}
}
