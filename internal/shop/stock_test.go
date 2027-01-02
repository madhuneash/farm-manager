package shop

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
)

type rig struct {
	*testing.T
	s   *Service
	sh  Shop
	ctx context.Context
	now time.Time
	mu  sync.Mutex
}

// newRig is a made-up farm with an open shop, on a real file so several connections can compete.
// livePay works like the test page, under another name.
type livePay struct{ Sandbox }

func (livePay) Name() string { return "live" }

func newRig(t *testing.T) *rig {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "farm.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	r := &rig{T: t, ctx: context.Background(), now: time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)}
	f := farm.New(conn)
	f.Now = func() time.Time { r.mu.Lock(); defer r.mu.Unlock(); return r.now }
	r.s = New(f)
	r.s.Pay = livePay{} // counts as real money; the tests about test orders change it
	r.unlock()
	r.exec(`INSERT INTO users(id,email,name,password_hash,created_at) VALUES ('u1','owner@example.com','Asha','x','now')`)
	r.exec(`INSERT INTO farms(id,name,country,currency,created_at) VALUES ('f1','Green Test Farm','IN','INR','now')`)
	r.exec(`INSERT INTO farm_members(farm_id,user_id,role) VALUES ('f1','u1','owner')`)
	for _, sp := range []string{"cow", "goat", "chicken", "dog"} {
		if err := f.SetSpecies(r.ctx, "f1", "u1", sp, true, "", nil); err != nil {
			t.Fatal(err)
		}
	}
	if r.sh, err = r.s.SaveSettings(r.ctx, "f1", "u1", "Green Test Shop", true, Settings{DogBreederReg: "TEST-1"}); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *rig) exec(q string, a ...any) {
	r.Helper()
	if _, err := r.s.DB.Exec(q, a...); err != nil {
		r.Fatal(err)
	}
}

func (r *rig) must(err error) {
	r.Helper()
	if err != nil {
		r.Fatal(err)
	}
}

func (r *rig) pass(d time.Duration) { r.mu.Lock(); r.now = r.now.Add(d); r.mu.Unlock() }

func (r *rig) num(q string, a ...any) (n int64) {
	r.Helper()
	r.must(r.s.DB.QueryRow(q, a...).Scan(&n))
	return n
}

func (r *rig) item(title string, stock int64) *Listing {
	r.Helper()
	price := int64(5000)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: title, Category: "produce", PriceMinor: &price}, []Source{{Kind: "manual", Unit: "piece", Qty: 1}}, stock)
	r.must(err)
	return l
}

func (r *rig) cart() string {
	r.Helper()
	id, _, err := r.s.NewCart(r.ctx, "f1", "")
	r.must(err)
	return id
}

func (r *rig) free(l *Listing) int64 {
	r.Helper()
	got, err := r.s.Listing(r.ctx, r.sh, l.ID)
	r.must(err)
	return got.Available
}

func (r *rig) want(what string, got, want int64) {
	r.Helper()
	if got != want {
		r.Fatalf("%s: got %d, want %d", what, got, want)
	}
}

func (r *rig) view(cart string) Cart {
	r.Helper()
	c, err := r.s.Cart(r.ctx, r.sh, cart)
	r.must(err)
	return c
}

func (r *rig) emails(to string) int64 {
	r.Helper()
	n := int64(0)
	for _, m := range r.mails() {
		if m.To == to {
			n++
		}
	}
	return n
}

func TestManyBuyersOneItem(t *testing.T) {
	r := newRig(t)
	l := r.item("Last coconut", 1)
	const n = 25
	carts := make([]string, n)
	for i := range carts {
		carts[i] = r.cart()
	}
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range carts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = r.s.Add(r.ctx, r.sh, carts[i], l.ID, 1)
		}()
	}
	close(start)
	wg.Wait()
	won := 0
	for _, err := range errs {
		var out errStock
		switch {
		case err == nil:
			won++
		case !errors.As(err, &out):
			t.Fatalf("the losers should hear it sold out, got %v", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d carts got the last one", won)
	}
	r.want("held", r.num(`SELECT SUM(qty_base) FROM shop_holds`), 1)
}

// Two programs on the same file, each with its own connection, can't both take the last one either.
func TestTwoProgramsOneItem(t *testing.T) {
	r := newRig(t)
	var path, a, b string
	r.must(r.s.DB.QueryRow(`PRAGMA database_list`).Scan(&a, &b, &path))
	conn, err := db.Open(path)
	r.must(err)
	defer conn.Close()
	other := New(farm.New(conn))
	other.Now, other.Farms.Now = r.s.Now, r.s.Farms.Now
	for round := range 15 {
		l := r.item("Round "+itoa(int64(round)), 1)
		c1, c2 := r.cart(), r.cart()
		var e1, e2 error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); e1 = r.s.Add(r.ctx, r.sh, c1, l.ID, 1) }()
		go func() { defer wg.Done(); e2 = other.Add(r.ctx, r.sh, c2, l.ID, 1) }()
		wg.Wait()
		if (e1 == nil) == (e2 == nil) {
			t.Fatalf("round %d: exactly one should win: %v / %v", round, e1, e2)
		}
	}
}

func TestHoldRunsOut(t *testing.T) {
	r := newRig(t)
	l := r.item("Tomatoes", 5)
	mine := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, mine, l.ID, 3))
	r.want("free after adding", r.free(l), 2)
	first := r.view(mine).Items[0].ExpiresMS
	r.want("20 minutes", first-r.s.ms(), 20*60*1000)

	r.pass(10 * time.Minute)
	r.must(r.s.Add(r.ctx, r.sh, mine, l.ID, 1))
	if r.view(mine).Items[0].ExpiresMS != first {
		t.Fatal("adding one more must not restart the clock")
	}
	r.pass(10*time.Minute - time.Millisecond)
	r.want("free just before", r.free(l), 1)
	r.pass(time.Millisecond)
	r.want("free on the dot, before any clean-up", r.free(l), 5)
	c := r.view(mine)
	if len(c.Items) != 1 || !c.Items[0].Expired || c.Total != 0 {
		t.Fatalf("the item should stay, expired and not counted: %+v", c)
	}
	if n, err := r.s.Sweep(r.ctx, "f1"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	r.want("free after the clean-up", r.free(l), 5)

	r.must(r.s.Readd(r.ctx, r.sh, mine, c.Items[0].ID))
	c = r.view(mine)
	if c.Items[0].Expired || c.Items[0].ExpiresMS-r.s.ms() != HoldFor.Milliseconds() {
		t.Fatal("re-adding should give a fresh 20 minutes")
	}
	r.want("free after re-adding", r.free(l), 1)

	r.pass(HoldFor)
	other := r.cart()
	r.must(r.s.Add(r.ctx, r.sh, other, l.ID, 2))
	err := r.s.Readd(r.ctx, r.sh, mine, c.Items[0].ID)
	var out errStock
	if !errors.As(err, &out) || out.Left != 3 {
		t.Fatalf("should say 3 are left, got %v", err)
	}
	if !r.view(mine).Items[0].Expired {
		t.Fatal("a failed re-add must leave the item as it was")
	}
}

func TestAwaitingPaymentOnlyWhenSoldOut(t *testing.T) {
	r := newRig(t)
	l := r.item("Honey", 3)
	a, b := r.cart(), r.cart()
	awaiting := func(cart string) int64 {
		got, err := r.s.Listing(r.ctx, r.sh, l.ID)
		r.must(err)
		n, err := r.s.AwaitingPayment(r.ctx, got, cart)
		r.must(err)
		return n
	}
	r.must(r.s.Add(r.ctx, r.sh, a, l.ID, 2))
	r.want("one still free: nothing said", awaiting(b), 0)
	r.must(r.s.Add(r.ctx, r.sh, b, l.ID, 1))
	r.want("sold out, seen by someone else", awaiting(""), 3)
	r.want("your own don't count", awaiting(a), 1)
	r.pass(HoldFor)
	r.want("back in stock", awaiting(""), 0)
}

func TestBackInStockEmails(t *testing.T) {
	r := newRig(t)
	l := r.item("Eggs", 1)
	if err := r.s.Wait(r.ctx, r.sh, l.ID, "early@example.com"); err == nil {
		t.Fatal("no need to wait for something in stock")
	}
	r.must(r.s.Add(r.ctx, r.sh, r.cart(), l.ID, 1))
	r.must(r.s.Wait(r.ctx, r.sh, l.ID, "Meena@Example.com"))
	r.must(r.s.Wait(r.ctx, r.sh, l.ID, "meena@example.com"))
	r.want("asked twice, kept once", r.num(`SELECT COUNT(*) FROM shop_waitlist`), 1)
	r.pass(HoldFor)
	_, err := r.s.Sweep(r.ctx, "f1")
	r.must(err)
	r.want("told when the hold ran out", r.emails("meena@example.com"), 1)
	var body string
	body = r.mails()[0].Body
	if !strings.Contains(body, "/unsubscribe?t=") {
		t.Fatal("no unsubscribe link")
	}

	// A restock by hand in Farm Manager.
	zero, ten := int64(0), int64(10)
	r.must(r.s.SetStock(r.ctx, "f1", "u1", l.ID, &zero, ""))
	r.must(r.s.Wait(r.ctx, r.sh, l.ID, "ravi@example.com"))
	r.must(r.s.SetStock(r.ctx, "f1", "u1", l.ID, &ten, "new trays"))
	r.want("told after the restock", r.emails("ravi@example.com"), 1)
	r.want("told only once", r.emails("meena@example.com"), 1)
	r.want("in the activity log", r.num(`SELECT COUNT(*) FROM audit_log WHERE action='shop.stock' AND user_id='u1' AND detail LIKE 'Eggs: 0 → 10 (new trays)'`), 1)

	r.must(r.s.SetStock(r.ctx, "f1", "u1", l.ID, &zero, ""))
	r.must(r.s.Wait(r.ctx, r.sh, l.ID, "gone@example.com"))
	var tok string
	v, _ := r.s.open()
	r.must(r.s.DB.QueryRow(`SELECT token FROM shop_waitlist WHERE email_find=?`, v.Find("f1", "gone@example.com")).Scan(&tok))
	r.must(r.s.Unwait(r.ctx, tok))
	r.must(r.s.SetStock(r.ctx, "f1", "u1", l.ID, &ten, ""))
	r.want("unsubscribed", r.emails("gone@example.com"), 0)
}

func TestStockFollowsTheFarm(t *testing.T) {
	r := newRig(t)
	f := r.s.Farms
	price := int64(100000)
	cow, err := f.CreateAnimal(r.ctx, "f1", "u1", "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female", Nickname: "Lakshmi"}})
	r.must(err)
	l, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Cow", Category: "livestock", PriceMinor: &price}, []Source{{Kind: "animal", ID: cow.ID, Qty: 1}}, 0)
	r.must(err)
	r.want("one cow", r.free(l), 1)
	for _, st := range []string{"quarantine", "sick"} {
		_, err = f.RecordEvent(r.ctx, "f1", "u1", "INR", farm.Event{SubjectType: "animal", SubjectID: cow.ID, Type: "status", Data: map[string]any{"status": st}})
		r.must(err)
		r.want(st, r.free(l), 0)
	}
	_, err = f.RecordEvent(r.ctx, "f1", "u1", "INR", farm.Event{SubjectType: "animal", SubjectID: cow.ID, Type: "status", Data: map[string]any{"status": "active"}})
	r.must(err)
	r.want("well again", r.free(l), 1)

	// Milk: 10 litres today sell as 20 half-litre packs; the day it is 3 days old none is left.
	milk := func(day string, qty float64) farm.EventResult {
		e, err := f.RecordEvent(r.ctx, "f1", "u1", "INR", farm.Event{SubjectType: "animal", SubjectID: cow.ID, Type: "production", Date: day, Data: map[string]any{"product": "milk", "qty": qty}})
		r.must(err)
		return e
	}
	m, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Milk", Category: "dairy", UnitLabel: "500 ml", PriceMinor: &price}, []Source{{Kind: "milk", ID: "cow", Qty: 500}}, 0)
	r.must(err)
	milk("2026-06-01", 10)
	r.want("packs of milk", r.free(m), 20)
	litre, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Milk, 1 litre", Category: "dairy", UnitLabel: "1 litre", PriceMinor: &price}, []Source{{Kind: "milk", ID: "cow", Qty: 1000}}, 0)
	r.must(err)
	r.must(r.s.Add(r.ctx, r.sh, r.cart(), litre.ID, 4))
	r.want("both sizes share the milk", r.free(m), 12)
	r.pass(3 * 24 * time.Hour)
	r.want("too old", r.free(m), 0)

	// After medicine, milk is logged but not sold.
	p, err := f.AddHealthProduct(r.ctx, "f1", "u1", farm.HealthProduct{Name: "Test antibiotic", Kind: "medicine", WithdrawalMilkDays: 5})
	r.must(err)
	_, err = f.RecordEvent(r.ctx, "f1", "u1", "INR", farm.Event{SubjectType: "animal", SubjectID: cow.ID, Type: "treatment", Date: "2026-06-04", Data: map[string]any{"product_id": p.ID}})
	r.must(err)
	milk("2026-06-04", 8)
	r.want("under withdrawal", r.free(m), 0)

	// A flock, with a limit on how many are for sale.
	b, err := f.CreateBatch(r.ctx, "f1", "u1", "INR", farm.NewBatch{Batch: farm.Batch{SpeciesID: "chicken", Stage: "layer", LiveCount: 40, StartDate: "2026-01-01"}})
	r.must(err)
	h, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Country chicken", Category: "poultry", PriceMinor: &price}, []Source{{Kind: "batch", ID: b.ID, Qty: 1}}, 0)
	r.must(err)
	r.want("the flock", r.free(h), b64(b.LiveCount))
	five := int64(5)
	r.must(r.s.SetStock(r.ctx, "f1", "u1", h.ID, &five, ""))
	r.want("limited", r.free(h), 5)
	r.must(r.s.SetStock(r.ctx, "f1", "u1", h.ID, nil, ""))
	r.want("all again", r.free(h), b64(b.LiveCount))
}

func b64(n int) int64 { return int64(n) }

func TestLotsSellOldestFirst(t *testing.T) {
	in := func() []lot { return []lot{{"2026-06-01", 10}, {"2026-06-03", 10}} }
	for _, c := range []struct {
		name  string
		out   []lot
		shelf int
		today string
		want  int64
	}{
		{"nothing sold", nil, 2, "2026-06-03", 20},
		{"first lot too old", nil, 2, "2026-06-04", 10},
		{"sold from the old lot", []lot{{"2026-06-02", 6}}, 2, "2026-06-04", 10},
		{"sold across both", []lot{{"2026-06-03", 12}}, 2, "2026-06-04", 8},
		{"never spoils", []lot{{"2026-06-03", 12}}, 0, "2027-06-04", 8},
		{"sold before it was logged", []lot{{"2026-05-30", 3}}, 0, "2026-06-04", 17},
	} {
		if got, _, _ := left(in(), c.out, c.shelf, c.today); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestBoxFollowsItsParts(t *testing.T) {
	r := newRig(t)
	a, b := r.item("Carrots", 10), r.item("Beans", 3)
	price := int64(20000)
	box, err := r.s.Create(r.ctx, r.sh, "u1", Listing{Title: "Farm box", Category: "bundle", PriceMinor: &price},
		[]Source{{PoolID: a.Parts[0].PoolID, Qty: 2}, {PoolID: b.Parts[0].PoolID, Qty: 1}}, 0)
	r.must(err)
	r.want("boxes", r.free(box), 3)
	r.must(r.s.Add(r.ctx, r.sh, r.cart(), box.ID, 2))
	r.want("carrots left", r.free(a), 6)
	r.want("beans left", r.free(b), 1)
}
