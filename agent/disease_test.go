package main

import "testing"

func TestParseWatchAndSources(t *testing.T) {
	res, err := parseWatch("Here you go: {\"summary\":\"ok\",\"alerts\":[{\"disease\":\"PPR\",\"sources\":[{\"url\":\"https://a.gov/x\"},{\"url\":\"https://made.up/y\"}]}]} done")
	if err != nil || res.Summary != "ok" || len(res.Alerts) != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	seen := map[string]string{"https://a.gov/x": "Dept"}
	kept := citedSources(res.Alerts[0].Sources, seen)
	if len(kept) != 1 || kept[0].Title != "Dept" {
		t.Errorf("only cited pages the search returned: %+v", kept)
	}
	if got := citedSources([]source{{URL: "https://made.up/y"}}, seen); len(got) != 0 {
		t.Errorf("no fallback to other results: %+v", got)
	}
	if res, err := parseWatch("{\"summary\":\"nothing\"}"); err != nil || res.Alerts == nil {
		t.Errorf("empty alerts list: %+v %v", res, err)
	}
	if _, err := parseWatch("no json"); err == nil {
		t.Error("bad answer refused")
	}
}
