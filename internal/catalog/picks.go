package catalog

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed picks.json
var picksJSON []byte

var picks = func() map[string][]string {
	var out map[string][]string
	if err := json.Unmarshal(picksJSON, &out); err != nil {
		panic("catalog: picks.json: " + err.Error())
	}
	return out
}()

// Picks are the usual answers a form offers in its drop-downs, by the kind of answer: "site", "breed:cow", "eggs".
// They are only suggestions: every drop-down also lets the farmer type something else.
// Breeds, couriers, feeds and usual prices fit the country: a list named "breed:sheep@GB" is for that country, "@*" for the ones without a list, and the plain
// one is for India and its neighbours, or when the country isn't known.
func Picks(country string) map[string][]string {
	home := map[string]bool{"": true, "IN": true, "LK": true, "BD": true, "NP": true, "PK": true, "BT": true}[country]
	out := make(map[string][]string, len(picks))
	for k, v := range picks {
		if strings.Contains(k, "@") {
			continue
		}
		if !home {
			if w, ok := picks[k+"@"+country]; ok {
				v = w
			} else if w, ok := picks[k+"@*"]; ok {
				v = w
			}
		}
		out[k] = v
	}
	return out
}
