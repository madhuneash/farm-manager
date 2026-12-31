package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

//go:embed produce.json
var produceRaw []byte

// Produce is one thing a plant is sold as: its fruit, flowers or leaves, the whole plant, or something made from it.
type Produce struct {
	Name     string   `json:"name"`
	Category string   `json:"category"`        // the shop's: produce | plants | compost | other
	Main     bool     `json:"main,omitempty"`  // what the farmer weighs and logs as the harvest
	Made     bool     `json:"made,omitempty"`  // dried, pressed, ground ... after the harvest
	Needs    string   `json:"needs,omitempty"` // the machine it takes, if any
	Units    []SoldAs `json:"units"`           // the commonest first
	Found    bool     `json:"-"`               // by the agent, not from the built-in list
}

// SoldAs is a unit the market sells it in. Grams is about what one weighs, 0 when that isn't known or doesn't matter.
type SoldAs struct {
	Label string `json:"label"`
	Grams int64  `json:"grams,omitempty"`
	Guess bool   `json:"-"` // the weight is the agent's, and nothing confirms it
}

var produceBook struct {
	Plants []struct {
		Match []string  `json:"match"`
		Items []Produce `json:"items"`
	} `json:"plants"`
	Kinds map[string][]Produce `json:"kinds"`
}

func init() {
	if err := json.Unmarshal(produceRaw, &produceBook); err != nil {
		panic(fmt.Sprintf("catalog: bad produce.json: %v", err))
	}
}

// UsualProduce is what a plant is commonly sold as, from the built-in list: by its id or name, or else by its kind.
func UsualProduce(id, name, category string) []Produce {
	words := " " + strings.Join(plantWords(strings.ReplaceAll(id, "_", " ")+" "+name), " ") + " "
	for _, p := range produceBook.Plants {
		for _, m := range p.Match {
			if strings.Contains(words, " "+strings.Join(plantWords(strings.ReplaceAll(m, "_", " ")), " ")+" ") {
				return CleanProduce(p.Items)
			}
		}
	}
	list, ok := produceBook.Kinds[category]
	if !ok {
		list = produceBook.Kinds[""]
	}
	return CleanProduce(list)
}

var notLetters = regexp.MustCompile(`[^\pL\pM]+`)

// plantWords are the words of a name, in the singular, so "Coconuts" finds coconut.
func plantWords(s string) []string {
	out := strings.Fields(notLetters.ReplaceAllString(strings.ToLower(s), " "))
	for i, w := range out {
		switch {
		case strings.HasSuffix(w, "ies") && len(w) > 4:
			w = w[:len(w)-3] + "y"
		case strings.HasSuffix(w, "oes"):
			w = w[:len(w)-2]
		case strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") && len(w) > 3:
			w = w[:len(w)-1]
		}
		out[i] = w
	}
	return out
}

var weightLabel = regexp.MustCompile(`(?i)^(\d+(?:\.\d+)?)?\s*(g|gm|gram|grams|kg|kilo|kilogram|kilograms|quintal|quintals|tonne|tonnes|ton|tons)$`)

// LabelGrams reads "500 g", "5 kg" and "1 tonne".
func LabelGrams(label string) int64 {
	m := weightLabel.FindStringSubmatch(strings.TrimSpace(label))
	if m == nil {
		return 0
	}
	n := 1.0
	if m[1] != "" {
		n, _ = strconv.ParseFloat(m[1], 64)
	}
	switch u := strings.ToLower(m[2]); u[0] {
	case 'k':
		n *= 1000
	case 'q':
		n *= 100_000
	case 't':
		n *= 1_000_000
	}
	return int64(n + 0.5)
}

// CleanProduce keeps what can be used of a list that came from an agent or a page.
func CleanProduce(in []Produce) []Produce {
	out, seen := []Produce{}, map[string]bool{}
	for _, p := range in {
		p.Name, p.Needs = trimTo(p.Name, 50), trimTo(p.Needs, 60)
		if key := strings.Join(plantWords(p.Name), " "); p.Name == "" || seen[key] || len(out) == 14 {
			continue
		} else {
			seen[key] = true
		}
		switch p.Category {
		case "produce", "plants", "compost", "other":
		default:
			p.Category = "produce"
		}
		p.Made = p.Made || p.Needs != ""
		p.Main = p.Main && !p.Made && p.Category != "plants" // the harvest isn't seedlings or seeds
		units, had := []SoldAs{}, map[string]bool{}
		for _, u := range p.Units {
			u.Label = trimTo(u.Label, 30)
			if g := LabelGrams(u.Label); g > 0 {
				u.Grams = g
				if u.Label[0] < '0' || u.Label[0] > '9' {
					u.Label = "1 " + strings.ToLower(u.Label)
				}
			}
			if u.Label == "" || had[strings.ToLower(u.Label)] || len(units) == 6 {
				continue
			}
			if u.Grams < 0 || u.Grams > 50_000_000 {
				u.Grams = 0
			}
			had[strings.ToLower(u.Label)] = true
			units = append(units, u)
		}
		if len(units) == 0 {
			units = []SoldAs{{Label: "1 kg", Grams: 1000}}
		}
		p.Units = units
		out = append(out, p)
	}
	return out
}

// MoreProduce puts what the agent found together with the plant's built-in list. Where the list knows better it wins: its
// weights replace the agent's, and only its harvest is the harvest. Weights that only the agent gives are marked as guesses.
// What is harvested comes first.
func MoreProduce(id, name, category string, found []Produce) []Produce {
	usual := UsualProduce(id, name, category)
	var crop *Produce
	for i := range usual {
		if usual[i].Main {
			crop = &usual[i]
		}
	}
	own := crop != nil && !anyPlant(crop.Name) // the list names this very crop, not just "Fruit"
	out, had, harvest := []Produce{}, map[string]bool{}, false
	for _, f := range found {
		var like *Produce
		for i := range usual {
			if u := &usual[i]; sameProduce(f.Name, u.Name) && (like == nil || len(u.Name) > len(like.Name)) {
				like = u
			}
		}
		if like == nil && own && sameCrop(f.Name, crop.Name) {
			like = crop
		}
		if own {
			f.Main = like == crop
		} else {
			f.Main = f.Main && !harvest // leaves or seeds beside the crop aren't logged as its harvest
		}
		harvest = harvest || f.Main
		units := []SoldAs{}
		for _, u := range f.Units {
			u.Guess = u.Grams > 0 && LabelGrams(u.Label) == 0
			if like != nil {
				for _, k := range like.Units {
					if k.Grams > 0 && strings.EqualFold(k.Label, u.Label) {
						u.Grams, u.Guess = k.Grams, false
					}
				}
			}
			units = append(units, u)
		}
		if like != nil {
			had[like.Name] = true
			if like == crop {
				units = append(units, like.Units...) // doubles go when it is cleaned
			}
		}
		f.Units, f.Found = units, true
		out = append(out, f)
	}
	for _, u := range usual {
		if !had[u.Name] && !(u.Main && harvest) {
			out = append(out, u)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Main && !out[j].Main })
	return CleanProduce(out)
}

// anyPlant says whether a harvest's name is one the list uses for a whole kind of plant, such as "Fruit".
func anyPlant(name string) bool {
	for _, list := range produceBook.Kinds {
		for _, p := range list {
			if p.Main && p.Name == name {
				return true
			}
		}
	}
	return false
}

// plainWords describe a crop without making it something else.
var plainWords = map[string]bool{"mature": true, "ripe": true, "raw": true, "fresh": true, "whole": true, "dry": true, "brown": true, "green": true, "husked": true, "dehusked": true,
	"large": true, "medium": true, "small": true, "organic": true, "loose": true, "with": true, "without": true, "husk": true, "nut": true}

// sameCrop says whether a found name is the crop itself, only described: "Mature dry coconut", but not "Coconut leaf bundle".
func sameCrop(found, crop string) bool {
	left := map[string]bool{}
	for _, w := range plantWords(crop) {
		left[w] = true
	}
	for _, w := range plantWords(found) {
		if left[w] {
			delete(left, w)
		} else if !plainWords[w] {
			return false
		}
	}
	return len(left) == 0
}

// sameProduce says whether all the words of one name are in the other: "Fresh coir pith" and "Coir pith".
func sameProduce(a, b string) bool {
	plain := func(s string) string { s, _, _ = strings.Cut(s, "("); return strings.Join(plantWords(s), " ") }
	if p := plain(a); p != "" && p == plain(b) { // "Copra (dried kernel)"
		return true
	}
	x, y := plantWords(a), plantWords(b)
	if len(x) > len(y) {
		x, y = y, x
	}
	if len(x) == 0 || len(x) == 1 && len(y) > 1 { // "Coconut" isn't "Coconut oil"
		return false
	}
	for _, w := range x {
		found := false
		for _, v := range y {
			found = found || v == w
		}
		if !found {
			return false
		}
	}
	return true
}

func trimTo(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		s = strings.TrimSpace(string(r[:n]))
	}
	return s
}
