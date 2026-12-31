package shop

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/farm"
)

var goodDetails = Details{Name: "Meena Test", Email: "meena@example.com", Phone: "98765 43210", Mode: "pickup", AcceptLive: true,
	Address: Address{Line1: "1 Test Street", City: "Testville", Region: "Tamil Nadu", Postcode: "600 001"}}

func (r *rig) shopper() Customer {
	r.Helper()
	c, err := r.s.Register(r.ctx, "f1", "meena@example.com", "Meena Test", "test-password-1")
	r.must(err)
	return c
}

func (r *rig) buy(c Customer, cart string) *Order {
	r.Helper()
	o, _, err := r.s.Checkout(r.ctx, r.sh, c, cart, goodDetails)
	r.must(err)
	return o
}

func (r *rig) pay(o *Order) *Order {
	r.Helper()
	r.must(r.s.PayReturn(r.ctx, o, map[string]string{"result": "paid"}))
	o, err := r.s.FarmOrder(r.ctx, "f1", o.ID)
	r.must(err)
	return o
}

// farmIncome is what the farm's own money page says came in.
func (r *rig) farmIncome() int64 {
	return r.num(`SELECT COALESCE(SUM(amount_minor),0) FROM money_entries WHERE farm_id='f1' AND kind='income' AND voided_at IS NULL`)
}

func TestCheckoutStopsAtExpiredItems(t *testing.T) {
	r := newRig(t)
	a, b := r.item("Carrots", 5), r.item("Beans", 5)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, a.ID, 1))
	r.pass(HoldFor)
	r.must(r.s.Add(r.ctx, r.sh, cart, b.ID, 1))
	_, _, err := r.s.Checkout(r.ctx, r.sh, r.shopper(), cart, goodDetails)
	var late ErrExpired
	if !errors.As(err, &late) || len(late.Items) != 1 || late.Items[0].Listing.Title != "Carrots" {
		t.Fatalf("checkout should name the expired item, got %v", err)
	}
	r.want("no order was made", r.num(`SELECT COUNT(*) FROM shop_orders`), 0)
	r.must(r.s.Readd(r.ctx, r.sh, cart, late.Items[0].ID))
	if _, err := r.s.Guard(r.ctx, r.sh, cart); err != nil {
		t.Fatal("after adding it again checkout should go on:", err)
	}
	r.pass(HoldFor)
	for _, i := range r.view(cart).Items {
		if i.Listing.ID == a.ID {
			r.must(r.s.RemoveItem(r.ctx, "f1", cart, i.ID))
		} else {
			r.must(r.s.Readd(r.ctx, r.sh, cart, i.ID))
		}
	}
	if _, err := r.s.Guard(r.ctx, r.sh, cart); err != nil {
		t.Fatal("after removing it checkout should go on:", err)
	}
}

func TestGuestCartSurvivesSignIn(t *testing.T) {
	r := newRig(t)
	a, b := r.item("Carrots", 5), r.item("Beans", 5)
	c := r.shopper()
	old, _, err := r.s.NewCart(r.ctx, "f1", c.ID)
	r.must(err)
	r.must(r.s.Add(r.ctx, r.sh, old, b.ID, 1))
	guest := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, guest, a.ID, 2))
	ends := r.view(guest).Items[0].ExpiresMS
	r.pass(60e9)
	r.must(r.s.JoinCart(r.ctx, "f1", guest, c.ID))
	v := r.view(guest)
	if len(v.Items) != 2 {
		t.Fatalf("both carts' items should be there: %+v", v.Items)
	}
	for _, i := range v.Items {
		if i.ExpiresMS != ends || i.Expired {
			t.Fatal("signing in must not touch the time left")
		}
	}
	r.want("carrots still held once", r.free(a), 3)
	other, err := r.s.Register(r.ctx, "f1", "ravi@example.com", "Ravi Test", "test-password-2")
	r.must(err)
	if err := r.s.JoinCart(r.ctx, "f1", guest, other.ID); !errors.Is(err, farm.ErrForbidden) {
		t.Fatal("nobody else may take a customer's cart:", err)
	}
}

func TestPaidOrder(t *testing.T) {
	r := newRig(t)
	l := r.item("Carrots", 5)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 2))
	o := r.buy(r.shopper(), cart)

	r.must(r.s.PayReturn(r.ctx, o, map[string]string{"result": "fail"}))
	r.want("a failed payment keeps the cart", int64(len(r.view(cart).Items)), 1)
	r.want("and its hold", r.free(l), 3)

	o = r.pay(o)
	r.pay(o) // told twice
	if o.Status != "paid" || o.Paid != 10000 || o.Invoice != "INV-2026-0001" {
		t.Fatalf("%+v", o)
	}
	r.want("cart is empty", int64(len(r.view(cart).Items)), 0)
	r.want("stock is gone for good", r.free(l), 3)
	r.want("no holds left", r.num(`SELECT COUNT(*) FROM shop_holds`), 0)
	r.want("money in the farm's books, once", r.farmIncome(), 10000)
	r.want("one farm order", r.num(`SELECT COUNT(*) FROM orders WHERE farm_id='f1'`), 1)
	r.want("one email", r.emails("meena@example.com"), 1)

	for _, st := range []string{"preparing", "packed", "delivered"} {
		if _, err := r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, Step{Status: st}); err != nil {
			t.Fatal(st, err)
		}
	}
	r.want("an email each step", r.emails("meena@example.com"), 4)
	r.want("stock unchanged by delivery", r.free(l), 3)
	r.want("farm order delivered", r.num(`SELECT COUNT(*) FROM orders WHERE farm_id='f1' AND status='delivered'`), 1)
}

func TestLatePayment(t *testing.T) {
	r := newRig(t)
	l := r.item("Last pumpkin", 1)
	c := r.shopper()
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 1))
	o := r.buy(c, cart)
	r.pass(HoldFor)
	other := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, other, l.ID, 1))
	o = r.pay(o)
	if o.Status != "cancelled" {
		t.Fatal("the pumpkin is someone else's now:", o.Status)
	}
	r.want("the money went back", r.num(`SELECT COALESCE(SUM(amount_minor),0) FROM shop_refunds WHERE status='done'`), 5000)
	r.want("nothing in the farm's books", r.farmIncome(), 0)
	r.want("the other cart keeps it", int64(len(r.view(other).Items)), 1)

	// Late, but still in stock: it goes through.
	m := r.item("Melon", 1)
	cart2 := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart2, m.ID, 1))
	o2 := r.buy(c, cart2)
	r.pass(HoldFor)
	if o2 = r.pay(o2); o2.Status != "paid" {
		t.Fatal("still in stock, so it should go through:", o2.Status)
	}
}

func TestRefundAndRestock(t *testing.T) {
	r := newRig(t)
	l := r.item("Carrots", 5)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 2))
	o := r.pay(r.buy(r.shopper(), cart))
	o, err := r.s.Refund(r.ctx, r.sh, "u1", "Asha", o.ID, 3000, false, "one was damaged")
	r.must(err)
	if o.Status != "paid" {
		t.Fatal("a part refund doesn't end the order")
	}
	r.want("farm keeps the rest", r.farmIncome(), 7000)
	if _, err := r.s.Refund(r.ctx, r.sh, "u1", "Asha", o.ID, 8000, false, "too much"); err == nil {
		t.Fatal("can't refund more than was paid")
	}
	o, err = r.s.Refund(r.ctx, r.sh, "u1", "Asha", o.ID, 7000, true, "changed their mind")
	r.must(err)
	if o.Status != "refunded" {
		t.Fatal(o.Status)
	}
	r.want("farm keeps nothing", r.farmIncome(), 0)
	r.want("stock is back", r.free(l), 5)
}

func TestAnimalWithDeposit(t *testing.T) {
	r := newRig(t)
	f := r.s.Farms
	dob := "2026-05-01"
	pup, err := f.CreateAnimal(r.ctx, "f1", "u1", "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "dog", Sex: "male", Nickname: "Bolt", DOB: &dob}})
	r.must(err)
	price := int64(500000)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Puppy", Category: "puppies", PriceMinor: &price, DepositMinor: 100000}, []Source{{Kind: "animal", ID: pup.ID, Qty: 1}}, 0)
	r.must(err)
	facts, err := r.s.Facts(r.ctx, r.sh, l)
	r.must(err)
	raw, _ := json.Marshal(facts)
	if !strings.Contains(string(raw), "1 May 2026") || !strings.Contains(string(raw), "Vaccinations") {
		t.Fatal(string(raw))
	}
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 1))
	o := r.pay(r.buy(r.shopper(), cart))
	r.want("deposit paid", o.Paid, 100000)
	r.want("still owed", o.Owed, 400000)
	r.want("off the website", r.free(l), 0)
	waits := func() []Waiting { w, err := r.s.Waiting(r.ctx, "f1"); r.must(err); return w }
	if w := waits(); len(w) != 1 || w[0].Kind != "animal" || w[0].ID != pup.ID || w[0].Qty != 1 || len(w[0].Orders) != 1 || w[0].Orders[0] != o.Number {
		t.Fatalf("sold, and waiting for handover: %+v", w)
	}

	step := func(st Step) error { _, err := r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, st); return err }
	r.must(step(Step{Status: "preparing"}))
	if step(Step{Status: "packed"}) == nil {
		t.Fatal("needs a health check")
	}
	r.must(step(Step{Status: "packed", Healthy: true}))
	if err := step(Step{Status: "delivered"}); err == nil || !strings.Contains(err.Error(), "8 weeks") {
		t.Fatal("too young to leave:", err)
	}
	r.pass(30 * 24 * 3600e9)
	if err := step(Step{Status: "delivered"}); err == nil || !strings.Contains(err.Error(), "still to pay") {
		t.Fatal("the balance comes first:", err)
	}
	_, err = r.s.TakeBalance(r.ctx, r.sh, "u1", "Asha", o.ID, "Cash")
	r.must(err)
	r.want("all the money is in the books", r.farmIncome(), 500000)
	r.must(step(Step{Status: "delivered"}))
	a, err := f.GetAnimal(r.ctx, "f1", pup.ID)
	r.must(err)
	if a.Status != "sold" {
		t.Fatal("the farm's record should say sold, says", a.Status)
	}
	r.want("the sale added no second income", r.farmIncome(), 500000)
	if w := waits(); len(w) != 0 {
		t.Fatalf("handed over, so nothing waits: %+v", w)
	}
}

func TestDeliveryAreas(t *testing.T) {
	r := newRig(t)
	r.must(r.s.SaveDelivery(r.ctx, r.sh, "u1", []Zone{{Prefixes: "600, 601", Fee: 4000, Free: 50000}, {Category: "ornamental", Prefixes: "6", Fee: 9000}}, nil))
	for _, c := range []struct {
		pin, cat string
		want     bool
	}{{"600001", "produce", true}, {"700001", "produce", false}, {"600001", "livestock", false}, {"620001", "ornamental", true}} {
		m, err := r.s.CanDeliver(r.ctx, r.sh, c.pin)
		r.must(err)
		if m[c.cat] != c.want {
			t.Errorf("%s to %s: %v", c.cat, c.pin, m[c.cat])
		}
	}
	if _, err := r.s.CanDeliver(r.ctx, r.sh, "012345"); err == nil {
		t.Error("a PIN code can't begin with 0")
	}
	l := r.item("Carrots", 50)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 1))
	d := goodDetails
	d.Mode = "delivery"
	o, _, err := r.s.Checkout(r.ctx, r.sh, r.shopper(), cart, d)
	r.must(err)
	r.want("total with delivery", o.Total, 9000)
	if o = r.pay(o); o.Status != "paid" {
		t.Fatal(o.Status)
	}
	r.want("delivery fee is in the books too", r.farmIncome(), 9000)
}

func TestAccounts(t *testing.T) {
	r := newRig(t)
	c := r.shopper()
	if _, err := r.s.Register(r.ctx, "f1", "MEENA@example.com", "X", "test-password-9"); !errors.Is(err, ErrTaken) {
		t.Fatal(err)
	}
	if _, err := r.s.Login(r.ctx, "f1", "meena@example.com", "wrong-password"); !errors.Is(err, ErrLogin) {
		t.Fatal(err)
	}
	tok, err := r.s.NewSession(r.ctx, c.ID)
	r.must(err)
	r.must(r.s.AskReset(r.ctx, r.sh, "nobody@example.com")) // says nothing
	r.must(r.s.AskReset(r.ctx, r.sh, "meena@example.com"))
	var body string
	r.must(r.s.DB.QueryRow(`SELECT body FROM shop_emails`).Scan(&body))
	link := strings.Fields(body[strings.Index(body, "/reset?t=")+9:])[0]
	_, err = r.s.Reset(r.ctx, link, "test-password-3")
	r.must(err)
	if _, err := r.s.Reset(r.ctx, link, "test-password-4"); err == nil {
		t.Fatal("a link works once")
	}
	if _, err := r.s.SignedIn(r.ctx, "f1", tok); !errors.Is(err, ErrSignIn) {
		t.Fatal("a reset should sign out other places")
	}
	_, err = r.s.Login(r.ctx, "f1", "meena@example.com", "test-password-3")
	r.must(err)

	// Someone registers another person's email; the real owner then uses Google.
	_, err = r.s.Register(r.ctx, "f1", "ravi@example.com", "Not Ravi", "attacker-pass-1")
	r.must(err)
	_, err = r.s.SignInWith(r.ctx, "f1", "google", Profile{Subject: "g1", Email: "ravi@example.com", EmailVerified: true, Name: "Ravi"})
	r.must(err)
	if _, err := r.s.Login(r.ctx, "f1", "ravi@example.com", "attacker-pass-1"); !errors.Is(err, ErrLogin) {
		t.Fatal("the unproved password must stop working")
	}
	ig, err := r.s.SignInWith(r.ctx, "f1", "instagram", Profile{Subject: "i1", Name: "Insta"})
	r.must(err)
	if ig.Email != "" {
		t.Fatal("Instagram gives no email")
	}
}

func TestRazorpay(t *testing.T) {
	r := newRig(t)
	refunds := map[string]int{}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if id, pw, _ := q.BasicAuth(); id != "rzp_test_x" || pw != "secret" {
			w.WriteHeader(401)
			return
		}
		switch {
		case q.URL.Path == "/v1/orders":
			io.WriteString(w, `{"id":"order_1"}`)
		case strings.HasSuffix(q.URL.Path, "/refund"):
			refunds[q.Header.Get("X-Refund-Idempotency")]++
			io.WriteString(w, `{"id":"rfnd_1"}`)
		default:
			io.WriteString(w, `{"id":"pay_1","order_id":"order_1","amount":5000,"currency":"INR","status":"captured","method":"upi"}`)
		}
	}))
	defer fake.Close()
	r.s.Pay = &Razorpay{KeyID: "rzp_test_x", KeySecret: "secret", WebhookSecret: "hook", URL: fake.URL}
	l := r.item("Carrots", 5)
	cart := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 1))
	o := r.buy(r.shopper(), cart)
	if o.Test {
		t.Fatal("a real provider isn't a test order")
	}
	if err := r.s.PayReturn(r.ctx, o, map[string]string{"razorpay_payment_id": "pay_1", "razorpay_signature": "made-up"}); !errors.Is(err, errSignature) {
		t.Fatal("a made-up payment got through:", err)
	}
	body := []byte(`{"event":"payment.captured","payload":{"payment":{"entity":{"id":"pay_1","order_id":"order_1","amount":5000,"currency":"INR","status":"captured","method":"upi"}}}}`)
	h := http.Header{}
	h.Set("X-Razorpay-Event-Id", "e1")
	h.Set("X-Razorpay-Signature", "wrong")
	if err := r.s.Hook(r.ctx, "razorpay", h, body); !errors.Is(err, errSignature) {
		t.Fatal("a forged webhook got through:", err)
	}
	h.Set("X-Razorpay-Signature", sign("hook", string(body)))
	r.must(r.s.Hook(r.ctx, "razorpay", h, body))
	r.must(r.s.Hook(r.ctx, "razorpay", h, body))
	r.must(r.s.PayReturn(r.ctx, o, map[string]string{"razorpay_payment_id": "pay_1", "razorpay_signature": sign("secret", "order_1|pay_1")}))
	r.want("webhook twice and the page: paid once", r.farmIncome(), 5000)
	_, err := r.s.Refund(r.ctx, r.sh, "u1", "Asha", o.ID, 5000, true, "test")
	r.must(err)
	r.want("one refund sent", int64(len(refunds)), 1)
}

// A phone has the farm's orders but none of the shop's tables: it must not take a payment for a website order.
func TestPhoneLeavesWebsiteOrdersAlone(t *testing.T) {
	r := newRig(t)
	id := farm.ShopOrderPrefix + farm.NewID()
	r.exec(`INSERT INTO orders(id,farm_id,customer,phone,item,category,qty,unit,amount_minor,due_on,notes,created_by,created_at) VALUES (?,'f1','Meena','','Honey','other',1,'',35000,'2026-06-02','Website order W1','u1','now')`, id)
	_, err := r.s.Farms.PayOrder(r.ctx, "f1", "u1", "INR", farm.OrderPayment{ID: farm.NewID(), OrderID: id, AmountMinor: 100, Date: "2026-06-01"})
	if err == nil || !strings.Contains(err.Error(), "Website shop") {
		t.Fatal("a website order was paid from the phone:", err)
	}
}
