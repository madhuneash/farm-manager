package main

import (
	"encoding/json"
	"testing"
)

func TestParseResult(t *testing.T) {
	res, err := parseResult("Here you go:\n```json\n{\"summary\":\"Water less\",\"care\":[\"mulch\"],\"sources\":[{\"title\":\"TNAU\",\"url\":\"https://agritech.tnau.ac.in\"}]}\n```")
	if err != nil || res.Summary != "Water less" || len(res.Care) != 1 || len(res.Sources) != 1 {
		t.Fatalf("%v %+v", err, res)
	}
	for _, bad := range []string{"no json here", "{\"care\":[]}", "{broken"} {
		if _, err := parseResult(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestParsePlant(t *testing.T) {
	res, err := parsePlant("Here you go:\n{\"is_plant\":true,\"matches\":[{\"common_name\":\"Monstera\",\"scientific_name\":\"Monstera deliciosa\",\"confidence\":0.92}],\"care\":{\"name\":\"Monstera\"}}")
	if err != nil || len(res.Matches) != 1 || string(res.Care) != `{"name":"Monstera"}` {
		t.Fatalf("%v %+v", err, res)
	}
	if _, err := parsePlant(`{"is_plant":true,"matches":[]}`); err == nil {
		t.Error("a plant with no match should fail")
	}
	if res, err := parsePlant(`{"is_plant":false,"matches":[],"health":"a cat"}`); err != nil || res.IsPlant {
		t.Errorf("not a plant: %v %+v", err, res)
	}
	got := keepSources([]source{{URL: "https://made.up"}, {URL: "https://rhs.org.uk/x"}}, map[string]string{"https://rhs.org.uk/x": "RHS"})
	if len(got) != 1 || got[0].Title != "RHS" {
		t.Errorf("sources: %+v", got)
	}
}

func TestParseCrop(t *testing.T) {
	seen := map[string]string{"https://example.org/teak": "Teak"}
	res, err := parseCrop(`Here it is: {"found": true, "crop": {"name": "Teak", "kind": "timber", "sources": ["https://example.org/teak", "https://made.up"]}}`, seen)
	if err != nil || !res.Found || res.Crop["name"] != "Teak" {
		t.Fatalf("got %+v, %v", res, err)
	}
	if links := res.Crop["sources"].([]string); len(links) != 1 || links[0] != "https://example.org/teak" {
		t.Errorf("an invented link was kept: %v", links)
	}
	if res, err := parseCrop(`{"found": false}`, nil); err != nil || res.Found {
		t.Errorf("not a crop: %+v, %v", res, err)
	}
	if _, err := parseCrop("no idea", nil); err == nil {
		t.Error("an answer without JSON was accepted")
	}
}

func TestParseProduce(t *testing.T) {
	res, err := parseProduce(`Here: {"found": true, "items": [{"name": "Coir pith"}], "sources": [{"title": "a", "url": "https://a.org"}, {"title": "b", "url": "https://made-up.org"}]}`, map[string]string{"https://a.org": "A"})
	if err != nil || !res.Found || len(res.Items) != 1 || len(res.Sources) != 1 {
		t.Fatalf("%+v, %v", res, err)
	}
	if res, err := parseProduce(`{"found": false}`, nil); err != nil || res.Found {
		t.Errorf("not a plant: %+v, %v", res, err)
	}
	if _, err := parseProduce("sorry", nil); err == nil {
		t.Error("no JSON accepted")
	}
}

func TestParseHelpKeepsRealLinks(t *testing.T) {
	res, err := parseHelp(`Here: {"summary":"ok","sources":[{"title":"a","url":"https://a.org"},{"title":"b","url":"https://made-up.org"}]}`, map[string]string{"https://a.org": "A"})
	if err != nil || len(res["sources"].([]source)) != 1 || res["summary"] != "ok" {
		t.Fatalf("%v %v", res, err)
	}
	if _, err := parseHelp("sorry", nil); err == nil {
		t.Error("no JSON accepted")
	}
	var r helpRequest
	if err := json.Unmarshal([]byte(`{"question":"q","language":"Tamil","images":[{"media_type":"image/png","base64":"QQ=="}]}`), &r); err != nil || len(r.Images) != 1 || r.rest["question"] != "q" || r.rest["images"] != nil {
		t.Errorf("%+v %v", r, err)
	}
}
