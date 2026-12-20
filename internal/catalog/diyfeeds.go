package catalog

import (
	_ "embed"
	"encoding/json"
)

//go:embed diyfeeds.json
var diyJSON []byte

// DIYFeed is a feed the farm can grow or make itself.
type DIYFeed struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Icon         string            `json:"icon"`
	Space        string            `json:"space"` // backyard (needs no farm land) | land
	For          []string          `json:"for"`
	What         string            `json:"what"`
	Grow         []string          `json:"grow"`
	StartDays    int               `json:"start_days"` // until the first harvest
	Yield        string            `json:"yield"`
	Feeding      map[string]string `json:"feeding"`       // species (or "fish") -> how much to give
	ReplaceShare float64           `json:"replace_share"` // about how much bought feed it can replace
	Care         []string          `json:"care"`
	Sources      []string          `json:"sources"`
}

type diyBook struct {
	Note  string    `json:"note"`
	Feeds []DIYFeed `json:"feeds"`
}

var diy = func() diyBook {
	var b diyBook
	if err := json.Unmarshal(diyJSON, &b); err != nil {
		panic("catalog: diyfeeds.json: " + err.Error())
	}
	return b
}()

// DIYNote says where the home-grown feed figures come from.
func DIYNote() string { return diy.Note }

// DIYFeeds lists the home-grown feeds that suit any of the species given, in catalog order.
func DIYFeeds(species []string) []DIYFeed {
	have := map[string]bool{}
	for _, sp := range species {
		have[sp] = true
	}
	out := []DIYFeed{}
	for _, f := range diy.Feeds {
		for _, sp := range f.For {
			if have[sp] {
				out = append(out, f)
				break
			}
		}
	}
	return out
}

// FeedingFor is how to feed a home-grown feed to a species ("fish" covers every fish).
func (f DIYFeed) FeedingFor(species string) string {
	if v, ok := f.Feeding[species]; ok {
		return v
	}
	if cs, ok := Get(species); ok && len(cs.FishStages) > 0 {
		return f.Feeding["fish"]
	}
	return ""
}
