package api

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestPagesAreCompressed(t *testing.T) {
	body := strings.Repeat("const farm = 1;\n", 500)
	s := &Server{Static: fstest.MapFS{"index.html": {Data: []byte("<p>home")}, "js/app.js": {Data: []byte(body)}, "a.png": {Data: []byte("png")}}}
	h := s.static()
	get := func(path string, head ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		for i := 0; i+1 < len(head); i += 2 {
			r.Header.Set(head[i], head[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := get("/js/app.js", "Accept-Encoding", "gzip, br")
	if w.Header().Get("Content-Encoding") != "gzip" || w.Body.Len() > len(body)/5 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("not compressed: %v %d", w.Header(), w.Body.Len())
	}
	g, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := io.ReadAll(g); string(b) != body {
		t.Error("the page changed on the way")
	}
	if again := get("/js/app.js", "Accept-Encoding", "gzip", "If-None-Match", w.Header().Get("ETag")); again.Code != 304 {
		t.Errorf("an unchanged page is not sent again: %d", again.Code)
	}
	if plain := get("/js/app.js"); plain.Body.String() != body {
		t.Error("plain for those that can't unpack it")
	}
	if w := get("/a.png", "Accept-Encoding", "gzip"); w.Header().Get("Content-Encoding") != "" {
		t.Error("pictures are small already")
	}
	if w := get("/no/such/page"); w.Body.String() != "<p>home" {
		t.Error("the app's own links open the app")
	}
}

func TestLongAnswersAreCompressed(t *testing.T) {
	for _, n := range []int{10, 5000} {
		h := squeeze(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, strings.Repeat("rice ", n)) }))
		r := httptest.NewRequest("GET", "/api/farms/x/money", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var body io.Reader = w.Body
		if zip := w.Header().Get("Content-Encoding") == "gzip"; zip != (n > 1000) {
			t.Fatalf("%d: compressed %v", n, zip)
		} else if zip {
			body, _ = gzip.NewReader(w.Body)
		}
		if b, err := io.ReadAll(body); err != nil || strings.Count(string(b), "rice") != n {
			t.Errorf("%d: %v, %d words", n, err, strings.Count(string(b), "rice"))
		}
	}
}
