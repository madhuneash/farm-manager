package shop

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/vault"
)

func (r *rig) unlock() *vault.Vault {
	r.Helper()
	v, err := vault.New()
	r.must(err)
	r.must(r.s.UseVault(r.ctx, v))
	return v
}

// mails is the outbox as it was written, private links included, oldest first.
func (r *rig) mails() (out []Email) {
	r.Helper()
	var ids, who []string
	r.must(each(r.ctx, r.s.DB, func(scan func(...any) error) error {
		var m Email
		var id, c string
		err := scan(&id, &c, &m.To, &m.Subject, &m.Body)
		out, ids, who = append(out, m), append(ids, id), append(who, mailOwner("f1", c))
		return err
	}, `SELECT id,customer_id,recipient,subject,body FROM shop_emails ORDER BY created_ms,rowid`))
	ks := r.s.keyring(r.s.DB)
	for i := range out {
		k, err := ks.of(r.ctx, who[i])
		r.must(err)
		r.must(openAll(k, "shop_emails", ids[i], "recipient", &out[i].To, "body", &out[i].Body))
	}
	return out
}

func (r *rig) mailsSaying(words ...string) (n int64) {
	for _, m := range r.mails() {
		all := true
		for _, w := range words {
			all = all && strings.Contains(m.Body, w)
		}
		if all {
			n++
		}
	}
	return n
}

// secrets are the made-up customer's details. None may be readable anywhere in the database file.
var secrets = []string{"meena", "98765", "43210", "test street", "testville", "600001", "other lane", "leave it by the gate"}

// readable looks through every byte of the database file and its log.
func (r *rig) readable() (found []string) {
	r.Helper()
	var file string
	r.must(r.s.DB.QueryRow(`SELECT file FROM pragma_database_list WHERE name='main'`).Scan(&file))
	var all []byte
	for _, f := range []string{file, file + "-wal"} {
		raw, err := os.ReadFile(f)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			r.Fatal(err)
		}
		all = append(all, raw...)
	}
	all = bytes.ToLower(all)
	for _, s := range secrets {
		if bytes.Contains(all, []byte(s)) {
			found = append(found, s)
		}
	}
	return found
}

// bought is a customer with a delivered order, with every kind of detail filled in.
func (r *rig) bought(price int64) (Customer, *Order, *Listing) {
	r.Helper()
	l, c, cart := r.item("Honey", 10), r.shopper(), r.cart()
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 2))
	d := goodDetails
	d.Note = "Leave it by the gate"
	o, _, err := r.s.Checkout(r.ctx, r.sh, c, cart, d)
	r.must(err)
	o = r.pay(o)
	r.must(r.s.SaveMine(r.ctx, r.sh, c, MyDetails{Name: "Meena Test", Phone: "9876543210", Address: goodDetails.Address, Billing: &Address{Line1: "9 Other Lane", City: "Testville", Postcode: "600001"}}))
	return c, o, l
}

func (r *rig) deliver(o *Order) {
	r.Helper()
	for _, st := range []string{"preparing", "packed", "delivered"} {
		_, err := r.s.Advance(r.ctx, r.sh, "u1", "Asha", o.ID, Step{Status: st})
		r.must(err)
	}
	r.must(r.s.ApplySales(r.ctx, r.sh))
}

func TestNothingPersonalIsReadable(t *testing.T) {
	r := newRig(t)
	c, o, _ := r.bought(0)
	r.must(r.s.AskReset(r.ctx, r.sh, "MEENA@example.com"))
	r.pass(50 * time.Hour)
	r.must(r.s.Tick(r.ctx)) // alerts
	if f := r.readable(); len(f) > 0 {
		t.Fatalf("readable in the database: %v", f)
	}
	// And all of it is there for who may see it.
	got, err := r.s.FarmOrder(r.ctx, "f1", o.ID)
	r.must(err)
	if got.Name != "Meena Test" || got.Phone != "+919876543210" || got.Email != "meena@example.com" || got.Address.Line1 != "1 Test Street" || got.Note != "Leave it by the gate" {
		t.Fatalf("%+v", got)
	}
	me, err := r.s.Login(r.ctx, "f1", "Meena@Example.com", "test-password-1")
	r.must(err)
	if me.ID != c.ID || me.Billing == nil || me.Billing.Line1 != "9 Other Lane" || me.Billing.Name != "Meena Test" || !me.HasPassword {
		t.Fatalf("%+v %+v", me, me.Billing)
	}
	if _, err := r.s.Register(r.ctx, "f1", "MEENA@example.com", "Someone", "test-password-2"); !errors.Is(err, ErrTaken) {
		t.Fatal("one account for each email: ", err)
	}
	buyers, err := r.s.Farms.Buyers(r.ctx, "f1", "meena")
	r.must(err)
	if len(buyers) != 1 || buyers[0].Phone != "+919876543210" {
		t.Fatalf("%+v", buyers)
	}
	r.want("the farm's order book has the number", r.num(`SELECT COUNT(*) FROM orders WHERE customer='Website order '||? AND phone=''`, o.Number), 1)
}

func TestPasswordsMoveToArgon2(t *testing.T) {
	r := newRig(t)
	c := r.shopper()
	old, err := bcrypt.GenerateFromPassword([]byte("test-password-1"), bcrypt.MinCost)
	r.must(err)
	r.exec(`UPDATE shop_customers SET password_hash=? WHERE id=?`, string(old), c.ID)
	if _, err := r.s.Login(r.ctx, "f1", "meena@example.com", "wrong-password"); !errors.Is(err, ErrLogin) {
		t.Fatal(err)
	}
	r.want("a wrong password changes nothing", r.num(`SELECT COUNT(*) FROM shop_customers WHERE password_hash LIKE '$2%'`), 1)
	for range 2 {
		_, err = r.s.Login(r.ctx, "f1", "meena@example.com", "test-password-1")
		r.must(err)
		r.want("replaced", r.num(`SELECT COUNT(*) FROM shop_customers WHERE password_hash LIKE '$argon2id$%'`), 1)
	}
}

// TestOldRecordsAreEncrypted opens a shop as an earlier version left it: everything readable.
func TestOldRecordsAreEncrypted(t *testing.T) {
	r := newRig(t)
	c, o, l := r.bought(0)
	v, _ := r.s.open()
	before, err := r.s.FarmOrder(r.ctx, "f1", o.ID)
	r.must(err)
	mails := r.mails()
	// Undo the encryption by hand.
	addr, _ := json.Marshal(before.Address)
	r.exec(`UPDATE shop_customers SET email='meena@example.com',name='Meena Test',phone='+919876543210',email_find=''`)
	r.exec(`UPDATE shop_addresses SET line1='1 Test Street',line2='',city='Testville',region='Tamil Nadu',postcode='600001',name='',phone='',billing='{"line1":"9 Other Lane","city":"Testville","postcode":"600001"}'`)
	r.exec(`UPDATE shop_orders SET name='Meena Test',email='meena@example.com',phone='+919876543210',address=?,note='Leave it by the gate'`, string(addr))
	r.exec(`UPDATE shop_emails SET customer_id='',recipient='meena@example.com',body=?,error='550 no such user Meena@example.com'`, mails[0].Body)
	r.exec(`INSERT INTO shop_waitlist(id,listing_id,email,token,created_ms) VALUES ('w1',?,'meena@example.com','tok',1)`, l.ID)
	r.exec(`UPDATE orders SET customer='Meena Test',phone='+919876543210',notes='Deliver to: Meena Test, 1 Test Street' WHERE id LIKE 'web-%'`)
	r.exec(`UPDATE money_entries SET description='Honey: Meena Test'`)
	r.exec(`UPDATE audit_log SET detail='W1: paid, Meena Test' WHERE action='shop.order'`)
	r.exec(`DELETE FROM shop_keys`)
	r.exec(`DELETE FROM shop_vault`)
	r.s.vault.Store(nil)
	if len(r.readable()) != len(secrets) {
		t.Fatalf("the test should start readable: %v", r.readable())
	}

	r.must(r.s.UseVault(r.ctx, v))
	if f := r.readable(); len(f) > 0 {
		t.Fatalf("still readable: %v", f)
	}
	after, err := r.s.FarmOrder(r.ctx, "f1", o.ID)
	r.must(err)
	if after.Name != before.Name || after.Phone != before.Phone || after.Address != before.Address || after.Note != before.Note || after.CustomerID != c.ID {
		t.Fatalf("%+v\n%+v", before, after)
	}
	if m := r.mails(); m[0].To != "meena@example.com" || m[0].Body != mails[0].Body {
		t.Fatal("the emails changed")
	}
	r.want("emails belong to their customer", r.num(`SELECT COUNT(*) FROM shop_emails WHERE customer_id<>?`, c.ID), 0)
	me, err := r.s.Login(r.ctx, "f1", "meena@example.com", "test-password-1")
	r.must(err)
	if me.Address.Line1 != "1 Test Street" || me.Billing.Line1 != "9 Other Lane" {
		t.Fatalf("%+v", me)
	}
	r.must(r.s.UseVault(r.ctx, v)) // a second start changes nothing
	r.must(r.s.Wait(r.ctx, r.sh, r.soldOut().ID, "meena@example.com"))
}

func (r *rig) soldOut() *Listing {
	r.Helper()
	l := r.item("Ghee", 1)
	zero := int64(0)
	r.must(r.s.SetStock(r.ctx, "f1", "u1", l.ID, &zero, ""))
	return l
}

func TestKeyFileAndRecovery(t *testing.T) {
	r := newRig(t)
	conn, err := db.Open(filepath.Join(t.TempDir(), "other.db"))
	r.must(err)
	defer conn.Close()
	file := filepath.Join(t.TempDir(), "shop-key.json")
	first := New(farm.New(conn))
	r.must(first.OpenVault(r.ctx, file, ""))
	v, _ := first.open()
	key := v.RecoveryKey()
	again := New(farm.New(conn))
	r.must(again.OpenVault(r.ctx, file, ""))

	r.must(os.Remove(file))
	lost := New(farm.New(conn))
	if err := lost.OpenVault(r.ctx, file, ""); err == nil || !lost.Locked() {
		t.Fatal("a lost key must lock the shop, not make a new one")
	}
	if _, err := os.Stat(file); err == nil {
		t.Fatal("a new key was made")
	}
	if _, err := lost.Register(r.ctx, "f1", "a@example.com", "A", "long-enough"); !errors.Is(err, ErrLocked) {
		t.Fatal("locked means no new customers", err)
	}
	r.must(lost.Tick(r.ctx))
	other, _ := vault.New()
	if err := lost.Recover(r.ctx, "f1", "u1", other.RecoveryKey()); err == nil {
		t.Fatal("another shop's key opened it")
	}
	r.must(lost.Recover(r.ctx, "f1", "u1", strings.ToLower(key)))
	if lost.Locked() {
		t.Fatal("still locked")
	}
	r.must(New(farm.New(conn)).OpenVault(r.ctx, file, "")) // and it is kept here again
	r.must(New(farm.New(conn)).OpenVault(r.ctx, filepath.Join(t.TempDir(), "none.json"), key))
}

func TestForgetAndDelete(t *testing.T) {
	r := newRig(t)
	c, o, l := r.bought(0)
	tok, err := r.s.NewSession(r.ctx, c.ID)
	r.must(err)
	if err := r.s.DeleteAccount(r.ctx, r.sh, c, "test-password-1"); err == nil || !strings.Contains(err.Error(), o.Number) {
		t.Fatal("an open order must arrive first:", err)
	}
	r.must(r.s.ForgetDetails(r.ctx, c))
	me, err := r.s.SignedIn(r.ctx, "f1", tok)
	r.must(err)
	if me.Address != nil || me.Billing != nil || me.Phone != "" || me.Name != "Meena Test" {
		t.Fatalf("%+v", me)
	}
	r.deliver(o)
	cart, _, err := r.s.NewCart(r.ctx, "f1", c.ID)
	r.must(err)
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 3))
	free := r.free(l)
	r.must(r.s.AskReset(r.ctx, r.sh, "meena@example.com"))
	if err := r.s.DeleteAccount(r.ctx, r.sh, c, "wrong"); !errors.Is(err, ErrWrongPassword) {
		t.Fatal(err)
	}
	r.must(r.s.DeleteAccount(r.ctx, r.sh, c, "test-password-1"))
	r.want("the cart's stock is back", r.free(l), free+3)
	if _, err := r.s.SignedIn(r.ctx, "f1", tok); !errors.Is(err, ErrSignIn) {
		t.Fatal("still signed in")
	}
	if _, err := r.s.Login(r.ctx, "f1", "meena@example.com", "test-password-1"); !errors.Is(err, ErrLogin) {
		t.Fatal(err)
	}
	if got, err := r.s.FarmOrder(r.ctx, "f1", o.ID); err != nil || got.Name != "Meena Test" {
		t.Fatal("the farm's sales record must stay", err)
	}
	r.want("only the order's emails stay", r.num(`SELECT COUNT(*) FROM shop_emails WHERE order_id=''`), 0)
	b, err := r.s.Farms.Buyers(r.ctx, "f1", "")
	r.must(err)
	if len(b) != 1 || b[0].Name != "Website customer" || b[0].Phone != "" {
		t.Fatalf("%+v", b)
	}
	n, err := r.s.Register(r.ctx, "f1", "meena@example.com", "Meena Again", "test-password-9") // the email is free again
	r.must(err)
	if list, err := r.s.MyOrders(r.ctx, n); err != nil || len(list) != 0 {
		t.Fatal("a new account must not see the old one's orders", err)
	}
	// Someone who never bought anything leaves nothing at all.
	r.must(r.s.DeleteAccount(r.ctx, r.sh, n, "test-password-9"))
	r.want("no trace", r.num(`SELECT (SELECT COUNT(*) FROM shop_customers WHERE id=?1)+(SELECT COUNT(*) FROM shop_keys WHERE owner=?1)`, n.ID), 0)
}

func TestArchiveAfterThreeYears(t *testing.T) {
	r := newRig(t)
	r.s.ArchiveDir = filepath.Join(t.TempDir(), "shop-archive")
	c, o, l := r.bought(0)
	r.exec(`UPDATE shop_pools SET shelf_days=0`) // keeps for ever, so only the sale itself changes what is left
	r.deliver(o)
	cart, _, err := r.s.NewCart(r.ctx, "f1", c.ID)
	r.must(err)
	r.must(r.s.Add(r.ctx, r.sh, cart, l.ID, 1))
	open := r.pay(r.buy(c, cart)) // never handed over
	r.must(r.s.Tick(r.ctx))
	r.pass(3 * 24 * time.Hour)
	r.must(r.s.Tick(r.ctx)) // asks how it was
	free := r.free(l)
	income := r.farmIncome()

	r.pass(time.Duration(3*365-30) * 24 * time.Hour)
	r.must(r.s.Tick(r.ctx))
	r.want("not yet three years", r.num(`SELECT COUNT(*) FROM shop_orders`), 2)
	r.pass(40 * 24 * time.Hour)
	r.must(r.s.Tick(r.ctx))
	r.want("only the open order stays", r.num(`SELECT COUNT(*) FROM shop_orders WHERE id=?`, open.ID), 1)
	r.want("the old one is gone", r.num(`SELECT COUNT(*) FROM shop_orders`), 1)
	r.want("with its emails", r.num(`SELECT COUNT(*) FROM shop_emails WHERE order_id=?`, o.ID), 0)
	r.want("what it sold isn't for sale again", r.free(l), free)
	r.want("the farm's income stays", r.farmIncome(), income)
	files, _ := filepath.Glob(filepath.Join(r.s.ArchiveDir, "*"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	raw, err := os.ReadFile(files[0])
	r.must(err)
	if low := bytes.ToLower(raw); bytes.Contains(low, []byte("meena")) || bytes.Contains(low, []byte("honey")) {
		t.Fatal("the archive is readable")
	}
	show := func() string {
		var out bytes.Buffer
		r.must(r.s.PrintArchive(r.ctx, files[0], &out))
		return out.String()
	}
	if s := show(); !strings.Contains(s, "Meena Test") || !strings.Contains(s, "Honey") || !strings.Contains(s, "INV-2026-0001") || !strings.Contains(s, "1 Test Street") {
		t.Fatal(s)
	}
	// Deleting the account later makes the archived details unreadable too.
	r.deliver(open)
	r.must(r.s.DeleteAccount(r.ctx, r.sh, c, "test-password-1"))
	mails := len(r.mails())
	r.pass(3 * 24 * time.Hour)
	r.must(r.s.Tick(r.ctx))
	r.want("nobody writes to someone who left", int64(len(r.mails())), int64(mails))
	r.pass(4 * 365 * 24 * time.Hour)
	r.must(r.s.Tick(r.ctx))
	r.want("everything archived", r.num(`SELECT COUNT(*) FROM shop_orders`), 0)
	r.want("and the customer's key destroyed", r.num(`SELECT COUNT(*) FROM shop_keys WHERE owner=?`, c.ID), 0)
	all, _ := filepath.Glob(filepath.Join(r.s.ArchiveDir, "*"))
	for _, files[0] = range all {
		if s := show(); strings.Contains(s, "Meena") || strings.Contains(s, "98765") || strings.Contains(s, "Test Street") || !strings.Contains(s, "Honey") {
			t.Fatal(s)
		}
	}
	r.want("two files", int64(len(all)), 2)
	// A cut-off file is noticed.
	r.must(os.WriteFile(files[0], raw[:len(raw)/2], 0o600))
	if r.s.PrintArchive(r.ctx, files[0], &bytes.Buffer{}) == nil {
		t.Fatal("half a file was accepted")
	}
}
