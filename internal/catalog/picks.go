package catalog

import (
	_ "embed"
	"encoding/json"
	"maps"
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
func Picks() map[string][]string { return maps.Clone(picks) }
