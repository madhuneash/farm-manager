package catalog

import (
	"regexp"
	"strings"
)

// HarvestUnit is a way a crop's harvest is counted: nuts, bunches, poles, tonnes. Grams is about what one weighs, 0 when
// that differs too much to say. The farmer can always correct it.
type HarvestUnit struct {
	Label  string `json:"label"`
	Grams  int64  `json:"grams"`
	Weight bool   `json:"weight,omitempty"` // a unit of weight, so nothing has to be guessed
	Own    bool   `json:"own,omitempty"`    // the weight is from this farm's last harvest
	Guess  bool   `json:"guess,omitempty"`  // the weight is the agent's, and nothing confirms it
}

var (
	unitKg      = HarvestUnit{Label: "kg", Grams: 1000, Weight: true}
	unitQuintal = HarvestUnit{Label: "quintals", Grams: 100_000, Weight: true}
	unitTonne   = HarvestUnit{Label: "tonnes", Grams: 1_000_000, Weight: true}
	unitCrate   = HarvestUnit{Label: "crates", Grams: 20_000}
)

func counted(label string, grams int64) HarvestUnit { return HarvestUnit{Label: label, Grams: grams} }

// harvestBook says how each crop's harvest is usually counted in India, the commonest first. The weights are typical ones,
// from TNAU, ICAR, NHB and market reports where they give one; docs/HARVEST-UNITS.md lists them.
var harvestBook = []struct {
	match []string
	units []HarvestUnit
}{
	{[]string{"coconut"}, []HarvestUnit{counted("nuts", 600), counted("tender coconuts", 1500), unitKg, unitTonne}},
	{[]string{"banana", "plantain"}, []HarvestUnit{counted("bunches", 15_000), counted("hands", 2000), unitKg, unitTonne}},
	{[]string{"teak", "mahogany", "rosewood", "sissoo", "gmelina"}, []HarvestUnit{unitTonne, counted("cubic feet", 0), counted("logs", 0), counted("trees", 0), unitKg}},
	{[]string{"sandalwood", "red_sanders"}, []HarvestUnit{unitKg, unitTonne, counted("logs", 0), counted("trees", 0)}},
	{[]string{"casuarina", "eucalyptus", "melia", "malabar_neem", "silver_oak", "acacia", "subabul", "poplar"}, []HarvestUnit{unitTonne, counted("poles", 0), counted("cubic feet", 0), counted("trees", 0), unitKg}},
	{[]string{"bamboo"}, []HarvestUnit{counted("poles", 0), counted("bundles", 0), unitTonne, unitKg}},
	{[]string{"sugarcane"}, []HarvestUnit{unitTonne, counted("canes", 1500), counted("bundles", 15_000), unitKg}},
	{[]string{"rice", "paddy"}, []HarvestUnit{counted("bags", 75_000), unitQuintal, unitTonne, unitKg}},
	{[]string{"maize", "corn"}, []HarvestUnit{unitQuintal, counted("cobs", 250), counted("bags", 50_000), unitTonne, unitKg}},
	{[]string{"cotton"}, []HarvestUnit{unitKg, unitQuintal}},
	{[]string{"jackfruit"}, []HarvestUnit{counted("fruits", 8000), unitKg, unitTonne}},
	{[]string{"papaya"}, []HarvestUnit{counted("fruits", 2000), unitCrate, unitKg, unitTonne}},
	{[]string{"pineapple"}, []HarvestUnit{counted("fruits", 1500), unitKg, unitTonne}},
	{[]string{"watermelon"}, []HarvestUnit{counted("fruits", 4000), unitKg, unitTonne}},
	{[]string{"pumpkin", "ash_gourd"}, []HarvestUnit{counted("fruits", 4000), unitKg, unitTonne}},
	{[]string{"mango"}, []HarvestUnit{unitKg, counted("fruits", 250), unitCrate, unitTonne}},
	{[]string{"lemon", "lime"}, []HarvestUnit{counted("fruits", 50), unitKg, counted("bags", 50_000)}},
	{[]string{"orange", "guava", "pomegranate", "sapota", "custard_apple", "dragon_fruit"}, []HarvestUnit{unitKg, counted("fruits", 0), unitCrate, unitTonne}},
	{[]string{"grape"}, []HarvestUnit{unitKg, unitCrate, unitTonne}},
	{[]string{"moringa", "drumstick"}, []HarvestUnit{counted("pods", 150), counted("bundles", 0), unitKg}},
	{[]string{"cabbage", "cauliflower", "lettuce"}, []HarvestUnit{unitKg, counted("heads", 0), counted("bags", 50_000), unitTonne}},
	{[]string{"leafy_greens", "spinach", "palak", "amaranth", "keerai", "fenugreek", "methi"}, []HarvestUnit{counted("bunches", 250), unitKg}},
	{[]string{"coriander", "mint", "dill"}, []HarvestUnit{counted("bunches", 100), unitKg}},
	{[]string{"curry_leaf"}, []HarvestUnit{unitKg, counted("bunches", 50)}},
	{[]string{"betel", "betel_vine", "betelvine"}, []HarvestUnit{counted("leaves", 0), counted("bundles", 0), unitKg}},
	{[]string{"rose", "gerbera", "carnation", "anthurium", "lily", "gladiolus", "orchid"}, []HarvestUnit{counted("stems", 0), counted("bunches", 0), unitKg}},
	{[]string{"jasmine", "marigold", "chrysanthemum", "crossandra", "tuberose"}, []HarvestUnit{unitKg}},
}

var harvestKinds = map[string][]HarvestUnit{
	"timber":    {unitTonne, counted("cubic feet", 0), counted("logs", 0), counted("poles", 0), unitKg},
	"cereal":    {unitQuintal, counted("bags", 50_000), unitKg, unitTonne},
	"pulse":     {unitKg, unitQuintal, counted("bags", 50_000)},
	"oilseed":   {unitKg, unitQuintal, counted("bags", 50_000)},
	"fruit":     {unitKg, counted("fruits", 0), unitCrate, unitTonne},
	"vegetable": {unitKg, unitCrate, counted("bags", 50_000), unitTonne},
	"tuber":     {unitKg, counted("bags", 50_000), unitTonne},
	"flower":    {unitKg, counted("stems", 0), counted("bunches", 0)},
	"fodder":    {unitKg, unitTonne, counted("bundles", 0)},
	"medicinal": {unitKg, counted("bunches", 100)},
	"":          {unitKg, unitQuintal, unitTonne, counted("bags", 50_000)},
}

// HarvestUnits is how a plant's harvest is counted, by its id or name, or else by its kind.
func HarvestUnits(id, name, category string) []HarvestUnit {
	list, _ := harvestUnits(id, name, category)
	return list
}

// MoreHarvest adds what the agent found. For a crop in the built-in list the list comes first and its weights stand; for any
// other crop the agent knows better than a list for the whole kind of plant.
func MoreHarvest(id, name, category string, found []HarvestUnit) []HarvestUnit {
	usual, listed := harvestUnits(id, name, category)
	found = CleanHarvest(found)
	out, had := []HarvestUnit{}, map[string]bool{}
	add := func(list []HarvestUnit) {
		for _, u := range list {
			if had[u.Label] {
				continue
			}
			had[u.Label] = true
			for _, k := range usual {
				if k.Label == u.Label && k.Grams > 0 {
					u = k
				}
			}
			out = append(out, u)
		}
	}
	if listed {
		add(usual)
		add(found)
	} else {
		add(found)
		add(usual)
	}
	return out
}

// CleanHarvest keeps what can be used of units that came from an agent.
func CleanHarvest(in []HarvestUnit) []HarvestUnit {
	out, had := []HarvestUnit{}, map[string]bool{}
	for _, u := range in {
		label := strings.ToLower(trimTo(u.Label, 30))
		c := HarvestUnit{Label: label, Grams: u.Grams}
		if w, _, ok := WeightUnit(label); ok {
			c = w
		} else if c.Grams < 0 || c.Grams > 50_000_000 {
			c.Grams = 0
		}
		if c.Label == "" || had[c.Label] || len(out) == 6 {
			continue
		}
		had[c.Label], c.Guess = true, !c.Weight && c.Grams > 0
		out = append(out, c)
	}
	return out
}

func harvestUnits(id, name, category string) (units []HarvestUnit, listed bool) {
	words := " " + strings.Join(plantWords(strings.ReplaceAll(id, "_", " ")+" "+name), " ") + " "
	for _, p := range harvestBook {
		for _, m := range p.match {
			if strings.Contains(words, " "+strings.Join(plantWords(strings.ReplaceAll(m, "_", " ")), " ")+" ") {
				return append([]HarvestUnit{}, p.units...), true
			}
		}
	}
	list, ok := harvestKinds[category]
	if !ok {
		list = harvestKinds[""]
	}
	return append([]HarvestUnit{}, list...), false
}

var bareWeight = regexp.MustCompile(`(?i)^(kgs?|kilos?|kilograms?|quintals?|tonnes?|tons?)$`)

// WeightUnit reads a unit of weight however it was typed: the unit it is kept as and how many of it one typed unit makes.
func WeightUnit(label string) (HarvestUnit, float64, bool) {
	g := LabelGrams(label)
	if g == 0 {
		return HarvestUnit{}, 0, false
	}
	if bareWeight.MatchString(strings.TrimSpace(label)) {
		switch g {
		case unitQuintal.Grams:
			return unitQuintal, 1, true
		case unitTonne.Grams:
			return unitTonne, 1, true
		}
	}
	return unitKg, float64(g) / 1000, true
}
