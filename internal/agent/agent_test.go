package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAskSendsTokenAndCleansAnswer(t *testing.T) {
	var got Request
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/advice" || r.Header.Get("Authorization") != "Bearer s3cret" {
			http.Error(w, `{"error":"bad token"}`, http.StatusUnauthorized)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		_ = json.NewEncoder(w).Encode(Result{
			Summary:    strings.Repeat("a", 5000),
			Watering:   &Watering{Advice: "every 3 days", IntervalDays: 900},
			Fertilizer: []FertStep{{When: "day 0", What: "compost", Type: "biological"}},
			Sources:    []Source{{Title: "FAO", URL: "https://www.fao.org/x"}, {Title: "bad", URL: "javascript:alert(1)"}},
		})
	}))
	defer ts.Close()

	c, err := New(ts.URL+"/", "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Ask(context.Background(), Request{Today: "2026-06-01", Plot: PlotInfo{Crop: "Okra"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Plot.Crop != "Okra" {
		t.Errorf("agent got %+v", got)
	}
	if len([]rune(res.Summary)) > 2001 || res.Watering.IntervalDays != 0 || res.Fertilizer[0].Type != "" {
		t.Errorf("answer not cleaned: %+v", res)
	}
	if len(res.Sources) != 1 || res.Sources[0].URL != "https://www.fao.org/x" {
		t.Errorf("sources: %+v", res.Sources)
	}

	bad, _ := New(ts.URL, "wrong")
	if _, err := bad.Ask(context.Background(), Request{}); err == nil || !strings.Contains(err.Error(), "bad token") {
		t.Errorf("want the agent's error, got %v", err)
	}
}

func TestNewValidatesURL(t *testing.T) {
	if c, err := New("", ""); c != nil || err != nil {
		t.Errorf("empty URL should mean no agent")
	}
	if _, err := New("ftp://x", ""); err == nil {
		t.Errorf("ftp accepted")
	}
}
