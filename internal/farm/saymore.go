package farm

import (
	"context"
	"math"
	"regexp"
	"strings"
	"time"
)

const wagesTo = "Wages: "

// saidWeekdays from Sunday, in the three languages.
var saidWeekdays = [7][]string{
	{"sunday", "ஞாயி", "रविवार", "इतवार"}, {"monday", "திங்கள", "திங்கட்", "सोमवार"}, {"tuesday", "செவ்வாய்", "मंगलवार"}, {"wednesday", "புதன்", "बुधवार"},
	{"thursday", "வியாழ", "गुरुवार", "गुरूवार", "बृहस्पति"}, {"friday", "வெள்ளிக்", "வெள்ளி", "शुक्रवार"}, {"saturday", "சனி", "शनिवार"},
}

// saidDay is the day of the week a word names, or -1.
func saidDay(tok string) int {
	for d, words := range saidWeekdays {
		if saidHas([]string{tok}, words) && !strings.HasPrefix(tok, "வெள்ளா") && !strings.HasPrefix(tok, "வெள்ளரி") {
			return d
		}
	}
	return -1
}

// saidWeekday is how many days ahead the named day of the week comes next: 1 to 7.
func saidWeekday(toks []string, today string) (int, bool) {
	t, err := time.Parse(dateLayout, today)
	if err != nil {
		return 0, false
	}
	for _, tok := range toks {
		if d := saidDay(tok); tok != "" && d >= 0 {
			ahead := (d - int(t.Weekday()) + 7) % 7
			if ahead == 0 {
				ahead = 7
			}
			return ahead, true
		}
	}
	return 0, false
}

// sharedMilk makes one entry for each animal of "Lakshmi and Kaveri gave 12 litres", an equal part each, to be looked at.
func sharedMilk(d Said) Said {
	each := math.Round(d.Qty/float64(len(d.Subjects))*100) / 100
	var all []Said
	for _, p := range d.Subjects {
		x := d
		x.SubjectType, x.SubjectID, x.SubjectName, x.CropID, x.Qty = p.Type, p.ID, p.Name, p.CropID, each
		x.Needs, x.Subjects, x.More = []string{}, []SaidPick{}, nil
		all = append(all, x)
	}
	out := all[0]
	out.More = all[1:]
	return out
}

// saidWorker is the one worker a sentence names, or nil.
func (s *Store) saidWorker(ctx context.Context, farmID string, toks []string) (*Worker, error) {
	list, err := s.Workers(ctx, farmID, "")
	if err != nil {
		return nil, err
	}
	var hit *Worker
	for i := range list {
		if list[i].LeftOn == "" && namedIn(list[i].Name, toks) > 1 {
			if hit != nil {
				return nil, nil
			}
			hit = &list[i]
		}
	}
	return hit, nil
}

var buyerFirst = regexp.MustCompile(`(?i)^(.{1,40}?)\s+(?:took|takes|bought|buys|has taken|got)\s`)
var buyerLast = regexp.MustCompile(`(?i)\sto\s+(.{1,40}?)(?:\s+(?:on|for|at)\s|[.,]|$)`)

// saidBuyer is who took something on credit.
func saidBuyer(text string) string {
	for _, re := range []*regexp.Regexp{buyerFirst, buyerLast} {
		if m := re.FindStringSubmatch(text); m != nil {
			return strings.TrimSpace(m[1])
		}
	}
	if f := strings.Fields(text); len(f) > 0 && f[0][0] > 127 { // Tamil and Hindi begin with the person
		return strings.TrimSuffix(f[0], ",")
	}
	return ""
}

var saidGood = []struct{ word, name string }{{"milk", "Milk"}, {"eggs", "Eggs"}, {"honey", "Honey"}}

// saidGoods is what was taken, when it is something the farm sells every day.
func saidGoods(toks []string) string {
	for _, g := range saidGood {
		if saidHas(toks, saidWords[g.word]) {
			return g.name
		}
	}
	for crop, words := range saidCrops {
		if saidHas(toks, append([]string{crop}, words...)) {
			return strings.ToUpper(crop[:1]) + crop[1:]
		}
	}
	return ""
}

// saidSaleCategory is the kind of income a thing sold is.
func saidSaleCategory(goods string) string {
	toks := saidTokens(goods)
	for _, g := range saidGood {
		if saidHas(toks, saidWords[g.word]) {
			return g.word
		}
	}
	if saidGoods(toks) != "" {
		return "crop_sale"
	}
	for sp, words := range saidSpecies {
		if saidHas(toks, words) {
			if sp == "chicken" || sp == "duck" || sp == "quail" {
				return "bird_sale"
			}
			return "animal_sale"
		}
	}
	return "other"
}
