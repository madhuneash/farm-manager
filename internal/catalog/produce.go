package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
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
}

// SoldAs is a unit the market sells it in. Grams is about what one weighs, 0 when that isn't known or doesn't matter.
type SoldAs struct {
	Label string `json:"label"`
	Grams int64  `json:"grams,omitempty"`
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
			units = []SoldAs{{"1 kg", 1000}}
		}
		p.Units = units
		out = append(out, p)
	}
	return out
}

// MoreProduce adds to found what the built-in list has besides.
func MoreProduce(found, usual []Produce) []Produce {
	out := append([]Produce{}, found...)
	for _, u := range usual {
		same := false
		for _, f := range found {
			if same = sameProduce(f.Name, u.Name) || f.Main && u.Main; same {
				break
			}
		}
		if !same {
			out = append(out, u)
		}
	}
	return CleanProduce(out)
}

// sameProduce says whether all the words of one name are in the other: "Fresh coir pith" and "Coir pith".
func sameProduce(a, b string) bool {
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
