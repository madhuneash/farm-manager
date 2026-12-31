package catalog

import "strings"

// grown says what a species is called as it grows, and until what age in days it is the first and the second.
type grown struct {
	names    [3]string
	to1, to2 int
}

// Birds and fish take their ages from the breeding book. For the others the first word lasts as long as farmers use it.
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

// AgeIDs are the three age groups, youngest first.
var AgeIDs = [3]string{"baby", "young", "adult"}

func grownOf(sp Species) grown {
	g, ok := growing[sp.ID]
	if !ok {
		g.names = [3]string{"Little ones", "Young ones", "Adults"}
		if strings.HasPrefix(sp.Category, "fish") {
			g.names = [3]string{"Fry and fingerlings", "Young fish", "Full-grown"}
		}
	}
	if g.to1 == 0 {
		for _, k := range Breeding().Kinds {
			if k.Species == sp.ID {
				g.to1, g.to2 = k.BroodDays, min(k.SaleDays, k.FirstBreedDays)
				break
			}
		}
	}
	return g
}

// AgeNames are a species' own words for its age groups: chicks, growers, adults.
func AgeNames(sp Species) [3]string { return grownOf(sp).names }

// AgeGroup is the group at an age in days, "" when the ages aren't known. The last begins at the usual selling size, which
// broilers reach in about 6 weeks.
func AgeGroup(sp Species, purpose string, days int) string {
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
