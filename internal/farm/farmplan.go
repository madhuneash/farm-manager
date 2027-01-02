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
	Pieces      []LandPiece  `json:"pieces"`        // the land for the animals and their sheds, piece by piece
	AreaM2      float64      `json:"area_m2"`       // the whole of it; enough by itself when the sides aren't known
	EastWestM   float64      `json:"east_west_m"`   // the sides of a single rectangle, from older plans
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
	Tiers     int    `json:"tiers,omitempty"` // cages one above another; 0 means the usual number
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
	RoamM2      float64 `json:"roam_m2"` // ground each has to run on by day, between the sheds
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

// PlanBlock is one thing on the blueprint. X runs east from the west side of its piece and Y south from the north side, in metres.
type PlanBlock struct {
	Kind      string  `json:"kind"` // shed, pond, store, sick, manure
	Number    int     `json:"number"`
	Piece     int     `json:"piece"` // which piece of land it stands on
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
	Rows      int     `json:"rows,omitempty"`  // of cages, side by side
	Tiers     int     `json:"tiers,omitempty"` // of cages, one above another
	need      int
	apart     bool // keep other animals well away: poultry and pigs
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
	ID        string      `json:"id"`
	Input     PlanInput   `json:"input"`
	Pieces    []PlanPiece `json:"pieces"`
	Assumed   bool        `json:"assumed"`           // some of the land's shape was guessed
	Fits      bool        `json:"fits"`              // everything asked for fits
	NeedsM2   float64     `json:"needs_m2"`          // when it doesn't: about how much land would do
	Instead   []Instead   `json:"instead,omitempty"` // kept this way, everything would fit here
	Animals   []PlanNeed  `json:"animals"`
	Blocks    []PlanBlock `json:"blocks"`
	Model     []PlanFace  `json:"model"` // the same in three dimensions
	Totals    PlanTotals  `json:"totals"`
	Direction []PlanLine  `json:"direction"`
	Keep      []PlanLine  `json:"keep"`  // distances to keep
	Steps     []PlanLine  `json:"steps"` // what to do, in order
	Note      string      `json:"note"`
	Sources   []string    `json:"sources"`
	CreatedAt string      `json:"created_at"`
	BuiltAt   string      `json:"built_at"`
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

// WorkOutPlan turns what the farmer said into a blueprint with numbers.
func WorkOutPlan(in PlanInput, country string, lat *float64) (FarmPlan, error) {
	p := FarmPlan{Sources: []string{}, Blocks: []PlanBlock{}, Note: catalog.Housing().Note}
	in.Name = clipRunes(strings.TrimSpace(in.Name), 60)
	switch {
	case len(in.Pieces) > maxPieces:
		return p, Invalid("at most %d pieces of land", maxPieces)
	case len(in.Pieces) > 0:
	case in.EastWestM != 0 && in.NorthSouthM != 0:
		in.Pieces = []LandPiece{{Shape: "rect", EastWestM: in.EastWestM, NorthSouthM: in.NorthSouthM}}
	default:
		in.Pieces = []LandPiece{{Shape: "area", AreaM2: in.AreaM2}}
	}
	in.AreaM2, in.EastWestM, in.NorthSouthM = 0, 0, 0
	grounds := []ground{}
	for i, l := range in.Pieces {
		piece, err := l.Outline()
		if err != nil {
			if len(in.Pieces) > 1 {
				why, _ := InvalidMessage(err)
				return p, Invalid("piece %d: %s", i+1, why)
			}
			return p, err
		}
		in.AreaM2 += piece.AreaM2
		p.Assumed = p.Assumed || piece.Assumed
		p.Pieces = append(p.Pieces, piece)
		grounds = append(grounds, newGround(piece))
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
	if in.AreaM2 < 50 {
		return p, Invalid("give at least 50 m² (about 1.25 cents) of land for the animals")
	}
	if len(in.Animals) == 0 || len(in.Animals) > 12 {
		return p, Invalid("choose 1 to 12 kinds of animal")
	}
	in.Animals = append([]PlanAnimal{}, in.Animals...)
	ways := make([]catalog.HousingWay, len(in.Animals))
	kinds := []kind{}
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
		if a.Tiers < 0 || a.Tiers > way.MaxTiers && way.MaxTiers > 0 {
			return p, Invalid("cages for %s can stand 1 to %d high", sp.Name, way.MaxTiers)
		}
		k := kind{at: i, sp: sp, whole: way, way: stack(way, a.Tiers), asked: a.Count}
		in.Animals[i].Tiers = k.way.Tiers
		ways[i] = k.way
		kinds = append(kinds, k)
	}
	// Always the same order, whichever way the animals were chosen.
	sort.SliceStable(kinds, func(i, j int) bool {
		if kinds[i].each() != kinds[j].each() {
			return kinds[i].each() > kinds[j].each()
		}
		return kinds[i].sp.ID+kinds[i].way.ID < kinds[j].sp.ID+kinds[j].way.ID
	})
	got, blocks, fits := settle(grounds, in.Road, kinds)
	counts := make([]int, len(in.Animals))
	for i, k := range kinds {
		counts[k.at] = got[i]
	}
	if p.Fits = fits; !fits {
		p.NeedsM2 = landNeeded(p.Pieces, in.Road, kinds)
		p.Instead = insteadOf(grounds, in.Road, kinds)
	}
	// Numbered by what they are: the store, the animals as they were chosen, the dung heap and the sick pen.
	rank := func(b PlanBlock) int {
		return map[string]int{"store": -1, "shed": b.need, "pond": b.need, "manure": 100, "sick": 101}[b.Kind]
	}
	sort.SliceStable(blocks, func(i, j int) bool { return rank(blocks[i]) < rank(blocks[j]) })
	for i := range blocks {
		blocks[i].Number = i + 1
		blocks[i].X, blocks[i].Y = round2(blocks[i].X), round2(blocks[i].Y)
	}
	p.Input, p.Blocks = in, blocks
	p.Model = p.model()
	open, roamers := (&site{grounds: grounds, blocks: blocks}).openGround(), 0
	for i, w := range ways {
		if w.RoamM2 > 0 {
			roamers += counts[i]
		}
	}
	p.addUp(ways, counts)
	for i := range p.Animals {
		if ways[i].RoamM2 > 0 && roamers > 0 {
			p.Animals[i].RoamM2 = round2(open / float64(roamers))
		}
	}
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
	small := p.Input.AreaM2 < 1000
	if poultry > 0 && country == "IN" && (!small || poultry >= 500) {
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
	if len(p.Animals) > 1 && poultry > 0 && small {
		line(&p.Keep, "🐔", "Birds as far from the others as you can", "There is no room here for the 10 m that is best. Clean the bird house often, shut the birds in at night, and keep ducks and chickens in separate houses.")
	} else if len(p.Animals) > 1 && poultry > 0 {
		line(&p.Keep, "🐔", "Birds away from other animals", "Leave 10 m or more between them, with separate boots and tools. Never keep ducks and chickens in one shed.")
	}

	if country == "GB" {
		line(&p.Steps, "📜", "Ask about planning permission", "Ask your council before you build. Farm buildings on small holdings often need planning permission. Look for open grants before you spend.")
		if len(p.Animals) > 0 {
			line(&p.Steps, "🔖", "Get your holding number first", "You need a county parish holding (CPH) number before cattle, sheep, goats or pigs arrive, then a herd or flock mark from APHA. Hens, ducks and other poultry must be registered too, even one hen.")
			p.Sources = append(p.Sources, "https://www.gov.uk/guidance/apply-for-a-county-parish-holding-cph-number")
		}
	} else {
		line(&p.Steps, "📜", "Ask for permission", "Ask your village or town office and the animal husbandry office what your farm needs, and which subsidies are open, before you spend.")
	}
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
			if b.Tiers > 0 { // stacked cages hold more than the floor tells
				n := b.Count
				l.Capacity = &n
			}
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
