package farm

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
)

// Order is something a customer asked for, with what they paid and still owe.
type Order struct {
	ID          string         `json:"id"`
	Customer    string         `json:"customer"`
	Phone       string         `json:"phone"`
	Item        string         `json:"item"`
	Category    string         `json:"category"` // an income category
	Qty         float64        `json:"qty"`
	Unit        string         `json:"unit"`
	AmountMinor int64          `json:"amount_minor"`
	DueOn       string         `json:"due_on"`
	Status      string         `json:"status"` // open | delivered | cancelled
	DeliveredOn string         `json:"delivered_on"`
	Notes       string         `json:"notes"`
	CreatedAt   string         `json:"created_at"`
	Paid        int64          `json:"paid"`
	StockKey    string         `json:"stock_key"` // what it is taken from; "none" = not from stock
	Owed        int64          `json:"owed"`      // 0 for a cancelled order
	Payments    []OrderPayment `json:"payments"`
}

// OrderPayment is money received for an order.
type OrderPayment struct {
	ID          string `json:"id"`
	OrderID     string `json:"order_id"`
	Date        string `json:"date"`
	AmountMinor int64  `json:"amount_minor"`
}

// CustomerDues is what one customer still owes for what was delivered.
type CustomerDues struct {
	Customer string `json:"customer"`
	Phone    string `json:"phone"`
	Owed     int64  `json:"owed"`
	Since    string `json:"since"` // the oldest unpaid delivery
	Orders   int    `json:"orders"`
}

// OrderBook is every order with the dues.
type OrderBook struct {
	Orders    []Order        `json:"orders"`
	Dues      []CustomerDues `json:"dues"`
	TotalOwed int64          `json:"total_owed"`
}

func (s *Store) checkOrder(farmID string, o *Order) error {
	var err error
	if o.Customer = strings.Join(strings.Fields(o.Customer), " "); o.Customer == "" || len([]rune(o.Customer)) > 80 {
		return Invalid("enter the customer's name")
	}
	if o.Item = strings.TrimSpace(o.Item); o.Item == "" || len([]rune(o.Item)) > 80 {
		return Invalid("enter what they ordered")
	}
	if o.Phone, err = cleanPhone(o.Phone); err != nil {
		return err
	}
	if o.Category == "" {
		o.Category = "other"
	}
	if !validCategory("income", o.Category) {
		return Invalid("unknown kind of sale %q", o.Category)
	}
	if o.Qty < 0 || math.IsNaN(o.Qty) || o.Qty > 1e7 {
		return Invalid("enter how much they ordered")
	}
	if o.AmountMinor < 0 || o.AmountMinor > 1e13 {
		return Invalid("enter the price of the order")
	}
	if o.DueOn == "" {
		o.DueOn = s.today(farmID)
	}
	if _, err := ParseDate(o.DueOn); err != nil {
		return err
	}
	o.Unit, o.Notes = clipRunes(strings.TrimSpace(o.Unit), 20), clipRunes(strings.TrimSpace(o.Notes), 500)
	return nil
}

// SaveOrder adds an order, or changes one when o.ID is known.
func (s *Store) SaveOrder(ctx context.Context, farmID, userID string, o Order) (Order, error) {
	if err := s.checkOrder(farmID, &o); err != nil {
		return o, err
	}
	stock, err := s.StockLeft(ctx, s.DB, farmID, o.ID)
	if err != nil {
		return o, err
	}
	if o.StockKey == "" {
		o.StockKey = guessStock(stock, o.Category, o.Item, "", "")
		if _, ok := inStockUnits(o.StockKey, o.Qty, o.Unit); !ok {
			o.StockKey = "" // in bunches or boxes: only the farmer knows how much that is
		}
	}
	if err := s.orderStock(ctx, farmID, &o, stock, o.DueOn <= s.today(farmID)); err != nil {
		return o, err
	}
	if o.ID != "" {
		cur, err := s.order(ctx, farmID, o.ID)
		if err != nil {
			return o, err
		}
		if err := s.fromShop(ctx, o.ID); err != nil {
			return o, err
		}
		if o.AmountMinor < cur.Paid {
			return o, Invalid("they already paid more than that; remove the payment first")
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE orders SET customer=?, phone=?, item=?, category=?, qty=?, unit=?, amount_minor=?, due_on=?, notes=?, stock_key=? WHERE id=? AND farm_id=?`,
			o.Customer, o.Phone, o.Item, o.Category, o.Qty, o.Unit, o.AmountMinor, o.DueOn, o.Notes, o.StockKey, o.ID, farmID); err != nil {
			return o, err
		}
	} else {
		o.ID = NewID()
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO orders(id,farm_id,customer,phone,item,category,qty,unit,amount_minor,due_on,notes,stock_key,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			o.ID, farmID, o.Customer, o.Phone, o.Item, o.Category, o.Qty, o.Unit, o.AmountMinor, o.DueOn, o.Notes, o.StockKey, userID, s.stamp()); err != nil {
			return o, err
		}
	}
	if err := s.Audit(ctx, s.DB, farmID, userID, "order.save", "order", o.ID, o.Customer); err != nil {
		return o, err
	}
	return s.order(ctx, farmID, o.ID)
}

// orderStock checks what an order is taken from. leaves says that it goes now, so there must be enough.
func (s *Store) orderStock(ctx context.Context, farmID string, o *Order, stock []StockLeft, leaves bool) error {
	if o.StockKey == "" || o.StockKey == noStock {
		return nil
	}
	if !validStockKey(o.StockKey, stock) {
		if leaves {
			return ask(ctx, "Nothing is logged to take this order from. Save it anyway?")
		}
		return nil
	}
	n, ok := inStockUnits(o.StockKey, o.Qty, o.Unit)
	if !ok {
		return Invalid("enter how much in %s, so it can be taken from your stock, or choose Not from stock", map[string]string{"egg": "eggs", "litre": "litres", "kg": "kg"}[stockUnit(o.StockKey)])
	}
	o.Qty = n
	if u := stockUnit(o.StockKey); n != 0 {
		o.Unit = map[string]string{"egg": "eggs", "litre": "litres", "kg": "kg"}[u]
	}
	if n == 0 {
		return ask(ctx, "No amount is filled in, so nothing is taken from your stock. Save it anyway?")
	}
	if !leaves {
		return nil
	}
	return s.enough(ctx, stock, o.StockKey, n)
}

func (s *Store) order(ctx context.Context, farmID, id string) (Order, error) {
	list, err := s.orders(ctx, farmID, id)
	if err != nil {
		return Order{}, err
	}
	if len(list) == 0 {
		return Order{}, ErrNotFound
	}
	return list[0], nil
}

func (s *Store) orders(ctx context.Context, farmID, id string) ([]Order, error) {
	q, args := `SELECT id,customer,phone,item,category,qty,unit,amount_minor,due_on,status,delivered_on,notes,stock_key,created_at FROM orders WHERE farm_id=?`, []any{farmID}
	if id != "" {
		q, args = q+` AND id=?`, append(args, id)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY status<>'open', CASE status WHEN 'open' THEN due_on END, created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	out, at := []Order{}, map[string]int{}
	for rows.Next() {
		o := Order{Payments: []OrderPayment{}}
		if err := rows.Scan(&o.ID, &o.Customer, &o.Phone, &o.Item, &o.Category, &o.Qty, &o.Unit, &o.AmountMinor, &o.DueOn, &o.Status, &o.DeliveredOn, &o.Notes, &o.StockKey, &o.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		at[o.ID] = len(out)
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	pays, err := s.DB.QueryContext(ctx, `SELECT id,order_id,date,amount_minor FROM order_payments WHERE farm_id=? AND voided_at IS NULL ORDER BY date, created_at`, farmID)
	if err != nil {
		return nil, err
	}
	defer pays.Close()
	for pays.Next() {
		var p OrderPayment
		if err := pays.Scan(&p.ID, &p.OrderID, &p.Date, &p.AmountMinor); err != nil {
			return nil, err
		}
		if i, ok := at[p.OrderID]; ok {
			out[i].Payments = append(out[i].Payments, p)
			out[i].Paid += p.AmountMinor
		}
	}
	for i := range out {
		if out[i].Status != "cancelled" {
			out[i].Owed = max(0, out[i].AmountMinor-out[i].Paid)
		}
	}
	return out, pays.Err()
}

// Orders is the order book: open orders by the day they are due, then the rest, and what each customer owes.
func (s *Store) Orders(ctx context.Context, farmID string) (OrderBook, error) {
	book := OrderBook{Dues: []CustomerDues{}}
	var err error
	if book.Orders, err = s.orders(ctx, farmID, ""); err != nil {
		return book, err
	}
	dues := map[string]*CustomerDues{}
	for _, o := range book.Orders {
		if o.Status != "delivered" || o.Owed <= 0 {
			continue // what isn't delivered yet isn't owed yet
		}
		k := strings.ToLower(o.Customer)
		d := dues[k]
		if d == nil {
			d = &CustomerDues{Customer: o.Customer, Since: o.DeliveredOn}
			dues[k] = d
		}
		if d.Phone == "" {
			d.Phone = o.Phone
		}
		d.Since = min(d.Since, o.DeliveredOn)
		d.Owed += o.Owed
		d.Orders++
		book.TotalOwed += o.Owed
	}
	for _, d := range dues {
		book.Dues = append(book.Dues, *d)
	}
	sort.Slice(book.Dues, func(i, j int) bool {
		if book.Dues[i].Since != book.Dues[j].Since {
			return book.Dues[i].Since < book.Dues[j].Since
		}
		return book.Dues[i].Customer < book.Dues[j].Customer
	})
	return book, nil
}

// SetOrderStatus marks an order delivered, cancelled or open again.
func (s *Store) SetOrderStatus(ctx context.Context, farmID, userID, id, status, day string) (Order, error) {
	o, err := s.order(ctx, farmID, id)
	if err != nil {
		return o, err
	}
	if err := s.fromShop(ctx, id); err != nil {
		return o, err
	}
	switch status {
	case "delivered":
		if day == "" {
			day = s.today(farmID)
		}
		if _, err := ParseDate(day); err != nil {
			return o, err
		}
		if day > addDays(s.today(farmID), 1) {
			return o, Invalid("the date can't be in the future")
		}
		stock, err := s.StockLeft(ctx, s.DB, farmID, id)
		if err != nil {
			return o, err
		}
		if o.StockKey == "" { // logged only after the order was written down
			o.StockKey = guessStock(stock, o.Category, o.Item, "", "")
			if _, ok := inStockUnits(o.StockKey, o.Qty, o.Unit); !ok {
				o.StockKey = ""
			}
		}
		if err := s.orderStock(ctx, farmID, &o, stock, true); err != nil {
			return o, err
		}
	case "cancelled":
		if o.Paid > 0 {
			return o, Invalid("they already paid for this order; remove the payment first")
		}
		day = ""
	case "open":
		day = ""
	default:
		return o, Invalid("an order is open, delivered or cancelled")
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE orders SET status=?, delivered_on=?, stock_key=?, qty=?, unit=? WHERE id=? AND farm_id=?`, status, day, o.StockKey, o.Qty, o.Unit, id, farmID); err != nil {
		return o, err
	}
	if err := s.Audit(ctx, s.DB, farmID, userID, "order."+status, "order", id, o.Customer); err != nil {
		return o, err
	}
	return s.order(ctx, farmID, id)
}

// PayOrder records money received for an order, and the same amount as income.
func (s *Store) PayOrder(ctx context.Context, farmID, userID, currency string, p OrderPayment) (Order, error) {
	o, err := s.order(ctx, farmID, p.OrderID)
	if err != nil {
		return o, err
	}
	if err := s.fromShop(ctx, p.OrderID); err != nil {
		return o, err
	}
	if p.ID == "" {
		p.ID = NewID()
	}
	for _, x := range o.Payments {
		if x.ID == p.ID {
			return o, nil // sent twice
		}
	}
	if o.Status == "cancelled" {
		return o, Invalid("this order was cancelled")
	}
	if p.AmountMinor <= 0 {
		return o, Invalid("enter the amount received")
	}
	if p.AmountMinor > o.Owed {
		return o, Invalid("that is more than the %s still to pay", FormatMoney(o.Owed, currency))
	}
	if p.Date == "" {
		p.Date = s.today(farmID)
	}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		m, err := s.insertMoney(ctx, tx, farmID, userID, MoneyEntry{Kind: "income", Category: o.Category, AmountMinor: p.AmountMinor, Currency: currency, Date: p.Date, Description: o.Item + ": " + o.Customer})
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO order_payments(id,farm_id,order_id,date,amount_minor,money_entry_id,created_by,created_at) VALUES (?,?,?,?,?,?,?,?)`,
			p.ID, farmID, p.OrderID, p.Date, p.AmountMinor, m.ID, userID, s.stamp()); err != nil {
			return err
		}
		return s.Audit(ctx, tx, farmID, userID, "order.pay", "order", p.OrderID, p.ID)
	})
	if err != nil {
		return o, err
	}
	return s.order(ctx, farmID, p.OrderID)
}

// VoidOrderPayment takes back a payment entered by mistake.
func (s *Store) VoidOrderPayment(ctx context.Context, farmID, userID, id string) error {
	var order string
	if err := s.DB.QueryRowContext(ctx, `SELECT order_id FROM order_payments WHERE id=? AND farm_id=?`, id, farmID).Scan(&order); err == nil {
		if err := s.fromShop(ctx, order); err != nil {
			return err
		}
	}
	return s.voidPayment(ctx, "order_payments", "order.unpay", farmID, userID, id)
}

// orderReminders tells of orders to deliver and money owed for more than two weeks.
func (s *Store) orderReminders(ctx context.Context, farmID string, add func(Reminder)) error {
	book, err := s.Orders(ctx, farmID)
	if err != nil {
		return err
	}
	today := s.today(farmID)
	for _, o := range book.Orders {
		if o.Status == "open" && daysBetween(today, o.DueOn) <= 1 {
			level, what := "info", o.Item
			if o.DueOn < today {
				level = "warn"
			}
			if o.Qty > 0 {
				what = strings.TrimSpace(strconvFloat(o.Qty)+" "+o.Unit) + " " + o.Item
			}
			add(Reminder{Kind: "order_due", Level: level, Date: o.DueOn, Title: "Order for " + o.Customer + ": " + what, SubjectType: "order", SubjectID: o.ID})
		}
	}
	for _, d := range book.Dues {
		if days := daysBetween(d.Since, today); days >= 14 {
			add(Reminder{Kind: "dues", Level: "info", Date: today, Title: fmt.Sprintf("%s still owes you for an order from %d days ago", d.Customer, days), SubjectType: "order"})
		}
	}
	return nil
}
