package assistant

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/madhuneash/farm-manager/internal/account"
)

// insights answers from the pages that help a farmer do better, and the farm's orders, workers and prices.
func (s *Server) insights(ctx context.Context, f account.Farm, args map[string]any, out map[string]any) error {
	topic, days, day := str(args, "topic"), num(args, "days", 90), str(args, "date")
	if day == "" {
		day = s.at(f.ID).Format("2006-01-02")
	}
	switch topic {
	case "earners", "sell_time", "prices", "orders", "workers":
		if !canSeeMoney(f) {
			return refuse("money is only for the farm's owner and managers")
		}
	}
	var got any
	var err error
	switch topic {
	case "warnings":
		got, _, err = s.Farms.EarlyWarnings(ctx, f.ID)
	case "weekly":
		got, err = s.Farms.WeeklyReport(ctx, f.ID, f.Currency, day, canSeeMoney(f))
	case "deaths":
		got, err = s.Farms.Deaths(ctx, f.ID, "", days)
	case "weather":
		got, err = s.Farms.AnimalWeather(ctx, f.ID, nil, false)
	case "next_crop":
		got, err = s.Farms.Rotations(ctx, f.ID, "")
	case "earners":
		got, err = s.Farms.Earners(ctx, f.ID, f.Currency, days)
	case "sell_time":
		got, err = s.Farms.TimeToSell(ctx, f.ID, f.Currency)
	case "prices":
		got, err = s.Farms.Market(ctx, f.ID, f.Currency)
	case "orders":
		got, err = s.Farms.Orders(ctx, f.ID)
	case "workers":
		got, err = s.Farms.Workers(ctx, f.ID, day[:7])
	}
	if err != nil {
		return err
	}
	raw, err := json.Marshal(got)
	if err != nil {
		return err
	}
	var plain any
	if err := json.Unmarshal(raw, &plain); err != nil {
		return err
	}
	out[topic] = inCurrency(plain, moneyFor(f))
	return nil
}

// moneyFields are the amounts in minor units whose names don't end in _minor.
var moneyFields = map[string]bool{"income": true, "costs": true, "net": true, "net_head_month": true, "cost_per_unit": true, "loose_income": true, "feed_price": true, "price": true,
	"day_value": true, "day_cost": true, "worth": true, "month_earned": true, "month_paid": true, "owed": true, "paid": true, "total_owed": true}

// inCurrency turns every amount from minor units into the farm's currency, so the assistant can't read paise as rupees.
func inCurrency(v any, m money) any {
	switch x := v.(type) {
	case []any:
		for i := range x {
			x[i] = inCurrency(x[i], m)
		}
	case map[string]any:
		cash, _ := x["money"].(bool)
		for k, w := range x {
			n, isNumber := w.(float64)
			name, minor := strings.CutSuffix(k, "_minor")
			switch {
			case isNumber && (minor || moneyFields[k] || cash && (k == "value" || k == "before")):
				delete(x, k)
				x[name] = m.v(int64(n))
			case !isNumber:
				x[k] = inCurrency(w, m)
			}
		}
	}
	return v
}
