package farm

import (
	"context"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Trees of one kind planted in different years are separate crops of the plot, each an age group with its own planting
// date, number and stage: a sapling, growing, yielding (for timber, ready to cut) or old.

var treeStages = map[string]bool{"": true, "sapling": true, "growing": true, "yielding": true, "old": true}

// pastPrime is the age in years at which a kind's yield is known to fall. Kinds without a sourced figure are never
// called old by the app; the farmer can say so.
var pastPrime = map[string]int{"coconut": 60}

// factsOf fills in the growing times of a plant that was only typed by name, when the built-in list knows it.
// IsTimber says whether a crop is grown for its wood.
func IsTimber(i *catalog.CropInfo) bool { return i != nil && factsOf(*i).Kind == "timber" }

func factsOf(i catalog.CropInfo) catalog.CropInfo {
	if i.FirstHarvest > 0 || len(i.RotationYears) == 2 {
		return i
	}
	for _, k := range catalog.CropInfos() {
		if strings.EqualFold(k.Name, i.Name) {
			return k
		}
		for _, a := range k.Aliases {
			if strings.EqualFold(a, i.Name) {
				return k
			}
		}
	}
	return i
}

// treeStageAt is the stage of a tree this many days after planting, or "" when the kind's times aren't known.
func treeStageAt(i catalog.CropInfo, days int) string {
	i = factsOf(i)
	first := i.FirstHarvest
	if len(i.RotationYears) == 2 {
		first = i.RotationYears[0] * 365
	}
	small := 365 // the first year is when most saplings are lost and need the most care
	if first > 0 {
		small = min(small, first/3)
	}
	years := pastPrime[strings.ToLower(i.Name)]
	switch {
	case days < 0:
		return ""
	case days < small:
		return "sapling"
	case first == 0:
		return ""
	case days < first:
		return "growing"
	case years > 0 && days >= years*365:
		return "old"
	}
	return "yielding"
}

// TreeAge is how old one group of trees is.
type TreeAge struct {
	Stage  string `json:"age_stage"`      // the farmer's choice, or by age; "" when not known
	ByAge  string `json:"age_stage_auto"` // what the age alone says
	Days   *int   `json:"age_days"`
	Timber bool   `json:"timber"` // yielding means ready to cut
}

func (s *Store) treeAge(farmID string, i catalog.CropInfo, planted, chosen *string) TreeAge {
	a := TreeAge{Timber: factsOf(i).Kind == "timber"}
	if planted != nil && *planted != "" {
		if d := daysBetween(*planted, s.today(farmID)); d >= 0 {
			a.Days, a.ByAge = &d, treeStageAt(i, d)
		}
	}
	a.Stage = a.ByAge
	if chosen != nil && *chosen != "" {
		a.Stage = *chosen
	}
	return a
}

// keepStage settles the chosen stage of a saved crop: an app that doesn't know about stages sends none, and must not
// wipe it; another crop starts afresh.
func keepStage(in, cur *string, sameCrop bool) (*string, error) {
	if in == nil && sameCrop {
		in = cur
	}
	if in == nil {
		none := ""
		return &none, nil
	}
	if !treeStages[*in] {
		return nil, Invalid("the stage must be sapling, growing, yielding or old")
	}
	return in, nil
}

// SetTreeAge says when one group of trees was planted and, if the farmer knows better than the age, its stage.
func (s *Store) SetTreeAge(ctx context.Context, farmID, userID, plotID, extra string, planted *string, stage string) error {
	p, err := s.GetPlot(ctx, farmID, plotID)
	if err != nil {
		return err
	}
	if !treeStages[stage] {
		return Invalid("the stage must be sapling, growing, yielding or old")
	}
	if planted = nilIfEmpty(planted); planted == nil {
		return Invalid("give the day or year they were planted")
	}
	if _, err := ParseDate(*planted); err != nil {
		return err
	}
	if *planted > s.today(farmID) {
		return Invalid("the date can't be in the future")
	}
	tree, table, id := p.TreeCrop && p.CropID != "", "plots", p.ID
	if extra != "" {
		tree = false
		for _, c := range p.Crops {
			if c.ID == extra {
				tree, table, id = c.TreeCrop, "plot_crops", c.ID
			}
		}
	}
	if !tree {
		return Invalid("there are no such trees in this plot")
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE `+table+` SET planted_on=?, tree_stage=?, status=CASE status WHEN 'planned' THEN 'growing' ELSE status END WHERE id=? AND farm_id=?`,
		*planted, stage, id, farmID); err != nil {
		return err
	}
	return s.Audit(ctx, s.DB, farmID, userID, "plot.tree_age", "plot", plotID, *planted+" "+stage)
}

// newTreeGroup plants a new age group for an entry that asks for one: more trees of a kind ("new_group"), or saplings
// in place of lost trees (replanted_with "new"). The entry is checked first, so a refused one plants nothing.
func (s *Store) newTreeGroup(ctx context.Context, farmID, userID string, p Plot, l *PlotLog) (Plot, error) {
	more := l.Data["new_group"] == true && dataStr(l.Data, "change") == "planted"
	swap := dataStr(l.Data, "replanted_with") == "new"
	delete(l.Data, "new_group")
	delete(l.Data, "replanted_new")
	if !more && !swap {
		return p, nil
	}
	if swap && num(l.Data, "replanted") == 0 {
		return p, Invalid("give how many were replaced")
	}
	try := *l
	try.Data = map[string]any{}
	for k, v := range l.Data {
		try.Data[k] = v
	}
	if swap {
		try.Data["replanted_with"] = "same"
	}
	if err := s.checkTreeLog(p, &try); err != nil {
		return p, err
	}
	c := PlotCrop{CropID: p.CropID, CropName: p.CropName, CropInfo: p.CropInfo, Variety: p.Variety}
	for _, o := range p.Crops {
		if o.ID == dataStr(l.Data, "plot_crop_id") {
			c = PlotCrop{CropID: o.CropID, CropName: o.CropName, CropInfo: o.CropInfo, Variety: o.Variety}
		}
	}
	day := l.Date
	c.PlantedOn = &day
	c, err := s.AddPlotCrop(ctx, farmID, userID, p.ID, c)
	if err != nil {
		return p, err
	}
	if more {
		l.Data["plot_crop_id"] = c.ID
	} else {
		l.Data["replanted_with"], l.Data["replanted_new"] = c.ID, true
	}
	return s.GetPlot(ctx, farmID, p.ID)
}

// plantGrowth is a house plant's stage. No guide gives one age for every kind, so these are rules of thumb: young until
// it has settled in its pot, about half a year, and full grown after about two years. Only the farmer calls one old.
func plantGrowth(days int) string {
	switch {
	case days < 0:
		return ""
	case days < 183:
		return "sapling"
	case days < 730:
		return "growing"
	}
	return "yielding"
}
