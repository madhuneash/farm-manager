package catalog

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed breeding.json
var breedingJSON []byte

// AdviceLine is one piece of advice: what, and in a few words how.
type AdviceLine struct {
	Icon   string `json:"icon"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// BreedingKind is what is known about breeding one kind of animal for sale.
type BreedingKind struct {
	ID             string        `json:"id"`
	Species        string        `json:"species"`
	Icon           string        `json:"icon"`
	Group          string        `json:"group"`          // poultry, livestock, bees, fish_edible or fish_ornamental
	Mode           string        `json:"mode,omitempty"` // "fish" or "bees" where the sums differ
	Name           string        `json:"name"`
	Purpose        string        `json:"purpose,omitempty"` // whose growth stages the young follow
	FemalesPerMale int           `json:"females_per_male"`
	MaxPerMale     int           `json:"max_per_male"`
	Sets           bool          `json:"sets,omitempty"` // kept as pens of one male and his females
	EggsYear       float64       `json:"eggs_year,omitempty"`
	GoodEggsPct    float64       `json:"good_eggs_pct,omitempty"` // clean and whole enough to set
	HatchPct       float64       `json:"hatch_pct,omitempty"`     // chicks from 100 eggs set
	LittersYear    float64       `json:"litters_year,omitempty"`
	YoungBorn      float64       `json:"young_born,omitempty"` // in a litter
	CarryDays      int           `json:"carry_days"`           // incubation or pregnancy
	CandleDays     []int         `json:"candle_days,omitempty"`
	BroodDays      int           `json:"brood_days"` // under heat, or on their mother's milk
	BroodLossPct   float64       `json:"brood_loss_pct"`
	GrowLossPct    float64       `json:"grow_loss_pct"`
	SaleDays       int           `json:"sale_days"`
	MinSaleDays    int           `json:"min_sale_days"`
	MaxSaleDays    int           `json:"max_sale_days"`
	FirstBreedDays int           `json:"first_breed_days"` // age at the first egg or mating
	KeepDays       int           `json:"keep_days"`        // how long a parent is used
	ParentWay      string        `json:"parent_way"`       // housing
	GrowWay        string        `json:"grow_way"`
	BroodM2        float64       `json:"brood_m2,omitempty"` // each, at the end of brooding
	FeederCM       float64       `json:"brood_feeder_cm,omitempty"`
	PerDrinker     int           `json:"chicks_per_drinker,omitempty"`
	EggsUnderHen   int           `json:"eggs_under_hen,omitempty"`
	MalesEach      int           `json:"males_each,omitempty"`     // males to one female, for fish that need more males
	MinFemales     int           `json:"min_females,omitempty"`    // fewer would soon be inbred
	ParentFeedKg   float64       `json:"parent_feed_kg,omitempty"` // bought feed for one parent a day
	YoungFeedKg    float64       `json:"young_feed_kg,omitempty"`  // for one fish until the usual selling age
	RoomM2         float64       `json:"room_m2,omitempty"`        // open ground for one hive
	Stages         []GrowthStage `json:"stages,omitempty"`         // where there is no growth plan
	Note           string        `json:"note"`
	Needs          []AdviceLine  `json:"needs"`
	Sources        []string      `json:"sources"`
}

// BreedingBook is all of it.
type BreedingBook struct {
	Note          string         `json:"note"`
	Kinds         []BreedingKind `json:"kinds"`
	StepsHatching []AdviceLine   `json:"steps_hatching"`
	StepsBirths   []AdviceLine   `json:"steps_births"`
	StepsFish     []AdviceLine   `json:"steps_fish"`
	StepsBees     []AdviceLine   `json:"steps_bees"`
}

var breeding = func() BreedingBook {
	var b BreedingBook
	if err := json.Unmarshal(breedingJSON, &b); err != nil {
		panic("catalog: breeding.json: " + err.Error())
	}
	return b
}()

// nameBreeding takes the names, pictures and groups from the species list, once that is ready.
var nameBreeding = sync.OnceFunc(func() {
	for i := range breeding.Kinds {
		k := &breeding.Kinds[i]
		k.Group, k.Icon = k.Species, "🐝"
		if sp, ok := Get(k.Species); ok {
			k.Icon, k.Group = sp.Icon, sp.Category
			if k.Mode == "fish" {
				k.Name = sp.Name
			}
		}
	}
})

// Breeding returns the breeding guide.
func Breeding() BreedingBook {
	nameBreeding()
	return breeding
}

// GetBreeding finds a kind by its id, or by its species.
func GetBreeding(id string) (BreedingKind, bool) {
	for _, k := range Breeding().Kinds {
		if k.ID == id || k.Species == id {
			return k, true
		}
	}
	return BreedingKind{}, false
}
