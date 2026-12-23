package plantnet

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestDiseases(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
		}
		if r.URL.Path != "/v2/diseases/identify" || len(r.MultipartForm.File["images"]) != 2 || len(r.MultipartForm.Value["organs"]) != 2 {
			t.Errorf("%s with %d photos", r.URL.Path, len(r.MultipartForm.File["images"]))
		}
		w.Write([]byte(`{"results":[{"name":"APHISP","score":0.91,"description":"Aphis sp."},{"name":"X","score":0.02,"description":""}]}`))
	}))
	defer ts.Close()
	got, err := New("k", ts.URL).Diseases(context.Background(), []Photo{{[]byte("a"), "image/jpeg"}, {[]byte("b"), "image/png"}})
	if err != nil || len(got) != 2 || got[0].Name != "Aphis sp." || got[0].Score != 0.91 || got[1].Name != "X" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := New("k", ts.URL).Diseases(context.Background(), []Photo{{[]byte("a"), "image/webp"}}); err == nil {
		t.Error("WebP accepted")
	}
}

// TestLiveDiseases sends one picture to the real service: LIVE_PHOTO=leaf.jpg with FARM_PLANTNET_KEY set.
func TestLiveDiseases(t *testing.T) {
	photo, key := os.Getenv("LIVE_PHOTO"), os.Getenv("FARM_PLANTNET_KEY")
	if photo == "" || key == "" {
		t.Skip("set LIVE_PHOTO and FARM_PLANTNET_KEY to ask Pl@ntNet")
	}
	raw, err := os.ReadFile(photo)
	if err != nil {
		t.Fatal(err)
	}
	got, err := New(key, "").Diseases(context.Background(), []Photo{{raw, "image/jpeg"}})
	t.Logf("%+v %v", got, err)
	if err != nil && !errors.Is(err, ErrNotFound) {
		t.Error("Pl@ntNet refused the request")
	}
}
