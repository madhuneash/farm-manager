package farm

import (
	"math"
	"testing"
)

func outline(t *testing.T, l LandPiece) PlanPiece {
	t.Helper()
	p, err := l.Outline()
	if err != nil {
		t.Fatalf("%+v: %v", l, err)
	}
	return p
}

func TestLandShapes(t *testing.T) {
	near := func(what string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.15 {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	near("rectangle", outline(t, LandPiece{Shape: "rect", EastWestM: 40, NorthSouthM: 25}).AreaM2, 1000)
	for _, c := range []string{"ne", "nw", "se", "sw"} {
		p := outline(t, LandPiece{Shape: "l", EastWestM: 40, NorthSouthM: 30, CutEWM: 20, CutNSM: 10, Corner: c})
		near("L "+c, p.AreaM2, 1000)
		g := newGround(p)
		for k, at := range map[string]Point{"ne": {39, 1}, "nw": {1, 1}, "se": {39, 29}, "sw": {1, 29}} {
			if g.has(at[0], at[1]) == (k == c) {
				t.Errorf("L %s: corner %s", c, k)
			}
		}
	}
	tri := outline(t, LandPiece{Shape: "triangle", Sides: []float64{30, 40, 50}}) // south 30, east 40: a right angle at the south-east
	near("triangle", tri.AreaM2, 600)
	near("triangle height", tri.NorthSouthM, 40)
	sq := outline(t, LandPiece{Shape: "quad", Sides: []float64{30, 40, 30, 40}, DiagonalM: 50})
	near("four sides", sq.AreaM2, 1200)
	if sq.Assumed {
		t.Error("nothing was guessed")
	}
	near("four sides, no diagonal", outline(t, LandPiece{Shape: "quad", Sides: []float64{30, 40, 30, 40}}).AreaM2, 1200)
	// An uneven one: corners (0,0) (30,-5) (35,28) (0,25) measured with a tape.
	d := func(a, b Point) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }
	nw, ne, se, sw := Point{0, 0}, Point{30, -5}, Point{35, 28}, Point{0, 25}
	near("uneven", outline(t, LandPiece{Shape: "quad", Sides: []float64{d(nw, ne), d(ne, se), d(se, sw), d(sw, nw)}, DiagonalM: d(nw, se)}).AreaM2, math.Abs(signedArea([]Point{nw, ne, se, sw})))
	// A U walked round its edge either way, with the last side left out.
	u := []LandSide{{"e", 30}, {"s", 20}, {"w", 10}, {"n", 10}, {"w", 10}, {"s", 10}, {"w", 10}}
	p := outline(t, LandPiece{Shape: "walk", Steps: u})
	near("U", p.AreaM2, 500)
	near("U closing", p.ClosingM, 20)
	if len(p.Points) != 8 {
		t.Errorf("U has %d corners", len(p.Points))
	}
	near("slanting", outline(t, LandPiece{Shape: "walk", Steps: []LandSide{{"e", 20}, {"s", 20}, {"w", 20}, {"nw", 14.142}, {"ne", 14.142}}}).AreaM2, 500)
	for _, bad := range []LandPiece{{Shape: "blob"}, {Shape: "rect", EastWestM: 5}, {Shape: "rect", EastWestM: math.NaN(), NorthSouthM: 5}, {Shape: "l", EastWestM: 10, NorthSouthM: 10, CutEWM: 10, CutNSM: 2},
		{Shape: "triangle", Sides: []float64{10, 10, 30}}, {Shape: "quad", Sides: []float64{10, 10, 10, 90}}, {Shape: "quad", Sides: []float64{10, 10, 10, 10}, DiagonalM: 60},
		{Shape: "walk", Steps: []LandSide{{"e", 10}}}, {Shape: "walk", Steps: []LandSide{{"e", 10}, {"w", 5}}}, {Shape: "walk", Steps: []LandSide{{"e", 20}, {"s", 10}, {"w", 10}, {"n", 20}, {"w", 5}, {"s", 3}}},
		{Shape: "rect", EastWestM: 20, NorthSouthM: 20, Things: []LandThing{{Kind: "well", FromWestM: 50, EastWestM: 2, NorthSouthM: 2}}}} {
		if _, err := bad.Outline(); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestPlanOnAnyShape(t *testing.T) {
	t.Parallel()
	animals := []PlanAnimal{{SpeciesID: "cow", Count: 4}, {SpeciesID: "goat", Count: 15}, {SpeciesID: "chicken"}}
	big := []LandPiece{
		{Shape: "l", EastWestM: 60, NorthSouthM: 50, CutEWM: 30, CutNSM: 25, Corner: "ne"},
		{Shape: "l", EastWestM: 60, NorthSouthM: 50, CutEWM: 30, CutNSM: 25, Corner: "sw"},
		{Shape: "triangle", Sides: []float64{90, 80, 85}},
		{Shape: "quad", Sides: []float64{60, 45, 70, 50}},
		{Shape: "walk", Steps: []LandSide{{"e", 60}, {"s", 60}, {"w", 20}, {"n", 30}, {"w", 20}, {"s", 30}, {"w", 20}}},
	}
	for _, l := range big {
		for _, road := range []string{"north", "south", "east", "west"} {
			p, err := WorkOutPlan(PlanInput{Pieces: []LandPiece{l}, Road: road, Animals: animals}, "IN", nil)
			if err != nil {
				t.Fatal(err)
			}
			checkLayout(t, l.Shape+" "+road, p)
			if !p.Fits || p.Animals[0].Count != 4 || p.Animals[1].Count != 15 || p.Animals[2].Count < 300 {
				t.Errorf("%s %s: %v %d %d %d", l.Shape, road, p.Fits, p.Animals[0].Count, p.Animals[1].Count, p.Animals[2].Count)
			}
			if len(p.Model) == 0 {
				t.Error("no model")
			}
		}
	}
	// Two pieces hold more than either, and nothing is built on the house or the well.
	one := LandPiece{Shape: "rect", EastWestM: 40, NorthSouthM: 25, Things: []LandThing{{Kind: "house", FromWestM: 15, FromNorthM: 8, EastWestM: 10, NorthSouthM: 8}, {Kind: "well", FromWestM: 36, FromNorthM: 2, EastWestM: 2, NorthSouthM: 2}}}
	goats := func(l ...LandPiece) int {
		p, err := WorkOutPlan(PlanInput{Pieces: l, Animals: []PlanAnimal{{SpeciesID: "goat"}}}, "IN", nil)
		if err != nil {
			t.Fatal(err)
		}
		checkLayout(t, "pieces", p)
		return p.Animals[0].Count
	}
	free := one
	free.Things = nil
	if a, b, c := goats(one), goats(free), goats(one, free); a >= b || c <= b {
		t.Errorf("with a house %d, without %d, both %d", a, b, c)
	}
}

// The same land must give the same farm however the question is put.
func TestPlanDoesNotContradictItself(t *testing.T) {
	t.Parallel()
	run := func(area float64, a ...PlanAnimal) FarmPlan {
		p, err := WorkOutPlan(PlanInput{AreaM2: area, Animals: a}, "IN", nil)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, sp := range []string{"chicken", "goat", "cow", "duck", "pig"} {
		for _, cents := range []float64{5, 10, 20, 50, 100} {
			area := cents * AreaUnits["cent"]
			most := run(area, PlanAnimal{SpeciesID: sp}).Animals[0].Count
			for f := 0.15; f < 3; f += 0.19 {
				n := int(float64(most) * f)
				if n < 1 {
					continue
				}
				p := run(area, PlanAnimal{SpeciesID: sp, Count: n})
				got := p.Animals[0].Count
				if (got != n && (n <= most || got != most)) || p.Fits != (got == n) {
					t.Errorf("%v cents: as many as fit is %d %s, but asking for %d gives %d", cents, most, sp, n, got)
				}
				if !p.Fits && p.NeedsM2 <= area && p.NeedsM2 != 0 {
					t.Errorf("%v cents, %d %s: needs %v", cents, n, sp, p.NeedsM2)
				}
			}
		}
	}
	area := 50 * AreaUnits["cent"]
	cow, goat := PlanAnimal{SpeciesID: "cow", Count: 5}, PlanAnimal{SpeciesID: "goat", Count: 20}
	open := run(area, cow, goat, PlanAnimal{SpeciesID: "chicken"})
	over := run(area, cow, goat, PlanAnimal{SpeciesID: "chicken", Count: 3000})
	turned := run(area, PlanAnimal{SpeciesID: "chicken"}, goat, cow)
	hens := open.Animals[2].Count
	if hens < 1900 || turned.Animals[0].Count != hens || turned.Animals[2].Count != 5 {
		t.Errorf("order changes the answer: %d and %d hens", hens, turned.Animals[0].Count)
	}
	if over.Fits || over.Animals[0].Count != 5 || over.Animals[1].Count != 20 || over.Animals[2].Count != hens || over.NeedsM2 <= area {
		t.Errorf("too many hens pushed out the others: %+v", over.Animals)
	}
}

func TestMatchPhoto(t *testing.T) {
	// A made-up camera looks at the land; its marks must bring back the same camera.
	land := outline(t, LandPiece{Shape: "l", EastWestM: 50, NorthSouthM: 40, CutEWM: 20, CutNSM: 15, Corner: "ne"}).Points
	const w, h, f = 4000.0, 3000.0, 3100.0
	for _, cam := range [][5]float64{{25, 58, 1.6, 0, 8}, {-12, 60, 3, 35, 12}, {70, 20, 6, -100, 15}, {25, 20, 60, 0, 88}} { // east, south, up, turn from north, tilt down
		turn, tilt := cam[3]*math.Pi/180, cam[4]*math.Pi/180
		ahead := [3]float64{math.Sin(turn) * math.Cos(tilt), -math.Cos(turn) * math.Cos(tilt), -math.Sin(tilt)}
		right := [3]float64{math.Cos(turn), math.Sin(turn), 0}
		down := [3]float64{-math.Sin(turn) * math.Sin(tilt), math.Cos(turn) * math.Sin(tilt), -math.Cos(tilt)}
		see := func(x, y, z float64) (Point, float64) {
			d := [3]float64{x - cam[0], y - cam[1], z - cam[2]}
			dot := func(a [3]float64) float64 { return a[0]*d[0] + a[1]*d[1] + a[2]*d[2] }
			return Point{w/2 + f*dot(right)/dot(ahead), h/2 + f*dot(down)/dot(ahead)}, dot(ahead)
		}
		in := PhotoAsk{Width: w, Height: h}
		for _, p := range land {
			m, depth := see(p[0], p[1], 0)
			if depth <= 0 {
				t.Fatalf("camera %v doesn't see %v", cam, p)
			}
			in.Land, in.Marks = append(in.Land, p), append(in.Marks, m)
		}
		v, err := MatchPhoto(in)
		if err != nil {
			t.Fatalf("camera %v: %v", cam, err)
		}
		if math.Abs(v.EyeM-cam[2]) > 0.2 && cam[4] < 80 {
			t.Errorf("camera %v: eye at %v m", cam, v.EyeM)
		}
		for _, q := range [][3]float64{{10, 25, 0}, {10, 25, 4}, {40, 30, 3}} {
			want, _ := see(q[0], q[1], q[2])
			got := v.at(q[0], q[1], q[2])
			if off := math.Hypot(got[0]-want[0], got[1]-want[1]); off > 12 && (cam[4] < 80 || q[2] == 0) {
				t.Errorf("camera %v: %v is drawn %0.f px off", cam, q, off)
			}
		}
		// Marks in the wrong order are refused, not drawn wrong.
		in.Marks[0], in.Marks[2] = in.Marks[2], in.Marks[0]
		if _, err := MatchPhoto(in); err == nil {
			t.Errorf("camera %v: accepted swapped marks", cam)
		}
	}
	if _, err := MatchPhoto(PhotoAsk{Width: w, Height: h, Land: land[:3], Marks: land[:3]}); err == nil {
		t.Error("accepted three marks")
	}
}
