package shop

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/farm"
)

// Order is a customer's order.
type Order struct {
	ID            string      `json:"id"`
	Number        string      `json:"number"`
	TraceCode     string      `json:"trace_code"`
	CustomerID    string      `json:"-"`
	CartID        string      `json:"-"`
	FarmID        string      `json:"-"`
	Status        string      `json:"status"`
	StatusLabel   string      `json:"status_label"`
	Mode          string      `json:"mode"`
	Name          string      `json:"name"`
	Email         string      `json:"email"`
	Phone         string      `json:"phone"`
	Address       Address     `json:"address"`
	Billing       *Address    `json:"billing"` // null: the same as the address
	SlotOn        string      `json:"slot_on"`
	Slot          string      `json:"slot"`
	Note          string      `json:"note"`
	Currency      string      `json:"currency"`
	Goods         int64       `json:"goods_minor"`
	Fee           int64       `json:"fee_minor"`
	Total         int64       `json:"total_minor"`
	DueNow        int64       `json:"due_now_minor"`
	Paid          int64       `json:"paid_minor"`
	Refunded      int64       `json:"refunded_minor"`
	Owed          int64       `json:"owed_minor"`
	Courier       string      `json:"courier"`
	Tracking      string      `json:"tracking"`
	BillNo        string      `json:"bill_no"`
	TrackURL      string      `json:"track_url"`
	CheckedBy     string      `json:"checked_by"`
	FeeOrderID    string      `json:"-"`
	Test          bool        `json:"test"`
	CreatedMS     int64       `json:"created_ms"`
	StatusMS      int64       `json:"status_ms"`
	Invoice       string      `json:"invoice"`
	PaymentMethod string      `json:"payment_method"`
	PaymentRef    string      `json:"payment_ref"`
	Items         []OrderItem `json:"items"`
	Events        []Event     `json:"events"`
	Notes         []string    `json:"notes"`      // what to expect, by kind of product
	Next          []string    `json:"next"`       // statuses staff can move it to
	Live          bool        `json:"live"`       // has animals or fish, so needs a health check
	ToWeigh       bool        `json:"to_weigh"`   // something sold by weight isn't weighed yet, so the total is about right
	Over          int64       `json:"over_minor"` // paid too much, as it weighed less than expected
	overBack      int64       // of that, already refunded
	say           string      // a note for the customer, in the next email
}

// OrderItem is one line, as it was when ordered.
type OrderItem struct {
	ID          string `json:"id"`
	ListingID   string `json:"listing_id"`
	CartItemID  string `json:"-"`
	Title       string `json:"title"`
	Category    string `json:"category"`
	UnitLabel   string `json:"unit_label"`
	Qty         int64  `json:"qty"`
	Price       int64  `json:"price_minor"`
	Deposit     int64  `json:"deposit_minor"`
	TaxBP       int64  `json:"tax_bp"`
	HSN         string `json:"hsn"`
	PreorderOn  string `json:"preorder_on"`
	Origin      []Fact `json:"origin"`
	Purpose     string `json:"purpose"`
	Rate        int64  `json:"rate_minor"` // sold by weight: the price of a kg
	UnitG       int64  `json:"unit_g"`     // about what one weighs
	Weighed     int64  `json:"weighed_g"`  // the whole line on the scale; 0 = not yet
	Line        int64  `json:"line_minor"` // what the line costs
	FarmOrderID string `json:"-"`
}

func (i OrderItem) line() int64 {
	if i.Rate > 0 && i.Weighed > 0 {
		return byWeight(i.Rate, i.Weighed)
	}
	return i.Price * i.Qty
}

// weight says what a line sold by weight weighs, or about what. For several it says that it is all of them together.
func (i OrderItem) weight() string {
	all := ""
	if i.Qty > 1 {
		all = " in total"
	}
	if i.Weighed > 0 {
		return kgText(i.Weighed) + " weighed" + all
	}
	return "about " + kgText(i.UnitG*i.Qty) + all + ", weighed before it leaves"
}

// sizedWeight is the weight after what one is, such as a pack of two fish. "each" says nothing beside a weight.
func (i OrderItem) sizedWeight(sep string) string {
	if i.UnitLabel == "" || i.UnitLabel == "each" {
		return i.weight()
	}
	return i.UnitLabel + sep + i.weight()
}
func (i OrderItem) dueNow() int64 {
	if i.Deposit > 0 {
		return i.Deposit * i.Qty
	}
	return i.line()
}

// Event is one thing that happened to an order.
type Event struct {
	AtMS   int64  `json:"at_ms"`
	Actor  string `json:"actor"`
	Kind   string `json:"kind"`
	Status string `json:"status"`
	Note   string `json:"note"`
}

func statusLabel(o *Order) string {
	pickup := o.Mode == "pickup"
	switch o.Status {
	case "awaiting_payment":
		return "Waiting for payment"
	case "paid":
		return "Payment confirmed"
	case "preparing":
		if o.Live {
			return "Health check"
		}
		return "Preparing"
	case "packed":
		if pickup {
			return "Ready for pickup"
		}
		return "Packed"
	case "out_for_delivery":
		return "Out for delivery"
	case "delivered":
		if pickup {
			return "Collected"
		}
		return "Delivered"
	case "cancelled":
		return "Cancelled"
	case "refunded":
		return "Refunded"
	}
	return o.Status
}

// nextStatuses are the steps staff may take: the next one, or straight to delivered.
func nextStatuses(o *Order) []string {
	switch o.Status {
	case "paid":
		return []string{"preparing", "delivered"}
	case "preparing":
		return []string{"packed", "delivered"}
	case "packed":
		if o.Mode == "pickup" {
			return []string{"delivered"}
		}
		return []string{"out_for_delivery", "delivered"}
	case "out_for_delivery":
		return []string{"delivered"}
	}
	return []string{}
}

func (o *Order) expect() {
	seen := map[string]bool{}
	for _, i := range o.Items {
		if hasLive(i.Category, i.Purpose) {
			o.Live = true
		}
		if seen[i.Category] {
			continue
		}
		seen[i.Category] = true
		switch i.Category {
		case "puppies":
			o.Notes = append(o.Notes, "Your puppy is health-checked before handover, and never leaves before 8 weeks of age. Please come at the time you chose.")
		case "livestock", "poultry":
			o.Notes = append(o.Notes, "Animals are checked on the day they leave. Please bring a suitable carrier or vehicle.")
		case "ornamental":
			o.Notes = append(o.Notes, "Fish are packed with oxygen just before they leave. Float the closed bag in your tank for 20 minutes before letting them out.")
		case "produce", "dairy", "eggs", "meat", "fish":
			if !seen["fresh"] {
				seen["fresh"] = true
				o.Notes = append(o.Notes, "Fresh items are packed as close to your slot as possible. Please keep them cool.")
			}
		}
		if i.PreorderOn != "" {
			o.Notes = append(o.Notes, i.Title+" is a pre-order, expected around "+niceDate(i.PreorderOn)+".")
		}
	}
}

const orderCols = `o.id,o.farm_id,o.number,o.trace_code,o.customer_id,o.cart_id,o.status,o.mode,o.name,o.email,o.phone,o.address,o.slot_on,o.slot,o.note,o.currency,o.goods_minor,o.fee_minor,o.total_minor,o.due_now_minor,
	o.paid_minor,o.refunded_minor,o.over_refunded_minor,o.courier,o.tracking,o.billing,o.bill_no,o.checked_by,o.fee_order_id,o.test,o.created_ms,o.status_ms,COALESCE((SELECT number FROM shop_invoices WHERE order_id=o.id),''),
	COALESCE((SELECT method FROM shop_payments WHERE order_id=o.id AND status IN ('paid','refunded') ORDER BY created_ms LIMIT 1),''),COALESCE((SELECT payment_ref FROM shop_payments WHERE order_id=o.id AND status IN ('paid','refunded') ORDER BY created_ms LIMIT 1),'')`

// orders reads orders with their items; events too when full.
func (s *Service) orders(ctx context.Context, q queryer, full bool, where string, args ...any) ([]*Order, error) {
	if s.Locked() {
		return nil, ErrLocked
	}
	list, sealed := []*Order{}, [][2]string{}
	err := each(ctx, q, func(scan func(...any) error) error {
		o := &Order{Items: []OrderItem{}, Events: []Event{}, Notes: []string{}}
		var addr, bill string
		if err := scan(&o.ID, &o.FarmID, &o.Number, &o.TraceCode, &o.CustomerID, &o.CartID, &o.Status, &o.Mode, &o.Name, &o.Email, &o.Phone, &addr, &o.SlotOn, &o.Slot, &o.Note, &o.Currency, &o.Goods, &o.Fee, &o.Total, &o.DueNow,
			&o.Paid, &o.Refunded, &o.overBack, &o.Courier, &o.Tracking, &bill, &o.BillNo, &o.CheckedBy, &o.FeeOrderID, &o.Test, &o.CreatedMS, &o.StatusMS, &o.Invoice, &o.PaymentMethod, &o.PaymentRef); err != nil {
			return err
		}
		if o.Status != "cancelled" && o.Status != "refunded" && o.Status != "awaiting_payment" {
			o.Owed = max(0, o.Total-o.Paid+o.overBack)
			o.Over = max(0, min(o.Paid-o.overBack-o.Total, o.Paid-o.Refunded))
		}
		o.TrackURL = trackURL(o.Courier, o.Tracking)
		list, sealed = append(list, o), append(sealed, [2]string{addr, bill})
		return nil
	}, `SELECT `+orderCols+` FROM shop_orders o WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	ks := s.keyring(q)
	for n, o := range list {
		k, err := ks.of(ctx, o.CustomerID)
		if err == nil {
			err = openOrder(k, o, sealed[n][0], sealed[n][1])
		}
		if err != nil {
			return nil, fmt.Errorf("order %s: %w", o.Number, err)
		}
		err = each(ctx, q, func(scan func(...any) error) error {
			var i OrderItem
			var origin string
			if err := scan(&i.ID, &i.ListingID, &i.CartItemID, &i.Title, &i.Category, &i.UnitLabel, &i.Qty, &i.Price, &i.Deposit, &i.TaxBP, &i.HSN, &i.PreorderOn, &origin, &i.FarmOrderID, &i.Purpose, &i.Rate, &i.UnitG, &i.Weighed); err != nil {
				return err
			}
			err := json.Unmarshal([]byte(origin), &i.Origin)
			i.Line = i.line()
			o.ToWeigh = o.ToWeigh || i.Rate > 0 && i.Weighed == 0
			o.Items = append(o.Items, i)
			return err
		}, `SELECT id,listing_id,cart_item_id,title,category,unit_label,qty,price_minor,deposit_minor,tax_bp,hsn,preorder_on,origin,farm_order_id,purpose,rate_minor,unit_g,weighed_g FROM shop_order_items WHERE order_id=? ORDER BY rowid`, o.ID)
		if err != nil {
			return nil, err
		}
		o.expect()
		o.StatusLabel, o.Next = statusLabel(o), nextStatuses(o)
		if full {
			err = each(ctx, q, func(scan func(...any) error) error {
				var e Event
				err := scan(&e.AtMS, &e.Actor, &e.Kind, &e.Status, &e.Note)
				o.Events = append(o.Events, e)
				return err
			}, `SELECT at_ms,actor,kind,status,note FROM shop_order_events WHERE order_id=? ORDER BY id`, o.ID)
			if err != nil {
				return nil, err
			}
		}
	}
	return list, nil
}

func (s *Service) order(ctx context.Context, q queryer, id string) (*Order, error) {
	list, err := s.orders(ctx, q, true, `o.id=?`, id)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, farm.ErrNotFound
	}
	return list[0], nil
}

// MyOrders are one customer's orders; MyOrder is one of them, without what only staff should read.
func (s *Service) MyOrders(ctx context.Context, c Customer) ([]*Order, error) {
	return s.orders(ctx, s.DB, false, `o.customer_id=? AND NOT (o.status='cancelled' AND o.paid_minor=0 AND o.refunded_minor=0) ORDER BY o.created_ms DESC LIMIT 200`, c.ID)
}

func (s *Service) MyOrder(ctx context.Context, c Customer, id string) (*Order, error) {
	o, err := s.order(ctx, s.DB, id)
	if err != nil {
		return nil, err
	}
	if o.CustomerID != c.ID {
		return nil, farm.ErrNotFound
	}
	pub := []Event{}
	for _, e := range o.Events {
		if e.Kind == "status" || e.Kind == "refund" || e.Kind == "weigh" {
			e.Actor = ""
			if e.Kind == "status" {
				e.Note = ""
			}
			pub = append(pub, e)
		}
	}
	o.Events, o.CheckedBy, o.Next = pub, "", nil
	return o, nil
}

// FarmOrders are a farm's orders, for its staff.
func (s *Service) FarmOrders(ctx context.Context, farmID, status string) ([]*Order, error) {
	where, args, first := `o.farm_id=?`, []any{farmID}, ``
	switch status {
	case "open":
		where += ` AND o.status IN ('paid','preparing','packed','out_for_delivery')`
	case "":
		first = `o.status IN ('paid','preparing','packed','out_for_delivery') DESC, ` // the ones with work to do are never left out of a long list
	default:
		where, args = where+` AND o.status=?`, append(args, status)
	}
	return s.orders(ctx, s.DB, false, where+` ORDER BY `+first+`o.created_ms DESC LIMIT 300`, args...)
}

// FarmOrder is one of them with its whole history.
// The farm's order book knows it by the id of one of its lines, so that works too.
func (s *Service) FarmOrder(ctx context.Context, farmID, id string) (*Order, error) {
	if strings.HasPrefix(id, farm.ShopOrderPrefix) {
		err := s.DB.QueryRowContext(ctx, `SELECT o.id FROM shop_orders o LEFT JOIN shop_order_items i ON i.order_id=o.id WHERE o.farm_id=?1 AND (i.farm_order_id=?2 OR o.fee_order_id=?2) LIMIT 1`, farmID, id).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, farm.ErrNotFound
		}
		if err != nil {
			return nil, err
		}
	}
	o, err := s.order(ctx, s.DB, id)
	if err == nil && o.FarmID != farmID {
		return nil, farm.ErrNotFound
	}
	return o, err
}

func (s *Service) event(ctx context.Context, q queryer, orderID, actor, kind, status, note string) error {
	_, err := q.ExecContext(ctx, `INSERT INTO shop_order_events(order_id,at_ms,actor,kind,status,note) VALUES (?,?,?,?,?,?)`, orderID, s.ms(), actor, kind, status, clip(note, 500))
	return err
}

// ---------- Checkout ----------

// Details are what a customer must give before paying.
type Details struct {
	Name       string   `json:"name"`
	Email      string   `json:"email"`
	Phone      string   `json:"phone"`
	Address    Address  `json:"address"`
	Billing    *Address `json:"billing"` // nil: the same as the address
	Mode       string   `json:"mode"`    // delivery | pickup
	SlotID     string   `json:"slot_id"`
	SlotOn     string   `json:"slot_on"`
	Note       string   `json:"note"`
	AcceptLive bool     `json:"accept_live"`
}

func (d Details) billing() string {
	if d.Billing == nil {
		return ""
	}
	b, _ := json.Marshal(d.Billing)
	return string(b)
}

// ErrExpired lists the items whose time ran out: the customer removes them or adds them again first.
type ErrExpired struct{ Items []CartItem }

func (e ErrExpired) Error() string { return "some items in your cart ran out of time" }

// Guard says whether a cart can go to checkout.
func (s *Service) Guard(ctx context.Context, sh Shop, cartID string) (Cart, error) {
	c, err := s.Cart(ctx, sh, cartID)
	if err != nil {
		return c, err
	}
	if len(c.Items) == 0 {
		return c, farm.Invalid("your cart is empty")
	}
	var late []CartItem
	for _, i := range c.Items {
		if i.Expired || i.Gone {
			late = append(late, i)
		}
	}
	if len(late) > 0 {
		return c, ErrExpired{late}
	}
	return c, nil
}

// Zone is where one kind of product is delivered.
type Zone struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Prefixes string `json:"prefixes"`
	Fee      int64  `json:"fee_minor"`
	Free     int64  `json:"free_minor"`
}

func (s *Service) Zones(ctx context.Context, farmID string) ([]Zone, error) {
	out := []Zone{}
	return out, each(ctx, s.DB, func(scan func(...any) error) error {
		var z Zone
		err := scan(&z.ID, &z.Category, &z.Prefixes, &z.Fee, &z.Free)
		out = append(out, z)
		return err
	}, `SELECT id,category,prefixes,fee_minor,free_minor FROM shop_zones WHERE farm_id=? ORDER BY category,rowid`, farmID)
}

// zoneFor finds the delivery area for a product. Live animals need one that names them.
func zoneFor(zones []Zone, cat, postcode string) (Zone, bool) {
	c, _ := category(cat)
	post := strings.ReplaceAll(postcode, " ", "")
	var hit Zone
	found := false
	for _, z := range zones {
		if z.Category != cat && (z.Category != "" || c.Live) || found && z.Category == "" {
			continue
		}
		for _, p := range strings.Split(z.Prefixes, ",") {
			if p = strings.ToUpper(strings.ReplaceAll(p, " ", "")); p != "" && strings.HasPrefix(post, p) {
				hit, found = z, true
			}
		}
	}
	return hit, found
}

// CanDeliver tells which kinds of product go to a postcode.
func (s *Service) CanDeliver(ctx context.Context, sh Shop, postcode string) (map[string]bool, error) {
	post, err := CleanPostcode(sh.Country, postcode)
	if err != nil {
		return nil, err
	}
	zones, err := s.Zones(ctx, sh.FarmID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, c := range Categories {
		_, out[c.ID] = zoneFor(zones, c.ID, post)
	}
	return out, nil
}

// Slot is a time orders can be delivered or collected; Dates are the next days with room.
type Slot struct {
	ID       string   `json:"id"`
	Mode     string   `json:"mode"`
	Weekday  int      `json:"weekday"`
	From     string   `json:"from"`
	To       string   `json:"to"`
	Capacity int      `json:"capacity"`
	Dates    []string `json:"dates"`
}

func (sl Slot) label() string { return sl.From + "–" + sl.To }

func (s *Service) Slots(ctx context.Context, farmID string) ([]Slot, error) {
	out := []Slot{}
	err := each(ctx, s.DB, func(scan func(...any) error) error {
		sl := Slot{Dates: []string{}}
		err := scan(&sl.ID, &sl.Mode, &sl.Weekday, &sl.From, &sl.To, &sl.Capacity)
		out = append(out, sl)
		return err
	}, `SELECT id,mode,weekday,from_t,to_t,capacity FROM shop_slots WHERE farm_id=? ORDER BY mode,weekday,from_t`, farmID)
	if err != nil {
		return nil, err
	}
	today, _ := time.Parse("2006-01-02", s.Farms.Today(farmID))
	for i := range out {
		for d := 1; d <= 60; d++ {
			day := today.AddDate(0, 0, d)
			if int(day.Weekday()) != out[i].Weekday {
				continue
			}
			on := day.Format("2006-01-02")
			var n int
			if err := s.DB.QueryRowContext(ctx, slotUse, farmID, out[i].Mode, on, out[i].label(), s.ms()-HoldFor.Milliseconds()).Scan(&n); err != nil {
				return nil, err
			}
			if n < out[i].Capacity {
				out[i].Dates = append(out[i].Dates, on)
			}
		}
	}
	return out, nil
}

// slotUse counts a slot's orders; one still being paid for keeps its place for as long as a cart does.
const slotUse = `SELECT COUNT(*) FROM shop_orders WHERE farm_id=? AND mode=? AND slot_on=? AND slot=? AND (status NOT IN ('cancelled','refunded','awaiting_payment') OR status='awaiting_payment' AND created_ms>?)`

// SaveDelivery replaces the shop's delivery areas and times.
func (s *Service) SaveDelivery(ctx context.Context, sh Shop, userID string, zones []Zone, slots []Slot) error {
	if len(zones) > 100 || len(slots) > 100 {
		return farm.Invalid("that is too many")
	}
	return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_zones WHERE farm_id=?`, sh.FarmID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_slots WHERE farm_id=?`, sh.FarmID); err != nil {
			return err
		}
		for _, z := range zones {
			if _, ok := category(z.Category); z.Category != "" && !ok {
				return farm.Invalid("unknown kind of product")
			}
			if strings.Trim(z.Prefixes, ", ") == "" || len(z.Prefixes) > 2000 {
				return farm.Invalid("enter the postcodes you deliver to, or how they begin")
			}
			if z.Fee < 0 || z.Free < 0 {
				return farm.Invalid("a delivery fee can't be negative")
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO shop_zones(id,farm_id,category,prefixes,fee_minor,free_minor) VALUES (?,?,?,?,?,?)`, farm.NewID(), sh.FarmID, z.Category, z.Prefixes, z.Fee, z.Free); err != nil {
				return err
			}
		}
		for _, sl := range slots {
			a, err1 := time.Parse("15:04", sl.From)
			b, err2 := time.Parse("15:04", sl.To)
			if err1 != nil || err2 != nil || !a.Before(b) || sl.Weekday < 0 || sl.Weekday > 6 || sl.Capacity < 1 || sl.Mode != "delivery" && sl.Mode != "pickup" {
				return farm.Invalid("check the day, times and number of orders of each slot")
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO shop_slots(id,farm_id,mode,weekday,from_t,to_t,capacity) VALUES (?,?,?,?,?,?,?)`, farm.NewID(), sh.FarmID, sl.Mode, sl.Weekday, sl.From, sl.To, sl.Capacity); err != nil {
				return err
			}
		}
		return s.Farms.Audit(ctx, tx, sh.FarmID, userID, "shop.delivery", "shop", sh.FarmID, fmt.Sprintf("%d areas, %d times", len(zones), len(slots)))
	})
}

// Checkout checks the details, makes the order and opens a payment. The stock stays held by the cart until it is paid.
func (s *Service) Checkout(ctx context.Context, sh Shop, c Customer, cartID string, d Details) (*Order, map[string]any, error) {
	if _, err := s.Guard(ctx, sh, cartID); err != nil {
		return nil, nil, err
	}
	var err error
	if d.Name = clip(d.Name, 80); d.Name == "" {
		return nil, nil, farm.Invalid("enter your full name")
	}
	if d.Email, err = cleanEmail(d.Email); err != nil {
		return nil, nil, err
	}
	if d.Phone, err = cleanContact(sh.Country, d.Phone); err != nil {
		return nil, nil, err
	}
	if err = d.Address.check(sh.Country); err != nil {
		return nil, nil, err
	}
	if d.Mode == "pickup" { // one address, for the invoice
		d.Billing, d.Address.Name, d.Address.Phone = nil, "", ""
	}
	if d.Billing != nil {
		if err = d.Billing.check(sh.Country); err != nil {
			return nil, nil, farm.Invalid("billing address: %s", strings.TrimPrefix(err.Error(), farm.ErrInvalid.Error()+": "))
		}
	}
	if d.Mode != "delivery" && d.Mode != "pickup" {
		return nil, nil, farm.Invalid("choose delivery or pickup")
	}
	cart, err := s.Guard(ctx, sh, cartID)
	if err != nil {
		return nil, nil, err
	}
	o := &Order{ID: farm.NewID(), Status: "awaiting_payment", Mode: d.Mode, Currency: sh.Currency, Test: s.Pay.Name() == "sandbox"}
	zones, err := s.Zones(ctx, sh.FarmID)
	if err != nil {
		return nil, nil, err
	}
	from := "" // the first day everything can go
	var minHand, freeFrom int64
	for _, i := range cart.Items {
		l := i.Listing
		o.Goods += l.Price * i.Qty
		if hasLive(l.Category, l.Purpose) && !d.AcceptLive {
			return nil, nil, farm.Invalid("please accept the live animal terms")
		}
		if d.Mode == "delivery" {
			z, ok := zoneFor(zones, l.Category, d.Address.Postcode)
			if !ok {
				return nil, nil, farm.Invalid("%s can't be delivered to %s: choose pickup, or take it out of the cart", l.Title, d.Address.Postcode)
			}
			if z.Fee > minHand {
				minHand, freeFrom = z.Fee, z.Free
			}
		}
		ready, err := s.minHandover(ctx, s.DB, sh.FarmID, l)
		if err != nil {
			return nil, nil, err
		}
		from = max(from, ready, l.PreorderOn)
	}
	if o.Fee = minHand; freeFrom > 0 && o.Goods >= freeFrom {
		o.Fee = 0
	}
	slots, err := s.Slots(ctx, sh.FarmID)
	if err != nil {
		return nil, nil, err
	}
	capacity := 0
	any := false
	for _, sl := range slots {
		if sl.Mode != d.Mode {
			continue
		}
		any = true
		if sl.ID == d.SlotID {
			for _, on := range sl.Dates {
				if on == d.SlotOn {
					o.SlotOn, o.Slot, capacity = on, sl.label(), sl.Capacity
				}
			}
		}
	}
	if any && o.SlotOn == "" {
		return nil, nil, farm.Invalid("choose a day and time")
	}
	if o.SlotOn != "" && o.SlotOn < from {
		return nil, nil, farm.Invalid("something in your cart is ready only from %s: choose a later day", niceDate(from))
	}
	o.Total = o.Goods + o.Fee
	origins := map[string]string{}
	o.DueNow = o.Fee
	for _, i := range cart.Items {
		facts, err := s.Facts(ctx, sh, i.Listing)
		if err != nil {
			return nil, nil, err
		}
		raw, _ := json.Marshal(facts)
		origins[i.Listing.ID] = string(raw)
		o.DueNow += OrderItem{Price: i.Listing.Price, Deposit: i.Listing.DepositMinor, Qty: i.Qty}.dueNow()
	}
	rawAddr, _ := json.Marshal(d.Address)
	err = s.tx(ctx, sh.FarmID, func(tx *sql.Tx) error {
		var late, n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(expires_ms<=?),0) FROM shop_cart_items WHERE cart_id=?`, s.ms(), cartID).Scan(&n, &late); err != nil {
			return err
		}
		if n != len(cart.Items) || late > 0 {
			return farm.Invalid("your cart changed: look at it again before paying")
		}
		if o.SlotOn != "" {
			// This cart's own unpaid order doesn't take a place from it.
			if err := tx.QueryRowContext(ctx, slotUse+` AND cart_id<>?`, sh.FarmID, o.Mode, o.SlotOn, o.Slot, s.ms()-HoldFor.Milliseconds(), cartID).Scan(&n); err != nil {
				return err
			}
			if n >= capacity {
				return farm.Invalid("that time has just filled up: choose another")
			}
		}
		if err := s.saveDetails(ctx, tx, c, d.Name, d.Email, d.Phone, d.Address, d.billing()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET status='cancelled', status_ms=? WHERE cart_id=? AND status='awaiting_payment'`, s.ms(), cartID); err != nil {
			return err
		}
		var no int64
		if err := tx.QueryRowContext(ctx, `UPDATE shop_settings SET order_no=order_no+1 WHERE farm_id=? RETURNING order_no`, sh.FarmID).Scan(&no); err != nil {
			return err
		}
		o.Number = "W" + itoa(no)
		k, err := s.dataKey(ctx, tx, sh.FarmID, c.ID, true)
		if err != nil {
			return err
		}
		name, email, phone, addr, bill, note := d.Name, d.Email, d.Phone, string(rawAddr), d.billing(), clip(d.Note, 500)
		if err := sealAll(k, "shop_orders", o.ID, "name", &name, "email", &email, "phone", &phone, "address", &addr, "billing", &bill, "note", &note); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_orders(id,farm_id,number,trace_code,customer_id,cart_id,status,mode,name,email,phone,address,billing,slot_on,slot,note,currency,goods_minor,fee_minor,total_minor,due_now_minor,test,created_ms,status_ms)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, o.ID, sh.FarmID, o.Number, newToken()[:20], c.ID, cartID, o.Status, o.Mode, name, email, phone, addr, bill, o.SlotOn, o.Slot, note,
			o.Currency, o.Goods, o.Fee, o.Total, o.DueNow, o.Test, s.ms(), s.ms()); err != nil {
			return err
		}
		for _, i := range cart.Items {
			l := i.Listing
			if _, err := tx.ExecContext(ctx, `INSERT INTO shop_order_items(id,order_id,listing_id,cart_item_id,title,category,unit_label,qty,price_minor,deposit_minor,tax_bp,hsn,preorder_on,origin,purpose,rate_minor,unit_g) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				farm.NewID(), o.ID, l.ID, i.ID, l.Title, l.Category, l.UnitLabel, i.Qty, l.Price, l.DepositMinor, l.TaxBP, l.HSN, l.PreorderOn, origins[l.ID], l.Purpose, l.Rate, l.UnitG); err != nil {
				return err
			}
		}
		return s.event(ctx, tx, o.ID, "customer", "status", "awaiting_payment", "Order placed")
	})
	if err != nil {
		return nil, nil, err
	}
	ref, page, err := s.Pay.Start(ctx, o.Number, o.Currency, o.DueNow)
	if err != nil {
		s.Log.Error("start payment", "order", o.Number, "err", err)
		_ = s.event(ctx, s.DB, o.ID, "payment", "payment", "", "The payment could not be started: "+err.Error())
		return nil, nil, farm.Invalid("the payment service isn't answering: please try again in a minute")
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO shop_payments(id,order_id,provider,provider_ref,amount_minor,created_ms) VALUES (?,?,?,?,?,?)`, farm.NewID(), o.ID, s.Pay.Name(), ref, o.DueNow, s.ms()); err != nil {
		return nil, nil, err
	}
	full, err := s.order(ctx, s.DB, o.ID)
	return full, page, err
}

// PayReturn handles what the page sends back after paying.
func (s *Service) PayReturn(ctx context.Context, o *Order, form map[string]string) error {
	var ref string
	var amount int64
	err := s.DB.QueryRowContext(ctx, `SELECT provider_ref,amount_minor FROM shop_payments WHERE order_id=? AND provider=? ORDER BY created_ms DESC, rowid DESC LIMIT 1`, o.ID, s.Pay.Name()).Scan(&ref, &amount)
	if errors.Is(err, sql.ErrNoRows) {
		return farm.ErrNotFound
	}
	if err != nil {
		return err
	}
	p, err := s.Pay.Check(ctx, ref, form)
	if err != nil {
		return err
	}
	if p.Amount == -1 { // the test page pays what was asked
		p.Amount = amount
	}
	return s.Settle(ctx, s.Pay.Name(), p)
}

// Hook handles a message from the payment provider, once.
func (s *Service) Hook(ctx context.Context, provider string, h map[string][]string, body []byte) error {
	if provider != s.Pay.Name() {
		return farm.ErrNotFound
	}
	id, p, ok, err := s.Pay.Webhook(h, body)
	if err != nil || !ok {
		return err
	}
	var seen int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_webhook_events WHERE provider=? AND event_id=?`, provider, id).Scan(&seen); err != nil || seen > 0 {
		return err
	}
	if err := s.Settle(ctx, provider, p); err != nil {
		return err // not marked as seen, so the provider's next try is handled
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO shop_webhook_events(provider,event_id,at_ms) VALUES (?,?,?) ON CONFLICT DO NOTHING`, provider, id, s.ms())
	return err
}

var errNoStock = errors.New("sold out while paying")

// Settle records a payment. A repeat changes nothing. If the money came after the hold ran out, the order still goes
// through when the stock is there; otherwise the money goes back.
func (s *Service) Settle(ctx context.Context, provider string, p Paid) error {
	var id, orderID, status, farmID string
	var asked int64
	err := s.DB.QueryRowContext(ctx, `SELECT p.id,p.order_id,p.status,p.amount_minor,o.farm_id FROM shop_payments p JOIN shop_orders o ON o.id=p.order_id WHERE p.provider=? AND p.provider_ref=?`, provider, p.Ref).Scan(&id, &orderID, &status, &asked, &farmID)
	if errors.Is(err, sql.ErrNoRows) {
		s.Log.Warn("a payment for no order here", "provider", provider, "ref", p.Ref)
		return nil
	}
	if err != nil {
		return err
	}
	if p.Failed {
		return s.Farms.Tx(ctx, func(tx *sql.Tx) error {
			r, err := tx.ExecContext(ctx, `UPDATE shop_payments SET status='failed' WHERE id=? AND status='started'`, id)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n == 0 {
				return nil
			}
			// The same payment can still succeed on another try, and the cart keeps its time.
			return s.event(ctx, tx, orderID, "payment", "payment", "", "Payment failed. "+p.Reason)
		})
	}
	sh, err := s.Load(ctx, farmID)
	if err != nil {
		return err
	}
	why := ""
	if p.Amount < asked || p.Currency != "" && p.Currency != sh.Currency {
		why = "The amount paid doesn't match the order"
	} else {
		err = s.tx(ctx, farmID, func(tx *sql.Tx) error { return s.confirm(ctx, tx, sh, id, orderID, p) })
		if err == nil || !errors.Is(err, errNoStock) && !errors.Is(err, errClosed) {
			return err
		}
		why = "Something in the order sold out before the payment arrived"
		if errors.Is(err, errClosed) {
			why = "The order had already been cancelled or paid"
		}
	}
	err = s.tx(ctx, farmID, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `UPDATE shop_payments SET status='refund_due', payment_ref=?, method=?, amount_minor=? WHERE id=? AND status IN ('started','failed')`, p.Payment, p.Method, p.Amount, id)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return nil // seen before
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_refunds(id,payment_id,order_id,amount_minor,reason,created_ms) VALUES (?,?,?,?,?,?)`, farm.NewID(), id, orderID, p.Amount, why, s.ms()); err != nil {
			return err
		}
		o, err := s.order(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if o.Status == "awaiting_payment" {
			if err := s.setStatus(ctx, tx, o, "payment", "cancelled", why); err != nil {
				return err
			}
		}
		if err := s.event(ctx, tx, orderID, "payment", "refund", "", why+". The full payment is being refunded."); err != nil {
			return err
		}
		return s.email(ctx, tx, farmID, o.CustomerID, orderID, o.Email, "Your payment for order "+o.Number+" is being refunded", "Hello "+o.Name+",\n\nWe're sorry: "+strings.ToLower(why[:1])+why[1:]+
			", so order "+o.Number+" can't go ahead.\n\nThe full "+farm.FormatMoney(p.Amount, o.Currency)+" is being sent back to the account you paid with. Banks usually take 5 to 7 working days.\n\n"+sh.Name, false)
	})
	if err != nil {
		return err
	}
	return s.SendRefunds(ctx, farmID)
}

var errClosed = errors.New("the order is closed")

// confirm turns the cart's holds into a sale and writes the farm's order book, money and invoice, all or nothing.
func (s *Service) confirm(ctx context.Context, tx *sql.Tx, sh Shop, paymentID, orderID string, p Paid) error {
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT status FROM shop_payments WHERE id=?`, paymentID).Scan(&status); err != nil {
		return err
	}
	if status != "started" && status != "failed" {
		return nil // seen before
	}
	o, err := s.order(ctx, tx, orderID)
	if err != nil {
		return err
	}
	if o.Status != "awaiting_payment" {
		return errClosed
	}
	// The cart's own holds go first; what is then free is what this order may take.
	for _, i := range o.Items {
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_cart_items WHERE id=? AND cart_id=?`, i.CartItemID, o.CartID); err != nil {
			return err
		}
	}
	paid := p.Amount
	for n, i := range o.Items {
		type part struct {
			id  string
			qty int64
		}
		var parts []part
		var ids []string
		if err := each(ctx, tx, func(scan func(...any) error) error {
			var x part
			err := scan(&x.id, &x.qty)
			parts, ids = append(parts, x), append(ids, x.id)
			return err
		}, `SELECT pool_id,qty_base FROM shop_listing_parts WHERE listing_id=?`, i.ListingID); err != nil {
			return err
		}
		ps, err := s.pools(ctx, tx, sh.FarmID, ids...) // read for each line: two lines can share a pool
		if err != nil {
			return err
		}
		link, linkID := "farm", ""
		for _, x := range parts {
			pool := ps[x.id]
			if pool == nil || pool.Free() < x.qty*i.Qty {
				return errNoStock
			}
			if len(parts) == 1 {
				link, linkID = moneyLink(pool)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO shop_sales(id,order_item_id,pool_id,qty_base,date) VALUES (?,?,?,?,?)`, farm.NewID(), i.ID, x.id, x.qty*i.Qty, s.Farms.Today(sh.FarmID)); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE shop_pools SET limit_base=MAX(0,limit_base-?) WHERE id=? AND limit_base IS NOT NULL`, x.qty*i.Qty, x.id); err != nil {
				return err
			}
		}
		due := o.SlotOn
		if due == "" {
			due = max(i.PreorderOn, addDays(s.Farms.Today(sh.FarmID), 1))
		}
		c, _ := category(i.Category)
		pay := min(i.dueNow(), paid)
		paid -= pay
		o.Items[n].FarmOrderID = farm.ShopOrderPrefix + farm.NewID()
		unit := i.UnitLabel
		if unit == "each" {
			unit = ""
		}
		if err := s.Farms.BookShopLine(ctx, tx, sh.FarmID, sh.OwnerID, sh.Currency, farm.ShopLine{OrderID: o.Items[n].FarmOrderID, PaymentID: farm.NewID(), Customer: shopBuyer(o.Number), Item: i.Title,
			Notes: o.bookNote(), Category: c.Income, Qty: float64(i.Qty), Unit: unit, AmountMinor: i.line(), PaidMinor: pay, DueOn: due, LinkType: link, LinkID: linkID}); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_order_items SET farm_order_id=? WHERE id=?`, o.Items[n].FarmOrderID, i.ID); err != nil {
			return err
		}
	}
	if o.Fee > 0 {
		o.FeeOrderID = farm.ShopOrderPrefix + farm.NewID()
		if err := s.Farms.BookShopLine(ctx, tx, sh.FarmID, sh.OwnerID, sh.Currency, farm.ShopLine{OrderID: o.FeeOrderID, PaymentID: farm.NewID(), Customer: shopBuyer(o.Number), Item: "Delivery",
			Notes: o.bookNote(), Category: "other", AmountMinor: o.Fee, PaidMinor: min(o.Fee, paid), DueOn: max(o.SlotOn, s.Farms.Today(sh.FarmID))}); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE shop_payments SET status='paid', payment_ref=?, method=? WHERE id=?`, p.Payment, p.Method, paymentID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET paid_minor=?, fee_order_id=? WHERE id=?`, p.Amount, o.FeeOrderID, o.ID); err != nil {
		return err
	}
	var no int64
	if err := tx.QueryRowContext(ctx, `UPDATE shop_settings SET invoice_no=invoice_no+1 WHERE farm_id=? RETURNING invoice_no`, sh.FarmID).Scan(&no); err != nil {
		return err
	}
	o.Invoice = fmt.Sprintf("INV-%s-%04d", s.Farms.Today(sh.FarmID)[:4], no)
	if _, err := tx.ExecContext(ctx, `INSERT INTO shop_invoices(order_id,farm_id,number,issued_on) VALUES (?,?,?,?)`, o.ID, sh.FarmID, o.Invoice, s.Farms.Today(sh.FarmID)); err != nil {
		return err
	}
	if err := s.event(ctx, tx, o.ID, "payment", "payment", "", farm.FormatMoney(p.Amount, o.Currency)+" received by "+p.Method+" ("+p.Payment+")"); err != nil {
		return err
	}
	if err := s.event(ctx, tx, o.ID, "agent", "invoice", "", o.Invoice+" issued"); err != nil {
		return err
	}
	o.Paid = p.Amount
	if err := s.setStatus(ctx, tx, o, "payment", "paid", ""); err != nil {
		return err
	}
	return s.Farms.Audit(ctx, tx, sh.FarmID, farm.ActorShop, "shop.order", "shop_order", o.ID, o.Number+": "+farm.FormatMoney(o.Total, o.Currency))
}

func moneyLink(p *Pool) (string, string) {
	switch p.Kind {
	case "animal", "batch", "propagation", "houseplant":
		return p.Kind, p.SourceID
	case "eggs", "milk":
		return "species", p.SourceID
	case "crop":
		return "plot", p.SourceID
	case "honey":
		return "apiary", ""
	}
	return "farm", ""
}

// setStatus moves an order on, writes its history and emails the customer.
func (s *Service) setStatus(ctx context.Context, tx *sql.Tx, o *Order, actor, status, note string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET status=?, status_ms=? WHERE id=?`, status, s.ms(), o.ID); err != nil {
		return err
	}
	o.Status = status
	o.StatusLabel = statusLabel(o)
	if err := s.event(ctx, tx, o.ID, actor, "status", status, note); err != nil {
		return err
	}
	if o.Paid == 0 { // never paid: nothing to tell
		return nil
	}
	sh, err := s.shopName(ctx, tx, o.FarmID)
	if err != nil {
		return err
	}
	lines := map[string]string{
		"paid":             "Thank you for your order. We've received " + farm.FormatMoney(o.Paid, o.Currency) + ", and your invoice is attached.",
		"preparing":        "We're getting your order ready.",
		"packed":           "Your order is packed and will leave soon.",
		"out_for_delivery": "Your order is on its way.",
		"delivered":        "Your order has been delivered. Thank you for buying from our farm.",
		"cancelled":        "Your order has been cancelled.",
		"refunded":         "Your order has been cancelled and refunded. Banks usually take 5 to 7 working days.",
	}
	msg := lines[status]
	if o.Mode == "pickup" {
		switch status {
		case "packed":
			msg = "Your order is ready to collect from the farm."
		case "delivered":
			msg = "Your order has been collected. Thank you for buying from our farm."
		}
	}
	if o.Live && status == "preparing" {
		msg = "We're doing the health check before your order leaves."
	}
	body := "Hello " + o.Name + ",\n\n" + msg + "\n"
	if o.SlotOn != "" && (status == "paid" || status == "packed") {
		body += "\n" + map[string]string{"delivery": "Delivery", "pickup": "Pickup"}[o.Mode] + ": " + niceDate(o.SlotOn) + ", " + o.Slot + "\n"
	}
	if text := o.shipText(); text != "" && (status == "out_for_delivery" || status == "delivered") {
		body += "\n" + text
	}
	if status == "paid" {
		if o.Mode == "delivery" {
			body += "\nWe'll deliver to:\n" + strings.Join(o.sendTo(), "\n") + "\n"
		}
		body += "\n"
		for _, i := range o.Items {
			body += o.text(i) + "\n"
		}
		if o.Fee > 0 {
			body += "Delivery: " + farm.FormatMoney(o.Fee, o.Currency) + "\n"
		}
		body += "Total: " + farm.FormatMoney(o.Total, o.Currency) + "\n"
		if rest := o.Total - o.Paid; rest > 0 {
			body += "Still to pay when you collect: " + farm.FormatMoney(rest, o.Currency) + "\n"
		}
		if o.ToWeigh {
			body += "\nWhat is sold by weight is weighed before it leaves. The total then changes to match, and you pay or get back the difference.\n"
		}
		for _, n := range o.Notes {
			body += "\n" + n + "\n"
		}
	}
	if o.say != "" {
		body += "\nFrom the farm: " + o.say + "\n"
	}
	body += "\nFollow your order: " + s.BaseURL + "/order/" + o.ID + "\n\n" + sh
	return s.email(ctx, tx, o.FarmID, o.CustomerID, o.ID, o.Email, "Order "+o.Number+": "+strings.ToLower(o.StatusLabel), body, status == "paid")
}

func (s *Service) shopName(ctx context.Context, q queryer, farmID string) (string, error) {
	var name string
	err := q.QueryRowContext(ctx, `SELECT COALESCE(NULLIF(s.name,''),f.name) FROM farms f LEFT JOIN shop_settings s ON s.farm_id=f.id WHERE f.id=?`, farmID).Scan(&name)
	return name, err
}

// ---------- Staff ----------

// Step is what staff change on an order.
type Step struct {
	Status   string `json:"status"`
	Courier  string `json:"courier"`
	Tracking string `json:"tracking"`
	BillNo   string `json:"bill_no"`
	Note     string `json:"note"`
	Healthy  bool   `json:"healthy"` // the animals passed their check
}

// Advance moves an order one step on, or straight to delivered. What must be true before it leaves is checked either way.
func (s *Service) Advance(ctx context.Context, sh Shop, userID, userName, id string, st Step) (*Order, error) {
	err := s.tx(ctx, sh.FarmID, func(tx *sql.Tx) error {
		o, err := s.order(ctx, tx, id)
		if err != nil {
			return err
		}
		if o.FarmID != sh.FarmID {
			return farm.ErrNotFound
		}
		ok := false
		for _, n := range o.Next {
			ok = ok || n == st.Status
		}
		if !ok {
			return farm.Invalid("this order can't go from %q to that step", o.StatusLabel)
		}
		if o.Live && o.CheckedBy == "" && st.Status != "preparing" {
			if !st.Healthy {
				return farm.Invalid("confirm that the animals passed their health check first")
			}
			if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET checked_by=? WHERE id=?`, userName, id); err != nil {
				return err
			}
			if err := s.event(ctx, tx, id, userName, "note", "", "Health check passed"); err != nil {
				return err
			}
		}
		if st.Status == "out_for_delivery" || st.Status == "delivered" {
			if o.ToWeigh {
				return farm.Invalid("weigh it first: the price is by weight")
			}
			if o.Over > 0 && st.Status == "delivered" {
				return farm.Invalid("it weighed less than was paid for: refund %s first", farm.FormatMoney(o.Over, o.Currency))
			}
			for _, i := range o.Items {
				l, err := s.anyListing(ctx, tx, i.ListingID)
				if err != nil {
					return err
				}
				day, err := s.minHandover(ctx, tx, sh.FarmID, l)
				if err != nil {
					return err
				}
				if day > s.Farms.Today(sh.FarmID) {
					return farm.Invalid("%s is under 8 weeks old: it can leave from %s", i.Title, niceDate(day))
				}
			}
		}
		if st.Status == "delivered" && o.Owed > 0 {
			return farm.Invalid("%s is still to pay: record it first", farm.FormatMoney(o.Owed, o.Currency))
		}
		if p := (Shipment{st.Courier, st.Tracking, st.BillNo}); o.Mode == "delivery" && p != (Shipment{}) {
			p.clean()
			if err := s.saveShipment(ctx, tx, o, p); err != nil {
				return err
			}
		}
		o.say = clip(st.Note, 500)
		if err := s.setStatus(ctx, tx, o, userName, st.Status, st.Note); err != nil {
			return err
		}
		if st.Status == "delivered" {
			for _, fid := range o.farmOrders() {
				if err := s.Farms.SetShopLineStatus(ctx, tx, sh.FarmID, fid, "delivered"); err != nil {
					return err
				}
			}
		}
		return s.Farms.Audit(ctx, tx, sh.FarmID, userID, "shop.order."+st.Status, "shop_order", id, o.Number+": "+o.StatusLabel)
	})
	if err != nil {
		return nil, err
	}
	if st.Status == "delivered" {
		if err := s.ApplySales(ctx, sh); err != nil { // the agent tries again
			s.Log.Error("take sold stock off the farm's records", "err", err)
		}
	}
	return s.order(ctx, s.DB, id)
}

// anyListing reads a listing even after it was taken off the website.
func (s *Service) anyListing(ctx context.Context, q queryer, id string) (*Listing, error) {
	var l *Listing
	err := each(ctx, q, func(scan func(...any) error) (err error) { l, err = scanListing(scan); return err }, `SELECT `+listingCols+` FROM shop_listings l WHERE l.id=?`, id)
	if err != nil {
		return nil, err
	}
	if l == nil {
		return nil, farm.ErrNotFound
	}
	return l, each(ctx, q, func(scan func(...any) error) error {
		var p Part
		err := scan(&p.PoolID, &p.Qty, &p.Kind, &p.Source, &p.Unit)
		l.Parts = append(l.Parts, p)
		return err
	}, `SELECT x.pool_id,x.qty_base,p.kind,p.source_id,p.unit FROM shop_listing_parts x JOIN shop_pools p ON p.id=x.pool_id WHERE x.listing_id=?`, id)
}

func (o *Order) farmOrders() []string {
	var out []string
	for _, i := range o.Items {
		if i.FarmOrderID != "" {
			out = append(out, i.FarmOrderID)
		}
	}
	if o.FeeOrderID != "" {
		out = append(out, o.FeeOrderID)
	}
	return out
}

// lineLink is what an order line's money belongs to on the farm.
func (s *Service) lineLink(ctx context.Context, tx *sql.Tx, i OrderItem) (string, string, error) {
	l, err := s.anyListing(ctx, tx, i.ListingID)
	if err != nil || len(l.Parts) != 1 {
		return "farm", "", err
	}
	link, id := moneyLink(&Pool{Kind: l.Parts[0].Kind, SourceID: l.Parts[0].Source})
	return link, id, nil
}

// TakeBalance records the rest of the price, paid at the farm.
func (s *Service) TakeBalance(ctx context.Context, sh Shop, userID, userName, id, method string) (*Order, error) {
	if method = clip(method, 30); method == "" {
		method = "Cash"
	}
	err := s.tx(ctx, sh.FarmID, func(tx *sql.Tx) error {
		o, err := s.order(ctx, tx, id)
		if err != nil {
			return err
		}
		if o.FarmID != sh.FarmID {
			return farm.ErrNotFound
		}
		if o.Owed <= 0 {
			return farm.Invalid("nothing is left to pay on this order")
		}
		for _, i := range o.Items {
			owed, err := farm.ShopOwed(ctx, tx, i.FarmOrderID)
			if err != nil {
				return err
			}
			if owed <= 0 {
				continue
			}
			link, linkID, err := s.lineLink(ctx, tx, i)
			if err != nil {
				return err
			}
			if err := s.Farms.PayShopLine(ctx, tx, sh.FarmID, sh.OwnerID, sh.Currency, i.FarmOrderID, link, linkID, owed); err != nil {
				return err
			}
		}
		ref := farm.NewID()
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_payments(id,order_id,provider,provider_ref,payment_ref,method,amount_minor,status,created_ms) VALUES (?,?,'farm',?,'',?,?,'paid',?)`, ref, id, ref, method, o.Owed, s.ms()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET paid_minor=paid_minor+? WHERE id=?`, o.Owed, id); err != nil {
			return err
		}
		if err := s.event(ctx, tx, id, userName, "payment", "", farm.FormatMoney(o.Owed, o.Currency)+" received at the farm ("+method+")"); err != nil {
			return err
		}
		return s.Farms.Audit(ctx, tx, sh.FarmID, userID, "shop.balance", "shop_order", id, o.Number+": "+farm.FormatMoney(o.Owed, o.Currency))
	})
	if err != nil {
		return nil, err
	}
	return s.order(ctx, s.DB, id)
}

// Refund gives money back. Refunding everything ends the order; restock puts what it had back on sale.
func (s *Service) Refund(ctx context.Context, sh Shop, userID, userName, id string, amount int64, restock bool, reason string) (*Order, error) {
	if reason = clip(reason, 200); reason == "" {
		return nil, farm.Invalid("say why it is refunded")
	}
	err := s.changed(ctx, sh.FarmID, func(tx *sql.Tx) error {
		o, err := s.order(ctx, tx, id)
		if err != nil {
			return err
		}
		if o.FarmID != sh.FarmID {
			return farm.ErrNotFound
		}
		left := o.Paid - o.Refunded
		if left <= 0 {
			return farm.Invalid("nothing is left to refund on this order")
		}
		if amount <= 0 || amount > left {
			return farm.Invalid("enter an amount up to %s", farm.FormatMoney(left, o.Currency))
		}
		all := amount == left
		if restock && !all {
			return farm.Invalid("stock goes back only when the whole order is refunded")
		}
		type pay struct {
			id   string
			left int64
		}
		var pays []pay
		if err := each(ctx, tx, func(scan func(...any) error) error {
			var p pay
			err := scan(&p.id, &p.left)
			pays = append(pays, p)
			return err
		}, `SELECT p.id, p.amount_minor-COALESCE((SELECT SUM(r.amount_minor) FROM shop_refunds r WHERE r.payment_id=p.id),0) FROM shop_payments p WHERE p.order_id=? AND p.status='paid' ORDER BY p.created_ms DESC`, id); err != nil {
			return err
		}
		todo := amount
		for _, p := range pays {
			if n := min(todo, p.left); n > 0 {
				if _, err := tx.ExecContext(ctx, `INSERT INTO shop_refunds(id,payment_id,order_id,amount_minor,reason,created_ms) VALUES (?,?,?,?,?,?)`, farm.NewID(), p.id, id, n, reason, s.ms()); err != nil {
					return err
				}
				todo -= n
			}
		}
		if todo > 0 {
			return farm.Invalid("the payments on this order don't cover that")
		}
		todo = amount
		if back := min(amount, o.Over); back > 0 && !all {
			if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET over_refunded_minor=over_refunded_minor+? WHERE id=?`, back, id); err != nil {
				return err
			}
			for _, fid := range o.farmOrders() { // from the lines that were paid too much
				owed, err := farm.ShopOwed(ctx, tx, fid)
				if err != nil {
					return err
				}
				if n := min(todo, -owed); n > 0 {
					took, err := s.Farms.RefundShopLine(ctx, tx, sh.FarmID, sh.OwnerID, sh.Currency, fid, n)
					if err != nil {
						return err
					}
					todo -= took
				}
			}
		}
		for _, fid := range o.farmOrders() {
			if todo > 0 {
				took, err := s.Farms.RefundShopLine(ctx, tx, sh.FarmID, sh.OwnerID, sh.Currency, fid, todo)
				if err != nil {
					return err
				}
				todo -= took
			}
			if all {
				if err := s.Farms.SetShopLineStatus(ctx, tx, sh.FarmID, fid, "cancelled"); err != nil {
					return err
				}
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET refunded_minor=refunded_minor+? WHERE id=?`, amount, id); err != nil {
			return err
		}
		if err := s.event(ctx, tx, id, userName, "refund", "", farm.FormatMoney(amount, o.Currency)+" refunded: "+reason); err != nil {
			return err
		}
		if all {
			if err := s.setStatus(ctx, tx, o, userName, "refunded", reason); err != nil {
				return err
			}
			if restock {
				if err := s.giveBack(ctx, tx, sh.FarmID, o); err != nil {
					return err
				}
			}
		} else if err := s.email(ctx, tx, sh.FarmID, o.CustomerID, id, o.Email, "A refund for order "+o.Number, "Hello "+o.Name+",\n\nWe've refunded "+farm.FormatMoney(amount, o.Currency)+" of order "+o.Number+": "+reason+".\n\nBanks usually take 5 to 7 working days.\n\n"+sh.Name, false); err != nil {
			return err
		}
		return s.Farms.Audit(ctx, tx, sh.FarmID, userID, "shop.refund", "shop_order", id, o.Number+": "+farm.FormatMoney(amount, o.Currency)+", "+reason)
	})
	if err != nil {
		return nil, err
	}
	if err := s.SendRefunds(ctx, sh.FarmID); err != nil {
		s.Log.Error("refund", "err", err) // the agent tries again
	}
	return s.order(ctx, s.DB, id)
}

// giveBack puts an order's stock back on sale, and back into the farm's records if it had left them.
func (s *Service) giveBack(ctx context.Context, tx *sql.Tx, farmID string, o *Order) error {
	type sale struct {
		id, pool, kind, source string
		qty                    int64
		applied                bool
	}
	var sales []sale
	if err := each(ctx, tx, func(scan func(...any) error) error {
		var x sale
		err := scan(&x.id, &x.pool, &x.kind, &x.source, &x.qty, &x.applied)
		sales = append(sales, x)
		return err
	}, `SELECT x.id,x.pool_id,p.kind,p.source_id,x.qty_base,x.applied FROM shop_sales x JOIN shop_order_items i ON i.id=x.order_item_id JOIN shop_pools p ON p.id=x.pool_id WHERE i.order_id=? AND x.returned=0`, o.ID); err != nil {
		return err
	}
	for _, x := range sales {
		if x.applied && (x.kind == "animal" || x.kind == "batch") {
			return farm.Invalid("the animals have already left: undo the sale on their own page, then refund without putting stock back")
		}
		if x.applied {
			if err := s.Farms.UnsellForShop(ctx, tx, farmID, x.kind, x.source, "shop-"+x.id, x.qty); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_sales SET returned=1 WHERE id=?`, x.id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_pools SET limit_base=limit_base+? WHERE id=? AND limit_base IS NOT NULL`, x.qty, x.pool); err != nil {
			return err
		}
	}
	return s.event(ctx, tx, o.ID, "agent", "stock", "", "Stock put back on sale")
}

// SendRefunds asks the payment provider for every refund not sent yet.
func (s *Service) SendRefunds(ctx context.Context, farmID string) error {
	type due struct {
		id, payment, provider, ref string
		amount                     int64
	}
	var list []due
	err := each(ctx, s.DB, func(scan func(...any) error) error {
		var d due
		err := scan(&d.id, &d.payment, &d.provider, &d.ref, &d.amount)
		list = append(list, d)
		return err
	}, `SELECT r.id,p.id,p.provider,p.payment_ref,r.amount_minor FROM shop_refunds r JOIN shop_payments p ON p.id=r.payment_id JOIN shop_orders o ON o.id=r.order_id WHERE r.status='due' AND r.tries<20 AND o.farm_id=?`, farmID)
	if err != nil {
		return err
	}
	for _, d := range list {
		ref := "at the farm"
		var err error
		switch d.provider {
		case "farm": // cash: staff hand it back
		case s.Pay.Name():
			ref, err = s.Pay.Refund(ctx, d.ref, d.id, d.amount)
		default:
			err = fmt.Errorf("this was paid with %s, which is not set up now", d.provider)
		}
		if err != nil {
			s.Log.Error("refund", "id", d.id, "err", err)
			if _, err := s.DB.ExecContext(ctx, `UPDATE shop_refunds SET tries=tries+1, error=? WHERE id=?`, clip(err.Error(), 300), d.id); err != nil {
				return err
			}
			continue
		}
		if err := s.Farms.Tx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, `UPDATE shop_refunds SET status='done', provider_ref=?, error='' WHERE id=?`, ref, d.id); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `UPDATE shop_payments SET status='refunded' WHERE id=?1 AND amount_minor<=(SELECT SUM(amount_minor) FROM shop_refunds WHERE payment_id=?1 AND status='done')`, d.payment)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// ApplySales takes what was handed over off the farm's own records: the animal becomes sold, the flock smaller.
// Each has an id of its own, so doing it twice changes nothing.
func (s *Service) ApplySales(ctx context.Context, sh Shop) error {
	type sale struct {
		id, kind, source, number string
		qty, grams               int64
	}
	var list []sale
	err := each(ctx, s.DB, func(scan func(...any) error) error {
		var x sale
		err := scan(&x.id, &x.kind, &x.source, &x.qty, &x.number, &x.grams)
		list = append(list, x)
		return err
	}, `SELECT x.id,p.kind,p.source_id,x.qty_base,o.number,i.weighed_g FROM shop_sales x JOIN shop_order_items i ON i.id=x.order_item_id JOIN shop_orders o ON o.id=i.order_id JOIN shop_pools p ON p.id=x.pool_id
		WHERE o.farm_id=? AND o.status='delivered' AND x.applied=0 AND x.returned=0`, sh.FarmID)
	if err != nil {
		return err
	}
	for _, x := range list {
		note := "Website order " + x.number
		err := error(nil)
		switch x.kind {
		case "animal", "batch":
			var status string
			if x.kind == "animal" {
				_ = s.DB.QueryRowContext(ctx, `SELECT status FROM animals WHERE id=?`, x.source).Scan(&status)
			}
			data := map[string]any{"count": float64(x.qty), "notes": note}
			if x.grams > 0 {
				data["weight_kg"] = float64(x.grams) / 1000
			}
			if status != "sold" { // someone may have recorded the sale by hand
				_, err = s.Farms.RecordEvent(ctx, sh.FarmID, sh.OwnerID, sh.Currency, farm.Event{ID: "shop-" + x.id, SubjectType: x.kind, SubjectID: x.source, Type: "sale", Data: data})
			}
			if err == nil {
				_, err = s.DB.ExecContext(ctx, `UPDATE shop_sales SET applied=1, apply_error='' WHERE id=?`, x.id)
			}
		default:
			err = s.Farms.Tx(ctx, func(tx *sql.Tx) error {
				if x.kind == "propagation" || x.kind == "houseplant" || x.kind == "store" {
					if err := s.Farms.SellForShop(ctx, tx, sh.FarmID, sh.OwnerID, x.kind, x.source, "shop-"+x.id, x.qty, note); err != nil {
						return err
					}
				}
				_, err := tx.ExecContext(ctx, `UPDATE shop_sales SET applied=1, apply_error='' WHERE id=?`, x.id)
				return err
			})
		}
		if err != nil {
			if _, err := s.DB.ExecContext(ctx, `UPDATE shop_sales SET apply_error=? WHERE id=?`, clip(err.Error(), 300), x.id); err != nil {
				return err
			}
		}
	}
	return nil
}
