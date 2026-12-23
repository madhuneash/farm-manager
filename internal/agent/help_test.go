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
