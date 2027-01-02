package api

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// The shop is served on its own, so it has its own copy of the translator.
func TestWebWords(t *testing.T) {
	a, err := os.ReadFile("../../web/static/js/words.js")
	b, err2 := os.ReadFile("../../web/shop/words.js")
	if err != nil || err2 != nil || !bytes.Equal(a, b) {
		t.Error("the two copies of words.js differ", err, err2)
	}
	for _, f := range []string{"static/js/words-ta.json", "static/js/words-hi.json", "shop/words-ta.json", "shop/words-hi.json"} {
		raw, err := os.ReadFile("../../web/" + f)
		words := map[string]string{}
		if err != nil || json.Unmarshal(raw, &words) != nil || words["My orders"] == "" || words["My orders"] == "My orders" {
			t.Errorf("%s: no words (%v)", f, err)
		}
	}
}
