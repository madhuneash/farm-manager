package catalog

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed growth.json
var growthJSON []byte

// GrowthStage is one step of an animal's growth: from what age it starts, the feed for it and what else to do.
type GrowthStage struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	FromDays   int      `json:"from_days"`             // age in days when this stage starts
	BatchStage string   `json:"batch_stage,omitempty"` // the flock or batch stage it means (brooding, growing ...)
	Feed       string   `json:"feed"`
	KgPerDay   float64  `json:"kg_per_day,omitempty"` // typical bought feed per head a day in this stage
	Weight     string   `json:"weight,omitempty"`     // typical weight by the end of it
	Care       []string `json:"care,omitempty"`
}

// GrowthPlan is the stages one species (and purpose) goes through, oldest last.
type GrowthPlan struct {
	Species  string        `json:"species"`
	Purposes []string      `json:"purposes,omitempty"` // empty = any
	Stages   []GrowthStage `json:"stages"`
	// FromStage is true for fish: their stages run from when the batch entered the stage, not from hatching.
	FromStage bool `json:"from_stage,omitempty"`
}

type growthBook struct {
	Note      string            `json:"note"`
	Plans     []GrowthPlan      `json:"plans"`
	FishFeeds map[string]string `json:"fish_feeds"`
}

var growth = func() growthBook {
	var b growthBook
	if err := json.Unmarshal(growthJSON, &b); err != nil {
		panic("catalog: growth.json: " + err.Error())
	}
	return b
}()

// GrowthNote says where the growth figures come from and that they need checking.
func GrowthNote() string { return growth.Note }

// Growth returns the growth plan for a species and purpose. Fish plans are built from the fish catalog's stages.
func Growth(species, purpose string) (GrowthPlan, bool) {
	var any *GrowthPlan
	for i, p := range growth.Plans {
		if p.Species != species {
			continue
		}
		if len(p.Purposes) == 0 {
			any = &growth.Plans[i]
			continue
		}
		for _, pu := range p.Purposes {
			if pu == purpose {
				return p, true
			}
		}
		if any == nil {
			any = &growth.Plans[i] // a species' first plan stands in when the purpose isn't listed
		}
	}
	if any != nil {
		return *any, true
	}
	cs, ok := Get(species)
	if !ok || len(cs.FishStages) == 0 {
		return GrowthPlan{}, false
	}
	plan := GrowthPlan{Species: species, FromStage: true}
	from := 0
	for _, st := range cs.FishStages {
		feed := growth.FishFeeds[st.Name]
		if feed == "" {
			feed = "Feed sized for the fish's mouth, a few times a day"
		}
		plan.Stages = append(plan.Stages, GrowthStage{ID: st.Name, Name: strings.ReplaceAll(st.Name, "_", " "), FromDays: from, BatchStage: st.Name, Feed: feed})
		if st.Days <= 0 {
			break // the last stage has no end
		}
		from += st.Days
	}
	return plan, true
}

// StageAt is the stage for an age in days and the one after it (nil at the last stage).
func (p GrowthPlan) StageAt(ageDays int) (now GrowthStage, next *GrowthStage) {
	idx := 0
	for i, st := range p.Stages {
		if ageDays >= st.FromDays {
			idx = i
		}
	}
	now = p.Stages[idx]
	if idx+1 < len(p.Stages) {
		n := p.Stages[idx+1]
		next = &n
	}
	return now, next
}

// Index is where a stage id or batch stage sits in the plan, or -1.
func (p GrowthPlan) Index(stage string) int {
	for i, st := range p.Stages {
		if st.ID == stage || st.BatchStage == stage {
			return i
		}
	}
	return -1
}
