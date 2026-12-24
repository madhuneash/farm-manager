package farm

import (
	"context"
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
			if o.Piece == b.Piece && b.X < o.X+o.LengthM+1.9 && o.X < b.X+b.LengthM+1.9 && b.Y < o.Y+o.depth()+1.9 && o.Y < b.Y+b.depth()+1.9 {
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
			if a := p.Animals[b.need]; b.Kind == "shed" && (float64(b.Count)*a.EachM2 > b.LengthM*b.WidthM+0.01 || float64(b.Count)*a.EachOpenM2 > b.LengthM*b.YardM+0.01) {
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
		if p.Animals[2].System != "free_range" || p.Animals[0].FeedKgDay != 15 || p.Animals[0].GreenKgDay != 125 {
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
