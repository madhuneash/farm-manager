package farm

import (
	"context"
	"net/mail"
	"sort"
	"strings"
	"unicode"
)

// Buyer is someone the farm sold animals, birds, fish or produce to, gathered from sale and harvest entries.
type Buyer struct {
	Name       string     `json:"name"`
	Phone      string     `json:"phone,omitempty"`
	Email      string     `json:"email,omitempty"`
	Sales      int        `json:"sales"`
	TotalMinor int64      `json:"total_minor"`
	LastDate   string     `json:"last_date"`
	Bought     []BuyerBuy `json:"bought"`
}

// BuyerBuy is one sale to a buyer.
type BuyerBuy struct {
	Date       string `json:"date"`
	Type       string `json:"type"`
	Subject    string `json:"subject"`
	Count      int    `json:"count,omitempty"`
	PriceMinor int64  `json:"price_minor,omitempty"`
	EventID    string `json:"event_id"`
}

// cleanBuyer tidies the buyer fields of a sale or harvest: trims them, and checks the phone and email look right.
func cleanBuyer(d map[string]any) error {
	get := func(k string) string { s, _ := d[k].(string); return strings.TrimSpace(s) }
	name, phone, email := get("buyer"), get("buyer_phone"), get("buyer_email")
	if len(name) > 120 {
		return Invalid("buyer name is too long")
	}
	if phone != "" {
		digits := 0
		for _, r := range phone {
			switch {
			case unicode.IsDigit(r):
				digits++
			case strings.ContainsRune("+ -().", r):
			default:
				return Invalid("the buyer's phone can only have digits, spaces, + - ( )")
			}
		}
		if digits < 5 || digits > 15 || len(phone) > 24 {
			return Invalid("the buyer's phone should have 5 to 15 digits")
		}
	}
	if email != "" {
		a, err := mail.ParseAddress(email)
		if err != nil || a.Address != email || len(email) > 120 || !strings.Contains(email[strings.LastIndex(email, "@")+1:], ".") {
			return Invalid("the buyer's email doesn't look right")
		}
	}
	if name == "" && (phone != "" || email != "") {
		return Invalid("add the buyer's name with their phone or email")
	}
	for k, v := range map[string]string{"buyer": name, "buyer_phone": phone, "buyer_email": email} {
		if v == "" {
			delete(d, k)
		} else {
			d[k] = v
		}
	}
	return nil
}

// Buyers lists everyone the farm has sold to, newest first, with their contact details and what they bought.
// query, if given, matches the name, phone or email.
func (s *Store) Buyers(ctx context.Context, farmID, query string) ([]Buyer, error) {
	ev, err := s.ListEvents(ctx, farmID, EventFilter{Types: []string{"sale", "harvest", "slaughter"}, Limit: 5000})
	if err != nil {
		return nil, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	byKey := map[string]*Buyer{}
	var order []string
	for _, e := range ev { // newest first
		if e.VoidedAt != nil {
			continue
		}
		name, _ := e.Data["buyer"].(string)
		if strings.TrimSpace(name) == "" {
			continue
		}
		phone, _ := e.Data["buyer_phone"].(string)
		email, _ := e.Data["buyer_email"].(string)
		key := strings.ToLower(strings.Join(strings.Fields(name), " "))
		b := byKey[key]
		if b == nil {
			b = &Buyer{Name: name, LastDate: e.Date}
			byKey[key] = b
			order = append(order, key)
		}
		// The newest entry that has a phone or email gives the contact details.
		if b.Phone == "" {
			b.Phone = phone
		}
		if b.Email == "" {
			b.Email = email
		}
		buy := BuyerBuy{Date: e.Date, Type: e.Type, Subject: e.SubjectTag, EventID: e.ID, PriceMinor: int64(numOf(e.Data["price_minor"]))}
		buy.Count = int(numOf(e.Data["count"]))
		b.Sales++
		b.TotalMinor += buy.PriceMinor
		b.Bought = append(b.Bought, buy)
	}
	// Website customers, from their paid orders. The farm's own records of those sales carry no buyer, so nothing counts twice.
	rows, err := s.DB.QueryContext(ctx, `SELECT o.id,o.name,o.phone,o.email,date(o.created_ms/1000,'unixepoch','localtime'),o.paid_minor-o.refunded_minor,
			COALESCE((SELECT group_concat(i.qty||' × '||i.title,', ') FROM shop_order_items i WHERE i.order_id=o.id),'')
		FROM shop_orders o WHERE o.farm_id=? AND o.status NOT IN ('awaiting_payment','cancelled','refunded') ORDER BY o.created_ms DESC`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var buy BuyerBuy
		var name, phone, email string
		if err := rows.Scan(&buy.EventID, &name, &phone, &email, &buy.Date, &buy.PriceMinor, &buy.Subject); err != nil {
			return nil, err
		}
		buy.Type = "website"
		key := strings.ToLower(strings.Join(strings.Fields(name), " "))
		b := byKey[key]
		if b == nil {
			b = &Buyer{Name: name}
			byKey[key] = b
			order = append(order, key)
		}
		if b.Phone == "" {
			b.Phone = phone
		}
		if b.Email == "" {
			b.Email = email
		}
		b.LastDate = max(b.LastDate, buy.Date)
		b.Sales++
		b.TotalMinor += buy.PriceMinor
		b.Bought = append(b.Bought, buy)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, b := range byKey {
		sort.SliceStable(b.Bought, func(i, j int) bool { return b.Bought[i].Date > b.Bought[j].Date })
	}
	out := []Buyer{}
	for _, k := range order {
		b := byKey[k]
		if query != "" && !strings.Contains(strings.ToLower(b.Name+" "+b.Phone+" "+b.Email), query) {
			continue
		}
		out = append(out, *b)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].LastDate > out[j].LastDate })
	return out, nil
}

func numOf(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return 0
}
