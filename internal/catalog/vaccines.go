package catalog

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed vaccines.json
var vaccinesRaw []byte

// Vaccine is one entry of a country's vaccination schedule. Ages count from birth or hatch.
type Vaccine struct {
	ID         string   `json:"id"`
	Species    []string `json:"species"`
	Sex        string   `json:"sex,omitempty"` // female | male | "" for both
	Name       string   `json:"name"`
	Disease    string   `json:"disease"`
	Controls   string   `json:"controls"`             // what the disease does, in farmer words
	FirstAge   int      `json:"first_age_days"`       // age at the first dose
	UntilAge   int      `json:"until_age_days"`       // 0 = no limit; past it the first dose is no longer given
	Booster    int      `json:"booster_after_days"`   // 0 = no booster; days after the first dose
	Repeat     int      `json:"repeat_days"`          // 0 = once (plus booster); otherwise every n days
	Months     []int    `json:"months,omitempty"`     // repeats fall in these months (seasonal campaigns)
	RiskBased  bool     `json:"risk_based,omitempty"` // only where the risk is: off until the farm turns it on
	Note       string   `json:"note"`
	Sources    []string `json:"sources"`
	Verified   bool     `json:"verified"`
	Custom     bool     `json:"custom,omitempty"` // added by the farm
	RegionNote string   `json:"region_note,omitempty"`
}

// ForSpecies says whether the vaccine is given to a species.
func (v Vaccine) ForSpecies(sp string) bool {
	for _, s := range v.Species {
		if s == sp {
			return true
		}
	}
	return false
}

// StateRule changes a country's schedule for a state or region.
type StateRule struct {
	Names   []string         `json:"names"`
	Months  map[string][]int `json:"months"`
	Note    string           `json:"note"`
	Sources []string         `json:"sources"`
}

// VaccineRegion is one country's schedule.
type VaccineRegion struct {
	Country   string      `json:"country"`
	Name      string      `json:"name"`
	Authority string      `json:"authority"`
	Note      string      `json:"note"`
	Sources   []string    `json:"sources"`
	Vaccines  []Vaccine   `json:"vaccines"`
	States    []StateRule `json:"states"`
}

// Schedule is the schedule that applies to one farm's country and state.
type Schedule struct {
	Country   string    `json:"country"`
	Name      string    `json:"name"`
	Authority string    `json:"authority"`
	Note      string    `json:"note"`
	State     string    `json:"state,omitempty"` // the state rule that matched
	StateNote string    `json:"state_note,omitempty"`
	Sources   []string  `json:"sources"`
	Vaccines  []Vaccine `json:"vaccines"`
	Builtin   bool      `json:"builtin"` // false: no built-in schedule for this country
}

var vaccineRegions []VaccineRegion

func init() {
	var doc struct {
		Regions []VaccineRegion `json:"regions"`
	}
	if err := json.Unmarshal(vaccinesRaw, &doc); err != nil {
		panic(fmt.Sprintf("catalog: vaccines.json: %v", err))
	}
	vaccineRegions = doc.Regions
}

// VaccineCountries lists the countries with a built-in schedule.
func VaccineCountries() []string {
	out := make([]string, 0, len(vaccineRegions))
	for _, r := range vaccineRegions {
		out = append(out, r.Country)
	}
	return out
}

// VaccineSchedule returns the schedule for a country (ISO code) and state, with the state's timing applied.
func VaccineSchedule(country, state string) Schedule {
	for _, r := range vaccineRegions {
		if !strings.EqualFold(r.Country, country) {
			continue
		}
		s := Schedule{Country: r.Country, Name: r.Name, Authority: r.Authority, Note: r.Note, Sources: r.Sources, Builtin: true}
		var rule *StateRule
		st := strings.TrimSpace(state)
		for i, sr := range r.States {
			for _, n := range sr.Names {
				if st != "" && strings.EqualFold(n, st) {
					rule = &r.States[i]
				}
			}
		}
		if rule != nil {
			s.State, s.StateNote = st, rule.Note
			s.Sources = append(append([]string{}, s.Sources...), rule.Sources...)
		}
		for _, v := range r.Vaccines {
			v.Species = append([]string{}, v.Species...)
			if rule != nil {
				if m, ok := rule.Months[v.ID]; ok {
					v.Months = m
					v.RegionNote = rule.Note
				}
			}
			s.Vaccines = append(s.Vaccines, v)
		}
		return s
	}
	return Schedule{Country: strings.ToUpper(country), Builtin: false, Vaccines: []Vaccine{}}
}
