package farm

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// PlanInput is what a farmer starting a farm says: the land for housing and which animals they want.
type PlanInput struct {
	Name        string       `json:"name"`
	AreaM2      float64      `json:"area_m2"`       // land for the animals and their sheds
	EastWestM   float64      `json:"east_west_m"`   // its sides, when known
	NorthSouthM float64      `json:"north_south_m"` //
	Road        string       `json:"road"`          // which side the road or gate is on: north, south, east, west
	Coastal     bool         `json:"coastal"`       // near the sea, where storms lift roofs
	Wet         bool         `json:"wet"`           // heavy rain, or water stands on the land
	BuildRate   int64        `json:"build_rate"`    // building cost, minor units for a square metre of roofed shed
	FeedRate    int64        `json:"feed_rate"`     // feed price, minor units a kg
	Animals     []PlanAnimal `json:"animals"`       //
}

// PlanAnimal is one kind of animal in a plan. Count 0 means as many as fit.
type PlanAnimal struct {
	SpeciesID string `json:"species_id"`
	Purpose   string `json:"purpose"`
	System    string `json:"system"`
	Count     int    `json:"count"`
}

// PlanNeed is what one kind of animal in the plan needs.
type PlanNeed struct {
	PlanAnimal
	Name        string  `json:"name"`
	Icon        string  `json:"icon"`
	Asked       int     `json:"asked"` // 0 = as many as fit
	SystemName  string  `json:"system_name"`
	Note        string  `json:"note"`
	Verified    bool    `json:"verified"`
	Water       bool    `json:"water"`
	Sheds       int     `json:"sheds"`
	Pens        int     `json:"pens"`
	EachM2      float64 `json:"each_m2"`
	EachOpenM2  float64 `json:"each_open_m2"`
	CoveredM2   float64 `json:"covered_m2"`
	OpenM2      float64 `json:"open_m2"`
	FeedKgDay   float64 `json:"feed_kg_day"`   // bought feed when full grown
	CycleDays   int     `json:"cycle_days"`    // meat flocks: days until they are sold
	CycleFeedKg float64 `json:"cycle_feed_kg"` // and what the flock eats until then
	GreenKgDay  float64 `json:"green_kg_day"`
	DryKgDay    float64 `json:"dry_kg_day"`
	WaterLDay   float64 `json:"water_l_day"`
	ManureKgDay float64 `json:"manure_kg_day"`
	FirstIncome string  `json:"first_income"`
}

// PlanBlock is one thing on the blueprint. X runs east from the west side and Y south from the north side, in metres.
type PlanBlock struct {
	Kind      string  `json:"kind"` // shed, pond, store, sick, manure
	Number    int     `json:"number"`
	SpeciesID string  `json:"species_id,omitempty"`
	Icon      string  `json:"icon"`
	Name      string  `json:"name"`
	Count     int     `json:"count"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	LengthM   float64 `json:"length_m"` // east to west
	WidthM    float64 `json:"width_m"`  // roofed part, north to south
	YardM     float64 `json:"yard_m"`   // depth of the open yard along its south side
	HeightM   float64 `json:"height_m"`
	need      int
}

func (b PlanBlock) depth() float64 { return b.WidthM + b.YardM }

// PlanLine is one piece of advice: what, and in a few words why or how.
type PlanLine struct {
	Icon   string `json:"icon"`
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
}

// PlanTotals adds up the plan.
type PlanTotals struct {
	SiteM2        float64 `json:"site_m2"`
	RoofedM2      float64 `json:"roofed_m2"`
	OpenM2        float64 `json:"open_m2"`
	PondM2        float64 `json:"pond_m2"`
	FeedKgDay     float64 `json:"feed_kg_day"`
	FeedKgMonth   float64 `json:"feed_kg_month"`
	GreenKgDay    float64 `json:"green_kg_day"`
	DryKgDay      float64 `json:"dry_kg_day"`
	FodderLandM2  float64 `json:"fodder_land_m2"` // extra land to grow the green fodder on
	WaterLDay     float64 `json:"water_l_day"`
	TankL         float64 `json:"tank_l"` // two days of water
	ManureKgDay   float64 `json:"manure_kg_day"`
	Workers       int     `json:"workers"`
	BuildMinor    int64   `json:"build_minor"`     // 0 when no price was given
	FeedCostMonth int64   `json:"feed_cost_month"` // 0 when no price was given
}

// FarmPlan is a worked-out plan.
type FarmPlan struct {
	ID          string      `json:"id"`
	Input       PlanInput   `json:"input"`
	EastWestM   float64     `json:"east_west_m"`
	NorthSouthM float64     `json:"north_south_m"`
	Assumed     bool        `json:"assumed"` // the sides were guessed from the area
	Fits        bool        `json:"fits"`    // everything asked for fits
	Animals     []PlanNeed  `json:"animals"`
	Blocks      []PlanBlock `json:"blocks"`
	Totals      PlanTotals  `json:"totals"`
	Direction   []PlanLine  `json:"direction"`
	Keep        []PlanLine  `json:"keep"`  // distances to keep
	Steps       []PlanLine  `json:"steps"` // what to do, in order
	Note        string      `json:"note"`
	Sources     []string    `json:"sources"`
	CreatedAt   string      `json:"created_at"`
	BuiltAt     string      `json:"built_at"`
}

const (
	planEdge     = 3.0  // kept free along the boundary, to walk and drive round
	maxShedM     = 60.0 // longest shed
	maxPondM2    = 2000.0
	maxPlanSheds = 12 // of one kind, so "as many as fit" on a big farm stays a plan a person can run
)

func half(v float64) float64 { return math.Ceil(v*2-1e-6) / 2 }

// gapBetween is the space between two buildings: more around poultry and pigs, whose diseases travel.
func gapBetween(a, b PlanBlock, small bool) float64 {
	apart := func(p PlanBlock) bool {
		sp, _ := catalog.Get(p.SpeciesID)
		return p.Kind == "shed" && (sp.Category == "poultry" || p.SpeciesID == "pig")
	}
	switch {
	case small:
		return 2
	case a.SpeciesID != b.SpeciesID && (apart(a) || apart(b)) && a.Kind == "shed" && b.Kind == "shed":
		return 10
	}
	return 6
}

// shedsFor divides count animals over sheds (or ponds) no longer than the room there is. Shape is how many times longer
// than deep a shed is, with its yard.
func shedsFor(need int, way catalog.HousingWay, sp catalog.Species, count int, room, shape float64) []PlanBlock {
	if count <= 0 {
		return nil
	}
	longest := math.Min(maxShedM, room)
	if longest < 1 {
		return nil
	}
	area := float64(count) * way.CoveredM2
	kind := "shed"
	n := 1
	var width float64
	if way.Water {
		kind = "pond"
		n = int(math.Ceil(area / maxPondM2))
		width = half(math.Max(1, math.Sqrt(area/float64(n)/shape)))
	} else {
		length := math.Min(longest, math.Sqrt(float64(count)*(way.CoveredM2+way.OpenM2)*shape))
		narrow := math.Max(1, math.Min(way.MaxWidthM*0.45, math.Sqrt(area))) // never a corridor
		width = half(math.Min(way.MaxWidthM, math.Max(narrow, area/length)))
	}
	n = int(math.Max(float64(n), math.Ceil(area/width/longest-1e-9)))
	out := []PlanBlock{}
	for i := 0; i < n; i++ {
		c := count / n
		if i < count%n {
			c++
		}
		if c == 0 {
			continue
		}
		b := PlanBlock{Kind: kind, SpeciesID: sp.ID, Icon: sp.Icon, Name: sp.Name, Count: c, WidthM: width, HeightM: way.HeightM, need: need}
		b.LengthM = half(math.Max(1, float64(c)*way.CoveredM2/width))
		if way.OpenM2 > 0 {
			b.YardM = half(float64(c) * way.OpenM2 / b.LengthM)
		}
		out = append(out, b)
	}
	return out
}

// edgeOf is the strip kept free along the boundary.
func edgeOf(w, h float64) float64 {
	if w*h < 1000 {
		return 1.5
	}
	return planEdge
}

// place finds a spot for each block, starting at the road (the north-west until the plan is turned), and says whether
// they all fit. The sick pen and dung heap go as far from the road as they can.
func place(blocks []PlanBlock, w, h float64) bool {
	const tiny = 1e-6
	edge, small := edgeOf(w, h), w*h < 1000
	free := func(n int, x, y float64) bool {
		b := blocks[n]
		if x < edge-tiny || y < edge-tiny || x+b.LengthM > w-edge+tiny || y+b.depth() > h-edge+tiny {
			return false
		}
		for _, o := range blocks[:n] {
			g := gapBetween(b, o, small) - tiny
			if x < o.X+o.LengthM+g && o.X < x+b.LengthM+g && y < o.Y+o.depth()+g && o.Y < y+b.depth()+g {
				return false
			}
		}
		return true
	}
	for n := range blocks {
		b := &blocks[n]
		far := b.Kind == "sick" || b.Kind == "manure"
		found, bx, by := false, 0.0, 0.0
		try := func(x, y float64) {
			better := !found || y < by-tiny || (y < by+tiny && x < bx)
			if far {
				better = !found || y > by+tiny || (y > by-tiny && x > bx)
			}
			if better && free(n, x, y) {
				found, bx, by = true, x, y
			}
		}
		try(edge, edge)
		end, right := h-edge-b.depth(), w-edge-b.LengthM
		if far {
			try(right, end)
			try(edge, end)
		}
		for _, o := range blocks[:n] {
			g := gapBetween(*b, o, small)
			for _, y := range []float64{edge, o.Y, o.Y + o.depth() + g} {
				try(o.X+o.LengthM+g, y)
				try(o.X, y)
				try(edge, y)
			}
			if far {
				try(o.X+o.LengthM+g, end)
				try(o.X-g-b.LengthM, end)
				try(right, o.Y+o.depth()+g)
			}
		}
		if !found {
			return false
		}
		b.X, b.Y = bx, by
	}
	return true
}

// feedDay is the bought feed a full-grown animal eats a day; for meat birds, how long until they are sold and what one eats until then.
func feedDay(a PlanAnimal) (daily float64, days int, cycleKg float64) {
	if sp, ok := catalog.Get(a.SpeciesID); ok && strings.HasPrefix(sp.Category, "fish") {
		weight := 0.02 // kg; a small ornamental fish
		if r := sp.TargetHarvestG; r != nil && r.Min != nil && r.Max != nil {
			weight = (*r.Min + *r.Max) / 2000
		}
		return weight * 0.02, 0, 0 // about 2% of its weight
	}
	g, ok := catalog.Growth(a.SpeciesID, a.Purpose)
	if !ok || len(g.Stages) == 0 {
		return dailyFeedKg[a.SpeciesID], 0, 0
	}
	for i, st := range g.Stages {
		if st.ID == "market" && i > 0 {
			return daily, st.FromDays, cycleKg
		}
		daily = math.Max(daily, st.KgPerDay)
		if i+1 < len(g.Stages) {
			cycleKg += st.KgPerDay * float64(g.Stages[i+1].FromDays-st.FromDays)
		}
	}
	return daily, 0, 0
}

// planWay is how the animal will be kept: as asked, or the usual way for its purpose.
func planWay(a PlanAnimal) (catalog.HousingWay, bool) {
	if a.System == "" && a.Purpose != "" {
		for _, w := range catalog.Housing().Ways {
			for _, p := range w.Purposes {
				if w.Species == a.SpeciesID && p == a.Purpose {
					return w, true
				}
			}
		}
	}
	return catalog.GetHousing(a.SpeciesID, a.System)
}

// supportBlocks are the feed store at the gate, and the sick pen and dung heap at the far end.
func supportBlocks(in PlanInput, counts []int) (front, back []PlanBlock) {
	feed, dung, land := 0.0, 0.0, false
	for i, a := range in.Animals {
		d, _, _ := feedDay(a)
		feed += d * float64(counts[i])
		dung += catalog.Housing().Daily[a.SpeciesID].ManureKg * float64(counts[i])
		if w, ok := planWay(a); ok && !w.Water && counts[i] > 0 {
			land = true
		}
	}
	box := func(kind, icon, name string, area, height float64) PlanBlock {
		w := half(math.Min(6, math.Max(2, math.Sqrt(area/1.5))))
		return PlanBlock{Kind: kind, Icon: icon, Name: name, WidthM: w, LengthM: half(area / w), HeightM: height}
	}
	front = []PlanBlock{box("store", "🌾", "Feed store", math.Min(200, 6+feed*30/300), 3)} // a month of bags, stacked
	if land {
		back = []PlanBlock{box("manure", "🟤", "Dung heap", math.Min(300, 6+dung*30/700), 1), box("sick", "🩺", "Sick and new animals", 6, 2.5)}
	}
	return front, back
}

// lay tries to put these numbers of animals on the site.
func lay(in PlanInput, ways []catalog.HousingWay, counts []int, w, h float64) ([]PlanBlock, bool) {
	for _, shape := range []float64{2, 1.3, 1.6, 2.6, 3.5, 5, 1, 0.7} {
		for _, deepFirst := range []bool{false, true} {
			if b, ok := layShaped(in, ways, counts, w, h, shape, deepFirst); ok {
				return b, true
			}
		}
	}
	return nil, false
}

func layShaped(in PlanInput, ways []catalog.HousingWay, counts []int, w, h, shape float64, deepFirst bool) ([]PlanBlock, bool) {
	front, back := supportBlocks(in, counts)
	if deepFirst { // the small buildings stand the other way round, to leave a wide strip free beside them
		for _, l := range [][]PlanBlock{front, back} {
			for i := range l {
				l[i].LengthM, l[i].WidthM = l[i].WidthM, l[i].LengthM
			}
		}
	}
	blocks := front
	for i, a := range in.Animals {
		sp, _ := catalog.Get(a.SpeciesID)
		b := shedsFor(i, ways[i], sp, counts[i], w-2*edgeOf(w, h), shape)
		if counts[i] > 0 && (len(b) == 0 || (in.Animals[i].Count == 0 && len(b) > maxPlanSheds) || len(b) > 60) {
			return nil, false
		}
		blocks = append(blocks, b...)
	}
	if deepFirst {
		sheds := blocks[len(front):]
		sort.SliceStable(sheds, func(i, j int) bool { return sheds[i].depth() > sheds[j].depth() })
	}
	blocks = append(blocks, back...)
	return blocks, place(blocks, w, h)
}

// WorkOutPlan turns what the farmer said into a blueprint with numbers.
func WorkOutPlan(in PlanInput, country string, lat *float64) (FarmPlan, error) {
	p := FarmPlan{Sources: []string{}, Blocks: []PlanBlock{}, Note: catalog.Housing().Note}
	in.Name = clipRunes(strings.TrimSpace(in.Name), 60)
	for _, v := range []float64{in.AreaM2, in.EastWestM, in.NorthSouthM} {
		if math.IsNaN(v) || v < 0 || v > 1e7 {
			return p, Invalid("the land's size must be a positive number")
		}
	}
	if in.BuildRate < 0 || in.FeedRate < 0 || in.BuildRate > 1e10 || in.FeedRate > 1e10 {
		return p, Invalid("prices must be positive numbers")
	}
	switch in.Road {
	case "":
		in.Road = "south"
	case "north", "south", "east", "west":
	default:
		return p, Invalid("the road must be on the north, south, east or west side")
	}
	if in.EastWestM > 0 && in.NorthSouthM > 0 {
		in.AreaM2 = in.EastWestM * in.NorthSouthM
	}
	if in.AreaM2 < 50 {
		return p, Invalid("give at least 50 m² (about 1.25 cents) of land for the animals")
	}
	if len(in.Animals) == 0 || len(in.Animals) > 12 {
		return p, Invalid("choose 1 to 12 kinds of animal")
	}
	w, h := in.EastWestM, in.NorthSouthM
	if w <= 0 || h <= 0 {
		p.Assumed = true
		w = math.Sqrt(in.AreaM2 * 1.5)
		h = in.AreaM2 / w
	}
	ways := make([]catalog.HousingWay, len(in.Animals))
	blanks := 0
	for i, a := range in.Animals {
		sp, ok := catalog.Get(a.SpeciesID)
		if !ok {
			return p, Invalid("unknown animal %q", a.SpeciesID)
		}
		way, ok := planWay(a)
		if !ok || (a.System != "" && way.ID != a.System) {
			return p, Invalid("no space guide for %s kept that way", sp.Name)
		}
		if a.Count < 0 || a.Count > 1000000 {
			return p, Invalid("the number of animals must be 0 to 1,000,000")
		}
		ways[i] = way
		in.Animals[i].System = way.ID
		if a.Purpose == "" && len(way.Purposes) > 0 {
			in.Animals[i].Purpose = way.Purposes[0] // the way of keeping tells what the birds are for
		}
		if a.Count == 0 {
			blanks++
		}
	}

	// Kinds with a number come first. What is left goes to the "as many as fit" kinds in equal shares of land.
	numbers := func(asked, fill float64) []int {
		out := make([]int, len(in.Animals))
		for i, a := range in.Animals {
			if a.Count > 0 {
				out[i] = int(float64(a.Count)*asked + 1e-6)
				continue
			}
			n := int(in.AreaM2 / float64(blanks) / (ways[i].CoveredM2 + ways[i].OpenM2) * fill)
			switch {
			case n > 1000:
				n -= n % 100
			case n > 50:
				n -= n % 10
			}
			out[i] = n
		}
		return out
	}
	counts := numbers(1, 0)
	blocks, ok := lay(in, ways, counts, w, h)
	p.Fits = ok
	if ok && blanks > 0 {
		for fill := 1.0; fill > 0; fill -= 0.01 {
			c := numbers(1, fill)
			if b, ok := lay(in, ways, c, w, h); ok {
				counts, blocks = c, b
				break
			}
		}
	}
	if !ok {
		blocks, counts = []PlanBlock{}, make([]int, len(counts))
		for asked := 0.995; asked > 0.001; asked -= 0.005 {
			c := numbers(asked, 0)
			if b, ok := lay(in, ways, c, w, h); ok {
				counts, blocks = c, b
				break
			}
		}
	}
	for i := range blocks {
		b := &blocks[i]
		b.Number = i + 1
		// Rows were laid out from the north-west; turn them so the feed store is by the road.
		switch in.Road {
		case "south":
			b.Y = h - b.Y - b.depth()
		case "east":
			b.X = w - b.X - b.LengthM
		}
		b.X, b.Y = round2(b.X), round2(b.Y)
	}
	p.Input, p.EastWestM, p.NorthSouthM, p.Blocks = in, round1(w), round1(h), blocks
	p.addUp(ways, counts)
	p.advise(country, lat)
	return p, nil
}

func (p *FarmPlan) addUp(ways []catalog.HousingWay, counts []int) {
	t := &p.Totals
	t.SiteM2 = round1(p.Input.AreaM2)
	workers := 0.0
	seen := map[string]bool{}
	for i, a := range p.Input.Animals {
		sp, _ := catalog.Get(a.SpeciesID)
		way, n := ways[i], float64(counts[i])
		need := catalog.Housing().Daily[a.SpeciesID]
		out := PlanNeed{PlanAnimal: a, Name: sp.Name, Icon: sp.Icon, Asked: a.Count, SystemName: way.Name, Note: way.Note, Verified: way.Verified, Water: way.Water,
			EachM2: way.CoveredM2, EachOpenM2: way.OpenM2, FirstIncome: need.FirstIncome}
		out.Count = counts[i]
		for _, b := range p.Blocks {
			if (b.Kind == "shed" || b.Kind == "pond") && b.need == i {
				out.Sheds++
				out.CoveredM2 += b.LengthM * b.WidthM
				out.OpenM2 += b.LengthM * b.YardM
			}
		}
		if way.Group > 0 {
			out.Pens = int(math.Ceil(n / float64(way.Group)))
		}
		daily, days, cycle := feedDay(a)
		out.FeedKgDay, out.CycleDays, out.CycleFeedKg = round1(daily*n), days, round1(cycle*n)
		if f, ok := catalog.FodderNeedOf(a.SpeciesID); ok {
			out.GreenKgDay, out.DryKgDay = round1(f.GreenKg*n), round1(f.DryKg*n)
		}
		out.WaterLDay, out.ManureKgDay = round1(need.WaterL*n), round1(need.ManureKg*n)
		if need.PerWorker > 0 {
			workers += n / float64(need.PerWorker)
		} else if way.Water {
			workers += out.CoveredM2 / 10000 // about one person to a hectare of ponds
		}
		t.FeedKgDay += out.FeedKgDay
		t.GreenKgDay += out.GreenKgDay
		t.DryKgDay += out.DryKgDay
		t.WaterLDay += out.WaterLDay
		t.ManureKgDay += out.ManureKgDay
		p.Animals = append(p.Animals, out)
		for _, src := range way.Sources {
			if !seen[src] {
				seen[src] = true
				p.Sources = append(p.Sources, src)
			}
		}
	}
	for _, b := range p.Blocks {
		switch b.Kind {
		case "pond":
			t.PondM2 += b.LengthM * b.WidthM
		case "shed", "store", "sick":
			t.RoofedM2 += b.LengthM * b.WidthM
		}
		t.OpenM2 += b.LengthM * b.YardM
	}
	for _, v := range []*float64{&t.PondM2, &t.RoofedM2, &t.OpenM2, &t.FeedKgDay, &t.GreenKgDay, &t.DryKgDay, &t.WaterLDay, &t.ManureKgDay} {
		*v = round1(*v)
	}
	t.FeedKgMonth = round1(t.FeedKgDay * 30)
	t.TankL = round1(t.WaterLDay * 2)
	if y := catalog.Housing().FodderYield; y > 0 {
		t.FodderLandM2 = math.Round(t.GreenKgDay * 365 / y)
	}
	t.Workers = int(math.Ceil(workers - 1e-9))
	t.BuildMinor = estimate(t.RoofedM2 * float64(p.Input.BuildRate))
	t.FeedCostMonth = estimate(t.FeedKgMonth * float64(p.Input.FeedRate))
}

func (p *FarmPlan) advise(country string, lat *float64) {
	poultry, ponds, sheds, grazers := 0, false, false, false
	for _, a := range p.Animals {
		sp, _ := catalog.Get(a.SpeciesID)
		if sp.Category == "poultry" {
			poultry += a.Count
		}
		ponds = ponds || a.Water
		sheds = sheds || !a.Water
		grazers = grazers || a.GreenKgDay > 0
	}
	line := func(to *[]PlanLine, icon, title, detail string) { *to = append(*to, PlanLine{icon, title, detail}) }
	p.Direction, p.Keep, p.Steps = []PlanLine{}, []PlanLine{}, []PlanLine{}
	if sheds {
		line(&p.Direction, "🧭", "Long sides facing north and south", "Build each shed with its length running from east to west. The sun then passes over the roof and does not shine in from the sides.")
		line(&p.Direction, "🍃", "Open sides for air", "Keep the long sides open above a low wall, with wire mesh for birds. Hang curtains to let down in rain and on cold nights.")
		line(&p.Direction, "🌧️", "A roof that reaches out", "Let the roof hang about 1 m over the long sides to keep out rain and sun.")
		if p.Input.Coastal {
			line(&p.Direction, "🌀", "Near the sea, mind the storm wind", "Ask a local builder which way storms blow. A shed standing along that wind is less likely to lose its roof, even if it is then not quite east to west.")
		}
		if p.Input.Wet {
			line(&p.Direction, "💧", "Build high on wet land", "Raise the floors at least 30 to 45 cm above the ground, put the sheds on the highest part and dig drains round them.")
		}
		if lat != nil && math.Abs(*lat) > 30 {
			line(&p.Direction, "❄️", "Cold winters change this", "This far from the equator, ask locally: some farms turn sheds to catch the winter sun.")
		}
		p.Sources = append(p.Sources, catalog.Housing().DirectionSource)
	}
	if ponds {
		line(&p.Direction, "🐟", "Ponds in the open", "Dig ponds where the soil holds water, in full sun and away from trees. Fish sheds are not needed.")
	}
	if poultry > 0 && country == "IN" {
		line(&p.Keep, "🏘️", "500 m from houses", "India's pollution board guideline for poultry farms, as reported in the news. It is aimed at farms of 5,000 birds and more, but it is a good target for any size.")
		line(&p.Keep, "🏞️", "100 m from rivers, lakes, canals, drinking water and highways", "10 to 15 m from village roads.")
		if poultry >= 5000 {
			line(&p.Keep, "📜", "Ask about consent before you build", "With 5,000 birds or more, ask the State Pollution Control Board whether you need its consent.")
		}
		p.Sources = append(p.Sources, catalog.Housing().SitingSource)
	}
	if sheds {
		line(&p.Keep, "🚰", "Dung heap far from water", "Keep it at the low end, downwind of homes and well away from any well or borewell.")
		line(&p.Keep, "🩺", "Sick pen on its own", "New animals stay there for 2 to 3 weeks before they join the others.")
	}
	if len(p.Animals) > 1 && poultry > 0 {
		line(&p.Keep, "🐔", "Birds away from other animals", "Leave 10 m or more between them, with separate boots and tools. Never keep ducks and chickens in one shed.")
	}

	line(&p.Steps, "📜", "Ask for permission", "Ask your village or town office and the animal husbandry office what your farm needs, and which subsidies are open, before you spend.")
	line(&p.Steps, "🚰", "Prove the water", "Have the well or borewell tested, and check that it gives enough in summer.")
	line(&p.Steps, "📐", "Mark the ground", "Peg out the blueprint with string. Check where rain water runs and where a feed lorry can turn.")
	if ponds {
		line(&p.Steps, "🐟", "Dig and fill the ponds", "Lime the pond, fill it and let the water settle for one to two weeks before the fish come.")
	}
	if sheds {
		line(&p.Steps, "🏗️", "Build one shed first", "Start with one, learn from it and build the rest from what it earns.")
	}
	if grazers {
		line(&p.Steps, "🌿", "Plant fodder early", "Green fodder needs about 2 to 3 months before the first cut, so plant it before the animals arrive.")
	}
	line(&p.Steps, "🌾", "Store a month of feed", "Keep it dry, off the floor and safe from rats.")
	line(&p.Steps, "🐾", "Buy healthy animals", "Buy from a farm you can visit. Ask for the vaccination record, and start with fewer animals than the shed holds.")
	line(&p.Steps, "💉", "Set the vaccine dates", "Add the animals to this app, and it works out when each vaccine is due.")
	line(&p.Steps, "💰", "Keep money for the wait", "Feed, wages and medicine go on until the first sale, so set that money aside before you build.")
}

// SavedPlan is a plan as kept: what was said, not the result.
type SavedPlan struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Input     PlanInput `json:"input"`
	CreatedAt string    `json:"created_at"`
	UpdatedAt string    `json:"updated_at"`
	BuiltAt   string    `json:"built_at"`
}

// SaveFarmPlan keeps a plan, or changes the one with this id.
func (s *Store) SaveFarmPlan(ctx context.Context, farmID, userID, id string, in PlanInput) (string, error) {
	if len(id) > 64 {
		return "", Invalid("id too long")
	}
	p, err := WorkOutPlan(in, "", nil) // only plans that can be worked out are kept
	if err != nil {
		return "", err
	}
	name := p.Input.Name
	if name == "" {
		name = "Farm plan"
	}
	raw, err := json.Marshal(p.Input)
	if err != nil {
		return "", err
	}
	if id == "" {
		id = NewID()
	}
	r, err := s.DB.ExecContext(ctx, `INSERT INTO farm_plans(id,farm_id,name,input,created_by,created_at,updated_at) VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET name=excluded.name, input=excluded.input, updated_at=excluded.updated_at WHERE farm_plans.farm_id=excluded.farm_id AND farm_plans.deleted_at IS NULL`,
		id, farmID, name, string(raw), userID, s.stamp(), s.stamp())
	if err != nil {
		return "", err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return "", ErrNotFound
	}
	return id, s.Audit(ctx, s.DB, farmID, userID, "plan.save", "plan", id, name)
}

// FarmPlans lists the kept plans, newest first.
func (s *Store) FarmPlans(ctx context.Context, farmID string) ([]SavedPlan, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, input, created_at, updated_at, built_at FROM farm_plans WHERE farm_id=? AND deleted_at IS NULL ORDER BY created_at DESC, rowid DESC`, farmID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SavedPlan{}
	for rows.Next() {
		var p SavedPlan
		var raw string
		if err := rows.Scan(&p.ID, &p.Name, &raw, &p.CreatedAt, &p.UpdatedAt, &p.BuiltAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &p.Input); err != nil {
			return nil, fmt.Errorf("plan %s: %w", p.ID, err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PlanFor works out a plan for this farm.
func (s *Store) PlanFor(ctx context.Context, farmID, country string, in PlanInput) (FarmPlan, error) {
	land, err := s.GetLand(ctx, farmID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return FarmPlan{}, err
	}
	return WorkOutPlan(in, country, land.Latitude)
}

// GetFarmPlan returns one kept plan, worked out.
func (s *Store) GetFarmPlan(ctx context.Context, farmID, country, id string) (FarmPlan, error) {
	all, err := s.FarmPlans(ctx, farmID)
	if err != nil {
		return FarmPlan{}, err
	}
	for _, sp := range all {
		if sp.ID == id {
			p, err := s.PlanFor(ctx, farmID, country, sp.Input)
			p.ID, p.CreatedAt, p.BuiltAt = sp.ID, sp.CreatedAt, sp.BuiltAt
			return p, err
		}
	}
	return FarmPlan{}, ErrNotFound
}

// RemoveFarmPlan hides a plan. Sheds made from it stay.
func (s *Store) RemoveFarmPlan(ctx context.Context, farmID, userID, id string) error {
	r, err := s.DB.ExecContext(ctx, `UPDATE farm_plans SET deleted_at=? WHERE id=? AND farm_id=? AND deleted_at IS NULL`, s.stamp(), id, farmID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return s.Audit(ctx, s.DB, farmID, userID, "plan.remove", "plan", id, "")
}

// BuildFarmPlan adds the plan's sheds and ponds to the farm, once, and turns its animals on.
func (s *Store) BuildFarmPlan(ctx context.Context, farmID, userID, country, id string) ([]Location, error) {
	p, err := s.GetFarmPlan(ctx, farmID, country, id)
	if err != nil {
		return nil, err
	}
	if p.BuiltAt != "" {
		return nil, Invalid("the sheds of this plan are already on the farm")
	}
	out := []Location{}
	number := map[string]int{}
	err = s.withTx(ctx, func(tx *sql.Tx) error {
		r, err := tx.ExecContext(ctx, `UPDATE farm_plans SET built_at=?, updated_at=? WHERE id=? AND farm_id=? AND built_at=''`, s.stamp(), s.stamp(), id, farmID)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return Invalid("the sheds of this plan are already on the farm")
		}
		for _, b := range p.Blocks {
			if b.Kind != "shed" && b.Kind != "pond" {
				continue
			}
			sp, err := s.SpeciesFor(ctx, tx, farmID, b.SpeciesID)
			if err != nil {
				return err
			}
			if err := enableSpecies(ctx, tx, farmID, sp); err != nil {
				return err
			}
			number[b.SpeciesID]++
			l := Location{Kind: b.Kind, Name: fmt.Sprintf("%s %s %d", b.Name, b.Kind, number[b.SpeciesID]), SpeciesID: b.SpeciesID, System: p.Animals[b.need].System,
				LengthM: b.LengthM, WidthM: b.WidthM, OpenM2: round1(b.LengthM * b.YardM)}
			if l, err = s.insertPlace(ctx, tx, farmID, userID, l); err != nil {
				return err
			}
			out = append(out, l)
		}
		return s.Audit(ctx, tx, farmID, userID, "plan.build", "plan", id, fmt.Sprintf("%d places", len(out)))
	})
	return out, err
}

// estimate rounds an amount to three figures: more would promise an exactness it doesn't have.
func estimate(v float64) int64 {
	if v < 1 {
		return 0
	}
	by := math.Pow(10, math.Max(0, math.Floor(math.Log10(v))-2))
	return int64(math.Round(v/by) * by)
}
