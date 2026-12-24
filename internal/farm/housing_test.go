package farm

import (
	"context"
	"math"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

func TestHousingGuide(t *testing.T) {
	seen := map[string]bool{}
	for _, w := range catalog.Housing().Ways {
		if _, ok := catalog.Get(w.Species); !ok || w.CoveredM2 <= 0 || w.MaxWidthM <= 0 || seen[w.Species+w.ID] {
			t.Errorf("bad guide entry %+v", w)
		}
		if w.Verified && len(w.Sources) == 0 {
			t.Errorf("%s %s is marked checked without a source", w.Species, w.ID)
		}
		seen[w.Species+w.ID] = true
	}
	for _, sp := range catalog.All() {
		if _, ok := catalog.GetHousing(sp.ID, ""); !ok {
			t.Errorf("no space guide for %s", sp.ID)
		}
	}
}

func TestShedRoomAndMoney(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	shed, err := s.AddPlace(ctx, f, u, "INR", NewPlace{Location: Location{Kind: "shed", Name: "Hen house", SpeciesID: "chicken", LengthM: 10, WidthM: 5}, CostMinor: 5000000})
	if err != nil {
		t.Fatal(err)
	}
	if shed.Fits != 268 || shed.State != "room" { // 50 m² at 0.186 m² a hen
		t.Errorf("room for %d, %q", shed.Fits, shed.State)
	}
	if _, err := s.AddMoney(ctx, f, u, "INR", MoneyEntry{Kind: "running", Category: "repairs", AmountMinor: 20000, LinkType: "location", LinkID: shed.ID}); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListLocations(ctx, f)
	if err := s.AddPlaceMoney(ctx, f, "INR", list); err != nil || *list[0].Invested != 5000000 || *list[0].Running != 20000 {
		t.Errorf("money %v %+v", err, list[0])
	}
	if m, _ := s.PlaceMoney(ctx, f, shed.ID); len(m) != 2 || m[0].LinkLabel != "Hen house (SHD-01)" {
		t.Errorf("entries %+v", m)
	}

	b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", Stage: "laying", LiveCount: 300, LocationID: &shed.ID}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetLocation(ctx, f, shed.ID)
	if got.State != "over" || got.Count != 300 || len(got.Living) != 1 || got.Living[0].ID != b.ID {
		t.Errorf("crowded shed: %+v", got)
	}
	warned := false
	rem, _ := s.Reminders(ctx, f)
	for _, r := range rem {
		warned = warned || r.Kind == "crowded" && r.Title == "Hen house (SHD-01) has 300 animals and room for 268"
	}
	if !warned {
		t.Error("no warning about the crowded shed")
	}
	// The farmer's own limit counts before the guide's.
	own := 400
	got.Capacity = &own
	if got, err = s.UpdateLocation(ctx, f, u, shed.ID, got); err != nil || got.State != "room" || got.Limit != 400 {
		t.Errorf("own limit: %v %+v", err, got)
	}
	got.ClosedOn = "2026-06-01"
	if _, err := s.UpdateLocation(ctx, f, u, shed.ID, got); err == nil {
		t.Error("a shed with animals in it was closed")
	}
	empty, _ := s.CreateLocation(ctx, f, u, Location{Kind: "pen"})
	empty.ClosedOn = "2026-06-01"
	if _, err := s.UpdateLocation(ctx, f, u, empty.ID, empty); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListLocations(ctx, f); len(list) != 1 {
		t.Errorf("the closed pen is still listed: %+v", list)
	}
	for _, bad := range []Location{{Kind: "shed", LengthM: 5}, {Kind: "shed", LengthM: -1, WidthM: 2}, {Kind: "shed", SpeciesID: "dragon"}, {Kind: "shed", SpeciesID: "cow", System: "cages"}, {Kind: "shed", OpenM2: -4}} {
		if _, err := s.CreateLocation(ctx, f, u, bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if n, err := s.AddWrittenNote(ctx, f, u, WrittenNote{SubjectType: "location", SubjectID: shed.ID, Text: "Roof leaks"}); err != nil || n.Text != "Roof leaks" {
		t.Errorf("note on a shed: %v", err)
	}
}

// checkLayout fails when buildings overlap or leave the land.
func checkLayout(t *testing.T, what string, p FarmPlan) {
	t.Helper()
	for i, b := range p.Blocks {
		if b.LengthM <= 0 || b.WidthM <= 0 || b.Number != i+1 {
			t.Fatalf("%s: bad block %+v", what, b)
		}
		land := p.Pieces[b.Piece].Points
		for _, c := range []Point{{b.X, b.Y}, {b.X + b.LengthM, b.Y}, {b.X, b.Y + b.depth()}, {b.X + b.LengthM, b.Y + b.depth()}} {
			if g := newGround(p.Pieces[b.Piece]); !g.has(c[0], c[1]) {
				t.Fatalf("%s: %+v sticks out of %v", what, b, land)
			}
		}
		for _, o := range p.Blocks[:i] {
			gap := 5.9 // a path in a home yard, a lorry's width on a farm
			if a := p.Pieces[b.Piece].AreaM2; a < 1000 {
				gap = 0.9 + math.Max(0, (a-200)/800)
			}
			if o.Piece == b.Piece && b.X < o.X+o.LengthM+gap && o.X < b.X+b.LengthM+gap && b.Y < o.Y+o.depth()+gap && o.Y < b.Y+b.depth()+gap {
				t.Fatalf("%s: %+v too close to %+v", what, b, o)
			}
		}
		for _, x := range p.Pieces[b.Piece].Things {
			if b.X < x.FromWestM+x.EastWestM && x.FromWestM < b.X+b.LengthM && b.Y < x.FromNorthM+x.NorthSouthM && x.FromNorthM < b.Y+b.depth() {
				t.Fatalf("%s: %+v stands on %+v", what, b, x)
			}
		}
	}
	n := map[int]int{}
	for _, b := range p.Blocks {
		if b.Kind == "shed" || b.Kind == "pond" {
			n[b.need] += b.Count
			if a := p.Animals[b.need]; b.Tiers > 0 {
				w, _ := catalog.GetHousing(a.SpeciesID, a.System)
				if room := cageRoom(stack(w, b.Tiers), b.LengthM, b.WidthM); room < b.Count || b.Rows != cageRows(w, b.WidthM) {
					t.Errorf("%s: cages for %d: %+v", what, room, b)
				}
			} else if b.Kind == "shed" && (float64(b.Count)*a.EachM2 > b.LengthM*b.WidthM+0.01 || float64(b.Count)*a.EachOpenM2 > b.LengthM*b.YardM+0.01) {
				t.Errorf("%s: %d %s are crowded in %+v", what, b.Count, a.SpeciesID, b)
			}
		}
	}
	for i, a := range p.Animals {
		if n[i] != a.Count {
			t.Fatalf("%s: %d %s in the sheds, %d in the plan", what, n[i], a.SpeciesID, a.Count)
		}
	}
}

func TestFarmPlan(t *testing.T) {
	t.Parallel()
	cents := 50 * AreaUnits["cent"]
	plan := func(in PlanInput) FarmPlan {
		t.Helper()
		p, err := WorkOutPlan(in, "IN", nil)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	// 50 cents for 5 cows, 20 goats and as many country chickens as fit.
	in := PlanInput{AreaM2: cents, BuildRate: 100, FeedRate: 3000, Animals: []PlanAnimal{{SpeciesID: "cow", Count: 5}, {SpeciesID: "goat", Count: 20}, {SpeciesID: "chicken", Purpose: "dual"}}}
	for _, road := range []string{"south", "north", "east", "west"} {
		in.Road = road
		p := plan(in)
		checkLayout(t, road, p)
		if !p.Fits || p.Animals[0].Count != 5 || p.Animals[1].Count != 20 || p.Animals[2].Count < 100 {
			t.Errorf("%s: %+v", road, p.Animals)
		}
		if p.Animals[2].System != "roaming" || p.Animals[2].RoamM2 < 0.46 || p.Animals[0].FeedKgDay != 15 || p.Animals[0].GreenKgDay != 125 {
			t.Errorf("needs: %+v", p.Animals)
		}
		if p.Totals.BuildMinor == 0 || p.Totals.FeedCostMonth == 0 || p.Totals.Workers == 0 || len(p.Direction) == 0 || len(p.Keep) == 0 || len(p.Steps) == 0 {
			t.Errorf("totals: %+v", p.Totals)
		}
		store := p.Blocks[0]
		mid := store.Y + store.depth()/2
		if road == "south" && mid < p.Pieces[0].NorthSouthM/2 || road == "north" && mid > p.Pieces[0].NorthSouthM/2 {
			t.Errorf("%s: the feed store is away from the road: %+v", road, store)
		}
	}
	// Too many asked for: it says so and shows what does fit.
	p := plan(PlanInput{AreaM2: 400, Animals: []PlanAnimal{{SpeciesID: "buffalo", Count: 200}}})
	checkLayout(t, "too many", p)
	if p.Fits || p.Animals[0].Count < 8 || p.Animals[0].Count >= 40 || p.Animals[0].Asked != 200 {
		t.Errorf("too many: %v %+v", p.Fits, p.Animals)
	}
	// Every kind of animal, on narrow, long, tiny and huge land.
	for _, sp := range catalog.All() {
		for _, side := range [][2]float64{{8, 60}, {90, 12}, {10, 10}, {400, 300}} {
			for _, n := range []int{0, 1, 37} {
				p := plan(PlanInput{EastWestM: side[0], NorthSouthM: side[1], Animals: []PlanAnimal{{SpeciesID: sp.ID, Count: n}}})
				checkLayout(t, sp.ID, p)
			}
		}
	}
	// Broilers are sold at six weeks, so the plan counts a whole flock's feed.
	p = plan(PlanInput{AreaM2: 2000, Animals: []PlanAnimal{{SpeciesID: "chicken", Purpose: "broiler", Count: 1000}}})
	if a := p.Animals[0]; a.CycleDays != 42 || a.CycleFeedKg != 4180 || a.System != "broiler" {
		t.Errorf("broilers: %+v", a)
	}
	for _, bad := range []PlanInput{{AreaM2: 10, Animals: in.Animals}, {AreaM2: 500}, {AreaM2: 500, Road: "up", Animals: in.Animals}, {AreaM2: 500, Animals: []PlanAnimal{{SpeciesID: "dragon"}}}, {AreaM2: 500, Animals: []PlanAnimal{{SpeciesID: "cow", Count: -1}}}} {
		if _, err := WorkOutPlan(bad, "IN", nil); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

// A yard of 50 by 30 ft behind a house: what a family keeps there must fit, not be told off for want of a farm's spaces.
func TestPlanHomeYard(t *testing.T) {
	t.Parallel()
	const ft = 0.3048
	plan := func(ew, ns float64, road string, a ...PlanAnimal) FarmPlan {
		t.Helper()
		p, err := WorkOutPlan(PlanInput{Road: road, Pieces: []LandPiece{{Shape: "rect", EastWestM: ew * ft, NorthSouthM: ns * ft}}, Animals: a}, "IN", nil)
		if err != nil {
			t.Fatal(err)
		}
		checkLayout(t, "yard", p)
		return p
	}
	buffalo, dogs, rabbits := PlanAnimal{SpeciesID: "buffalo", Count: 2}, PlanAnimal{SpeciesID: "dog", Count: 2}, PlanAnimal{SpeciesID: "rabbit", Count: 10}
	loose := PlanAnimal{SpeciesID: "chicken", Count: 120, System: "roaming"}
	for _, road := range []string{"south", "north", "east", "west"} {
		for _, side := range [][2]float64{{50, 30}, {30, 50}} {
			p := plan(side[0], side[1], road, buffalo, loose, dogs, rabbits)
			if !p.Fits || p.Animals[1].RoamM2 < 0.46 || p.Animals[3].CoveredM2 > 5 {
				t.Errorf("%v %s: %v %+v", side, road, p.Fits, p.Animals)
			}
			if p := plan(side[0], side[1], road, rabbits, dogs, PlanAnimal{SpeciesID: "chicken", Count: 120}, buffalo); !p.Fits {
				t.Errorf("%v %s, laying hens: %+v", side, road, p.Animals)
			}
		}
	}
	// A fenced run for each bird is too much here; the plan says what does work, and it does.
	p := plan(50, 30, "south", buffalo, PlanAnimal{SpeciesID: "chicken", Count: 120, System: "free_range"}, dogs, rabbits)
	if p.Fits || len(p.Instead) != 1 || p.Instead[0].System != "roaming" || p.Instead[0].SpeciesID != "chicken" {
		t.Errorf("another way: %v %+v", p.Fits, p.Instead)
	}
	if p := plan(50, 30, "south", buffalo, PlanAnimal{SpeciesID: "chicken", Count: 1000, System: "roaming"}, dogs, rabbits); p.Fits || len(p.Instead) != 0 {
		t.Errorf("a thousand birds: %+v", p.Animals)
	}
	// Cages one above another take less ground, with room to walk between the rows, and are drawn as cages.
	last := 1e9
	for tiers := 1; tiers <= 3; tiers++ {
		p := plan(50, 30, "south", PlanAnimal{SpeciesID: "rabbit", Count: 100, Tiers: tiers})
		a, cages := p.Animals[0], 0
		for _, f := range p.Model {
			if f.Part == "cage" {
				cages++
			}
		}
		if !p.Fits || a.CoveredM2 >= last || cages == 0 || a.Tiers != tiers {
			t.Errorf("%d tiers: %v, %.1f m² after %.1f, %d cage sides", tiers, p.Fits, a.CoveredM2, last, cages)
		}
		last = a.CoveredM2
	}
	if _, err := WorkOutPlan(PlanInput{AreaM2: 200, Animals: []PlanAnimal{{SpeciesID: "rabbit", Tiers: 4}}}, "IN", nil); err == nil {
		t.Error("accepted cages out of reach")
	}
	if p := plan(50, 30, "south", PlanAnimal{SpeciesID: "rabbit", Count: 250, Tiers: 1}); p.Fits || len(p.Instead) != 1 || p.Instead[0].Tiers != 3 {
		t.Errorf("stacking would help: %+v", p.Instead)
	}
	// Too many hens don't break the five cows up over sheds of one.
	p, err := WorkOutPlan(PlanInput{Road: "west", Pieces: []LandPiece{{Shape: "l", EastWestM: 160 * ft, NorthSouthM: 140 * ft, CutEWM: 80 * ft, CutNSM: 60 * ft, Corner: "ne"}, {Shape: "triangle", Sides: []float64{90 * ft, 100 * ft, 110 * ft}}},
		Animals: []PlanAnimal{{SpeciesID: "cow", Count: 5}, {SpeciesID: "goat", Count: 20}, {SpeciesID: "chicken", Count: 1200, System: "free_range"}, {SpeciesID: "rabbit", Count: 60}}}, "IN", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range p.Animals[:2] {
		if a.Count != a.Asked || a.Sheds != 1 {
			t.Errorf("%s: %d in %d sheds", a.SpeciesID, a.Count, a.Sheds)
		}
	}
	// More land never holds clearly fewer.
	for _, sp := range []string{"chicken", "goat", "dog", "buffalo"} {
		most := 0
		for area := 60.0; area < 1000; area += 47 {
			p, err := WorkOutPlan(PlanInput{AreaM2: area, Animals: []PlanAnimal{{SpeciesID: sp}}}, "IN", nil)
			if err != nil {
				t.Fatal(err)
			}
			n := p.Animals[0].Count
			if float64(n) < 0.85*float64(most)-1 {
				t.Errorf("%s: %d on %.0f m², %d on less", sp, n, area, most)
			}
			most = max(most, n)
		}
	}
}

func TestKeepAndBuildPlan(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	id, err := s.SaveFarmPlan(ctx, f, u, "", PlanInput{Name: "My farm", AreaM2: 2000, Animals: []PlanAnimal{{SpeciesID: "duck", Count: 100}, {SpeciesID: "rohu", Count: 200}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveFarmPlan(ctx, f, u, id, PlanInput{Name: "My farm 2", AreaM2: 2000, Animals: []PlanAnimal{{SpeciesID: "duck", Count: 50}, {SpeciesID: "rohu", Count: 200}}}); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.FarmPlans(ctx, f); len(l) != 1 || l[0].Name != "My farm 2" {
		t.Errorf("plans %+v", l)
	}
	places, err := s.BuildFarmPlan(ctx, f, u, "IN", id)
	if err != nil || len(places) != 2 || places[0].Name != "Duck shed 1" || places[0].Fits < 50 || places[1].Kind != "pond" || places[1].Fits < 200 {
		t.Errorf("built %v %+v", err, places)
	}
	if _, err := s.BuildFarmPlan(ctx, f, u, "IN", id); err == nil {
		t.Error("built twice")
	}
	if sp, _ := s.SpeciesFor(ctx, s.DB, f, "duck"); !sp.Enabled {
		t.Error("ducks are not switched on")
	}
	if err := s.RemoveFarmPlan(ctx, f, u, id); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.FarmPlans(ctx, f); len(l) != 0 {
		t.Error("the removed plan is still listed")
	}
}
