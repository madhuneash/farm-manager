package shop

import (
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

// The customer's own page: both addresses can be changed and removed, and the account deleted with its password.
func TestMyAccountOnTheWebsite(t *testing.T) {
	r := newRig(t)
	ts := httptest.NewServer((&Web{S: r.s, Pages: fstest.MapFS{"index.html": {Data: []byte("<!DOCTYPE html>shop")}}, Shared: fstest.MapFS{}}).Handler())
	defer ts.Close()
	jar, _ := cookiejar.New(nil)
	a := &visitor{t, ts.URL, &http.Client{Jar: jar}}
	home := `{"name":"Meena Sample","phone":"9000000001","address":{"line1":"1 Test Street","city":"Exampleville","postcode":"600001"},"billing":{"name":"Sample Office","line1":"9 Office Road","city":"Exampleville","postcode":"600002"}}`
	a.do("PUT", "/api/me/details", home, 401)
	a.do("POST", "/api/me/delete", `{"password":"sample-pass"}`, 401)
	a.do("POST", "/api/register", `{"name":"Meena","email":"meena@example.com","password":"sample-pass"}`, 200)
	a.do("PUT", "/api/me/details", home, 200)
	me := a.do("GET", "/api/me", "", 200)["customer"].(map[string]any)
	if me["has_password"] != true || me["name"] != "Meena Sample" || me["address"].(map[string]any)["line1"] != "1 Test Street" || me["billing"].(map[string]any)["line1"] != "9 Office Road" {
		t.Fatal(me)
	}
	a.do("PUT", "/api/me/details", `{"name":"Meena","phone":"9000000001","address":{"line1":"1 Test Street","city":"Exampleville","postcode":"12"}}`, 400)
	me = a.do("DELETE", "/api/me/details", "", 200)["customer"].(map[string]any)
	if me["address"] != nil || me["billing"] != nil || me["phone"] != "" || me["email"] != "meena@example.com" {
		t.Fatal("only the saved details go:", me)
	}
	a.do("POST", "/api/me/delete", `{"password":"wrong-pass"}`, 400)
	if a.do("GET", "/api/me", "", 200)["customer"] == nil {
		t.Fatal("a wrong password deletes nothing")
	}
	a.do("POST", "/api/me/delete", `{"password":"sample-pass"}`, 200)
	if a.do("GET", "/api/me", "", 200)["customer"] != nil {
		t.Fatal("still signed in")
	}
	a.do("POST", "/api/login", `{"email":"meena@example.com","password":"sample-pass"}`, 401)
	a.do("POST", "/api/register", `{"name":"Meena","email":"meena@example.com","password":"another-pass"}`, 200) // the address is free again
}
