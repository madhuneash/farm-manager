package shop

import (
	"fmt"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Way is one usual way of selling a product, to start a listing from. The farmer can change any of it.
//
// They follow how Indian marketplaces and farm price lists sell: animals for meat by live weight, breeding stock by the
// animal, pair or set, ornamental fish by the piece or pair, eggs in 6, 10, 12 and trays of 30, and the rest in packs.
type Way struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Purpose   string `json:"purpose"` // "" | meat | breeding
	PerKg     bool   `json:"per_kg"`
	Qty       int64  `json:"qty"` // pieces, grams or millilitres in one unit
	UnitLabel string `json:"unit_label"`
	Stage     string `json:"stage,omitempty"` // the stage it is for
}

// Stage is how grown an animal is when it is sold, in its own word: chicks, growers, adults.
type Stage struct {
	ID   string `json:"id"` // baby | young | adult
	Name string `json:"name"`
}

// grown says what a species is called as it grows, and until what age in days it is the first and the second.
type grown struct {
	names    [3]string
	to1, to2 int
}

// Birds and fish take their ages from the breeding book. For the others the first word lasts as long as sellers use it.
var growing = map[string]grown{
	"chicken": {names: [3]string{"Chicks", "Growers", "Adults"}},
	"duck":    {names: [3]string{"Ducklings", "Growers", "Adults"}},
	"quail":   {names: [3]string{"Chicks", "Growers", "Adults"}},
	"cow":     {[3]string{"Calves", "Heifers and young bulls", "Adults"}, 365, 730},
	"buffalo": {[3]string{"Calves", "Heifers and young bulls", "Adults"}, 365, 1065},
	"goat":    {[3]string{"Kids", "Young goats", "Adults"}, 180, 273},
	"sheep":   {[3]string{"Lambs", "Young sheep", "Adults"}, 180, 273},
	"pig":     {[3]string{"Piglets", "Growers", "Adults"}, 70, 210},
	"rabbit":  {[3]string{"Kits", "Growers", "Adults"}, 56, 84},
	"horse":   {[3]string{"Foals", "Young horses", "Adults"}, 365, 1095},
	"dog":     {[3]string{"Puppies", "Young dogs", "Adults"}, 180, 547},
}

var stageIDs = [3]string{"baby", "young", "adult"}

func grownOf(sp catalog.Species) grown {
	g, ok := growing[sp.ID]
	if !ok {
		g.names = [3]string{"Little ones", "Young ones", "Adults"}
		if strings.HasPrefix(sp.Category, "fish") {
			g.names = [3]string{"Fry and fingerlings", "Young fish", "Full-grown"}
		}
	}
	if g.to1 == 0 {
		for _, k := range catalog.Breeding().Kinds {
			if k.Species == sp.ID {
				g.to1, g.to2 = k.BroodDays, min(k.SaleDays, k.FirstBreedDays)
				break
			}
		}
	}
	return g
}

// AnyStages are the words when the kind of animal isn't known.
func AnyStages() []Stage { return stages(catalog.Species{}) }

func stages(sp catalog.Species) []Stage {
	out := []Stage{}
	for i, n := range grownOf(sp).names {
		out = append(out, Stage{stageIDs[i], n})
	}
	return out
}

// stageAt is the stage at an age in days, "" when the ages aren't known. The last begins at the usual selling size, which
// broilers reach in about 6 weeks. It is only where the form starts: the farmer knows the animals.
func stageAt(sp catalog.Species, purpose string, days int) string {
	g := grownOf(sp)
	if purpose == "broiler" {
		g.to1, g.to2 = 21, 40
	}
	switch {
	case g.to1 == 0 || days < 0:
		return ""
	case days < g.to1:
		return "baby"
	case days < g.to2:
		return "young"
	}
	return "adult"
}

func stageName(species, stage string) string {
	sp, _ := catalog.Get(species)
	for _, x := range stages(sp) {
		if x.ID == stage {
			return x.Name
		}
	}
	return ""
}

// noMeat are never offered for meat. Cattle are left out as India's states restrict their slaughter.
var noMeat = map[string]bool{"dog": true, "horse": true, "cow": true, "buffalo": true}

func packs(per int64, unit, big string, sizes ...int64) []Way {
	var out []Way
	for _, n := range sizes {
		label := itoa(n) + " " + unit
		if n >= per {
			label = strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/float64(per)), ".0") + " " + big
		}
		out = append(out, Way{ID: "pack_" + itoa(n), Name: label, Qty: n, UnitLabel: label})
	}
	return out
}

// ways lists how something is usually sold. each is one animal's weight in grams, 0 when it was never weighed.
func ways(kind string, sp catalog.Species, each int64) []Way {
	switch kind {
	case "eggs":
		out := []Way{}
		for _, n := range []int64{6, 10, 12, 30} {
			label := itoa(n) + " eggs"
			if n == 30 {
				label = "Tray of 30"
			}
			out = append(out, Way{ID: "pack_" + itoa(n), Name: label, Qty: n, UnitLabel: label})
		}
		return append(out, Way{ID: "hatching", Name: "For hatching, 12 fertile eggs", Purpose: "breeding", Qty: 12, UnitLabel: "12 hatching eggs"})
	case "milk":
		return packs(1000, "ml", "litre", 500, 1000)
	case "honey":
		return packs(1000, "g", "kg", 250, 500, 1000)
	case "crop":
		return packs(1000, "g", "kg", 250, 500, 1000, 5000)
	case "store":
		return packs(1000, "g", "kg", 1000, 5000, 10000, 25000)
	case "animal", "batch":
	default:
		return nil
	}
	many := kind == "batch"
	out := []Way{}
	add := func(stage, purpose, id, name string, perKg bool, qty int64, label string) {
		out = append(out, Way{ID: stage + "_" + id, Name: name, Stage: stage, Purpose: purpose, PerKg: perKg, Qty: qty, UnitLabel: label})
	}
	one := func(stage, purpose string) { add(stage, purpose, purpose+"each", "Price for each", false, 1, "each") }
	kg := func(stage, purpose string) {
		add(stage, purpose, purpose+"kg", "By live weight, price for a kg", true, 1, "each")
	}
	lot := func(stage string, n int64, what string) {
		add(stage, "", "lot"+itoa(n), itoa(n)+" at a time", false, n, itoa(n)+" "+what)
	}
	couple := func(stage, purpose string) {
		add(stage, purpose, purpose+"pair", "A pair: 1 male and 1 female", false, 2, "pair")
	}
	// Little and half-grown ones are sold to grow out. Only full-grown animals go for meat or as breeding stock.
	switch {
	case strings.Contains(sp.Category, "ornamental"):
		for _, stage := range stageIDs {
			one(stage, "")
			lot(stage, 6, "fish")
		}
		lot("baby", 25, "young fish")
		couple("adult", "")
		one("adult", "breeding")
		couple("adult", "breeding")
	case strings.HasPrefix(sp.Category, "fish"): // fish seed goes by the hundred and the thousand
		lot("baby", 100, "young fish")
		lot("baby", 1000, "young fish")
		lot("young", 100, "young fish")
		one("young", "")
		if each > 0 && each <= 700 {
			n := (1000 + each/2) / each
			add("adult", "meat", "pack", "About 1 kg at a time, "+itoa(n)+" fish", true, n, "about 1 kg ("+itoa(n)+" fish)")
		}
		kg("adult", "meat")
		kg("adult", "breeding")
		one("adult", "breeding")
	case sp.Category == "poultry":
		one("baby", "")
		for _, n := range []int64{10, 25, 50, 100} {
			lot("baby", n, strings.ToLower(grownOf(sp).names[0]))
		}
		one("young", "")
		kg("young", "")
		lot("young", 10, "growers")
		if sp.ID == "quail" { // small birds go by the piece
			one("adult", "meat")
			kg("adult", "meat")
		} else {
			kg("adult", "meat")
			one("adult", "meat")
		}
		one("adult", "breeding")
		couple("adult", "breeding")
		for _, k := range catalog.Breeding().Kinds {
			if n := int64(k.FemalesPerMale); k.Species == sp.ID && n > 1 {
				add("adult", "breeding", "set", "A breeding set: 1 male and "+itoa(n)+" females", false, n+1, "set (1 male, "+itoa(n)+" females)")
				break
			}
		}
		one("adult", "")
	case noMeat[sp.ID]:
		for _, stage := range stageIDs {
			one(stage, "")
		}
		one("adult", "breeding")
	default: // goat, sheep, pig, rabbit
		if sp.ID == "rabbit" {
			one("baby", "")
			couple("baby", "")
			one("young", "")
			couple("young", "")
		} else {
			kg("baby", "")
			one("baby", "")
		}
		kg("young", "")
		if sp.ID != "rabbit" {
			one("young", "")
		}
		kg("adult", "meat")
		kg("adult", "breeding")
		one("adult", "breeding")
		couple("adult", "breeding")
		if sp.ID == "rabbit" {
			add("adult", "breeding", "trio", "A trio: 1 male and 2 females", false, 3, "trio (1 male, 2 females)")
		}
		one("adult", "")
	}
	if many {
		return out
	}
	single := out[:0] // one animal can't be a pair
	for _, w := range out {
		if w.Qty == 1 {
			single = append(single, w)
		}
	}
	return single
}

// hasLive says a line is live animals or fish: they need a health check, and the buyer accepts the live terms.
func hasLive(cat, purpose string) bool {
	c, _ := category(cat)
	return c.Live || cat == "fish" && purpose == "breeding"
}

// kgText is a weight for people: 1.85 kg, or 240 g.
func kgText(g int64) string {
	if g < 1000 {
		return itoa(g) + " g"
	}
	return amount(g, "g")
}
