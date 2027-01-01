package farmsync

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
)

type device struct {
	db    *sql.DB
	farms *farm.Store
	acc   *account.Service
	sync  *Store
}

func newDevice(t *testing.T) device {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "farm.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st, err := Open(context.Background(), conn)
	if err != nil {
		t.Fatal(err)
	}
	return device{db: conn, farms: farm.New(conn), acc: account.New(conn), sync: st}
}

type pairResult struct {
	laptop, phone device
	hub           *Hub
	client        *Client
	url           string
	user          account.User
	farmID        string
}

// pairUp makes a laptop with an account and a farm, a phone, and pairs them.
func pairUp(t *testing.T, phoneSetup func(phone device)) pairResult {
	t.Helper()
	ctx := context.Background()
	laptop, phone := newDevice(t), newDevice(t)
	u, err := laptop.acc.Register(ctx, "ann@example.test", "Ann", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	f, err := laptop.acc.CreateFarm(ctx, u.ID, account.NewFarm{Name: "Green Valley", Country: "IN", Currency: "INR", Species: []string{"cow", "chicken"}})
	if err != nil {
		t.Fatal(err)
	}
	if phoneSetup != nil {
		phoneSetup(phone)
	}
	cert, err := LoadOrCreateCert(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	hub := &Hub{Store: laptop.sync, Cert: cert}
	srv := httptest.NewUnstartedServer(hub.Handler())
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	client := &Client{Store: phone.sync, Name: "Test phone"}
	url, fp, err := client.Probe(ctx, srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if fp != hub.Fingerprint() {
		t.Fatalf("probe saw %s, laptop has %s", fp, hub.Fingerprint())
	}
	code := hub.NewPairCode(u.ID, DefaultPort).Code
	if _, err := client.Pair(ctx, url, fp, code); err != nil {
		t.Fatal(err)
	}
	return pairResult{laptop: laptop, phone: phone, hub: hub, client: client, url: url, user: u, farmID: f.ID}
}

func (p pairResult) syncOK(t *testing.T) Summary {
	t.Helper()
	s, err := p.client.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func count(t *testing.T, d device, q string, args ...any) int {
	t.Helper()
	var n int
	if err := d.db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func tags(t *testing.T, d device, farmID string) string {
	t.Helper()
	rows, err := d.db.Query(`SELECT tag FROM animals WHERE farm_id=? ORDER BY tag`, farmID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		rows.Scan(&s)
		out = append(out, s)
	}
	return strings.Join(out, ",")
}

func TestPairAndFirstSync(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	for i := 0; i < 3; i++ {
		if _, err := p.laptop.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female"}}); err != nil {
			t.Fatal(err)
		}
	}
	sum := p.syncOK(t)
	if sum.Received == 0 {
		t.Fatal("nothing arrived")
	}
	if got, want := tags(t, p.phone, p.farmID), tags(t, p.laptop, p.farmID); got != want || got == "" {
		t.Fatalf("phone has %q, laptop %q", got, want)
	}
	// The same password signs in on the phone, with no account made there.
	if _, _, err := p.phone.acc.Login(ctx, "ann@example.test", "correct horse battery"); err != nil {
		t.Fatalf("sign in on the phone: %v", err)
	}
	// Nothing changed: a second sync moves nothing.
	if s := p.syncOK(t); s.Sent != 0 || s.Received != 0 {
		t.Fatalf("idle sync moved %+v", s)
	}
}

func TestBothSidesAddAnimalsAndTheNumbersClash(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	p.syncOK(t)
	// Apart, each side numbers a new cow COW-26-0001.
	onPhone, err := p.phone.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female", Nickname: "Phone cow"}})
	if err != nil {
		t.Fatal(err)
	}
	onLaptop, err := p.laptop.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female", Nickname: "Laptop cow"}})
	if err != nil {
		t.Fatal(err)
	}
	if onPhone.Tag != onLaptop.Tag {
		t.Fatalf("expected a clash, got %s and %s", onPhone.Tag, onLaptop.Tag)
	}
	sum := p.syncOK(t)
	if len(sum.Renumbered) != 1 {
		t.Fatalf("renumbered %v", sum.Renumbered)
	}
	lt, pt := tags(t, p.laptop, p.farmID), tags(t, p.phone, p.farmID)
	if lt != pt || strings.Count(lt, ",") != 1 || strings.Contains(lt, "~") {
		t.Fatalf("laptop %q phone %q", lt, pt)
	}
	// The laptop's cow keeps its number; the phone's gets the next free one.
	var tag string
	p.phone.db.QueryRow(`SELECT tag FROM animals WHERE id=?`, onLaptop.ID).Scan(&tag)
	if tag != onLaptop.Tag {
		t.Fatalf("laptop cow is %s on the phone", tag)
	}
	// A new cow on the laptop doesn't reuse a number now in use.
	next, err := p.laptop.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "male"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(lt, next.Tag) {
		t.Fatalf("number %s reused", next.Tag)
	}
	if s := p.syncOK(t); s.Received != 1 {
		t.Fatalf("expected the new cow, got %+v", s)
	}
	if s := p.syncOK(t); s.Sent != 0 || s.Received != 0 {
		t.Fatalf("not settled: %+v", s)
	}
}

func TestFlockCountAddsBothSidesLosses(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	b, err := p.laptop.farms.CreateBatch(ctx, p.farmID, p.user.ID, "INR", farm.NewBatch{Batch: farm.Batch{SpeciesID: "chicken", LiveCount: 100}})
	if err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	death := func(d device, n float64) farm.EventResult {
		r, err := d.farms.RecordEvent(ctx, p.farmID, p.user.ID, "INR", farm.Event{SubjectType: "batch", SubjectID: b.ID, Type: "death", Data: map[string]any{"count": n}})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	death(p.phone, 3)
	r := death(p.laptop, 2)
	p.syncOK(t)
	for name, d := range map[string]device{"laptop": p.laptop, "phone": p.phone} {
		if n := count(t, d, `SELECT live_count FROM batches WHERE id=?`, b.ID); n != 95 {
			t.Errorf("%s has %d hens, want 95", name, n)
		}
	}
	// Voiding the laptop's entry gives the two hens back on both.
	if err := p.laptop.farms.VoidEvent(ctx, p.farmID, p.user.ID, r.Event.ID, "counted twice"); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if n := count(t, p.phone, `SELECT live_count FROM batches WHERE id=?`, b.ID); n != 97 {
		t.Errorf("phone has %d hens after the void, want 97", n)
	}
}

func TestNewerEditWins(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	a, _ := p.laptop.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female"}})
	p.syncOK(t)
	name := func(s string) *string { return &s }
	if _, err := p.laptop.farms.UpdateAnimal(ctx, p.farmID, p.user.ID, a.ID, farm.AnimalPatch{Nickname: name("Older")}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := p.phone.farms.UpdateAnimal(ctx, p.farmID, p.user.ID, a.ID, farm.AnimalPatch{Nickname: name("Newer")}); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	for nm, d := range map[string]device{"laptop": p.laptop, "phone": p.phone} {
		var got string
		d.db.QueryRow(`SELECT nickname FROM animals WHERE id=?`, a.ID).Scan(&got)
		if got != "Newer" {
			t.Errorf("%s kept %q", nm, got)
		}
	}
}

func TestPhoneStartedOnItsOwnThenPaired(t *testing.T) {
	ctx := context.Background()
	var phoneFarm string
	p := pairUp(t, func(phone device) {
		u, err := phone.acc.Register(ctx, "ann@example.test", "Ann on phone", "phone password 1")
		if err != nil {
			t.Fatal(err)
		}
		f, err := phone.acc.CreateFarm(ctx, u.ID, account.NewFarm{Name: "Backyard", Country: "IN", Currency: "INR", Species: []string{"chicken"}})
		if err != nil {
			t.Fatal(err)
		}
		phoneFarm = f.ID
		if _, err := phone.farms.CreateBatch(ctx, f.ID, u.ID, "INR", farm.NewBatch{Batch: farm.Batch{SpeciesID: "chicken", LiveCount: 12}}); err != nil {
			t.Fatal(err)
		}
	})
	p.syncOK(t)
	// The phone's farm is now on the laptop, owned by the laptop's account, and the phone has both farms.
	if n := count(t, p.laptop, `SELECT COUNT(*) FROM farm_members WHERE farm_id=? AND user_id=? AND role='owner'`, phoneFarm, p.user.ID); n != 1 {
		t.Fatal("phone's farm did not reach the laptop under the laptop's account")
	}
	if n := count(t, p.laptop, `SELECT live_count FROM batches WHERE farm_id=?`, phoneFarm); n != 12 {
		t.Fatalf("laptop has %d hens from the phone", n)
	}
	if n := count(t, p.phone, `SELECT COUNT(*) FROM users`); n != 1 {
		t.Fatalf("phone has %d accounts, want only the laptop's", n)
	}
	if n := count(t, p.phone, `SELECT COUNT(*) FROM farms`); n != 2 {
		t.Fatalf("phone has %d farms", n)
	}
	if _, _, err := p.phone.acc.Login(ctx, "ann@example.test", "correct horse battery"); err != nil {
		t.Fatal("the laptop's password should work on the phone now")
	}
}

func TestOtherPeoplesFarmsStayOnTheLaptop(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	bob, _ := p.laptop.acc.Register(ctx, "bob@example.test", "Bob", "bobs password 99")
	other, _ := p.laptop.acc.CreateFarm(ctx, bob.ID, account.NewFarm{Name: "Bob's farm", Country: "IN", Currency: "INR", Species: []string{"cow"}})
	p.laptop.farms.CreateAnimal(ctx, other.ID, bob.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "male"}})
	// Ann's worker on her farm comes across without a usable password.
	if _, err := p.laptop.acc.AddMember(ctx, p.user.ID, p.farmID, "bob@example.test", "worker"); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if n := count(t, p.phone, `SELECT COUNT(*) FROM farms WHERE id=?`, other.ID); n != 0 {
		t.Fatal("Bob's farm reached Ann's phone")
	}
	if n := count(t, p.phone, `SELECT COUNT(*) FROM animals WHERE farm_id=?`, other.ID); n != 0 {
		t.Fatal("Bob's animals reached Ann's phone")
	}
	var hash string
	p.phone.db.QueryRow(`SELECT password_hash FROM users WHERE id=?`, bob.ID).Scan(&hash)
	if hash != "!" {
		t.Fatalf("Bob's password hash on Ann's phone: %q", hash)
	}
	// A phone can't write into a farm its user doesn't run.
	res, err := p.laptop.sync.Apply(ctx, []Row{{Table: "animals", PK: []any{"x1"}, Farm: other.ID, Version: "9999", Node: "evil",
		Data: map[string]any{"id": "x1", "farm_id": other.ID, "tag": "X", "species_id": "cow", "sex": "male", "created_at": "now"}}},
		nil, AsHub, p.laptop.sync.acceptFrom(ctx, p.user.ID, mustScope(t, p.laptop.sync, p.user.ID), nil), -1)
	if err != nil {
		t.Fatal(err)
	}
	if res.Refused != 1 || count(t, p.laptop, `SELECT COUNT(*) FROM animals WHERE id='x1'`) != 0 {
		t.Fatalf("write into Bob's farm was not refused: %+v", res)
	}
}

func mustScope(t *testing.T, s *Store, user string) *Scope {
	sc, err := s.scopeFor(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

func TestRemovalsTravel(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	bob, _ := p.laptop.acc.Register(ctx, "bob@example.test", "Bob", "bobs password 99")
	p.laptop.acc.AddMember(ctx, p.user.ID, p.farmID, "bob@example.test", "worker")
	p.syncOK(t)
	if count(t, p.phone, `SELECT COUNT(*) FROM farm_members WHERE user_id=?`, bob.ID) != 1 {
		t.Fatal("member did not arrive")
	}
	if err := p.laptop.acc.RemoveMember(ctx, p.user.ID, p.farmID, bob.ID); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if count(t, p.phone, `SELECT COUNT(*) FROM farm_members WHERE user_id=?`, bob.ID) != 0 {
		t.Fatal("removal did not reach the phone")
	}
}

func TestManyChangesGoInPages(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	a, _ := p.laptop.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female"}})
	tx, _ := p.laptop.db.Begin()
	for i := 0; i < PageSize*2+50; i++ {
		if _, err := tx.Exec(`INSERT INTO events(id,farm_id,subject_type,subject_id,type,date,data,created_by,created_at) VALUES (?,?,?,?,?,?,?,?,?)`,
			fmt.Sprintf("e%05d", i), p.farmID, "animal", a.ID, "note", "2026-06-01", `{"text":"x"}`, p.user.ID, "now"); err != nil {
			t.Fatal(err)
		}
	}
	tx.Commit()
	p.syncOK(t)
	if n := count(t, p.phone, `SELECT COUNT(*) FROM events WHERE subject_id=?`, a.ID); n < PageSize*2+50 {
		t.Fatalf("phone has %d of the events", n)
	}
}

func TestPairingIsGuarded(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	other := &Client{Store: newDevice(t).sync}
	// Wrong codes: five end the window, after which even the right code fails.
	code := p.hub.NewPairCode(p.user.ID, DefaultPort).Code
	for i := 0; i < 5; i++ {
		if _, err := other.Pair(ctx, p.url, p.hub.Fingerprint(), "00000000"); err == nil {
			t.Fatal("a wrong code paired")
		}
	}
	if _, err := other.Pair(ctx, p.url, p.hub.Fingerprint(), code); err == nil {
		t.Fatal("the code still worked after five wrong tries")
	}
	// A code works once.
	code = p.hub.NewPairCode(p.user.ID, DefaultPort).Code
	if _, err := other.Pair(ctx, p.url, p.hub.Fingerprint(), code); err != nil {
		t.Fatal(err)
	}
	third := &Client{Store: newDevice(t).sync}
	if _, err := third.Pair(ctx, p.url, p.hub.Fingerprint(), code); err == nil {
		t.Fatal("a code paired two phones")
	}
	// A different certificate is refused.
	code = p.hub.NewPairCode(p.user.ID, DefaultPort).Code
	if _, err := third.Pair(ctx, p.url, "AAAA BBBB", code); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("wrong fingerprint: %v", err)
	}
	// Forgetting the phone on the laptop stops its syncs.
	phones, _ := p.laptop.sync.Phones(ctx, p.user.ID)
	for _, ph := range phones {
		if ph.Name == "Test phone" {
			if err := p.laptop.sync.ForgetPhone(ctx, p.user.ID, ph.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := p.client.Sync(ctx); err == nil || !strings.Contains(err.Error(), "not paired") {
		t.Fatalf("forgotten phone synced: %v", err)
	}
	if l, _ := p.client.Status(ctx); l.LastError == "" {
		t.Fatal("the failure should be kept for the phone's screen")
	}
}

func TestURLs(t *testing.T) {
	for in, want := range map[string]string{
		"192.168.1.20":              "https://192.168.1.20:8445",
		"192.168.1.20:9000":         "https://192.168.1.20:9000",
		" https://laptop.lan:8445 ": "https://laptop.lan:8445",
		"100.101.1.2":               "https://100.101.1.2:8445",
	} {
		if got, err := NormalizeURL(in); err != nil || got != want {
			t.Errorf("%q: got %q %v", in, got, err)
		}
	}
	if _, err := NormalizeURL("http://192.168.1.20"); err == nil {
		t.Error("plain http should be refused")
	}
}

func TestPhoneAsksTheLaptop(t *testing.T) {
	p := pairUp(t, nil)
	ctx := context.Background()
	var gotUser, gotKind, gotBody string
	p.hub.Ask = func(ctx context.Context, userID, kind string, body []byte) (int, []byte) {
		gotUser, gotKind, gotBody = userID, kind, string(body)
		return 202, []byte(`{"id":"x1","status":"pending"}`)
	}
	code, reply, err := p.client.Ask(ctx, "plant-id", []byte(`{"name":"fig"}`))
	if err != nil || code != 202 || !strings.Contains(string(reply), `"pending"`) {
		t.Fatalf("ask: %d %s %v", code, reply, err)
	}
	if gotUser != p.user.ID || gotKind != "plant-id" || gotBody != `{"name":"fig"}` {
		t.Errorf("laptop got %q %q %q", gotUser, gotKind, gotBody)
	}
	// An unpaired phone can't ask.
	if err := p.client.Unpair(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.client.Ask(ctx, "plant-id", []byte(`{}`)); !errors.Is(err, ErrNotPaired) {
		t.Errorf("unpaired: %v", err)
	}
}

func TestPhotosTravelInPagesBySize(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	a, _ := p.laptop.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female"}})
	// Each photo row is about 4 MB of text, so a page must stop well before PageSize rows.
	big := strings.Repeat("A", 4<<20)
	for i := 0; i < 10; i++ {
		if _, err := p.laptop.db.Exec(`INSERT INTO photos(id,farm_id,subject_type,subject_id,mime,data,taken_on,created_at) VALUES (?,?,?,?,?,?,?,?)`,
			fmt.Sprintf("p%02d", i), p.farmID, "animal", a.ID, "image/jpeg", big, "2026-06-01", "2026-06-01T00:00:00Z"); err != nil {
			t.Fatal(err)
		}
	}
	rows, _, more, err := p.laptop.sync.Export(ctx, 0, PageSize, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !more || len(rows) >= 20 {
		t.Fatalf("one page held %d rows (more %v); it should stop near %d MB", len(rows), more, PageBytes>>20)
	}
	p.syncOK(t)
	if n := count(t, p.phone, `SELECT COUNT(*) FROM photos WHERE subject_id=?`, a.ID); n != 10 {
		t.Fatalf("phone has %d of 10 photos", n)
	}
	// A photo taken on the phone reaches the laptop; one removed on the laptop leaves the phone.
	pic := base64.StdEncoding.EncodeToString([]byte{0xFF, 0xD8, 0xFF, 0xE0, 1, 2, 3})
	ph, err := p.phone.farms.AddPhoto(ctx, p.farmID, p.user.ID, farm.Photo{SubjectType: "animal", SubjectID: a.ID}, pic)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.laptop.farms.DeletePhoto(ctx, p.farmID, p.user.ID, "p00"); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if count(t, p.laptop, `SELECT COUNT(*) FROM photos WHERE id=?`, ph.ID) != 1 {
		t.Error("the phone's photo did not reach the laptop")
	}
	if count(t, p.phone, `SELECT COUNT(*) FROM photos WHERE id='p00'`) != 0 {
		t.Error("the removal did not reach the phone")
	}
}

func TestMovingToAnotherAddress(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	// The same laptop at a second address (as its Tailscale one would be): the pairing moves and syncs.
	second := httptest.NewUnstartedServer(p.hub.Handler())
	second.TLS = &tls.Config{Certificates: []tls.Certificate{p.hub.Cert}, MinVersion: tls.VersionTLS13}
	second.StartTLS()
	defer second.Close()
	l, err := p.client.MoveTo(ctx, second.URL)
	if err != nil {
		t.Fatal(err)
	}
	if want, _ := NormalizeURL(second.URL); l.URL != want {
		t.Fatalf("link at %q, want %q", l.URL, want)
	}
	p.syncOK(t)
	// Another computer at that address is refused, and the pairing stays where it was.
	other, err := LoadOrCreateCert(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	impostor := httptest.NewUnstartedServer((&Hub{Store: p.laptop.sync, Cert: other}).Handler())
	impostor.TLS = &tls.Config{Certificates: []tls.Certificate{other}, MinVersion: tls.VersionTLS13}
	impostor.StartTLS()
	defer impostor.Close()
	if _, err := p.client.MoveTo(ctx, impostor.URL); err == nil || !strings.Contains(err.Error(), "isn't the laptop") {
		t.Fatalf("moved to another computer: %v", err)
	}
	if now, _ := p.client.Status(ctx); now.URL != l.URL {
		t.Fatalf("link moved to %q", now.URL)
	}
}

func TestTailscaleListedFirst(t *testing.T) {
	if !IsTailscale("100.101.102.103") || IsTailscale("192.168.1.50") || IsTailscale("nonsense") {
		t.Fatal("IsTailscale")
	}
}

func TestSlowAnswerOutlastsTheUsualTimeLimit(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	p.hub.Ask = func(ctx context.Context, userID, kind string, body []byte) (int, []byte) {
		select { // longer than the server's normal read and write limits below
		case <-time.After(600 * time.Millisecond):
		case <-ctx.Done():
			return 499, []byte(`{"error":"the request was cancelled while waiting"}`)
		}
		return 200, []byte(`{"status":"done"}`)
	}
	slow := httptest.NewUnstartedServer(p.hub.Handler())
	slow.Config.WriteTimeout = 200 * time.Millisecond
	slow.Config.ReadTimeout = 200 * time.Millisecond
	slow.TLS = &tls.Config{Certificates: []tls.Certificate{p.hub.Cert}, MinVersion: tls.VersionTLS13}
	slow.StartTLS()
	defer slow.Close()
	if _, err := p.client.MoveTo(ctx, slow.URL); err != nil {
		t.Fatal(err)
	}
	code, reply, err := p.client.Ask(ctx, "plant-id", []byte(`{}`))
	if err != nil || code != 200 || string(reply) != `{"status":"done"}` {
		t.Fatalf("slow answer: %d %q %v", code, reply, err)
	}
}

func TestRemindersTravel(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	p.syncOK(t)
	n, err := p.phone.farms.CreateNote(ctx, p.farmID, p.user.ID, farm.Note{Title: "Replace the queen", DueOn: "2030-01-02", DueTime: "07:00"})
	if err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	got, err := p.laptop.farms.GetNote(ctx, p.farmID, n.ID)
	if err != nil || got.Title != "Replace the queen" || got.DueTime != "07:00" {
		t.Fatalf("on the laptop: %+v %v", got, err)
	}
	// Done on the laptop: the phone sees it done.
	if _, _, err := p.laptop.farms.CompleteNote(ctx, p.farmID, p.user.ID, n.ID); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if got, _ := p.phone.farms.GetNote(ctx, p.farmID, n.ID); got.Status != "done" {
		t.Fatalf("on the phone: %+v", got)
	}
}

func TestABatchsVaccinesTravel(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	b, err := p.laptop.farms.CreateBatch(ctx, p.farmID, p.user.ID, "INR", farm.NewBatch{Batch: farm.Batch{SpeciesID: "chicken", LiveCount: 20, StartDate: "2026-01-01"}})
	if err != nil {
		t.Fatal(err)
	}
	v, err := p.laptop.farms.AddOwnVaccine(ctx, p.farmID, p.user.ID, "batch", b.ID, catalog.Vaccine{Name: "Only here", Disease: "E", FirstAge: 5})
	if err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if err := p.phone.farms.SetOwnVaccine(ctx, p.farmID, p.user.ID, "batch", b.ID, v.ID, false); err != nil {
		t.Fatalf("on the phone: %v", err)
	}
	p.syncOK(t)
	_, list, _ := p.laptop.farms.OwnVaccines(ctx, p.farmID, "batch", b.ID)
	if last := list[len(list)-1]; last.ID != v.ID || last.Enabled {
		t.Fatalf("on the laptop: %+v", last)
	}
	if err := p.laptop.farms.ResetOwnVaccine(ctx, p.farmID, p.user.ID, "batch", b.ID, v.ID); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if count(t, p.phone, `SELECT COUNT(*) FROM batch_vaccines`) != 0 {
		t.Fatal("removal did not reach the phone")
	}

	// One animal's own schedule travels too.
	cow, err := p.phone.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.phone.farms.SetOwnVaccine(ctx, p.farmID, p.user.ID, "animal", cow.ID, "fmd", false); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if count(t, p.laptop, `SELECT COUNT(*) FROM animal_vaccines WHERE animal_id=? AND enabled=0`, cow.ID) != 1 {
		t.Fatal("the animal's schedule did not reach the laptop")
	}
}

func TestWrittenNotesTravel(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	cow, err := p.laptop.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female"}})
	if err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	n, err := p.phone.farms.AddWrittenNote(ctx, p.farmID, p.user.ID, farm.WrittenNote{SubjectType: "animal", SubjectID: cow.ID, Text: "Shy"})
	if err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if l, _ := p.laptop.farms.WrittenNotes(ctx, p.farmID, "animal", cow.ID); len(l) != 1 || l[0].Text != "Shy" {
		t.Fatalf("on the laptop: %+v", l)
	}
	if err := p.laptop.farms.RemoveWrittenNote(ctx, p.farmID, p.user.ID, n.ID); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if l, _ := p.phone.farms.WrittenNotes(ctx, p.farmID, "animal", cow.ID); len(l) != 0 {
		t.Fatalf("still on the phone: %+v", l)
	}
}

func TestShedsAndFarmPlansTravel(t *testing.T) {
	ctx := context.Background()
	p := pairUp(t, nil)
	p.syncOK(t)
	l, err := p.phone.farms.AddPlace(ctx, p.farmID, p.user.ID, "INR", farm.NewPlace{Location: farm.Location{Kind: "shed", Name: "Hen house", SpeciesID: "chicken", LengthM: 10, WidthM: 5}, CostMinor: 5000000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.phone.farms.AddWrittenNote(ctx, p.farmID, p.user.ID, farm.WrittenNote{SubjectType: "location", SubjectID: l.ID, Text: "Roof leaks"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.phone.farms.SaveFarmPlan(ctx, p.farmID, p.user.ID, "", farm.PlanInput{AreaM2: 2000, Animals: []farm.PlanAnimal{{SpeciesID: "goat", Count: 10}}}); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if count(t, p.laptop, `SELECT COUNT(*) FROM locations WHERE id=? AND species_id='chicken' AND length_m=10`, l.ID) != 1 {
		t.Fatal("the shed did not reach the laptop")
	}
	if n, _ := p.laptop.farms.WrittenNotes(ctx, p.farmID, "location", l.ID); len(n) != 1 {
		t.Fatalf("its note: %+v", n)
	}
	plans, err := p.laptop.farms.FarmPlans(ctx, p.farmID)
	if err != nil || len(plans) != 1 {
		t.Fatalf("plans: %+v %v", plans, err)
	}
	if err := p.laptop.farms.RemoveFarmPlan(ctx, p.farmID, p.user.ID, plans[0].ID); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if left, _ := p.phone.farms.FarmPlans(ctx, p.farmID); len(left) != 0 {
		t.Fatal("removing the plan did not reach the phone")
	}
}

func text(t *testing.T, d device, q string, args ...any) string {
	t.Helper()
	var v sql.NullString
	if err := d.db.QueryRow(q, args...).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v.String
}

// Two people change different boxes of one cow before a sync: both changes must survive on both devices.
func TestEditsOfDifferentBoxesBothSurvive(t *testing.T) {
	ctx := context.Background()
	str := func(s string) *string { return &s }
	for _, phoneFirst := range []bool{true, false} {
		p := pairUp(t, nil)
		a, _ := p.laptop.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female"}})
		p.syncOK(t)
		phone := func() {
			if _, err := p.phone.farms.UpdateAnimal(ctx, p.farmID, p.user.ID, a.ID, farm.AnimalPatch{Nickname: str("Ganga")}); err != nil {
				t.Fatal(err)
			}
		}
		laptop := func() {
			if _, err := p.laptop.farms.UpdateAnimal(ctx, p.farmID, p.user.ID, a.ID, farm.AnimalPatch{Breed: str("Gir")}); err != nil {
				t.Fatal(err)
			}
		}
		if phoneFirst {
			phone()
			time.Sleep(5 * time.Millisecond)
			laptop()
		} else {
			laptop()
			time.Sleep(5 * time.Millisecond)
			phone()
		}
		p.syncOK(t)
		for nm, d := range map[string]device{"laptop": p.laptop, "phone": p.phone} {
			if got := text(t, d, `SELECT nickname||'/'||breed FROM animals WHERE id=?`, a.ID); got != "Ganga/Gir" {
				t.Errorf("phoneFirst=%v: %s has %q", phoneFirst, nm, got)
			}
			if n := count(t, d, `SELECT COUNT(*) FROM sync_notices`); n != 0 {
				t.Errorf("%s: nothing was lost, yet %d notices", nm, n)
			}
		}
		if s := p.syncOK(t); s.Sent+s.Received != 0 {
			t.Errorf("phoneFirst=%v: a second sync moved %+v", phoneFirst, s)
		}
	}
}

// The same box changed twice: the newer is kept and both devices say what was replaced, once.
func TestAReplacedEditIsTold(t *testing.T) {
	ctx := context.Background()
	str := func(s string) *string { return &s }
	p := pairUp(t, nil)
	a, _ := p.laptop.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female"}})
	p.syncOK(t)
	p.laptop.farms.UpdateAnimal(ctx, p.farmID, p.user.ID, a.ID, farm.AnimalPatch{Nickname: str("Older"), Breed: str("Gir")})
	time.Sleep(5 * time.Millisecond)
	p.phone.farms.UpdateAnimal(ctx, p.farmID, p.user.ID, a.ID, farm.AnimalPatch{Nickname: str("Newer")})
	p.syncOK(t)
	p.syncOK(t)
	for nm, d := range map[string]device{"laptop": p.laptop, "phone": p.phone} {
		if got := text(t, d, `SELECT nickname||'/'||breed FROM animals WHERE id=?`, a.ID); got != "Newer/Gir" {
			t.Errorf("%s has %q", nm, got)
		}
		if got := text(t, d, `SELECT group_concat(box||':'||kept||'<'||lost) FROM sync_notices`); got != "nickname:Newer<Older" {
			t.Errorf("%s notices: %q", nm, got)
		}
	}
	// A later edit, made after both had heard, replaces nothing unheard.
	p.phone.farms.UpdateAnimal(ctx, p.farmID, p.user.ID, a.ID, farm.AnimalPatch{Nickname: str("Third")})
	p.syncOK(t)
	p.laptop.farms.UpdateAnimal(ctx, p.farmID, p.user.ID, a.ID, farm.AnimalPatch{Nickname: str("Fourth")})
	p.syncOK(t)
	if n := count(t, p.phone, `SELECT COUNT(*) FROM sync_notices`); n != 1 {
		t.Errorf("%d notices, want 1", n)
	}
	if got := text(t, p.phone, `SELECT nickname FROM animals WHERE id=?`, a.ID); got != "Fourth" {
		t.Errorf("phone has %q", got)
	}
}

// Set up apart with the same farm, then paired and joined: one farm is left, with everything from both.
func TestTheSameFarmMadeTwiceIsJoined(t *testing.T) {
	ctx := context.Background()
	var own account.Farm
	p := pairUp(t, func(phone device) {
		u, err := phone.acc.Register(ctx, "phone@example.test", "Ann", "correct horse battery")
		if err != nil {
			t.Fatal(err)
		}
		if own, err = phone.acc.CreateFarm(ctx, u.ID, account.NewFarm{Name: "Phone farm", Country: "IN", Species: []string{"cow", "goat"}}); err != nil {
			t.Fatal(err)
		}
		for _, n := range []string{"Gowri", "Lakshmi"} {
			if _, err := phone.farms.CreateAnimal(ctx, own.ID, u.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female", Nickname: n}}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := phone.farms.AddMoney(ctx, own.ID, u.ID, "INR", farm.MoneyEntry{Kind: "running", Category: "labour", AmountMinor: 5000}); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := p.laptop.farms.CreateAnimal(ctx, p.farmID, p.user.ID, "INR", farm.NewAnimal{Animal: farm.Animal{SpeciesID: "cow", Sex: "female", Nickname: "Nandini"}}); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	if err := p.phone.farms.JoinFarm(ctx, p.user.ID, own.ID, p.farmID); err != nil {
		t.Fatal(err)
	}
	p.syncOK(t)
	p.syncOK(t)
	for name, d := range map[string]device{"phone": p.phone, "laptop": p.laptop} {
		if n := count(t, d, `SELECT COUNT(*) FROM animals WHERE farm_id=?`, p.farmID); n != 3 {
			t.Errorf("%s: %d animals in the joined farm: %s", name, n, tags(t, d, p.farmID))
		}
		if n := count(t, d, `SELECT COUNT(DISTINCT tag) FROM animals WHERE farm_id=?`, p.farmID); n != 3 {
			t.Errorf("%s: numbers clash", name)
		}
		if n := count(t, d, `SELECT COUNT(*) FROM money_entries WHERE farm_id=?`, p.farmID); n != 1 {
			t.Errorf("%s: %d costs", name, n)
		}
		if n := count(t, d, `SELECT COUNT(*) FROM farm_members WHERE farm_id=?`, own.ID); n != 0 {
			t.Errorf("%s: the old farm is still listed", name)
		}
	}
	if a, b := tags(t, p.phone, p.farmID), tags(t, p.laptop, p.farmID); a != b {
		t.Errorf("phone %s, laptop %s", a, b)
	}
}
