package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/db"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/farmsync"
)

const testLocalToken = "0123456789abcdef0123456789abcdef"

// newPhoneServer is the engine as the phone app runs it: one account, its own routes behind a token.
func newPhoneServer(t *testing.T) *httptest.Server {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st, err := farmsync.Open(context.Background(), conn)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Accounts: account.New(conn), Farms: farm.New(conn), LocalToken: testLocalToken,
		LinkClient: &farmsync.Client{Store: st, Name: "Test phone"}, SingleUser: true}
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func localCall(t *testing.T, ts *httptest.Server, method, path, token string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, ts.URL+path, strings.NewReader("{}"))
	req.Header.Set("X-Requested-With", "farm-manager")
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-Local-Token", token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := res.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return res.StatusCode, b.String()
}

func TestPhoneRoutesNeedTheAppToken(t *testing.T) {
	ts := newPhoneServer(t)
	for _, tok := range []string{"", "wrong", testLocalToken + "x"} {
		if code, _ := localCall(t, ts, "GET", "/api/local/status", tok); code != 403 {
			t.Errorf("token %q: got %d, want 403", tok, code)
		}
		if code, _ := localCall(t, ts, "POST", "/api/local/session", tok); code != 403 {
			t.Errorf("session with token %q: got %d, want 403", tok, code)
		}
	}
	code, body := localCall(t, ts, "GET", "/api/local/status", testLocalToken)
	if code != 200 || !strings.Contains(body, `"has_account":false`) || !strings.Contains(body, `"link":null`) {
		t.Fatalf("status: %d %s", code, body)
	}
	// No account yet: no session to hand out.
	if code, _ := localCall(t, ts, "POST", "/api/local/session", testLocalToken); code != 404 {
		t.Errorf("session before an account: got %d, want 404", code)
	}
	// Not paired: sync says so instead of failing oddly.
	if code, _ := localCall(t, ts, "POST", "/api/local/sync", testLocalToken); code != 409 {
		t.Errorf("sync before pairing: got %d, want 409", code)
	}
	// The laptop-only routes don't exist on a phone.
	if code, _ := localCall(t, ts, "POST", "/api/link/pair-code", ""); code != 404 {
		t.Errorf("pair-code on a phone: got %d, want 404", code)
	}
}

func TestPhoneHoldsOneAccount(t *testing.T) {
	ts := newPhoneServer(t)
	a := newClient(t, ts)
	if code, body := a.do("POST", "/api/auth/register", map[string]string{"email": "me@x.com", "name": "Me", "password": "longpassword"}, true); code != 201 {
		t.Fatalf("first account: %d %v", code, body)
	}
	b := newClient(t, ts)
	if code, _ := b.do("POST", "/api/auth/register", map[string]string{"email": "other@x.com", "name": "Other", "password": "longpassword"}, true); code != 409 {
		t.Errorf("second account on a phone: got %d, want 409", code)
	}
	// The app signs in without a password, and the session works for the farm routes.
	code, body := localCall(t, ts, "POST", "/api/local/session", testLocalToken)
	if code != 200 || !strings.Contains(body, `"token":"`) {
		t.Fatalf("session: %d %s", code, body)
	}
	tok := body[strings.Index(body, `"token":"`)+9:]
	tok = tok[:strings.Index(tok, `"`)]
	req, _ := http.NewRequest("GET", ts.URL+"/api/me", nil)
	req.AddCookie(&http.Cookie{Name: "fm_session", Value: tok})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Errorf("/api/me with the app's session: %d", res.StatusCode)
	}
}

func TestLaptopHasNoPhoneRoutes(t *testing.T) {
	ts := newServer(t) // a laptop started without a token
	if code, _ := localCall(t, ts, "GET", "/api/local/status", testLocalToken); code != 404 {
		t.Errorf("phone routes on a laptop: got %d, want 404", code)
	}
}
