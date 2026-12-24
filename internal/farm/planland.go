package farm

import (
	"math"
	"strings"
)

// Point is a spot on the land in metres: X runs east and Y runs south from the piece's north-west.
type Point [2]float64

// LandSide is one straight side of a piece walked round its edge.
type LandSide struct {
	Dir string  `json:"dir"` // n, ne, e, se, s, sw, w, nw
	M   float64 `json:"m"`
}

// LandThing is something already standing on the land that nothing may be built on.
type LandThing struct {
	Kind        string  `json:"kind"` // house, well, trees, other
	FromWestM   float64 `json:"from_west_m"`
	FromNorthM  float64 `json:"from_north_m"`
	EastWestM   float64 `json:"east_west_m"`
	NorthSouthM float64 `json:"north_south_m"`
}

// LandPiece is one piece of land as the farmer measured it.
//
//	rect      east_west_m × north_south_m
//	l         the same, with a corner cut out of it: cut_ew_m × cut_ns_m at corner
//	triangle  sides: south, then east, then west
//	quad      sides: north, east, south, west, and diagonal_m from the north-west to the south-east corner (0 = guess)
//	walk      steps round the edge, closed with a straight last side
//	area      only the area_m2 is known
type LandPiece struct {
	Name        string      `json:"name"`
	Shape       string      `json:"shape"`
	EastWestM   float64     `json:"east_west_m,omitempty"`
	NorthSouthM float64     `json:"north_south_m,omitempty"`
	CutEWM      float64     `json:"cut_ew_m,omitempty"`
	CutNSM      float64     `json:"cut_ns_m,omitempty"`
	Corner      string      `json:"corner,omitempty"` // ne, nw, se, sw
	Sides       []float64   `json:"sides,omitempty"`
	DiagonalM   float64     `json:"diagonal_m,omitempty"`
	Steps       []LandSide  `json:"steps,omitempty"`
	AreaM2      float64     `json:"area_m2,omitempty"`
	Things      []LandThing `json:"things,omitempty"`
}

// PlanPiece is a piece of land worked out: its corners and size.
type PlanPiece struct {
	Name        string      `json:"name"`
	Shape       string      `json:"shape"`
	Points      []Point     `json:"points"`
	AreaM2      float64     `json:"area_m2"`
	EastWestM   float64     `json:"east_west_m"`
	NorthSouthM float64     `json:"north_south_m"`
	Assumed     bool        `json:"assumed"`         // some of the shape was guessed
	ClosingM    float64     `json:"closing_m"`       // walked round: the last side, worked out
	Things      []LandThing `json:"things"`          //
	Error       string      `json:"error,omitempty"` // in a preview: why it can't be drawn
}

var walkDirs = map[string]Point{"n": {0, -1}, "s": {0, 1}, "e": {1, 0}, "w": {-1, 0},
	"ne": {math.Sqrt2 / 2, -math.Sqrt2 / 2}, "nw": {-math.Sqrt2 / 2, -math.Sqrt2 / 2}, "se": {math.Sqrt2 / 2, math.Sqrt2 / 2}, "sw": {-math.Sqrt2 / 2, math.Sqrt2 / 2}}

func signedArea(p []Point) float64 {
	a := 0.0
	for i, q := range p {
		n := p[(i+1)%len(p)]
		a += q[0]*n[1] - n[0]*q[1]
	}
	return a / 2
}

func cross(a, b, c Point) float64 { return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0]) }

// crossesItself says whether two sides that aren't neighbours meet.
func crossesItself(p []Point) bool {
	n := len(p)
	for i := 0; i < n; i++ {
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			a, b, c, d := p[i], p[(i+1)%n], p[j], p[(j+1)%n]
			if cross(a, b, c)*cross(a, b, d) <= 1e-9 && cross(c, d, a)*cross(c, d, b) <= 1e-9 &&
				math.Max(a[0], b[0]) >= math.Min(c[0], d[0]) && math.Max(c[0], d[0]) >= math.Min(a[0], b[0]) &&
				math.Max(a[1], b[1]) >= math.Min(c[1], d[1]) && math.Max(c[1], d[1]) >= math.Min(a[1], b[1]) {
				return true
			}
		}
	}
	return false
}

// apex is the third corner of a triangle standing on the line from a to b, on its north side: da from a and db from b.
func apex(a, b Point, da, db float64) (Point, bool) {
	dx, dy := b[0]-a[0], b[1]-a[1]
	base := math.Hypot(dx, dy)
	if base < 1e-6 || da+db <= base*(1+1e-9) || math.Abs(da-db) >= base*(1-1e-9) {
		return Point{}, false
	}
	t := (da*da - db*db + base*base) / (2 * base)
	up := math.Sqrt(math.Max(0, da*da-t*t))
	return Point{a[0] + dx/base*t + dy/base*up, a[1] + dy/base*t - dx/base*up}, true
}

// Outline turns the measurements into corners.
func (l LandPiece) Outline() (PlanPiece, error) {
	out := PlanPiece{Name: clipRunes(strings.TrimSpace(l.Name), 40), Shape: l.Shape, Things: l.Things, Points: []Point{}}
	if out.Things == nil {
		out.Things = []LandThing{}
	}
	bad := func(v ...float64) bool {
		for _, x := range v {
			if math.IsNaN(x) || x <= 0 || x > 5000 {
				return true
			}
		}
		return false
	}
	var p []Point
	switch l.Shape {
	case "rect":
		if bad(l.EastWestM, l.NorthSouthM) {
			return out, Invalid("give the length of both sides")
		}
		p = []Point{{0, 0}, {l.EastWestM, 0}, {l.EastWestM, l.NorthSouthM}, {0, l.NorthSouthM}}
	case "l":
		w, h, cw, ch := l.EastWestM, l.NorthSouthM, l.CutEWM, l.CutNSM
		if bad(w, h, cw, ch) {
			return out, Invalid("give both full sides and both sides of the missing corner")
		}
		if cw >= w || ch >= h {
			return out, Invalid("the missing corner must be smaller than the whole land")
		}
		switch l.Corner {
		case "ne", "":
			p = []Point{{0, 0}, {w - cw, 0}, {w - cw, ch}, {w, ch}, {w, h}, {0, h}}
		case "nw":
			p = []Point{{cw, 0}, {w, 0}, {w, h}, {0, h}, {0, ch}, {cw, ch}}
		case "se":
			p = []Point{{0, 0}, {w, 0}, {w, h - ch}, {w - cw, h - ch}, {w - cw, h}, {0, h}}
		case "sw":
			p = []Point{{0, 0}, {w, 0}, {w, h}, {cw, h}, {cw, h - ch}, {0, h - ch}}
		default:
			return out, Invalid("choose which corner is missing")
		}
	case "triangle":
		if len(l.Sides) != 3 || bad(l.Sides...) {
			return out, Invalid("give all three sides")
		}
		top, ok := apex(Point{0, 0}, Point{l.Sides[0], 0}, l.Sides[2], l.Sides[1])
		if !ok {
			return out, Invalid("these three sides don't meet: the longest must be shorter than the other two together")
		}
		p = []Point{top, {l.Sides[0], 0}, {0, 0}}
	case "quad":
		if len(l.Sides) != 4 || bad(l.Sides...) || l.DiagonalM < 0 || l.DiagonalM > 7100 || math.IsNaN(l.DiagonalM) {
			return out, Invalid("give all four sides")
		}
		n, e, s, w, d := l.Sides[0], l.Sides[1], l.Sides[2], l.Sides[3], l.DiagonalM
		if d == 0 { // without it, the four sides at their roomiest: all corners on one circle
			out.Assumed = true
			d = math.Sqrt((n*s + e*w) * (n*w + e*s) / (n*e + s*w))
		}
		// South side level; the north-west corner stands d from the south-east and w from the south-west.
		sw, se := Point{0, 0}, Point{s, 0}
		nw, ok := apex(sw, se, w, d)
		if !ok {
			return out, Invalid("these sides don't meet. Measure the four sides and the diagonal again")
		}
		ne, ok := apex(nw, se, n, e)
		if !ok {
			return out, Invalid("these sides don't meet. Measure the four sides and the diagonal again")
		}
		p = []Point{nw, ne, se, sw}
	case "walk":
		if len(l.Steps) < 2 || len(l.Steps) > 20 {
			return out, Invalid("give at least two sides, one after the other round the land")
		}
		at := Point{}
		p = []Point{at}
		for _, s := range l.Steps {
			d, ok := walkDirs[s.Dir]
			if !ok || bad(s.M) {
				return out, Invalid("give each side a direction and a length")
			}
			at = Point{at[0] + d[0]*s.M, at[1] + d[1]*s.M}
			p = append(p, at)
		}
		gap := math.Hypot(at[0], at[1])
		if gap < 0.02*pathLength(l.Steps) { // back at the start, give or take a step
			p = p[:len(p)-1]
		} else {
			out.ClosingM = round1(gap)
		}
		p = tidyCorners(p)
	case "area":
		if math.IsNaN(l.AreaM2) || l.AreaM2 <= 0 || l.AreaM2 > 1e7 {
			return out, Invalid("give the area of the land")
		}
		w := math.Sqrt(l.AreaM2 * 1.5)
		h := l.AreaM2 / w
		out.Assumed = true
		p = []Point{{0, 0}, {w, 0}, {w, h}, {0, h}}
	default:
		return out, Invalid("unknown land shape %q", l.Shape)
	}
	if len(p) < 3 || crossesItself(p) {
		return out, Invalid("the sides cross each other. Check the lengths and directions")
	}
	area := signedArea(p)
	if area < 0 { // always clockwise as seen from above, north up
		for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
			p[i], p[j] = p[j], p[i]
		}
		area = -area
	}
	if area < 1 {
		return out, Invalid("this land has no room inside. Check the lengths")
	}
	x0, y0, x1, y1 := bounds(p)
	for i := range p {
		p[i] = Point{round2(p[i][0] - x0), round2(p[i][1] - y0)}
	}
	out.Points, out.AreaM2, out.EastWestM, out.NorthSouthM = p, round1(area), round2(x1-x0), round2(y1-y0)
	if len(l.Things) > 10 {
		return out, Invalid("at most 10 things on one piece of land")
	}
	for _, t := range l.Things {
		if bad(t.EastWestM, t.NorthSouthM) || math.IsNaN(t.FromWestM+t.FromNorthM) || t.FromWestM < 0 || t.FromNorthM < 0 || t.FromWestM > out.EastWestM || t.FromNorthM > out.NorthSouthM {
			return out, Invalid("something on the land is outside it. Check its size and place")
		}
	}
	return out, nil
}

func pathLength(steps []LandSide) (n float64) {
	for _, s := range steps {
		n += s.M
	}
	return n
}

// tidyCorners drops points in the middle of a straight side.
func tidyCorners(p []Point) []Point {
	out := []Point{}
	for i, q := range p {
		a, b := p[(i+len(p)-1)%len(p)], p[(i+1)%len(p)]
		if math.Abs(cross(a, q, b)) > 1e-6*(1+math.Hypot(b[0]-a[0], b[1]-a[1])) {
			out = append(out, q)
		}
	}
	return out
}

func bounds(p []Point) (x0, y0, x1, y1 float64) {
	x0, y0, x1, y1 = math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, q := range p {
		x0, y0, x1, y1 = math.Min(x0, q[0]), math.Min(y0, q[1]), math.Max(x1, q[0]), math.Max(y1, q[1])
	}
	return
}

// OutlineAll works out each piece, saying per piece what is wrong with it: for drawing the land while it is typed.
func OutlineAll(in []LandPiece) []PlanPiece {
	out := []PlanPiece{}
	for i, l := range in {
		if i == maxPieces {
			break
		}
		p, err := l.Outline()
		if err != nil {
			p.Error, _ = InvalidMessage(err)
		}
		out = append(out, p)
	}
	return out
}

const maxPieces = 8
