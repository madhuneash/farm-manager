// Package advisor turns a plot (crop, area, planting date, soil, irrigation), the local weather and the
// farm's animals into a care plan: growth stage, watering, a fertilizer schedule (organic, inorganic or
// mixed) and fertilizers the farm can make from its own livestock. It is pure computation: no I/O.
package advisor

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/weather"
)

// Input is everything the plan is built from.
type Input struct {
	Crop        catalog.Crop
	Custom      bool   // crop not in the catalog: only generic advice
	CropName    string // display name for custom crops
	AreaM2      float64
	PlantedOn   string // YYYY-MM-DD, empty when not planted
	Today       string
	Irrigation  string // drip | sprinkler | flood | manual | rainfed
	Soil        string // sandy | loam | clay | ""
	Method      string // organic | inorganic | mixed
	Weather     *weather.Summary
	Herd        map[string]int    // species id -> head count
	HerdCat     map[string]string // species id -> category (fish_edible ...)
	DoneDoses   map[string]bool   // fertilizer dose keys already applied
	LastWatered string            // used when Waterings is empty
	Waterings   []Watering        // logged waterings of the last weeks
	Kit         Kit               // the plot's drip or sprinkler equipment
	Grass       string            // "grazed" or "hay": lasting grass, see catalog.GrassUse
	Tree        bool              // a tree, counted one by one
	Trees       int               // how many; 0 when the farmer hasn't said
	Timber      bool              // grown for its wood
	FirstYield  int               // days until a tree first bears or can be cut; 0 when not known
	LastHarvest string            // the last day some of it was harvested
}

// Plan is the advice for one plot.
type Plan struct {
	CropID     string           `json:"crop_id"`
	CropName   string           `json:"crop_name"`
	Icon       string           `json:"icon"`
	Custom     bool             `json:"custom"`
	Planted    bool             `json:"planted"`
	DayOfCrop  int              `json:"day_of_crop"`
	Age        string           `json:"age,omitempty"` // for trees: "24 years", in place of the day of the crop
	Cycle      int              `json:"cycle"`         // 0 = first crop; n = n-th regrowth / ratoon year
	Stage      Stage            `json:"stage"`
	Stages     []StageBar       `json:"stages"`
	Harvest    *Harvest         `json:"harvest,omitempty"`
	Water      Water            `json:"water"`
	Fertilizer Fertilizer       `json:"fertilizer"`
	FarmMade   FarmMade         `json:"farm_made"`
	Care       []Tip            `json:"care"`
	Weather    *weather.Summary `json:"weather,omitempty"`
	Sources    []string         `json:"sources"`
	Verified   bool             `json:"verified"`
}

// Stage is where the crop is now.
type Stage struct {
	Index       int     `json:"index"` // -1 not planted, 0-3 FAO stages, 4 past harvest
	Name        string  `json:"name"`
	DaysLeft    int     `json:"days_left"` // until the next stage
	Kc          float64 `json:"kc"`
	ProgressPct float64 `json:"progress_pct"`
	Tip         string  `json:"tip"`
}

// StageBar is one segment of the growth timeline.
type StageBar struct {
	Name  string `json:"name"`
	Start int    `json:"start"`
	Days  int    `json:"days"`
}

// Harvest is the expected harvest window.
type Harvest struct {
	From     string `json:"from"`
	To       string `json:"to"`
	DaysLeft int    `json:"days_left"`
	Label    string `json:"label"`
}

// Water is the watering advice and the irrigation schedule for the coming week.
type Water struct {
	Status     string       `json:"status"` // water_today | watered | rain_skip | ok | rainfed | flooded | not_planted | harvest
	Headline   string       `json:"headline"`
	Window     string       `json:"window,omitempty"` // best time for the next watering
	Timing     []string     `json:"timing"`
	Schedule   []Irrigation `json:"schedule"`  // waterings in the next 7 days
	Postponed  []Postpone   `json:"postponed"` // waterings rain moved back
	Balance    []BalanceDay `json:"balance,omitempty"`
	RootDepthM float64      `json:"root_depth_m"`
	TAWMM      float64      `json:"taw_mm"`     // water the root zone holds for the crop
	RAWMM      float64      `json:"raw_mm"`     // the part the crop uses before it suffers
	TriggerMM  float64      `json:"trigger_mm"` // used water at which watering is due
	DeficitMM  float64      `json:"deficit_mm"` // used since the soil was last full, this morning
	SoilPct    float64      `json:"soil_pct"`   // how full the root zone is this morning
	Assumed    bool         `json:"assumed"`    // nothing logged in the last two weeks: the start was assumed
	Kit        Kit          `json:"kit"`

	Rainfed       bool    `json:"rainfed"`
	Flooded       bool    `json:"flooded"`
	ET0           float64 `json:"et0_mm"`
	Kc            float64 `json:"kc"`
	CropMMDay     float64 `json:"crop_mm_day"`
	RainPast3MM   float64 `json:"rain_past3_mm"`
	RainNext3MM   float64 `json:"rain_next3_mm"`
	NeedMMDay     float64 `json:"need_mm_day"`
	IntervalDays  int     `json:"interval_days"`
	PerWateringMM float64 `json:"per_watering_mm"`
	PerWateringL  float64 `json:"per_watering_l"`
	PerWeekL      float64 `json:"per_week_l"`
	Efficiency    float64 `json:"efficiency"`
	Skip          bool    `json:"skip"`
	NextDate      string  `json:"next_date"`
	Advice        string  `json:"advice"`
	Estimated     bool    `json:"estimated"` // no local weather: a typical ET0 was used
}

// Fertilizer is the feeding schedule for the chosen method.
type Fertilizer struct {
	Method     string     `json:"method"`
	AreaHa     float64    `json:"area_ha"`
	NeedKg     [3]float64 `json:"need_kg"` // N, P2O5, K2O for this plot and crop (or cycle)
	Doses      []Dose     `json:"doses"`
	OrganicNKg float64    `json:"organic_n_kg"` // rough N the organic inputs make available this season
	Notes      []string   `json:"notes"`
}

// Dose is one fertilizer application.
type Dose struct {
	Key    string `json:"key"`
	Day    int    `json:"day"`
	Date   string `json:"date"`
	Label  string `json:"label"`
	Status string `json:"status"` // planned | upcoming | due | missed | done
	Items  []Item `json:"items"`
}

// Item is one product in a dose.
type Item struct {
	Name     string  `json:"name"`
	Kg       float64 `json:"kg,omitempty"`
	Litres   float64 `json:"litres,omitempty"`
	Organic  bool    `json:"organic"`
	FromFarm bool    `json:"from_farm,omitempty"`
	How      string  `json:"how"`
}

// FarmMade is what the farm's own animals can supply.
type FarmMade struct {
	Supply    []Supply     `json:"supply"`
	MonthKg   float64      `json:"month_kg"`
	MonthNPK  [3]float64   `json:"month_npk_kg"`
	SeasonNKg float64      `json:"season_n_kg"`
	NeedNKg   float64      `json:"need_n_kg"`
	CoversPct float64      `json:"covers_pct"`
	Recipes   []RecipeView `json:"recipes"`
	Safety    []string     `json:"safety"`
}

// Supply is one species' monthly manure.
type Supply struct {
	Species string     `json:"species"`
	Heads   int        `json:"heads"`
	MonthKg float64    `json:"month_kg"`
	NPKKg   [3]float64 `json:"npk_kg"`
	UrineL  float64    `json:"urine_l"`
	Kind    string     `json:"kind"`
	Note    string     `json:"note"`
}

// RecipeView is a recipe with whether this farm can make it.
type RecipeView struct {
	catalog.Recipe
	Have  bool     `json:"have"`
	Using []string `json:"using"` // species / categories on this farm it can use
}

// Tip is one care message.
type Tip struct {
	Level string `json:"level"` // info | warn | alert
	Text  string `json:"text"`
}

const dateLayout = "2006-01-02"

func addDays(date string, n int) string {
	t, err := time.Parse(dateLayout, date)
	if err != nil {
		return ""
	}
	return t.AddDate(0, 0, n).Format(dateLayout)
}

func daysBetween(a, b string) int {
	ta, err1 := time.Parse(dateLayout, a)
	tb, err2 := time.Parse(dateLayout, b)
	if err1 != nil || err2 != nil {
		return 0
	}
	return int(math.Round(tb.Sub(ta).Hours() / 24))
}

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

// Generic values for crops that are not in the catalog.
func genericCrop(name string) catalog.Crop {
	return catalog.Crop{ID: "custom", Name: name, Icon: "🌱", Category: "other", Kc: [3]float64{0.6, 1.0, 0.8},
		StageDays: [4]int{25, 35, 40, 20}, TempC: [2]float64{15, 32},
		StageTips: []string{"Keep the soil moist while the crop establishes.", "Weed regularly while plants grow.", "Flowering and fruit set need steady water.", "Reduce watering as the crop matures."}}
}

// Build makes the plan.
func Build(in Input) Plan {
	c := in.Crop
	known := in.Custom && in.Crop.Duration() > 0 // looked up: its growth period is known, its fertilizer isn't
	if in.Custom && !known {
		c = genericCrop(in.CropName)
	}
	if in.Method == "" {
		in.Method = "organic"
	}
	p := Plan{CropID: c.ID, CropName: c.Name, Icon: c.Icon, Custom: in.Custom, Weather: in.Weather, Sources: c.Sources, Verified: c.Verified}
	if in.Custom {
		p.CropID, p.CropName = "custom", in.CropName
	}
	start := 0
	for i, d := range c.StageDays {
		p.Stages = append(p.Stages, StageBar{Name: catalog.StageNames[i], Start: start, Days: d})
		start += d
	}

	p.Planted = in.PlantedOn != "" && in.PlantedOn <= in.Today
	day := 0
	if p.Planted {
		day = daysBetween(in.PlantedOn, in.Today)
	}
	p.DayOfCrop = day

	// Regrowth cycles (fodder cut every N days) and ratoon / second-year perennials.
	dayInCycle := day
	if p.Planted {
		dayInCycle, p.Cycle = cycleOf(c, day)
	}

	p.Stage = stageAt(c, p.Planted, dayInCycle, p.Cycle)
	if in.Tree && p.Planted {
		p.Stage, p.Stages, p.Age = treeStage(in, day, p.Stage), []StageBar{}, ageText(day)
	}
	if in.Grass != "" && p.Planted {
		p.Stage, p.Stages, p.Age, p.Cycle = grassStage(in), []StageBar{}, ageText(day), 0
	}
	p.Harvest = harvestWindow(c, in, p, dayInCycle)
	p.Water = water(c, in, p)
	p.Fertilizer = fertilizer(c, in, p, dayInCycle)
	p.FarmMade = farmMade(c, in, p)
	p.Care = care(c, in, p)
	return p
}

// cycleOf splits a crop day into the day within the current cycle and the cycle number.
func cycleOf(c catalog.Crop, day int) (dayInCycle, cycle int) {
	dur := c.Duration()
	switch {
	case c.CycleDays > 0 && day >= dur:
		return (day - dur) % c.CycleDays, 1 + (day-dur)/c.CycleDays
	case c.Perennial && dur > 0 && day >= dur:
		return day % dur, day / dur
	}
	return day, 0
}

func stageAt(c catalog.Crop, planted bool, day, cycle int) Stage {
	if !planted {
		return Stage{Index: -1, Name: "Not planted yet", Tip: "Prepare the land: clear weeds, plough, and mix in compost two to three weeks before planting."}
	}
	if c.CycleDays > 0 && cycle > 0 {
		return Stage{Index: 2, Name: regrowth(c, cycle), Kc: c.Kc[1], DaysLeft: c.CycleDays - day,
			ProgressPct: round(float64(day)/float64(c.CycleDays)*100, 0), Tip: c.StageTips[3]}
	}
	dur := c.Duration()
	if day >= dur {
		return Stage{Index: 4, Name: "Harvest time", Kc: c.Kc[2], ProgressPct: 100, Tip: c.StageTips[3]}
	}
	b := 0
	for i, d := range c.StageDays {
		if day < b+d {
			into := float64(day-b) / float64(d)
			kc := c.Kc[0]
			switch i {
			case 1:
				kc = c.Kc[0] + (c.Kc[1]-c.Kc[0])*into
			case 2:
				kc = c.Kc[1]
			case 3:
				kc = c.Kc[1] + (c.Kc[2]-c.Kc[1])*into
			}
			return Stage{Index: i, Name: catalog.StageNames[i], DaysLeft: b + d - day, Kc: round(kc, 2),
				ProgressPct: round(float64(day)/float64(dur)*100, 0), Tip: c.StageTips[i]}
		}
		b += d
	}
	return Stage{Index: 4, Name: "Harvest time"}
}

func regrowth(c catalog.Crop, cycle int) string {
	if c.Category == "fodder" {
		return fmt.Sprintf("Regrowth after cut %d", cycle)
	}
	return "Bearing"
}

func harvestWindow(c catalog.Crop, in Input, p Plan, dayInCycle int) *Harvest {
	if !p.Planted || in.Grass != "" {
		return nil
	}
	if c.CycleDays > 0 && in.LastHarvest >= in.PlantedOn && in.LastHarvest != "" {
		d := addDays(in.LastHarvest, c.CycleDays) // from when it was really picked
		label := "Next harvest"
		if c.Category == "fodder" {
			label = "Next cut"
		}
		return &Harvest{From: d, To: addDays(d, 7), DaysLeft: daysBetween(in.Today, d), Label: label}
	}
	if c.CycleDays > 0 {
		next := c.Duration()
		label := "First harvest"
		if c.Category == "fodder" {
			label = "First cut"
		}
		if p.Cycle > 0 {
			next = c.CycleDays - dayInCycle
			label = "Next harvest"
			if c.Category == "fodder" {
				label = fmt.Sprintf("Cut %d", p.Cycle+1)
			}
			d := addDays(in.Today, next)
			return &Harvest{From: d, To: addDays(d, 7), DaysLeft: next, Label: label}
		}
		d := addDays(in.PlantedOn, next)
		return &Harvest{From: d, To: addDays(d, 10), DaysLeft: daysBetween(in.Today, d), Label: label}
	}
	dur := c.Duration()
	from := addDays(in.PlantedOn, dur-c.StageDays[3]/2+p.Cycle*dur)
	to := addDays(in.PlantedOn, dur+p.Cycle*dur+7)
	label := "Harvest"
	if c.Perennial {
		label = "Main harvest"
	}
	return &Harvest{From: from, To: to, DaysLeft: daysBetween(in.Today, from), Label: label}
}

// Product nutrient content.
const (
	dapN, dapP = 0.18, 0.46 // DAP 18-46-0
	ureaN      = 0.46       // urea 46-0-0
	mopK       = 0.60       // muriate of potash 0-0-60
	compostN   = 0.005      // farmyard manure / compost, fresh
	vermiN     = 0.015
	poultryN   = 0.02 // composted poultry litter
	neemN      = 0.05
	availFirst = 0.5 // share of organic N the crop gets in its first season
)

func hasAny(in Input, ids ...string) bool {
	for _, id := range ids {
		if in.Herd[id] > 0 {
			return true
		}
		for sp, cat := range in.HerdCat {
			if cat == id && in.Herd[sp] > 0 {
				return true
			}
		}
	}
	return false
}

func fertilizer(c catalog.Crop, in Input, p Plan, dayInCycle int) Fertilizer {
	areaHa := in.AreaM2 / 10000
	f := Fertilizer{Method: in.Method, AreaHa: round(areaHa, 4)}
	if in.coconut() && p.Planted {
		return coconutDoses(in, f)
	}
	if in.Grass != "" {
		f.Notes = append(f.Notes, "Grass has no planting dose. Test the soil every 3 to 5 years and feed by the result. Hay takes much potash away, so put manure back after cutting.")
		return f
	}
	if in.Custom {
		f.Notes = append(f.Notes, "This crop isn't in the built-in guide, so there is no nutrient schedule. Ask the local agent, or your agriculture office, for local fertilizer advice.")
		return f
	}
	npk := c.NPK
	splits := c.FertSplits()
	regrowth := c.CycleDays > 0 && p.Cycle > 0
	if regrowth {
		if c.NPKPerCycle != nil {
			npk = *c.NPKPerCycle
		}
		splits = [][4]float64{{0, 100, 100, 100}}
	}
	need := [3]float64{npk[0] * areaHa, npk[1] * areaHa, npk[2] * areaHa}
	f.NeedKg = [3]float64{round(need[0], 2), round(need[1], 2), round(need[2], 2)}

	cattle := hasAny(in, "cow", "buffalo")
	dung := hasAny(in, "cow", "buffalo", "goat", "sheep", "horse", "rabbit")
	poultry := hasAny(in, "chicken", "duck", "quail")
	fish := hasAny(in, "fish_edible")
	vegetable := c.Category == "vegetable" || c.Category == "fruit"

	cycleStart := 0
	if p.Planted {
		cycleStart = p.DayOfCrop - dayInCycle
	}
	for _, s := range splits {
		day := int(s[0])
		d := Dose{Day: day, Key: fmt.Sprintf("c%d-d%d", p.Cycle, day)}
		switch {
		case regrowth:
			d.Label = fmt.Sprintf("After cut %d", p.Cycle)
		case day == 0:
			d.Label = "At planting (basal)"
		default:
			d.Label = fmt.Sprintf("Top dressing, day %d", day)
		}
		if p.Planted {
			d.Date = addDays(in.PlantedOn, cycleStart+day)
		}
		nN, nP, nK := need[0]*s[1]/100, need[1]*s[2]/100, need[2]*s[3]/100
		basal := day == 0
		how := "Spread in a ring around the plants or along the rows on moist soil, mix lightly into the top soil and water. Keep it off the leaves."
		if basal {
			how = "Mix into the soil (or the planting furrow / pits) just before planting."
		}

		chemical := func(shareN float64) []Item {
			var items []Item
			nFromDAP := 0.0
			if nP > 0 {
				dap := nP / dapP
				nFromDAP = dap * dapN
				items = append(items, Item{Name: "DAP (18-46-0)", Kg: round(dap, 2), How: how})
			}
			if n := nN*shareN - nFromDAP; n > 0.001 {
				items = append(items, Item{Name: "Urea (46-0-0)", Kg: round(n/ureaN, 2), How: how})
			}
			if nK > 0 {
				items = append(items, Item{Name: "Muriate of potash (0-0-60)", Kg: round(nK/mopK, 2), How: how})
			}
			return items
		}
		organic := func(share float64, withPK bool) []Item {
			var items []Item
			if basal {
				t := c.OrganicTHa * share
				name := "Compost or well-rotted farmyard manure"
				if cattle {
					name = "Compost / farmyard manure from your cattle dung"
				}
				items = append(items, Item{Name: name, Kg: round(t*1000*areaHa, 1), Organic: true, FromFarm: dung, How: "Spread evenly and mix into the top 15 cm of soil 1–2 weeks before planting."})
				f.OrganicNKg += t * 1000 * areaHa * compostN * availFirst
				if vegetable || c.Category == "spice" {
					items = append(items, Item{Name: "Neem cake", Kg: round(250*areaHa*share, 1), Organic: true, How: "Mix into the soil at planting: feeds the crop and keeps nematodes and soil pests down."})
					f.OrganicNKg += 250 * areaHa * share * neemN * availFirst
				}
				if nP > 0 && !regrowth && withPK {
					items = append(items, Item{Name: "Rock phosphate (or bone meal)", Kg: round(nP*share/0.2, 1), Organic: true, How: "Mix with the compost so the phosphorus becomes available slowly."})
				}
				return items
			}
			if nN > 0 {
				if poultry {
					kg := nN * share / poultryN / availFirst
					items = append(items, Item{Name: "Composted poultry litter (from your birds)", Kg: round(kg, 1), Organic: true, FromFarm: true, How: how})
					f.OrganicNKg += kg * poultryN * availFirst
				} else {
					kg := nN * share / vermiN / availFirst
					name := "Vermicompost"
					if dung {
						name = "Vermicompost (made from your animals' dung)"
					}
					items = append(items, Item{Name: name, Kg: round(kg, 1), Organic: true, FromFarm: dung, How: how})
					f.OrganicNKg += kg * vermiN * availFirst
				}
			}
			if nK > 0 && withPK {
				items = append(items, Item{Name: "Wood ash (for potassium)", Kg: round(nK*share/0.05, 1), Organic: true, How: "Sprinkle around plants and water in; avoid on alkaline soils."})
			}
			return items
		}

		switch in.Method {
		case "inorganic":
			d.Items = chemical(1)
		case "mixed":
			d.Items = append(organic(0.5, false), chemical(0.5)...)
		default:
			d.Items = organic(1, true)
		}
		if len(d.Items) == 0 {
			continue
		}
		d.Status = doseStatus(d, in)
		f.Doses = append(f.Doses, d)
	}

	// Liquid boosters every two weeks for organic and mixed farms that can make them.
	if in.Method != "inorganic" && p.Planted && p.Stage.Index >= 0 && p.Stage.Index < 4 {
		litres := round(500*areaHa, 1)
		if cattle {
			f.Notes = append(f.Notes, fmt.Sprintf("Every 15 days: about %.0f litres of jeevamrutha (from your cattle dung and urine) with the irrigation water.", math.Max(1, litres)))
		}
		if fish {
			f.Notes = append(f.Notes, fmt.Sprintf("Every 10–15 days: spray fish amino acid at 2–5 ml per litre (about %.0f litres of spray for this plot).", math.Max(1, 400*areaHa)))
		}
	}
	if in.Method == "organic" && need[0] > 0 {
		if f.OrganicNKg >= need[0] {
			f.Notes = append(f.Notes, fmt.Sprintf("Organic inputs release nutrients slowly: about %.1f kg of nitrogen becomes available this season, enough for the %.1f kg this crop needs. The rest builds the soil, and yields often rise over 2–3 seasons.", f.OrganicNKg, need[0]))
		} else {
			f.Notes = append(f.Notes, fmt.Sprintf("Organic inputs release nutrients slowly: only about %.1f kg of the %.1f kg of nitrogen this crop needs becomes available this season. Add the jeevamrutha or poultry-litter top-ups to close the gap; yields often rise over 2–3 seasons as the soil builds up.", f.OrganicNKg, need[0]))
		}
	}
	if c.Legume {
		f.Notes = append(f.Notes, "Legume: it fixes its own nitrogen. Treat the seed with rhizobium culture and don't overdo nitrogen.")
	}
	f.Notes = append(f.Notes, "These amounts are general starting points. A soil test (often free at the local agriculture office) tells you what your soil really needs.")
	f.OrganicNKg = round(f.OrganicNKg, 2)
	return f
}

func doseStatus(d Dose, in Input) string {
	if in.DoneDoses[d.Key] {
		return "done"
	}
	if d.Date == "" {
		return "planned"
	}
	diff := daysBetween(in.Today, d.Date)
	switch {
	case diff < -5:
		return "missed"
	case diff <= 3:
		return "due"
	default:
		return "upcoming"
	}
}

func farmMade(c catalog.Crop, in Input, p Plan) FarmMade {
	book := catalog.Manure()
	fm := FarmMade{Safety: book.Safety, NeedNKg: p.Fertilizer.NeedKg[0]}
	for _, m := range book.Manure {
		n := in.Herd[m.Species]
		if n <= 0 {
			continue
		}
		kg := float64(n) * m.KgDay * 30
		s := Supply{Species: m.Species, Heads: n, MonthKg: round(kg, 1), Kind: m.Kind, Note: m.Note, UrineL: round(float64(n)*m.UrineLDay*30, 0),
			NPKKg: [3]float64{round(kg*m.NPKPct[0]/100*book.CompostNKept, 2), round(kg*m.NPKPct[1]/100, 2), round(kg*m.NPKPct[2]/100, 2)}}
		fm.Supply = append(fm.Supply, s)
		fm.MonthKg += s.MonthKg
		for i := range fm.MonthNPK {
			fm.MonthNPK[i] += s.NPKKg[i]
		}
	}
	sort.Slice(fm.Supply, func(i, j int) bool { return fm.Supply[i].MonthKg > fm.Supply[j].MonthKg })
	months := float64(c.Duration()) / 30
	if c.CycleDays > 0 && p.Cycle > 0 {
		months = float64(c.CycleDays) / 30
	}
	fm.SeasonNKg = round(fm.MonthNPK[0]*months*availFirst, 1)
	if fm.NeedNKg > 0 {
		fm.CoversPct = round(math.Min(100, fm.SeasonNKg/fm.NeedNKg*100), 0)
	}
	fm.MonthKg = round(fm.MonthKg, 1)
	for i := range fm.MonthNPK {
		fm.MonthNPK[i] = round(fm.MonthNPK[i], 2)
	}
	for _, r := range book.Recipes {
		v := RecipeView{Recipe: r}
		for _, need := range r.NeedsAny {
			if hasAny(in, need) {
				v.Have = true
				v.Using = append(v.Using, need)
			}
		}
		fm.Recipes = append(fm.Recipes, v)
	}
	sort.SliceStable(fm.Recipes, func(i, j int) bool { return fm.Recipes[i].Have && !fm.Recipes[j].Have })
	return fm
}

func care(c catalog.Crop, in Input, p Plan) []Tip {
	var tips []Tip
	if p.Stage.Tip != "" {
		tips = append(tips, Tip{Level: "info", Text: p.Stage.Tip})
	}
	if in.Custom && in.Crop.Duration() > 0 {
		tips = append(tips, Tip{Level: "info", Text: "Its growth period was looked up by name: treat the dates and watering as a guide, and check them locally."})
	} else if in.Custom {
		tips = append(tips, Tip{Level: "info", Text: "This crop isn't in the built-in guide yet: watering uses general values. Ask the local agent for care advice for your area."})
	}
	if w := in.Weather; w != nil && len(w.Forecast) > 0 {
		maxT, minT := -100.0, 100.0
		for i := 0; i < 3 && i < len(w.Forecast); i++ {
			maxT = math.Max(maxT, w.Forecast[i].TMaxC)
			minT = math.Min(minT, w.Forecast[i].TMinC)
		}
		rain := w.RainNext(3)
		if p.Planted {
			if maxT > c.TempC[1]+3 {
				tips = append(tips, Tip{Level: "warn", Text: fmt.Sprintf("Hot days ahead (up to %.0f °C, above the %.0f °C this crop likes): water early morning or evening, mulch the soil and give young plants shade.", maxT, c.TempC[1])})
			}
			if minT <= 2 {
				tips = append(tips, Tip{Level: "alert", Text: fmt.Sprintf("Frost risk (down to %.0f °C): cover young plants overnight and water the soil in the afternoon, since moist soil holds heat.", minT)})
			} else if minT < c.TempC[0]-3 {
				tips = append(tips, Tip{Level: "warn", Text: fmt.Sprintf("Cold nights (down to %.0f °C, below the %.0f °C this crop likes): growth will slow; mulch and avoid heavy watering at night.", minT, c.TempC[0])})
			}
		}
		if rain >= 25 {
			tips = append(tips, Tip{Level: "warn", Text: fmt.Sprintf("Heavy rain expected (about %.0f mm in 3 days): hold back fertilizer and sprays until after it, and open drainage channels.", rain)})
		}
		dry := w.RainPast(7) < 1 && rain < 1
		if dry && p.Planted && in.Irrigation == "rainfed" && !(in.Timber && in.years() >= grownTimber) {
			tips = append(tips, Tip{Level: "warn", Text: "No rain for a week and none forecast: a rain-fed crop may need a life-saving watering."})
		}
	} else {
		tips = append(tips, Tip{Level: "info", Text: "Add the farm's location in Crops & land → Land settings to get local weather and rain-adjusted watering."})
	}
	for _, d := range p.Fertilizer.Doses {
		if d.Status == "due" {
			tips = append(tips, Tip{Level: "warn", Text: fmt.Sprintf("Fertilizer due: %s (%s).", d.Label, d.Date)})
		}
	}
	if in.Method != "inorganic" && (c.Category == "vegetable" || c.Category == "fruit") {
		tips = append(tips, Tip{Level: "info", Text: "Use only finished compost on vegetables: never fresh manure within 120 days of harvest."})
	}
	return tips
}
