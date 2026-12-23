package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

const helpAnswer = `{"summary":"Likely worms.","urgency":"SOON","urgency_why":"weak",
 "causes":[{"name":"","english":"Lumpy skin disease (LSD)","kind":"Disease","likelihood":"certain","why":"spots","check":["fever",""]}],
 "do_now":["Keep it apart"],"organic":[{"name":"Neem","amount":"50 g"},{"name":""}],
 "inorganic":[{"name":"Ivermectin","amount":"0.2 mg per kg","wait":"28 days","vet":true}],
 "avoid":[],"prevention":["Vaccinate"],"ask":[],"sources":[{"title":"Page","url":"%s"},{"title":"Bad","url":"javascript:alert(1)"}]}`

func TestHelpKeepsAmountsOnlyWithASource(t *testing.T) {
	var seen map[string]any
	link := ""
	c, pages := testChat(t, modelReplying(t, &seen, func(string) string { return fmt.Sprintf(helpAnswer, link) }))
	ask := HelpRequest{Question: "Lumps on the skin", Language: "Tamil", Today: "2026-12-23", Country: "IN",
		Subject: HelpSubject{Kind: "one animal", Name: "Cow"}, Images: []HelpImage{{"image/jpeg", "QUJD"}, {"image/png", "REVG"}}}

	link = pages.URL + "/lsd-news"
	got, err := c.Help(context.Background(), ask)
	if err != nil {
		t.Fatal(err)
	}
	if got.Unchecked || len(got.Sources) != 1 || got.Inorganic[0].Amount == "" || !got.Inorganic[0].Vet {
		t.Errorf("with a source: %+v", got)
	}
	if len(got.Organic) != 1 || got.Urgency != "soon" || got.Causes[0].Name != "Lumpy skin disease (LSD)" || got.Causes[0].Kind != "disease" || got.Causes[0].Likelihood != "low" || len(got.Causes[0].Check) != 1 {
		t.Errorf("not cleaned: %+v", got)
	}
	parts := seen["messages"].([]any)[1].(map[string]any)["content"].([]any)
	text := parts[0].(map[string]any)["text"].(string)
	if len(parts) != 3 || !strings.Contains(text, "Answer in Tamil") || strings.Contains(text, "QUJD") {
		t.Errorf("sent %d parts: %s", len(parts), text)
	}

	link = pages.URL + "/unrelated" // opens, but isn't about the cause
	got, err = c.Help(context.Background(), ask)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Unchecked || got.Inorganic[0].Amount != "" || got.Inorganic[0].Wait == "" || got.Organic[0].Amount == "" {
		t.Errorf("without a source: %+v", got)
	}
}

func TestHelpSaysWhenThePhotoWasNotSeen(t *testing.T) {
	photo := []HelpImage{{"image/jpeg", "QUJD"}}
	for _, c := range []struct {
		seen   string
		images []HelpImage
		want   bool
	}{{`"photo_seen": true,`, photo, false}, {`"photo_seen": false,`, photo, true}, {"", photo, true}, {"", nil, false}, {`"photo_seen": false,`, nil, false}} {
		var sent map[string]any
		client, _ := testChat(t, modelReplying(t, &sent, func(string) string { return "{" + c.seen + `"summary": "Could be worms.", "causes": []}` }))
		got, err := client.Help(context.Background(), HelpRequest{Question: "Thin", Language: "English", Images: c.images})
		if err != nil {
			t.Fatal(err)
		}
		if got.PhotoUnread != c.want || got.PhotoSeen != nil {
			t.Errorf("%q with %d photos: unread %v", c.seen, len(c.images), got.PhotoUnread)
		}
	}
}

func TestACropPhotoThatWasDescribedCountsAsSeen(t *testing.T) {
	for seen, unread := range map[string]bool{"Dark streaks on a palm trunk.": false, "": true} {
		second := ""
		client, _ := testChat(t, modelReplying(t, nil, func(user string) string {
			if strings.Contains(user, "The farmer says it is: a crop plot, Coconut") {
				return `{"seen": "` + seen + `"}`
			}
			second = user
			return `{"summary": "Stem bleeding.", "causes": [], "photo_seen": false}`
		}))
		got, err := client.Help(context.Background(), HelpRequest{Language: "English", Images: []HelpImage{{"image/jpeg", "QUJD"}}, Subject: HelpSubject{Kind: "a crop plot", Name: "Coconut"}})
		if err != nil {
			t.Fatal(err)
		}
		if got.PhotoUnread != unread || seen != "" && !strings.Contains(second, seen) {
			t.Errorf("%q: unread %v, asked %s", seen, got.PhotoUnread, second)
		}
	}
}

func TestSmallSlipsInAnAnswerAreMended(t *testing.T) {
	type answer struct {
		A []map[string]string `json:"a"`
		B []string            `json:"b"`
	}
	for _, text := range []string{
		`{"a": [{"n": "x, ]}"}], "b": ["y"]}`,
		`{"a": [{"n": "x, ]}"], "b": ["y"]}`,
		`{"a": [{"n": "x, ]}",}], "b": ["y",],}`,
		`{"a": [{"n": "x, ]}"}], "b": ["y"]`,
		`{"a": [{"n": "x, ]}"}], "b": ["y"]}} and {more}`,
	} {
		var got answer
		if err := jsonObject(text, &got); err != nil || len(got.A) != 1 || got.A[0]["n"] != "x, ]}" || len(got.B) != 1 || got.B[0] != "y" {
			t.Errorf("%s: %v %+v", text, err, got)
		}
	}
	for _, text := range []string{`{"a": [{"n": "cut off in the mid}`, `{"b": ["y" "z"]}`} {
		if err := jsonObject(text, &answer{}); err == nil {
			t.Errorf("accepted %s", text)
		}
	}
}

func TestHelpAsksOnceForABrokenAnswerAgain(t *testing.T) {
	var sent map[string]any
	calls := 0
	c, _ := testChat(t, modelReplying(t, &sent, func(string) string {
		if calls++; calls == 1 {
			return `{"summary" "Could be worms.", "causes": []}`
		}
		return `{"summary": "Could be worms.", "causes": []}`
	}))
	got, err := c.Help(context.Background(), HelpRequest{Question: "Thin", Language: "English"})
	if err != nil || got.Summary != "Could be worms." || calls != 2 {
		t.Errorf("%d calls, %v, %+v", calls, err, got)
	}
}

func TestAContagiousDiseaseInThePhotoIsKept(t *testing.T) {
	photo := []HelpImage{{"image/jpeg", "QUJD"}}
	mange := `{"summary": "Mange.", "urgency": "watch", "causes": [{"name": "Mange", "english": "Mange", "likelihood": "high", "kind": "parasite"}%s]}`
	for _, c := range []struct {
		name, verdict, more, animal string
		urgency, first, like        string
		calls                       int
	}{
		{"left out", "fits", "", "Cow", "now", "Lumpy skin disease", "medium", 4},
		{"played down", "Fits", `, {"name": "LSD", "english": "Lumpy skin disease (LSD)", "likelihood": "low", "kind": "disease"}`, "Cow", "now", "Mange", "high", 4},
		{"only possible", "possible", "", "Cow", "soon", "Mange", "high", 4},
		{"no sign", "no sign", "", "Cow", "watch", "Mange", "high", 4},
		{"no such list", "fits", "", "Rohu", "watch", "Mange", "high", 2},
	} {
		calls, second := 0, ""
		client, _ := testChat(t, modelReplying(t, nil, func(user string) string {
			calls++
			if strings.Contains(user, "The diseases:") {
				return `{"seen": "Round lumps on the neck.", "contagious": [{"name": "Lumpy skin disease", "verdict": "` + c.verdict + `", "why": "Round lumps."}, {"name": "Made up", "verdict": "fits", "why": ""}]}`
			}
			second = user
			return fmt.Sprintf(mange, c.more)
		}))
		got, err := client.Help(context.Background(), HelpRequest{Language: "English", Images: photo, Subject: HelpSubject{Kind: "one animal", Name: c.animal}})
		if err != nil {
			t.Fatal(err)
		}
		if got.Urgency != c.urgency || got.Causes[0].Name != c.first || got.Causes[0].Likelihood != c.like || calls != c.calls || strings.Contains(second, "Made up") {
			t.Errorf("%s: %d calls, %+v", c.name, calls, got)
		}
		if c.name == "played down" && (len(got.Causes) != 2 || got.Causes[1].Likelihood != "medium") {
			t.Errorf("%s: %+v", c.name, got.Causes)
		}
		if c.calls == 4 && (got.PhotoUnread || !strings.Contains(second, "Round lumps on the neck")) {
			t.Errorf("%s: the look wasn't used: %v %s", c.name, got.PhotoUnread, second)
		}
	}
	for text, want := range map[string]bool{"PPR in goats": true, "Peste des petits ruminants": true, "Goat pox": false} {
		if says(text, "peste des petits ruminants (PPR)") != want {
			t.Errorf("%s: %v", text, !want)
		}
	}
}

func TestSeveralLooksAreWeighed(t *testing.T) {
	for _, c := range []struct {
		looks [3]string
		want  string
	}{
		{[3]string{"fits", "no sign", "fits"}, "fits"},
		{[3]string{"no sign", "fits", "no sign"}, "possible"},
		{[3]string{"no sign", "possible", "no sign"}, "possible"},
		{[3]string{"no sign", "no sign", "no sign"}, "no sign"},
		{[3]string{"something else", "no sign", "no sign"}, "no sign"},
	} {
		n := 0
		client, _ := testChat(t, modelReplying(t, nil, func(string) string {
			n++
			return `{"seen": "A cow.", "contagious": [{"name": "lumpy skin disease", "verdict": "` + c.looks[n-1] + `", "why": "x"}]}`
		}))
		got := client.chat.look(context.Background(), HelpRequest{Language: "English", Subject: HelpSubject{Kind: "one animal", Name: "Cow"}}, []string{"data:image/jpeg;base64,QUJD"})
		if got == nil || n != 3 || got.Contagious[0].Verdict != c.want {
			t.Errorf("%v: %d looks, %+v", c.looks, n, got)
		}
	}
}

func TestAPossibleContagiousDiseaseKeepsTheAnimalApart(t *testing.T) {
	for _, language := range []string{"English", "Tamil", "Hindi", "Telugu"} {
		words, ok := keepApart[language]
		if !ok {
			words = keepApart["English"]
		}
		for verdict, want := range map[string]string{"fits": words[0], "possible": words[1], "no sign": "Feed it"} {
			out := HelpResult{Urgency: "watch", DoNow: []string{"Feed it"}, Causes: []HelpCause{{Name: "1"}, {Name: "2"}, {Name: "3"}, {Name: "4"}}}
			l := PhotoLook{Contagious: []PhotoMatch{{"lumpy skin disease", verdict, "Lumps."}}}
			l.addTo(&out, language)
			urgency, at := map[string]string{"fits": "now", "possible": "soon", "no sign": "watch"}[verdict], map[string]int{"fits": 0, "possible": 3}
			if out.DoNow[0] != want || out.Urgency != urgency || len(out.Causes) != 4 {
				t.Errorf("%s, %s: %+v", language, verdict, out)
			}
			if i, listed := at[verdict]; listed && out.Causes[i].Name != "Lumpy skin disease" {
				t.Errorf("%s: %+v", verdict, out.Causes)
			}
		}
	}
}

func TestTheRecogniserAndTheLookAreWeighed(t *testing.T) {
	const lsd = "lumpy skin disease"
	for _, c := range []struct {
		look  string // "" when the model can't see pictures
		score float64
		want  string
	}{
		{"fits", 0.1, "fits"}, {"possible", 0.8, "fits"}, {"possible", 0.4, "possible"}, {"no sign", 0.95, "possible"},
		{"no sign", 0.2, "no sign"}, {"", 0.9, "possible"}, {"", 0.1, ""},
	} {
		var l *PhotoLook
		if c.look != "" {
			l = &PhotoLook{Seen: "A cow.", Contagious: []PhotoMatch{{lsd, c.look, "x"}}}
		}
		got := l.weigh(HelpRequest{Language: "Tamil", Subject: HelpSubject{Kind: "one animal", Name: "Cow"}, PhotoModel: []HelpHint{{Name: "healthy", Score: 1 - c.score}, {Name: lsd, Score: c.score}}})
		switch {
		case c.want == "" && got != nil, c.want != "" && (got == nil || got.Contagious[0].Verdict != c.want):
			t.Errorf("%+v: %+v", c, got)
		case c.look == "no sign" && c.want == "possible" && !strings.Contains(got.Contagious[0].Why, "95%"):
			t.Errorf("why: %s", got.Contagious[0].Why)
		}
	}
}
