package catalog

import (
	_ "embed"
	"encoding/json"
)

//go:embed bees.json
var beesJSON []byte

// Bee is one kind of honey bee kept in hives, with planning figures.
type Bee struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Scientific    string     `json:"scientific"`
	Icon          string     `json:"icon"`
	HoneyKgYear   [2]float64 `json:"honey_kg_year"`  // typical honey per colony per year, low to high
	RequeenMonths int        `json:"requeen_months"` // replace the queen after this many months; 0 = not done
	InspectDays   [2]int     `json:"inspect_days"`   // look inside every this many days in the flowering season
	Boxes         []string   `json:"boxes"`
	Notes         string     `json:"notes"`
	Watch         []string   `json:"watch"` // pests and problems to look for
}

// BeeSource is a page the bee figures come from.
type BeeSource struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// BeeBook is the bee catalog.
type BeeBook struct {
	Note     string            `json:"note"`
	Verified bool              `json:"verified"`
	Sources  []BeeSource       `json:"sources"`
	Bees     []Bee             `json:"bees"`
	Boxes    map[string]string `json:"boxes"`
}

var beeBook BeeBook

func init() {
	if err := json.Unmarshal(beesJSON, &beeBook); err != nil {
		panic("catalog: bees.json: " + err.Error())
	}
}

// Bees returns the bee catalog.
func Bees() BeeBook { return beeBook }

// GetBee returns one kind of bee.
func GetBee(id string) (Bee, bool) {
	for _, b := range beeBook.Bees {
		if b.ID == id {
			return b, true
		}
	}
	return Bee{}, false
}
