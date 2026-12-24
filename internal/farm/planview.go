package farm

import (
	"math"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// The plan in three dimensions: simple outlines a screen can draw by itself, and the camera that puts them on a photo.

// PlanFace is one flat side of the model. Points are metres: east, south, up.
type PlanFace struct {
	Piece  int          `json:"piece"`
	Block  int          `json:"block"` // the block's number; 0 for the land, what stands there already and the person
	Part   string       `json:"part"`  // wall, roof, yard, water, heap, thing, person, and for cages: cage, post, cover
	Points [][3]float64 `json:"points"`
}

// model builds the outlines of everything on the plan.
func (p *FarmPlan) model() []PlanFace {
	out := []PlanFace{}
	face := func(piece, block int, part string, pts ...[3]float64) {
		for i := range pts {
			for j := range pts[i] {
				pts[i][j] = round2(pts[i][j])
			}
		}
		out = append(out, PlanFace{piece, block, part, pts})
	}
	box := func(piece, block int, part string, x, y, l, w, h float64) {
		a, b, c, d := [2]float64{x, y}, [2]float64{x + l, y}, [2]float64{x + l, y + w}, [2]float64{x, y + w}
		for _, s := range [][2][2]float64{{a, b}, {b, c}, {c, d}, {d, a}} {
			face(piece, block, part, [3]float64{s[0][0], s[0][1], 0}, [3]float64{s[1][0], s[1][1], 0}, [3]float64{s[1][0], s[1][1], h}, [3]float64{s[0][0], s[0][1], h})
		}
	}
	flat := func(piece, block int, part string, x, y, l, w, h float64) {
		face(piece, block, part, [3]float64{x, y, h}, [3]float64{x + l, y, h}, [3]float64{x + l, y + w, h}, [3]float64{x, y + w, h})
	}
	// roof is a ridge along the longer side, reaching a little over the walls.
	roof := func(piece, block int, x, y, l, w, h float64) {
		over := math.Min(1, math.Min(l, w)*0.12)
		rise := math.Min(l, w) * 0.22
		x, y, l, w = x-over, y-over, l+2*over, w+2*over
		if l >= w {
			m := y + w/2
			face(piece, block, "roof", [3]float64{x, y, h}, [3]float64{x + l, y, h}, [3]float64{x + l, m, h + rise}, [3]float64{x, m, h + rise})
			face(piece, block, "roof", [3]float64{x, y + w, h}, [3]float64{x + l, y + w, h}, [3]float64{x + l, m, h + rise}, [3]float64{x, m, h + rise})
			face(piece, block, "wall", [3]float64{x + over, y, h}, [3]float64{x + over, y + w, h}, [3]float64{x + over, m, h + rise})
			face(piece, block, "wall", [3]float64{x + l - over, y, h}, [3]float64{x + l - over, y + w, h}, [3]float64{x + l - over, m, h + rise})
			return
		}
		m := x + l/2
		face(piece, block, "roof", [3]float64{x, y, h}, [3]float64{x, y + w, h}, [3]float64{m, y + w, h + rise}, [3]float64{m, y, h + rise})
		face(piece, block, "roof", [3]float64{x + l, y, h}, [3]float64{x + l, y + w, h}, [3]float64{m, y + w, h + rise}, [3]float64{m, y, h + rise})
		face(piece, block, "wall", [3]float64{x, y + over, h}, [3]float64{x + l, y + over, h}, [3]float64{m, y + over, h + rise})
		face(piece, block, "wall", [3]float64{x, y + w - over, h}, [3]float64{x + l, y + w - over, h}, [3]float64{m, y + w - over, h + rise})
	}
	// cages stand open under a roof that lets the eye through: rows of them, tier on tier, with the paths between.
	cages := func(b PlanBlock) {
		way, _ := catalog.GetHousing(b.SpeciesID, p.Input.Animals[b.need].System)
		along, across := b.LengthM, b.WidthM       // the rows run along the shed
		at := func(a, c, la, lc, h0, h1 float64) { // a box from a along and c across, between two heights
			x, y, l, w := b.X+a, b.Y+c, la, lc
			for _, s := range [][2][2]float64{{{x, y}, {x + l, y}}, {{x + l, y}, {x + l, y + w}}, {{x + l, y + w}, {x, y + w}}, {{x, y + w}, {x, y}}} {
				face(b.Piece, b.Number, "cage", [3]float64{s[0][0], s[0][1], h0}, [3]float64{s[1][0], s[1][1], h0}, [3]float64{s[1][0], s[1][1], h1}, [3]float64{s[0][0], s[0][1], h1})
			}
			flat(b.Piece, b.Number, "cage", x, y, l, w, h1)
		}
		// Up to a dozen cages in a row are drawn; a long shed shows fewer, wider ones.
		n := max(1, min(12, 72/(b.Rows*b.Tiers), int(along/way.CageDeepM+0.5)))
		c := 0.0
		if across <= cagesOutsideM+eps {
			c = (across - float64(b.Rows)*way.CageDeepM) / 2
		}
		for row := 0; row < b.Rows; row++ {
			for tier := 0; tier < b.Tiers; tier++ {
				up := 0.35 + float64(tier)*way.TierM
				for i := 0; i < n; i++ {
					at(float64(i)*along/float64(n)+0.03, c, along/float64(n)-0.06, way.CageDeepM, up, up+way.TierM*0.78)
				}
			}
			c += way.CageDeepM
			if across > cagesOutsideM+eps && row%2 == 0 {
				c += cageAisleM
			}
		}
		for _, q := range [][2]float64{{b.X, b.Y}, {b.X + b.LengthM - 0.1, b.Y}, {b.X, b.Y + b.WidthM - 0.1}, {b.X + b.LengthM - 0.1, b.Y + b.WidthM - 0.1}} {
			box(b.Piece, b.Number, "post", q[0], q[1], 0.1, 0.1, b.HeightM)
		}
		from := len(out)
		roof(b.Piece, b.Number, b.X, b.Y, b.LengthM, b.WidthM, b.HeightM)
		for i := from; i < len(out); i++ {
			out[i].Part = "cover"
		}
	}
	for _, b := range p.Blocks {
		switch b.Kind {
		case "pond":
			flat(b.Piece, b.Number, "water", b.X, b.Y, b.LengthM, b.WidthM, 0)
		case "manure":
			box(b.Piece, b.Number, "heap", b.X, b.Y, b.LengthM, b.WidthM, b.HeightM)
			flat(b.Piece, b.Number, "heap", b.X, b.Y, b.LengthM, b.WidthM, b.HeightM)
		default:
			if b.Tiers > 0 {
				cages(b)
				continue
			}
			if b.YardM > 0 {
				flat(b.Piece, b.Number, "yard", b.X, b.Y+b.WidthM, b.LengthM, b.YardM, 0)
			}
			box(b.Piece, b.Number, "wall", b.X, b.Y, b.LengthM, b.WidthM, b.HeightM)
			roof(b.Piece, b.Number, b.X, b.Y, b.LengthM, b.WidthM, b.HeightM)
		}
	}
	for i, l := range p.Pieces {
		for _, t := range l.Things {
			h := map[string]float64{"house": 3.5, "well": 0.8, "trees": 5}[t.Kind]
			if h == 0 {
				h = 2
			}
			box(i, 0, "thing", t.FromWestM, t.FromNorthM, t.EastWestM, t.NorthSouthM, h)
			flat(i, 0, "thing", t.FromWestM, t.FromNorthM, t.EastWestM, t.NorthSouthM, h)
		}
	}
	for _, b := range p.Blocks { // someone 1.7 m tall in front of the feed store, to judge sizes by
		if b.Kind == "store" {
			x, y := b.X+b.LengthM/2, b.Y+b.WidthM/2
			switch p.Input.Road {
			case "north":
				y = b.Y - 1.2
			case "east":
				x = b.X + b.LengthM + 1.2
			case "west":
				x = b.X - 1.2
			default:
				y = b.Y + b.WidthM + 1.2
			}
			box(b.Piece, 0, "person", x-0.25, y-0.15, 0.5, 0.3, 1.7)
			break
		}
	}
	return out
}

// PhotoAsk is a photo of the land with its corners marked on it, in pixels.
type PhotoAsk struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Land   []Point `json:"land"`  // the corners in metres
	Marks  []Point `json:"marks"` // where each is on the photo; it may lie outside the picture
}

// PhotoView is the camera: it turns (east, south, up, 1) into a place on the photo, after dividing by the third number.
type PhotoView struct {
	Matrix [3][4]float64 `json:"matrix"`
	OffPx  float64       `json:"off_px"` // how far the marks are from where the land's shape puts them, on average
	EyeM   float64       `json:"eye_m"`  // how high above the ground the photo was taken
	Rough  bool          `json:"rough"`  // the marks don't agree well: heights and places may be off
}

// MatchPhoto works out where the camera stood from corners of the land whose real places are known. Four corners on
// flat ground fix the ground exactly; square pixels and an uncropped picture then give the heights.
func MatchPhoto(in PhotoAsk) (PhotoView, error) {
	var v PhotoView
	n := len(in.Land)
	if n < 4 || n != len(in.Marks) || n > 24 {
		return v, Invalid("mark at least four corners of the land on the photo")
	}
	if !(in.Width >= 50 && in.Height >= 50 && in.Width <= 20000 && in.Height <= 20000) {
		return v, Invalid("the photo's size isn't right")
	}
	big := math.Max(in.Width, in.Height)
	x0, y0, x1, y1 := bounds(in.Land)
	size := math.Max(x1-x0, y1-y0)
	for i := range in.Land {
		for _, c := range []float64{in.Land[i][0], in.Land[i][1], in.Marks[i][0], in.Marks[i][1]} {
			if math.IsNaN(c) || math.Abs(c) > 1e6 {
				return v, Invalid("a mark is out of reach")
			}
		}
	}
	if !(size > 0.5) {
		return v, Invalid("the land is too small")
	}
	wrong := Invalid("the marks don't match the shape of the land. Put each number on its own corner, in the same order as on the drawing")
	if signedArea(in.Land)*signedArea(in.Marks) <= 0 || crossesItself(in.Marks) {
		return v, wrong
	}
	// Both sides are scaled to about one, with the picture's middle at zero, to keep the sums exact.
	land, mark := make([]Point, n), make([]Point, n)
	for i := range in.Land {
		land[i] = Point{(in.Land[i][0] - (x0+x1)/2) / size, (in.Land[i][1] - (y0+y1)/2) / size}
		mark[i] = Point{(in.Marks[i][0] - in.Width/2) / big, (in.Marks[i][1] - in.Height/2) / big}
	}
	h, ok := homography(land, mark)
	if !ok {
		return v, wrong
	}
	// The ground is in front of the camera: every corner must have the same sign.
	sign := 0.0
	for _, p := range land {
		w := h[6]*p[0] + h[7]*p[1] + h[8]
		if sign == 0 {
			sign = math.Copysign(1, w)
		}
		if w*sign < 1e-4 {
			return v, wrong
		}
	}
	for i := range h {
		h[i] *= sign
	}
	// How much the lens magnifies: the land's two directions stay square to each other and equally long.
	a1, b1 := h[0]*h[1]+h[3]*h[4], h[6]*h[7]
	a2, b2 := h[0]*h[0]+h[3]*h[3]-h[1]*h[1]-h[4]*h[4], h[6]*h[6]-h[7]*h[7]
	focal := 0.8 // a phone's main camera, when the marks can't tell
	const wide, tele = 0.4, 4.0
	if d := a1*a1 + a2*a2; d > 1e-12 && b1*b1+b2*b2 > 1e-8 {
		inv := -(a1*b1 + a2*b2) / d // 1/focal²
		switch {
		case inv <= 1/(tele*tele):
			focal, v.Rough = tele, true
		case inv >= 1/(wide*wide):
			focal, v.Rough = wide, true
		default:
			focal = 1 / math.Sqrt(inv)
		}
	}
	r1 := [3]float64{h[0] / focal, h[3] / focal, h[6]}
	r2 := [3]float64{h[1] / focal, h[4] / focal, h[7]}
	t := [3]float64{h[2] / focal, h[5] / focal, h[8]}
	l1, l2 := norm(r1), norm(r2)
	if l1 < 1e-9 || l2 < 1e-9 {
		return v, wrong
	}
	scale := math.Sqrt(l1 * l2)
	up := [3]float64{r1[1]*r2[2] - r1[2]*r2[1], r1[2]*r2[0] - r1[0]*r2[2], r1[0]*r2[1] - r1[1]*r2[0]}
	lu := norm(up)
	if lu < 1e-9 {
		return v, wrong
	}
	for i := range up {
		up[i] *= scale / lu
	}
	eye := -(up[0]*t[0] + up[1]*t[1] + up[2]*t[2]) / (scale * scale)
	if eye < 0 { // up is the side the camera is on
		eye = -eye
		for i := range up {
			up[i] = -up[i]
		}
	}
	v.EyeM = round1(eye * size)
	// Back to metres and pixels.
	rows := [3][4]float64{{h[0], h[1], up[0] * focal, h[2]}, {h[3], h[4], up[1] * focal, h[5]}, {h[6], h[7], up[2], h[8]}}
	for i := range rows {
		cx, cy := (x0+x1)/2, (y0+y1)/2
		rows[i][3] -= (rows[i][0]*cx + rows[i][1]*cy) / size
		rows[i][0], rows[i][1], rows[i][2] = rows[i][0]/size, rows[i][1]/size, rows[i][2]/size
	}
	for j := 0; j < 4; j++ {
		v.Matrix[0][j] = rows[0][j]*big + rows[2][j]*in.Width/2
		v.Matrix[1][j] = rows[1][j]*big + rows[2][j]*in.Height/2
		v.Matrix[2][j] = rows[2][j]
	}
	for i, p := range in.Land {
		q := v.at(p[0], p[1], 0)
		v.OffPx += math.Hypot(q[0]-in.Marks[i][0], q[1]-in.Marks[i][1]) / float64(n)
	}
	v.OffPx = round1(v.OffPx)
	if stretch := l1 / l2; stretch > 1.25 || stretch < 0.8 || v.OffPx > 0.03*big {
		v.Rough = true
	}
	return v, nil
}

func (v PhotoView) at(x, y, z float64) Point {
	m := v.Matrix
	w := m[2][0]*x + m[2][1]*y + m[2][2]*z + m[2][3]
	return Point{(m[0][0]*x + m[0][1]*y + m[0][2]*z + m[0][3]) / w, (m[1][0]*x + m[1][1]*y + m[1][2]*z + m[1][3]) / w}
}

func norm(v [3]float64) float64 { return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2]) }

// homography finds the nine numbers that carry the land's corners to their marks, by least squares with the last fixed at 1.
// The land's middle is at zero and in view, so the last number is never zero.
func homography(from, to []Point) ([9]float64, bool) {
	var a [8][9]float64
	add := func(row [8]float64, y float64) {
		for i := 0; i < 8; i++ {
			for j := 0; j < 8; j++ {
				a[i][j] += row[i] * row[j]
			}
			a[i][8] += row[i] * y
		}
	}
	for i := range from {
		x, y, u, v := from[i][0], from[i][1], to[i][0], to[i][1]
		add([8]float64{x, y, 1, 0, 0, 0, -u * x, -u * y}, u)
		add([8]float64{0, 0, 0, x, y, 1, -v * x, -v * y}, v)
	}
	for c := 0; c < 8; c++ {
		best := c
		for r := c + 1; r < 8; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[best][c]) {
				best = r
			}
		}
		if math.Abs(a[best][c]) < 1e-13 {
			return [9]float64{}, false
		}
		a[c], a[best] = a[best], a[c]
		for r := 0; r < 8; r++ {
			if r != c {
				f := a[r][c] / a[c][c]
				for j := c; j < 9; j++ {
					a[r][j] -= f * a[c][j]
				}
			}
		}
	}
	var h [9]float64
	for i := 0; i < 8; i++ {
		h[i] = a[i][8] / a[i][i]
	}
	h[8] = 1
	return h, true
}
