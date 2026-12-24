package catalog

import (
	_ "embed"
	"encoding/json"
)

//go:embed housing.json
var housingJSON []byte

// HousingWay is one way of keeping a kind of animal and the space it takes, for each full-grown animal.
type HousingWay struct {
	Species   string   `json:"species"`
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	CoveredM2 float64  `json:"covered_m2"` // roofed floor, or water surface for fish
	OpenM2    float64  `json:"open_m2"`    // fenced yard beside it
	CageM2    float64  `json:"cage_m2,omitempty"`
	RoamM2    float64  `json:"roam_m2,omitempty"`     // ground to run on by day, shared, anywhere between the sheds
	CageDeepM float64  `json:"cage_deep_m,omitempty"` // front to back
	TierM     float64  `json:"tier_m,omitempty"`      // from one tier to the next, tray and all
	Tiers     int      `json:"tiers,omitempty"`       // cages one above another, as a rule
	MaxTiers  int      `json:"max_tiers,omitempty"`   // more can't be reached from the floor
	MaxWidthM float64  `json:"max_width_m"`           // wider sheds don't air well
	HeightM   float64  `json:"height_m"`              // at the eaves; a pond's depth
	Group     int      `json:"group"`                 // most animals in one pen
	Water     bool     `json:"water,omitempty"`
	Purposes  []string `json:"purposes,omitempty"`
	Note      string   `json:"note"`
	Verified  bool     `json:"verified"`
	Sources   []string `json:"sources,omitempty"`
}

// DailyNeed is what one full-grown animal drinks and leaves behind each day, and how many one worker can look after.
type DailyNeed struct {
	WaterL      float64 `json:"water_l"`
	ManureKg    float64 `json:"manure_kg"`
	PerWorker   int     `json:"per_worker"`
	FirstIncome string  `json:"first_income"`
}

// HousingBook is the space guide.
type HousingBook struct {
	Note            string               `json:"note"`
	DirectionSource string               `json:"direction_source"`
	SitingSource    string               `json:"siting_source"`
	FodderYield     float64              `json:"fodder_yield_kg_m2"` // green fodder from a square metre of watered land a year
	Ways            []HousingWay         `json:"ways"`
	Daily           map[string]DailyNeed `json:"daily"`
}

var housing = func() HousingBook {
	var b HousingBook
	if err := json.Unmarshal(housingJSON, &b); err != nil {
		panic("catalog: housing.json: " + err.Error())
	}
	return b
}()

// Housing returns the space guide.
func Housing() HousingBook { return housing }

// GetHousing returns one way of keeping a species; with an unknown or empty id, its first (usual) way.
func GetHousing(species, id string) (HousingWay, bool) {
	var first *HousingWay
	for i, w := range housing.Ways {
		if w.Species != species {
			continue
		}
		if w.ID == id {
			return w, true
		}
		if first == nil {
			first = &housing.Ways[i]
		}
	}
	if first == nil {
		return HousingWay{}, false
	}
	return *first, true
}
