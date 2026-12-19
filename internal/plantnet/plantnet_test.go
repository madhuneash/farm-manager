package plantnet

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIdentify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/identify/all" || r.URL.Query().Get("api-key") != "k" {
			http.Error(w, "bad", http.StatusUnauthorized)
			return
		}
		f, h, err := r.FormFile("images")
		if err != nil || h.Header.Get("Content-Type") != "image/jpeg" {
			http.Error(w, "no image", http.StatusBadRequest)
			return
		}
		b, _ := io.ReadAll(f)
		if string(b) != "JPEGDATA" || r.FormValue("organs") != "auto" {
			http.Error(w, "wrong form", http.StatusBadRequest)
			return
		}
		io.WriteString(w, `{"bestMatch":"Crassula ovata (Mill.) Druce","results":[
			{"score":0.91,"species":{"scientificNameWithoutAuthor":"Crassula ovata","commonNames":["Jade plant","Money tree"],"family":{"scientificNameWithoutAuthor":"Crassulaceae"}}},
			{"score":0.04,"species":{"scientificNameWithoutAuthor":"Portulacaria afra","commonNames":["Elephant bush"],"family":{"scientificNameWithoutAuthor":"Didiereaceae"}}}],
			"remainingIdentificationRequests":497}`)
	}))
	defer srv.Close()
	res, err := New("k", srv.URL).Identify(context.Background(), []byte("JPEGDATA"), "image/jpeg", "en")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Matches) != 2 || res.Matches[0].Scientific != "Crassula ovata" || res.Matches[0].Common[0] != "Jade plant" || res.Matches[0].Family != "Crassulaceae" || res.Remaining != 497 {
		t.Fatalf("got %+v", res)
	}
}

func TestIdentifyErrors(t *testing.T) {
	for code, want := range map[int]error{404: ErrNotFound, 429: ErrQuota, 401: ErrKey} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
		_, err := New("secret-key", srv.URL).Identify(context.Background(), []byte("x"), "image/png", "")
		srv.Close()
		if !errors.Is(err, want) {
			t.Fatalf("%d: got %v", code, err)
		}
	}
	if _, err := New("k", "").Identify(context.Background(), []byte("x"), "image/webp", ""); err == nil {
		t.Fatal("webp should be refused")
	}
	// A failed connection must not leak the key, which travels in the URL.
	_, err := New("secret-key", "http://127.0.0.1:1").Identify(context.Background(), []byte("x"), "image/jpeg", "")
	if err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Fatalf("got %v", err)
	}
}
