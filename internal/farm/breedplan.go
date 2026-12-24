package farm

import (
	"math"
	"sort"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// BreedingInput is what the farmer wants to sell, and their own results where they know them. Zeros mean the guide's figures.
type BreedingInput struct {
	Kind           string  `json:"kind"`
	Sell           int     `json:"sell"`
	Per            string  `json:"per"`        // month, quarter, half or year; empty means a month
	SellMonth      float64 `json:"sell_month"` // worked out from the two above; older callers give this one alone
	FemalesPerMale int     `json:"females_per_male"`
	SaleDays       int     `json:"sale_days"`
	EggsYear       float64 `json:"eggs_year"`    // from one hen
	HatchPct       float64 `json:"hatch_pct"`    // chicks from 100 eggs set
	LittersYear    float64 `json:"litters_year"` // from one mother
	YoungBorn      float64 `json:"young_born"`   // in a litter
	LossPct        float64 `json:"loss_pct"`     // young that die before they are sold
	FeedRate       int64   `json:"feed_rate"`    // minor units a kg
}

// BreedingParents is the breeding stock.
type BreedingParents struct {
	Females        int     `json:"females"`
	Males          int     `json:"males"`
	Sets           int     `json:"sets"` // pens of one male and his females; 0 when they are kept as one herd
	Needed         float64 `json:"needed"`
	CanSell        int     `json:"can_sell"` // in one selling period, when all of them breed as planned
	NewFemalesYear int     `json:"new_females_year"`
	NewMalesYear   int     `json:"new_males_year"`
	FirstBreedDays int     `json:"first_breed_days"`
}

// BreedingCycle is what has to happen in each selling period (a month, quarter, half-year or year) and week.
type BreedingCycle struct {
	Young          int `json:"young"` // hatched or born
	Eggs           int `json:"eggs"`  // to set
	EggsWeek       int `json:"eggs_week"`
	EggsLaid       int `json:"eggs_laid"`      // to have enough good ones
	IncubatorEggs  int `json:"incubator_eggs"` // it must hold this many
	BroodyHens     int `json:"broody_hens"`    // sitting at one time, instead of an incubator
	Matings        int `json:"matings"`        // or spawnings, or colonies divided
	BrooderYoung   int `json:"brooder_young"`  // under heat at one time
	BrooderFeedCM  int `json:"brooder_feeder_cm"`
	BrooderDrinker int `json:"brooder_drinkers"`
	NestBoxes      int `json:"nest_boxes"`
}

// BreedingSpace is the room one group needs.
type BreedingSpace struct {
	ID        string  `json:"id"` // parents, brooder, growing
	Count     int     `json:"count"`
	CoveredM2 float64 `json:"covered_m2"`
	OpenM2    float64 `json:"open_m2"`
	SetM2     float64 `json:"set_m2,omitempty"`      // under the roof for one set
	SetOpenM2 float64 `json:"set_open_m2,omitempty"` // and its run
	Tiers     int     `json:"tiers,omitempty"`       // cages one above another
	Water     bool    `json:"water,omitempty"`       // the room is water surface, not floor
}

// BreedingStage is one step of life: how many are in it at a time once the plan runs, and what they eat.
type BreedingStage struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Feed     string  `json:"feed"`
	FromDays int     `json:"from_days"`
	ToDays   int     `json:"to_days"`
	Count    int     `json:"count"`
	DayKg    float64 `json:"day_kg"`   // one of them, a day
	EachKg   float64 `json:"each_kg"`  // one of them, through the whole stage
	MonthKg  float64 `json:"month_kg"` // all of them; also what one month's group eats in this stage
}

// BreedingMonth is one row of the chart, counted from when the parents start: a month, or a few for slow animals.
type BreedingMonth struct {
	Month  int     `json:"month"` // the first month of the row
	To     int     `json:"to"`    // and the last
	Eggs   int     `json:"eggs"`  // set
	Mated  int     `json:"mated"`
	Born   int     `json:"born"`
	Stages []int   `json:"stages"` // alive in each stage, on average
	Alive  int     `json:"alive"`
	Sold   int     `json:"sold"`
	FeedKg float64 `json:"feed_kg"`
}

// BreedingTotals is the plan once it runs.
type BreedingTotals struct {
	FeedKgMonth   float64 `json:"feed_kg_month"`
	ParentsKg     float64 `json:"parents_feed_kg_month"`
	FeedEachKg    float64 `json:"feed_each_kg"` // for each one sold, the parents' share included
	FeedCostMonth int64   `json:"feed_cost_month"`
	FeedCostEach  int64   `json:"feed_cost_each"`
	WaterLDay     float64 `json:"water_l_day"`
	WaterM2       float64 `json:"water_m2"` // pond or tank surface
	CoveredM2     float64 `json:"covered_m2"`
	OpenM2        float64 `json:"open_m2"`
	FirstSaleDays int     `json:"first_sale_days"`
	FullMonth     int     `json:"full_month"` // the first month with everything to sell
}

// BreedingPlan is a worked-out breeding plan.
type BreedingPlan struct {
	Input    BreedingInput        `json:"input"` // with the guide's figures filled in
	Kind     catalog.BreedingKind `json:"kind"`
	Icon     string               `json:"icon"`
	Hatching bool                 `json:"hatching"`
	Parents  BreedingParents      `json:"parents"`
	Cycle    BreedingCycle        `json:"cycle"`
	Spaces   []BreedingSpace      `json:"spaces"`
	Stages   []BreedingStage      `json:"stages"`
	Months   []BreedingMonth      `json:"months"`
	Totals   BreedingTotals       `json:"totals"`
	Vaccines []BreedingVaccine    `json:"vaccines"` // before they are sold
	Steps    []catalog.AdviceLine `json:"steps"`
	Note     string               `json:"note"`
}

// BreedingVaccine is a vaccine the young need before they are sold.
type BreedingVaccine struct {
	Name    string `json:"name"`
	Disease string `json:"disease"`
	AgeDays int    `json:"age_days"`
}

// BreedingFor works out a plan with the vaccines given where the farm is.
func BreedingFor(country, region string, in BreedingInput) (BreedingPlan, error) {
	p, err := WorkOutBreeding(in)
	if err != nil {
		return p, err
	}
	for _, v := range catalog.VaccineSchedule(country, region).Vaccines {
		if v.ForSpecies(p.Kind.Species) && !v.RiskBased && v.Sex != "female" && v.FirstAge < p.Input.SaleDays {
			p.Vaccines = append(p.Vaccines, BreedingVaccine{v.Name, v.Disease, v.FirstAge})
		}
	}
	sort.SliceStable(p.Vaccines, func(i, j int) bool { return p.Vaccines[i].AgeDays < p.Vaccines[j].AgeDays })
	return p, nil
}

const monthDays = 365.0 / 12

// SellPeriods is how many months each selling period has.
var SellPeriods = map[string]int{"month": 1, "quarter": 3, "half": 6, "year": 12}

func up(v float64) int { return int(math.Ceil(v - 1e-6)) }

// WorkOutBreeding answers: to sell this many every month (or quarter, half-year or year), how many parents, eggs, young, how much room and feed?
func WorkOutBreeding(in BreedingInput) (BreedingPlan, error) {
	k, ok := catalog.GetBreeding(in.Kind)
	if !ok {
		return BreedingPlan{}, Invalid("no breeding figures for this animal yet")
	}
	in.Kind = k.ID
	if in.Per == "" {
		in.Per = "month"
	}
	period := float64(SellPeriods[in.Per])
	if period == 0 {
		return BreedingPlan{}, Invalid("sell by the month, quarter, half-year or year")
	}
	if in.Sell == 0 && in.SellMonth >= 1 && in.SellMonth <= 100000 {
		in.Sell = int(math.Round(in.SellMonth * period))
	}
	if in.Sell < 1 || in.Sell > 1000000 {
		return BreedingPlan{}, Invalid("say how many to sell, from 1 to 1,000,000")
	}
	rateSold := float64(in.Sell) / period // a month
	if rateSold > 100000 {
		return BreedingPlan{}, Invalid("that is more than 100,000 a month")
	}
	in.SellMonth = round2(rateSold)
	fish, bees := k.Mode == "fish", k.Mode == "bees"
	for _, f := range []struct {
		v           *float64
		usual       float64
		least, most float64
		what        string
	}{
		{&in.EggsYear, k.EggsYear, 5, 365, "eggs from one hen a year"},
		{&in.HatchPct, k.HatchPct, 5, 100, "chicks from 100 eggs"},
		{&in.LittersYear, k.LittersYear, 0.3, math.Max(12, 2*k.LittersYear), "litters a year"},
		{&in.YoungBorn, k.YoungBorn, 0.5, math.Max(25, 3*k.YoungBorn), "young in a litter"},
	} {
		if f.usual == 0 { // not for this animal
			*f.v = 0
			continue
		}
		if *f.v == 0 {
			*f.v = f.usual
		}
		if !(*f.v >= f.least && *f.v <= f.most) {
			return BreedingPlan{}, Invalid("%s must be from %v to %v", f.what, f.least, f.most)
		}
	}
	if in.FemalesPerMale == 0 {
		in.FemalesPerMale = k.FemalesPerMale
	}
	if in.FemalesPerMale < 1 || in.FemalesPerMale > k.MaxPerMale {
		return BreedingPlan{}, Invalid("one male can serve 1 to %d females", k.MaxPerMale)
	}
	if in.SaleDays == 0 {
		in.SaleDays = k.SaleDays
	}
	if in.SaleDays < k.MinSaleDays || in.SaleDays > k.MaxSaleDays {
		return BreedingPlan{}, Invalid("the selling age must be from %d to %d weeks", up(float64(k.MinSaleDays)/7), k.MaxSaleDays/7)
	}
	if in.FeedRate < 0 {
		return BreedingPlan{}, Invalid("the feed price can't be negative")
	}
	brood, grow := 1-k.BroodLossPct/100, 1-k.GrowLossPct/100
	if in.LossPct == 0 {
		in.LossPct = round1(100 * (1 - brood*grow))
	}
	most := 80.0
	if fish { // most young fish never grow up
		most = 99
	}
	if !(in.LossPct > 0 && in.LossPct <= most) {
		return BreedingPlan{}, Invalid("losses must be from 0 to %v in 100", most)
	}
	// The farmer's own losses are split over the two ages as the guide's are.
	live := 1 - in.LossPct/100
	brood = math.Pow(live, math.Log(brood)/math.Log(brood*grow))

	p := BreedingPlan{Input: in, Kind: k, Hatching: k.EggsYear > 0, Note: catalog.Breeding().Note, Vaccines: []BreedingVaccine{}, Steps: catalog.Breeding().StepsBirths, Icon: k.Icon}
	if fish {
		p.Steps = catalog.Breeding().StepsFish
	} else if bees {
		p.Steps = catalog.Breeding().StepsBees
	}
	each := in.LittersYear * in.YoungBorn / 12 // young from one female a month
	if p.Hatching {
		p.Steps = catalog.Breeding().StepsHatching
		each = in.EggsYear / 12 * k.GoodEggsPct / 100 * in.HatchPct / 100
	}

	// Some of the young replace old mothers, and those need mothers too.
	worn := 12 * float64(k.KeepDays) / 365 // months one parent is used
	if each*live <= 1/worn {
		return BreedingPlan{}, Invalid("with these figures the mothers don't even replace themselves")
	}
	par := &p.Parents
	par.Needed = math.Max(rateSold/(each*live-1/worn), float64(k.MinFemales))
	par.Females, par.Males = up(par.Needed), up(par.Needed/float64(in.FemalesPerMale))
	if k.Sets { // whole sets: one male with all his females
		par.Sets = par.Males
		par.Females = par.Sets * in.FemalesPerMale
	}
	if k.MalesEach > 0 {
		par.Males = par.Females * k.MalesEach
	} else if bees {
		par.Males = 0
	}
	par.CanSell = int(float64(par.Females)*(each*live-1/worn)*period + 1e-6)
	par.NewFemalesYear, par.NewMalesYear = up(float64(par.Females)*12/worn), up(float64(par.Males)*12/worn)
	par.Needed, par.FirstBreedDays = round1(par.Needed), k.FirstBreedDays

	kept := par.Needed / worn
	young := (rateSold + kept) / live // hatched or born a month
	c := &p.Cycle
	c.Young = up(young * period)
	eggs := 0.0
	if p.Hatching {
		eggs = young / in.HatchPct * 100
		c.Eggs, c.EggsWeek = up(eggs*period), up(eggs*7/monthDays)
		c.EggsLaid = up(eggs * period / k.GoodEggsPct * 100)
		c.IncubatorEggs = c.EggsWeek * (k.CarryDays/7 + 1) // a tray a week, and one hatching
		if k.EggsUnderHen > 0 {
			c.BroodyHens = up(float64(c.IncubatorEggs) / float64(k.EggsUnderHen))
		}
		c.BrooderYoung = up(young / monthDays * float64(k.BroodDays))
		c.BrooderFeedCM = up(float64(c.BrooderYoung) * k.FeederCM)
		c.BrooderDrinker = up(float64(c.BrooderYoung) / float64(k.PerDrinker))
		if k.EggsUnderHen > 0 { // quail lay on the cage floor
			c.NestBoxes = up(float64(par.Females) / 5)
		}
	} else {
		c.Matings = up(young * period / in.YoungBorn)
		if fish {
			c.BrooderYoung = up(young / monthDays * float64(k.BroodDays) * (1 + brood) / 2)
		}
	}

	// alive is the share still living at an age.
	alive := func(day float64) float64 {
		if day <= float64(k.BroodDays) {
			return 1 - (1-brood)*day/float64(k.BroodDays)
		}
		return brood - (brood-live)*math.Min(1, (day-float64(k.BroodDays))/math.Max(1, float64(in.SaleDays-k.BroodDays)))
	}
	plan, ok := catalog.Growth(k.Species, k.Purpose)
	if len(k.Stages) > 0 {
		plan, ok = catalog.GrowthPlan{Species: k.Species, Stages: k.Stages}, true
	}
	if fish {
		plan = fishFeed(k, plan)
	}
	if !ok {
		return BreedingPlan{}, Invalid("no growth figures for this animal yet")
	}
	stageOf := make([]int, in.SaleDays) // by age in days
	for i, st := range plan.Stages {
		if st.FromDays >= in.SaleDays {
			break
		}
		to := in.SaleDays
		if i+1 < len(plan.Stages) {
			to = min(to, plan.Stages[i+1].FromDays)
		}
		s := BreedingStage{ID: st.ID, Name: st.Name, Feed: st.Feed, FromDays: st.FromDays, ToDays: to, DayKg: st.KgPerDay, EachKg: small(st.KgPerDay * float64(to-st.FromDays))}
		if st.ID == "market" { // not sold yet at the usual age
			s.Name = "Until sold"
		}
		heads := 0.0
		for d := st.FromDays; d < to; d++ {
			stageOf[d] = i
			heads += young / monthDays * alive(float64(d)+0.5)
		}
		s.Count, s.MonthKg = up(heads), small(heads*st.KgPerDay*monthDays)
		p.Totals.FeedKgMonth += heads * st.KgPerDay * monthDays
		p.Stages = append(p.Stages, s)
	}
	adult := 0.0
	if k.ParentFeedKg > 0 {
		adult = k.ParentFeedKg
	} else if g, ok := catalog.Growth(k.Species, "breeder"); ok {
		adult = g.Stages[len(g.Stages)-1].KgPerDay
	}
	parents := float64(par.Females + par.Males)
	p.Totals.ParentsKg = small(parents * adult * monthDays)
	p.Totals.FeedKgMonth = small(p.Totals.FeedKgMonth + parents*adult*monthDays)
	p.Totals.FeedEachKg = small(p.Totals.FeedKgMonth / rateSold)
	p.Totals.FeedCostMonth = estimate(p.Totals.FeedKgMonth * float64(in.FeedRate))
	p.Totals.FeedCostEach = estimate(p.Totals.FeedKgMonth * float64(in.FeedRate) / rateSold)

	growing := 0.0
	for d := k.BroodDays; d < in.SaleDays; d++ {
		growing += young / monthDays * alive(float64(d)+0.5)
	}
	space := func(id, way string, n float64) {
		if bees {
			p.Spaces = append(p.Spaces, BreedingSpace{ID: id, Count: up(n), OpenM2: round1(float64(up(n)) * k.RoomM2)})
			return
		}
		w, ok := catalog.GetHousing(k.Species, way)
		if !ok || n <= 0 {
			return
		}
		w = stack(w, 0)
		s := BreedingSpace{ID: id, Count: up(n), Tiers: w.Tiers, Water: w.Water, CoveredM2: round1(float64(up(n)) * w.CoveredM2), OpenM2: round1(float64(up(n)) * (w.OpenM2 + w.RoamM2))}
		if id == "parents" && par.Sets > 0 {
			birds := float64(in.FemalesPerMale + 1)
			s.SetM2, s.SetOpenM2 = round2(birds*w.CoveredM2), round2(birds*w.OpenM2)
		}
		p.Spaces = append(p.Spaces, s)
	}
	space("parents", k.ParentWay, parents)
	if c.BrooderYoung > 0 {
		p.Spaces = append(p.Spaces, BreedingSpace{ID: "brooder", Water: fish, Count: c.BrooderYoung, CoveredM2: math.Max(0.5, round1(float64(c.BrooderYoung)*k.BroodM2))})
	}
	space("growing", k.GrowWay, growing)
	for _, s := range p.Spaces {
		if s.Water {
			p.Totals.WaterM2 += s.CoveredM2
		} else {
			p.Totals.CoveredM2 += s.CoveredM2
		}
		p.Totals.OpenM2 += s.OpenM2
	}
	p.Totals.WaterM2 = round1(p.Totals.WaterM2)
	p.Totals.CoveredM2, p.Totals.OpenM2 = round1(p.Totals.CoveredM2), round1(p.Totals.OpenM2)
	p.Totals.WaterLDay = round1((parents + growing) * catalog.Housing().Daily[k.Species].WaterL)

	// The chart: day by day from when the parents start, until the first month with everything to sell.
	p.Totals.FirstSaleDays = k.CarryDays + in.SaleDays
	p.Totals.FullMonth = up(float64(p.Totals.FirstSaleDays)/monthDays) + 1
	rate := young / monthDays
	since := func(perMonth float64, m, first int) int { // in all, by the end of month m
		return int(math.Round(perMonth * math.Max(0, float64(m)-float64(first)/monthDays)))
	}
	step := 1 // months in a row, so that slow animals don't fill the page
	if p.Totals.FullMonth > 36 {
		step = 6
	} else if p.Totals.FullMonth > 15 {
		step = 3
	}
	for m, end := 0, (p.Totals.FullMonth-1+step-1)/step*step+step; m < end; m += step {
		row := BreedingMonth{Month: m + 1, To: m + step, Stages: make([]int, len(p.Stages))}
		if p.Hatching {
			row.Eggs = since(eggs, m+step, 0) - since(eggs, m, 0)
		} else {
			row.Mated = since(young/in.YoungBorn, m+step, 0) - since(young/in.YoungBorn, m, 0)
		}
		from, to := int(math.Round(float64(m)*monthDays)), int(math.Round(float64(m+step)*monthDays))
		heads := make([]float64, len(p.Stages))
		for day := from; day < to; day++ {
			for age := 0; age < in.SaleDays && day-age >= k.CarryDays; age++ {
				heads[stageOf[age]] += rate * alive(float64(age)+0.5) / float64(to-from)
			}
		}
		feed := parents * adult * monthDays
		for i, n := range heads {
			row.Stages[i] = int(math.Round(n))
			row.Alive += row.Stages[i]
			feed += n * p.Stages[i].DayKg * monthDays
		}
		row.FeedKg = small(feed * float64(step))
		row.Born = since(young, m+step, k.CarryDays) - since(young, m, k.CarryDays)
		row.Sold = since(rateSold, m+step, p.Totals.FirstSaleDays) - since(rateSold, m, p.Totals.FirstSaleDays)
		p.Months = append(p.Months, row)
	}
	return p, nil
}

// small rounds to a tenth, or finer for the little that a small fish eats.
func small(v float64) float64 {
	if v >= 10 {
		return round1(v)
	}
	if v >= 0.1 {
		return round2(v)
	}
	return math.Round(v*10000) / 10000
}

func middle(r *catalog.Range) float64 {
	if r == nil || r.Min == nil || r.Max == nil {
		return 0
	}
	return (*r.Min + *r.Max) / 2
}

// fishFeed puts a feed figure on each stage of a fish's life: feed grows with the fish, from its feed for each kilo
// gained and its usual weight when sold.
func fishFeed(k catalog.BreedingKind, plan catalog.GrowthPlan) catalog.GrowthPlan {
	all := k.YoungFeedKg
	if sp, ok := catalog.Get(k.Species); ok && all == 0 {
		all = middle(sp.FCR) * middle(sp.TargetHarvestG) / 1000
	}
	by := func(day int) float64 { return all * math.Pow(float64(day)/float64(k.SaleDays), 2) }
	stages := append([]catalog.GrowthStage(nil), plan.Stages...)
	for i := range stages {
		from, to := stages[i].FromDays, max(k.SaleDays, stages[i].FromDays+30)
		if i+1 < len(stages) {
			to = stages[i+1].FromDays
		}
		stages[i].KgPerDay = (by(to) - by(from)) / float64(to-from)
	}
	plan.Stages = stages
	return plan
}
