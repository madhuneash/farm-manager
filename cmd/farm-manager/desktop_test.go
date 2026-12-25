package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The stop button's address answers only whoever holds the key in the data folder.
func TestDesktopStop(t *testing.T) {
	t.Chdir(t.TempDir())
	stopped := 0
	var h http.Handler
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.ServeHTTP(w, r) }))
	defer web.Close()
	var err error
	if h, err = desktopHandler(http.NotFoundHandler(), strings.TrimPrefix(web.URL, "http://"), func() { stopped++ }); err != nil {
		t.Fatal(err)
	}
	r, ok := findRunning()
	if !ok {
		t.Fatal("the running copy isn't found")
	}
	if (running{Addr: r.Addr, Key: "wrong"}).call(http.MethodPost, "stop") == nil || stopped != 0 {
		t.Error("stopped without the key")
	}
	if err := r.call(http.MethodPost, "stop"); err != nil || stopped != 1 {
		t.Errorf("stop: %v, %d", err, stopped)
	}
	web.Close()
	if _, ok := findRunning(); ok {
		t.Error("a copy that has stopped is still found")
	}
}
