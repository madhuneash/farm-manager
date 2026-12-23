package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
)

//go:embed crops.json
var cropsRaw []byte

//go:embed manure.json
var manureRaw []byte

// Crop is one entry of the crop catalog.
type Crop struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Icon        string       `json:"icon"`
	Category    string       `json:"category"` // cereal, vegetable, fruit, oilseed, cash, spice, fodder
	Legume      bool         `json:"legume,omitempty"`
	Perennial   bool         `json:"perennial,omitempty"`
	Tree        bool         `json:"tree,omitempty"` // counted one by one, see IsTree
	Flooded     bool         `json:"flooded,omitempty"`
	Kc          [3]float64   `json:"kc"`         // initial, mid, end
	StageDays   [4]int       `json:"stage_days"` // initial, development, mid, late
	TempC       [2]float64   `json:"temp_c"`     // good growing range
	NPK         [3]float64   `json:"npk"`        // kg/ha N, P2O5, K2O for one crop
	NPKPerCycle *[3]float64  `json:"npk_per_cycle,omitempty"`
	CycleDays   int          `json:"cycle_days,omitempty"` // regrowth between cuts (fodder)
	OrganicTHa  float64      `json:"organic_t_ha"`
	Splits      [][4]float64 `json:"splits,omitempty"` // [day, %N, %P, %K]
	StageTips   []string     `json:"stage_tips"`
	Sources     []string     `json:"sources"`
	Verified    bool         `json:"verified"`
}

// StageNames are the four FAO-56 growth stages in farmer words.
var StageNames = [4]string{"Establishment", "Vegetative growth", "Flowering & yield", "Maturity"}

// Duration is the length of one crop from planting to harvest (first cut for fodder).
func (c Crop) Duration() int {
	return c.StageDays[0] + c.StageDays[1] + c.StageDays[2] + c.StageDays[3]
}

// FertSplits returns the fertilizer splits, using a default for the crop type when the catalog has none.
func (c Crop) FertSplits() [][4]float64 {
	if len(c.Splits) > 0 {
		return c.Splits
	}
	d := float64(c.Duration())
	day := func(f float64) float64 { return float64(int(d*f + 0.5)) }
	switch {
	case c.Legume:
		return [][4]float64{{0, 100, 100, 100}}
	case c.Flooded:
		return [][4]float64{{0, 25, 100, 50}, {day(0.15), 25, 0, 0}, {day(0.35), 25, 0, 25}, {day(0.55), 25, 0, 25}}
	default:
		return [][4]float64{{0, 50, 100, 50}, {day(0.25), 25, 0, 25}, {day(0.5), 25, 0, 25}}
	}
}

// ManureSpec is the typical manure output of one adult animal.
type ManureSpec struct {
	Species   string     `json:"species"`
	KgDay     float64    `json:"kg_day"`
	NPKPct    [3]float64 `json:"npk_pct"`
	UrineLDay float64    `json:"urine_l_day,omitempty"`
	Kind      string     `json:"kind"` // cool | hot
	Note      string     `json:"note"`
}

// Recipe is a fertilizer a farm can make from its own animals.
type Recipe struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Icon        string   `json:"icon"`
	NeedsAny    []string `json:"needs_any"` // species ids, or fish_edible / fish_ornamental categories
	Ingredients string   `json:"ingredients"`
	Steps       []string `json:"steps"`
	ReadyDays   int      `json:"ready_days"`
	Use         string   `json:"use"`
	For         string   `json:"for"`
}

// ManureBook is the manure and recipe catalog.
type ManureBook struct {
	CompostNKept float64      `json:"compost_n_kept"`
	Manure       []ManureSpec `json:"manure"`
	Recipes      []Recipe     `json:"recipes"`
	Safety       []string     `json:"safety"`
}

var (
	crops      []Crop
	cropByID   = map[string]Crop{}
	manureBook ManureBook
)

func init() {
	var file struct {
		Sources map[string]string `json:"sources"`
		Crops   []Crop            `json:"crops"`
	}
	if err := json.Unmarshal(cropsRaw, &file); err != nil {
		panic(fmt.Sprintf("catalog: bad crops.json: %v", err))
	}
	for _, c := range file.Crops {
		if c.ID == "" || c.Duration() <= 0 || len(c.StageTips) != 4 {
			panic(fmt.Sprintf("catalog: crop %q needs an id, stage lengths and 4 stage tips", c.ID))
		}
		if _, dup := cropByID[c.ID]; dup {
			panic("catalog: duplicate crop " + c.ID)
		}
		if len(c.Sources) == 0 {
			c.Sources = []string{file.Sources["fao56"]}
		}
		cropByID[c.ID] = c
		crops = append(crops, c)
	}
	sort.SliceStable(crops, func(i, j int) bool { return crops[i].Name < crops[j].Name })
	loadCropFacts()
	if err := json.Unmarshal(manureRaw, &manureBook); err != nil {
		panic(fmt.Sprintf("catalog: bad manure.json: %v", err))
	}
}

// Crops returns every catalog crop, sorted by name.
func Crops() []Crop { return crops }

// GetCrop returns one crop by id.
func GetCrop(id string) (Crop, bool) {
	c, ok := cropByID[id]
	return c, ok
}

// Manure returns the manure and recipe catalog.
func Manure() ManureBook { return manureBook }
