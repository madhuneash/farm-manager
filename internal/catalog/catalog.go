// Package catalog holds the built-in species data (livestock, poultry, fish) that every farm starts from.
package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
)

//go:embed species.json
var raw []byte

// Range is a min/max pair. Temperatures also carry optimal and lethal limits.
type Range struct {
	Min        *float64 `json:"min,omitempty"`
	Max        *float64 `json:"max,omitempty"`
	OptimalMin *float64 `json:"optimal_min,omitempty"`
	OptimalMax *float64 `json:"optimal_max,omitempty"`
	LethalMin  *float64 `json:"lethal_min,omitempty"`
	LethalMax  *float64 `json:"lethal_max,omitempty"`
}

// Stage is one step of a fish batch's life (fry, fingerling, grow-out ...).
type Stage struct {
	Name string `json:"name"`
	Days int    `json:"days"`
}

// Species is one catalog entry. Livestock, poultry and fish share the type; unused fields stay empty.
type Species struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Code     string `json:"code"`     // numbering prefix: COW, CHK, FSE ...
	Category string `json:"category"` // livestock, poultry, fish_edible, fish_ornamental
	Icon     string `json:"icon"`
	Mode     string `json:"mode"` // default tracking mode: individual | batch

	// Mammals
	HeatCycleDays    *int   `json:"heat_cycle_days,omitempty"`
	InducedOvulator  bool   `json:"induced_ovulator,omitempty"`
	GestationDays    int    `json:"gestation_days,omitempty"`
	PregCheckDays    int    `json:"preg_check_days,omitempty"`
	WeaningDays      int    `json:"weaning_days,omitempty"`
	AfterBirthStatus string `json:"after_birth_status,omitempty"`
	YoungName        string `json:"young_name,omitempty"`
	YoungAsBatch     bool   `json:"young_as_batch,omitempty"`

	// Poultry
	IncubationDays int      `json:"incubation_days,omitempty"`
	IncubationNote string   `json:"incubation_note,omitempty"`
	Purposes       []string `json:"purposes,omitempty"`

	// Fish
	ScientificName  string  `json:"scientific_name,omitempty"`
	Use             string  `json:"use,omitempty"` // edible | ornamental
	Reproduction    string  `json:"reproduction,omitempty"`
	HatchDays       *Range  `json:"hatch_days,omitempty"`
	FishGestation   *Range  `json:"gestation_range,omitempty"`
	TemperatureC    *Range  `json:"temperature_c,omitempty"`
	PH              *Range  `json:"ph,omitempty"`
	DissolvedOxygen *Range  `json:"dissolved_oxygen_mg_l,omitempty"`
	TargetHarvestG  *Range  `json:"target_harvest_g,omitempty"`
	FCR             *Range  `json:"fcr,omitempty"`
	BroodSize       *Range  `json:"brood_size,omitempty"`
	FishStages      []Stage `json:"fish_stages,omitempty"`

	Stages   []string `json:"stages,omitempty"`
	Products []string `json:"products,omitempty"`
	Notes    string   `json:"notes,omitempty"`
	Sources  []string `json:"sources,omitempty"`
	Verified bool     `json:"verified"`
}

// fishJSON mirrors the file layout for fish, where "gestation_days" and "stages" are objects.
type fishJSON struct {
	Species
	Gestation *Range  `json:"gestation_days,omitempty"`
	StagesRaw []Stage `json:"stages,omitempty"`
}

type file struct {
	Livestock []Species         `json:"livestock"`
	Fish      []json.RawMessage `json:"fish"`
}

var (
	all  []Species
	byID map[string]Species
)

func init() {
	var f file
	if err := json.Unmarshal(raw, &f); err != nil {
		panic(fmt.Sprintf("catalog: %v", err))
	}
	all = append(all, f.Livestock...)
	for _, m := range f.Fish {
		var fj fishJSON
		if err := json.Unmarshal(m, &fj); err != nil {
			panic(fmt.Sprintf("catalog fish: %v", err))
		}
		s := fj.Species
		s.FishGestation = fj.Gestation
		s.FishStages = fj.StagesRaw
		s.Stages = nil
		for _, st := range fj.StagesRaw {
			s.Stages = append(s.Stages, st.Name)
		}
		s.Mode = "batch"
		if s.Use == "ornamental" {
			s.Code, s.Category = "FSO", "fish_ornamental"
		} else {
			s.Code, s.Category = "FSE", "fish_edible"
		}
		all = append(all, s)
	}
	byID = make(map[string]Species, len(all))
	for _, s := range all {
		if _, dup := byID[s.ID]; dup {
			panic("catalog: duplicate id " + s.ID)
		}
		byID[s.ID] = s
	}
}

// All returns every catalog species, livestock first, then fish sorted by use and name.
func All() []Species {
	out := make([]Species, len(all))
	copy(out, all)
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := rank(out[i].Category), rank(out[j].Category)
		if ri != rj {
			return ri < rj
		}
		if ri >= 2 {
			return out[i].Name < out[j].Name
		}
		return false
	})
	return out
}

func rank(category string) int {
	switch category {
	case "livestock":
		return 0
	case "poultry":
		return 1
	case "fish_edible":
		return 2
	default:
		return 3
	}
}

// Get returns a species by id.
func Get(id string) (Species, bool) {
	s, ok := byID[id]
	return s, ok
}

// WithOverrides returns the species with a farm's overrides applied (e.g. {"gestation_days": 280}).
func WithOverrides(s Species, overrides map[string]any) Species {
	if len(overrides) == 0 {
		return s
	}
	b, _ := json.Marshal(s)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for k, v := range overrides {
		switch k { // identity fields can't be overridden
		case "id", "code", "category", "use":
			continue
		}
		m[k] = v
	}
	b, _ = json.Marshal(m)
	var out Species
	if err := json.Unmarshal(b, &out); err != nil {
		return s
	}
	return out
}

// GestationOrIncubation returns the days from mating/setting eggs to birth/hatch, or 0 if unknown.
func (s Species) GestationOrIncubation() int {
	if s.GestationDays > 0 {
		return s.GestationDays
	}
	if s.IncubationDays > 0 {
		return s.IncubationDays
	}
	if s.FishGestation != nil && s.FishGestation.Max != nil {
		return int(*s.FishGestation.Max)
	}
	return 0
}
