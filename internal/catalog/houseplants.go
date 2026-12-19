package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed houseplants.json
var houseplantsRaw []byte

// HousePlant is the care guide for one indoor or ornamental plant.
type HousePlant struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Scientific  string        `json:"scientific"`
	Aliases     []string      `json:"aliases"`
	Icon        string        `json:"icon"`
	Group       string        `json:"group"`      // foliage, trailing, flowering, succulent, fern, palm, herb
	Difficulty  string        `json:"difficulty"` // easy, medium, hard
	Light       string        `json:"light"`      // low, medium, bright_indirect, direct, any
	LightNote   string        `json:"light_note"`
	WaterDays   [2]int        `json:"water_days"` // growing season, rest season
	WaterHow    string        `json:"water_how"`
	Humidity    string        `json:"humidity"` // low, medium, high
	TempC       [2]float64    `json:"temp_c"`
	Fertilizer  PlantFeed     `json:"fertilizer"`
	Soil        string        `json:"soil"`
	RepotYears  int           `json:"repot_years"`
	PetSafe     bool          `json:"pet_safe"`
	Toxicity    string        `json:"toxicity"`
	Propagation []Propagation `json:"propagation"`
	Problems    []Problem     `json:"problems"`
	Tips        []string      `json:"tips"`
	SaleNote    string        `json:"sale_note"`
	Verified    bool          `json:"verified"`
	Sources     []string      `json:"sources"`
}

// PlantFeed says which feed a plant takes and how often in the growing season.
type PlantFeed struct {
	Kind      string `json:"kind"` // key into the fertilizer book
	EveryDays int    `json:"every_days"`
}

// Propagation is one way to multiply a plant.
type Propagation struct {
	Method      string `json:"method"`
	How         string `json:"how"`
	WeeksToRoot int    `json:"weeks_to_root"`
	WeeksToSale int    `json:"weeks_to_sale"`
}

// Problem is a common symptom with its cause and fix.
type Problem struct {
	Sign  string `json:"sign"`
	Cause string `json:"cause"`
	Fix   string `json:"fix"`
}

// FeedType describes a houseplant fertilizer, with an organic alternative.
type FeedType struct {
	Name    string `json:"name"`
	Dose    string `json:"dose"`
	Organic string `json:"organic"`
}

// PlantBook is the whole house-plant catalog.
type PlantBook struct {
	Plants      []HousePlant        `json:"plants"`
	Fertilizers map[string]FeedType `json:"fertilizers"`
	Lights      map[string]string   `json:"lights"`
}

var plantBook PlantBook

func init() {
	if err := json.Unmarshal(houseplantsRaw, &plantBook); err != nil {
		panic(fmt.Sprintf("houseplants.json: %v", err))
	}
	seen := map[string]bool{}
	for _, p := range plantBook.Plants {
		if p.ID == "" || seen[p.ID] {
			panic("houseplants.json: missing or repeated id " + p.ID)
		}
		seen[p.ID] = true
		if p.WaterDays[0] <= 0 || p.WaterDays[1] <= 0 || p.Fertilizer.EveryDays <= 0 {
			panic("houseplants.json: " + p.ID + " needs water_days and fertilizer.every_days")
		}
		if _, ok := plantBook.Fertilizers[p.Fertilizer.Kind]; !ok {
			panic("houseplants.json: " + p.ID + " has unknown fertilizer kind " + p.Fertilizer.Kind)
		}
		if _, ok := plantBook.Lights[p.Light]; !ok {
			panic("houseplants.json: " + p.ID + " has unknown light " + p.Light)
		}
	}
}

// HousePlants returns the catalog.
func HousePlants() PlantBook { return plantBook }

// GetHousePlant returns one plant by id.
func GetHousePlant(id string) (HousePlant, bool) {
	for _, p := range plantBook.Plants {
		if p.ID == id {
			return p, true
		}
	}
	return HousePlant{}, false
}

func normName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexAny(s, "(,"); i > 0 {
		s = strings.TrimSpace(s[:i])
	}
	return strings.Join(strings.Fields(strings.NewReplacer("'", "", "’", "", "-", " ").Replace(s)), " ")
}

// MatchHousePlant finds a catalog plant by common or scientific name (for identification results).
func MatchHousePlant(names ...string) (HousePlant, bool) {
	for _, n := range names {
		n = normName(n)
		if n == "" {
			continue
		}
		for _, p := range plantBook.Plants {
			cands := append([]string{p.ID, p.Name, p.Scientific}, p.Aliases...)
			for _, c := range cands {
				c = normName(strings.ReplaceAll(c, "_", " "))
				// "monstera deliciosa" matches "monstera deliciosa"; a genus-only scientific name ("echeveria spp.") matches any species of it.
				if c == n || (strings.HasSuffix(c, " spp.") && strings.HasPrefix(n, strings.TrimSuffix(c, " spp.")+" ")) {
					return p, true
				}
			}
		}
	}
	return HousePlant{}, false
}
