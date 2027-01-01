package markets

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Amazon's addresses for sellers in India.
const (
	AmazonBase  = "https://sellingpartnerapi-eu.amazon.com"
	AmazonLogin = "https://api.amazon.com/auth/o2/token"
	AmazonIndia = "A21TJRUUN4KGV"
)

// Amazon lists products in the farmer's own seller account.
type Amazon struct {
	Base, Login string // AmazonBase and AmazonLogin; stand-ins in tests
	ClientID    string
	Secret      string
	Refresh     string
	Seller      string // the merchant token in Seller Central
	token       string
}

func (a *Amazon) hide(s string) string {
	for _, x := range []string{a.Secret, a.Refresh, a.token} {
		if x != "" {
			s = strings.ReplaceAll(s, x, "…")
		}
	}
	return cut(s, 300)
}

// signIn swaps the lasting token for one that is good for an hour.
func (a *Amazon) signIn(ctx context.Context) error {
	if a.token != "" {
		return nil
	}
	var r struct {
		Token string `json:"access_token"`
	}
	q := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {a.Refresh}, "client_id": {a.ClientID}, "client_secret": {a.Secret}}
	err := send(ctx, "Amazon", http.MethodPost, a.Login, map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, strings.NewReader(q.Encode()), &r, func(raw []byte) (string, bool) {
		var e struct {
			Code string `json:"error"`
			Say  string `json:"error_description"`
		}
		_ = json.Unmarshal(raw, &e)
		return a.hide(e.Say), e.Code == "invalid_grant" || e.Code == "invalid_client" || e.Code == "unauthorized_client"
	})
	if err == nil && r.Token == "" {
		err = &Problem{Code: 502, Say: "Amazon's answer couldn't be read"}
	}
	a.token = r.Token
	return err
}

func (a *Amazon) call(ctx context.Context, method, path string, q url.Values, body, out any) error {
	if err := a.signIn(ctx); err != nil {
		return err
	}
	head := map[string]string{"x-amz-access-token": a.token, "x-amz-date": time.Now().UTC().Format("20060102T150405Z"), "User-Agent": "FarmManager/1.1 (Language=Go)", "Accept": "application/json"}
	read, err := jsonBody(body)
	if err != nil {
		return err
	}
	if body == nil {
		read = nil
	} else {
		head["Content-Type"] = "application/json"
	}
	return send(ctx, "Amazon", method, a.Base+path+"?"+q.Encode(), head, read, out, func(raw []byte) (string, bool) {
		var e struct {
			Errors []struct{ Code, Message string } `json:"errors"`
		}
		_ = json.Unmarshal(raw, &e)
		if len(e.Errors) == 0 {
			return "", false
		}
		return a.hide(e.Errors[0].Message), false
	})
}

// Check tries the account without changing anything.
func (a *Amazon) Check(ctx context.Context) error {
	_, err := a.Types(ctx, "coconut")
	return err
}

// Found is a product that is on Amazon already.
type Found struct {
	ASIN  string `json:"asin"`
	Title string `json:"title"`
	Brand string `json:"brand,omitempty"`
}

// ByBarcode looks a barcode up in Amazon's catalogue. No match is no error.
func (a *Amazon) ByBarcode(ctx context.Context, code string) (*Found, error) {
	var r struct {
		Items []struct {
			ASIN      string `json:"asin"`
			Summaries []struct {
				Name  string `json:"itemName"`
				Brand string `json:"brand"`
			} `json:"summaries"`
		} `json:"items"`
	}
	kind := "EAN"
	if len(code) == 12 {
		kind = "UPC"
	}
	if err := a.call(ctx, http.MethodGet, "/catalog/2022-04-01/items", url.Values{"marketplaceIds": {AmazonIndia}, "identifiers": {code}, "identifiersType": {kind}, "includedData": {"summaries"}}, nil, &r); err != nil {
		return nil, err
	}
	if len(r.Items) == 0 || r.Items[0].ASIN == "" {
		return nil, nil
	}
	f := &Found{ASIN: r.Items[0].ASIN}
	if s := r.Items[0].Summaries; len(s) > 0 {
		f.Title, f.Brand = s[0].Name, s[0].Brand
	}
	return f, nil
}

// Type is one of Amazon's product types.
type Type struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Types lists the product types that suit a name, the likeliest first.
func (a *Amazon) Types(ctx context.Context, name string) ([]Type, error) {
	var r struct {
		Types []struct {
			Name    string `json:"name"`
			Display string `json:"displayName"`
		} `json:"productTypes"`
	}
	if err := a.call(ctx, http.MethodGet, "/definitions/2020-09-01/productTypes", url.Values{"marketplaceIds": {AmazonIndia}, "itemName": {name}, "locale": {"en_IN"}}, nil, &r); err != nil {
		return nil, err
	}
	out := []Type{}
	for _, t := range r.Types {
		if t.Display == "" {
			t.Display = strings.ToLower(strings.ReplaceAll(t.Name, "_", " "))
		}
		out = append(out, Type{t.Name, t.Display})
	}
	return out, nil
}

// Attribute is what the rules of a product type say about one of its details.
type Attribute struct {
	Title    string
	Hint     string
	Kind     string // string, integer, number or boolean; "" when it is more than one value
	Options  []Choice
	Language bool // its value says which language it is in
	Required bool
	Known    bool
}

// Choice is one allowed value.
type Choice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Rules are the details a product type has.
type Rules map[string]Attribute

type node struct {
	Type       string          `json:"type"`
	Title      string          `json:"title"`
	About      string          `json:"description"`
	Items      *node           `json:"items"`
	Properties map[string]node `json:"properties"`
	Required   []string        `json:"required"`
	Enum       []any           `json:"enum"`
	EnumNames  []string        `json:"enumNames"`
	AnyOf      []node          `json:"anyOf"`
	OneOf      []node          `json:"oneOf"`
}

// Rules reads what a product type needs. requirements is LISTING or LISTING_OFFER_ONLY.
func (a *Amazon) Rules(ctx context.Context, productType, requirements string) (Rules, error) {
	var r struct {
		Schema struct {
			Link struct {
				Resource string `json:"resource"`
			} `json:"link"`
		} `json:"schema"`
	}
	if err := a.call(ctx, http.MethodGet, "/definitions/2020-09-01/productTypes/"+url.PathEscape(productType), url.Values{"marketplaceIds": {AmazonIndia}, "sellerId": {a.Seller}, "requirements": {requirements}, "requirementsEnforced": {"ENFORCED"}, "locale": {"en_IN"}}, nil, &r); err != nil {
		return nil, err
	}
	at, err := url.Parse(r.Schema.Link.Resource)
	if err != nil || at.Host == "" || at.Scheme != "https" && !strings.HasPrefix(a.Base, "http://127.0.0.1:") {
		return nil, &Problem{Code: 502, Say: "Amazon's rules for this product couldn't be read"}
	}
	var top node
	if err := send(ctx, "Amazon", http.MethodGet, at.String(), nil, nil, &top, func([]byte) (string, bool) { return "", false }); err != nil { // a file on a store of its own: it gets no token
		return nil, err
	}
	out := Rules{}
	for name, p := range top.Properties {
		at := Attribute{Title: p.Title, Hint: cut(p.About, 200), Required: slices.Contains(top.Required, name), Known: true}
		if p.Items != nil {
			v, one := p.Items.Properties["value"]
			for k := range p.Items.Properties {
				if k != "value" && k != "marketplace_id" && k != "language_tag" {
					one = one && !slices.Contains(p.Items.Required, k)
				}
			}
			if one {
				at.Kind, at.Options = v.Type, choices(v)
				if at.Kind == "" {
					at.Kind = "string"
				}
				_, at.Language = p.Items.Properties["language_tag"]
			}
		}
		if at.Title == "" {
			at.Title = strings.ReplaceAll(name, "_", " ")
		}
		if name == excused {
			at.Title, at.Hint = "Has Amazon given you a GTIN exemption for this product?", "You need this when there is no barcode."
		}
		out[name] = at
	}
	return out, nil
}

const excused = "supplier_declared_has_product_identifier_exemption"

func choices(v node) []Choice {
	for _, n := range append([]node{v}, append(v.AnyOf, v.OneOf...)...) {
		if len(n.Enum) == 0 {
			continue
		}
		out := make([]Choice, 0, len(n.Enum))
		for i, e := range n.Enum {
			c := Choice{ID: fmt.Sprint(e)}
			if c.Name = c.ID; i < len(n.EnumNames) {
				c.Name = n.EnumNames[i]
			}
			out = append(out, c)
		}
		return out
	}
	return nil
}

// Need is a detail Amazon asks for that the farm doesn't have yet.
type Need struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Hint    string   `json:"hint,omitempty"`
	Options []Choice `json:"options,omitempty"`
}

// Item is the farm's product as Amazon is told about it.
type Item struct {
	SKU      string
	ASIN     string // it is this product on Amazon already; "" for a new one
	Type     string
	Title    string
	Body     string
	Brand    string
	Barcode  string
	Photo    string // a public address
	Price    string // in rupees, 120.50
	MRP      string
	Quantity int64
	More     map[string]string // the farmer's answers to what Amazon asked
}

// Attributes writes the item down the way the rules want it. needs are questions for the farmer; hard names details
// too involved to ask for here.
func (r Rules) Attributes(it Item) (attrs map[string]any, needs []Need, hard []string) {
	attrs = map[string]any{}
	one := func(name, value string) bool {
		at, ok := r[name]
		if !ok || value == "" || at.Kind == "" {
			return false
		}
		if len(at.Options) > 0 && !slices.ContainsFunc(at.Options, func(c Choice) bool { return c.ID == value }) {
			return false
		}
		v := map[string]any{"value": value, "marketplace_id": AmazonIndia}
		switch at.Kind {
		case "boolean":
			v["value"] = value == "true"
		case "integer", "number":
			n, err := strconv.ParseFloat(strings.ReplaceAll(value, ",", "."), 64)
			if err != nil {
				return false
			}
			v["value"] = n
		}
		if at.Language {
			v["language_tag"] = "en_IN"
		}
		attrs[name] = []any{v}
		return true
	}
	attrs["fulfillment_availability"] = []any{map[string]any{"fulfillment_channel_code": "DEFAULT", "quantity": it.Quantity}}
	attrs["purchasable_offer"] = []any{map[string]any{"currency": "INR", "audience": "ALL", "marketplace_id": AmazonIndia, "our_price": []any{map[string]any{"schedule": []any{map[string]any{"value_with_tax": json.Number(it.Price)}}}}}}
	one("condition_type", "new_new")
	if it.ASIN != "" {
		one("merchant_suggested_asin", it.ASIN)
	} else {
		one("item_name", it.Title)
		one("brand", it.Brand)
		one("product_description", it.Body)
		one("bullet_point", cut(firstLine(it.Body), 250))
		one("country_of_origin", "IN")
		if it.Photo != "" {
			attrs["main_product_image_locator"] = []any{map[string]any{"media_location": it.Photo, "marketplace_id": AmazonIndia}}
		}
		if it.Barcode != "" {
			kind := "ean"
			if len(it.Barcode) == 12 {
				kind = "upc"
			}
			attrs["externally_assigned_product_identifier"] = []any{map[string]any{"type": kind, "value": it.Barcode, "marketplace_id": AmazonIndia}}
		}
		one("maximum_retail_price", it.MRP)
	}
	for name, v := range it.More {
		one(name, strings.TrimSpace(v))
	}
	names := make([]string, 0, len(r))
	for name := range r {
		names = append(names, name)
	}
	sort.Strings(names)
	// Without a barcode Amazon wants to hear that it has excused the product. Only the farmer knows.
	if at, ok := r[excused]; ok && at.Kind != "" && it.ASIN == "" && it.Barcode == "" && it.More[excused] == "" {
		needs = append(needs, at.ask(excused))
		at.Required = false
		r[excused] = at
	}
	for _, name := range names {
		at := r[name]
		if _, have := attrs[name]; have || !at.Required {
			continue
		}
		if at.Kind == "" {
			hard = append(hard, at.Title)
			continue
		}
		needs = append(needs, at.ask(name))
	}
	return attrs, needs, hard
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return s
}

// Issue is something Amazon found wrong with a listing.
type Issue struct {
	Message    string   `json:"message"`
	Severity   string   `json:"severity"` // ERROR or WARNING
	Attributes []string `json:"attributeNames"`
}

// Put sends the listing. With try it is only looked over, and nothing changes in the shop.
func (a *Amazon) Put(ctx context.Context, sku, productType, requirements string, attrs map[string]any, try bool) (ok bool, issues []Issue, err error) {
	q := url.Values{"marketplaceIds": {AmazonIndia}, "issueLocale": {"en_IN"}}
	if try {
		q.Set("mode", "VALIDATION_PREVIEW")
	}
	var r struct {
		Status string  `json:"status"`
		Issues []Issue `json:"issues"`
	}
	err = a.call(ctx, http.MethodPut, a.item(sku), q, map[string]any{"productType": productType, "requirements": requirements, "attributes": attrs}, &r)
	for i := range r.Issues {
		r.Issues[i].Message = a.hide(r.Issues[i].Message)
	}
	return r.Status == "ACCEPTED" || r.Status == "VALID", r.Issues, err
}

func (a *Amazon) item(sku string) string {
	return "/listings/2021-08-01/items/" + url.PathEscape(a.Seller) + "/" + url.PathEscape(sku)
}

// Live is how a listing stands on Amazon now.
type Live struct {
	ASIN     string
	Type     string
	Buyable  bool
	Quantity int64
	Issues   []Issue
}

// Get reads a listing.
func (a *Amazon) Get(ctx context.Context, sku string) (Live, error) {
	var r struct {
		Summaries []struct {
			ASIN   string   `json:"asin"`
			Type   string   `json:"productType"`
			Status []string `json:"status"`
		} `json:"summaries"`
		Issues []Issue `json:"issues"`
		Stock  []struct {
			Channel  string `json:"fulfillmentChannelCode"`
			Quantity int64  `json:"quantity"`
		} `json:"fulfillmentAvailability"`
	}
	err := a.call(ctx, http.MethodGet, a.item(sku), url.Values{"marketplaceIds": {AmazonIndia}, "issueLocale": {"en_IN"}, "includedData": {"summaries,issues,fulfillmentAvailability"}}, nil, &r)
	l := Live{Issues: r.Issues}
	if len(r.Summaries) > 0 {
		s := r.Summaries[0]
		l.ASIN, l.Type, l.Buyable = s.ASIN, s.Type, slices.Contains(s.Status, "BUYABLE")
	}
	for _, s := range r.Stock {
		if s.Channel == "DEFAULT" {
			l.Quantity = s.Quantity
		}
	}
	return l, err
}

// Stock changes only how many can be bought.
func (a *Amazon) Stock(ctx context.Context, sku, productType string, quantity int64) error {
	var r struct {
		Status string  `json:"status"`
		Issues []Issue `json:"issues"`
	}
	err := a.call(ctx, http.MethodPatch, a.item(sku), url.Values{"marketplaceIds": {AmazonIndia}, "issueLocale": {"en_IN"}}, map[string]any{"productType": productType, "patches": []any{map[string]any{"op": "replace", "path": "/attributes/fulfillment_availability",
		"value": []any{map[string]any{"fulfillment_channel_code": "DEFAULT", "quantity": quantity}}}}}, &r)
	if err == nil && r.Status != "ACCEPTED" {
		say := "Amazon didn't take the new quantity"
		if len(r.Issues) > 0 {
			say += ": " + a.hide(r.Issues[0].Message)
		}
		return &Problem{Code: 400, Say: say}
	}
	return err
}

// Answered lists the questions the farmer has answered, so that they can still be changed.
func (r Rules) Answered(more map[string]string) []Need {
	out := []Need{}
	for name := range more {
		if at, ok := r[name]; ok && at.Kind != "" {
			out = append(out, at.ask(name))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (at Attribute) ask(name string) Need {
	n := Need{ID: name, Name: at.Title, Hint: at.Hint, Options: at.Options}
	if at.Kind == "boolean" {
		n.Options = []Choice{{"true", "Yes"}, {"false", "No"}}
	}
	return n
}
