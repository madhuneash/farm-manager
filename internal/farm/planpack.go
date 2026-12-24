package farm

import (
	"math"
	"sort"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Putting sheds on the land. Every answer comes from the same search, whatever was typed: the same land and animals
// must not give a different farm because a number was left out or the animals were chosen in another order.

const (
	planEdge     = 3.0  // kept free along the boundary, to walk and drive round
	maxShedM     = 60.0 // longest shed
	maxPondM2    = 2000.0
	maxPlanSheds = 12 // of one kind, so a big farm stays a plan a person can run
	keepOff      = 3.0
	eps          = 1e-6
)

func half(v float64) float64 { return math.Ceil(v*2-1e-6) / 2 }

// ground is a piece of land to build on.
type ground struct {
	pts    []Point
	things []LandThing
	area   float64
	edge   float64
	small  bool
	square bool // every side runs along or across
	x1, y1 float64
}

func newGround(p PlanPiece) ground {
	g := ground{pts: p.Points, things: p.Things, area: p.AreaM2, edge: planEdge, small: p.AreaM2 < 1000, square: true}
	if g.small {
		g.edge = 1.5
	}
	_, _, g.x1, g.y1 = bounds(p.Points)
	for i, a := range p.Points {
		b := p.Points[(i+1)%len(p.Points)]
		if math.Abs(a[0]-b[0]) > 0.05 && math.Abs(a[1]-b[1]) > 0.05 {
			g.square = false
		}
	}
	return g
}

func (g *ground) has(x, y float64) bool {
	in := false
	for i, a := range g.pts {
		b := g.pts[(i+1)%len(g.pts)]
		if (a[1] > y) != (b[1] > y) && x < (b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// clear says whether the box lies on the land, off its edge and off what stands there.
func (g *ground) clear(x, y, l, d float64) bool {
	const slack = 0.02
	x0, y0, x1, y1 := x-g.edge+slack, y-g.edge+slack, x+l+g.edge-slack, y+d+g.edge-slack
	if x0 < 0 || y0 < 0 || x1 > g.x1 || y1 > g.y1 {
		return false
	}
	for _, t := range g.things {
		if x < t.FromWestM+t.EastWestM+keepOff-slack && t.FromWestM < x+l+keepOff-slack && y < t.FromNorthM+t.NorthSouthM+keepOff-slack && t.FromNorthM < y+d+keepOff-slack {
			return false
		}
	}
	if !g.has((x0+x1)/2, (y0+y1)/2) {
		return false
	}
	for i, a := range g.pts {
		if crossesBox(a, g.pts[(i+1)%len(g.pts)], x0, y0, x1, y1) {
			return false
		}
	}
	return true
}

// crossesBox clips the line to the box: anything left means it passes through.
func crossesBox(a, b Point, x0, y0, x1, y1 float64) bool {
	t0, t1 := 0.0, 1.0
	dx, dy := b[0]-a[0], b[1]-a[1]
	for _, c := range [4][2]float64{{-dx, a[0] - x0}, {dx, x1 - a[0]}, {-dy, a[1] - y0}, {dy, y1 - a[1]}} {
		if c[0] == 0 {
			if c[1] < 0 {
				return false
			}
			continue
		}
		t := c[1] / c[0]
		if c[0] < 0 {
			t0 = math.Max(t0, t)
		} else {
			t1 = math.Min(t1, t)
		}
		if t0 > t1 {
			return false
		}
	}
	return true
}

// gapBetween is the space between two buildings: more around poultry and pigs, whose diseases travel.
func gapBetween(a, b *PlanBlock, small bool) float64 {
	switch {
	case small:
		return 2
	case a.SpeciesID != b.SpeciesID && a.Kind == "shed" && b.Kind == "shed" && (a.apart || b.apart):
		return 10
	}
	return 6
}

// site is the whole land with what has been put on it so far.
type site struct {
	grounds []ground
	road    string
	blocks  []PlanBlock
	tries   int // left before giving up on this order
}

func (s *site) free(b *PlanBlock) bool {
	g := &s.grounds[b.Piece]
	for i := range s.blocks {
		o := &s.blocks[i]
		if o.Piece != b.Piece {
			continue
		}
		if b.X >= o.X+o.LengthM+10 || o.X >= b.X+b.LengthM+10 || b.Y >= o.Y+o.depth()+10 || o.Y >= b.Y+b.depth()+10 {
			continue // far from it, whatever they are
		}
		gap := gapBetween(b, o, g.small) - 0.01
		if b.X < o.X+o.LengthM+gap && o.X < b.X+b.LengthM+gap && b.Y < o.Y+o.depth()+gap && o.Y < b.Y+b.depth()+gap {
			return false
		}
	}
	return g.clear(b.X, b.Y, b.LengthM, b.depth())
}

// spots are the places worth trying for a box on one piece: against the edges, and beside what stands there.
func (s *site) spots(b PlanBlock) (xs, ys []float64) {
	g := s.grounds[b.Piece]
	l, d := b.LengthM, b.depth()
	for _, p := range g.pts {
		xs = append(xs, p[0]+g.edge, p[0]-g.edge-l)
		ys = append(ys, p[1]+g.edge, p[1]-g.edge-d)
	}
	for _, t := range g.things {
		xs = append(xs, t.FromWestM+t.EastWestM+keepOff, t.FromWestM-keepOff-l)
		ys = append(ys, t.FromNorthM+t.NorthSouthM+keepOff, t.FromNorthM-keepOff-d)
	}
	for i := range s.blocks {
		if o := &s.blocks[i]; o.Piece == b.Piece {
			gap := gapBetween(&b, o, g.small)
			xs = append(xs, o.X+o.LengthM+gap, o.X-gap-l, o.X)
			ys = append(ys, o.Y+o.depth()+gap, o.Y-gap-d, o.Y)
		}
	}
	if !g.square { // along a slanting side any place may be the best one
		const steps = 24
		for i := 0; i <= steps; i++ {
			xs = append(xs, g.edge+(g.x1-l-2*g.edge)*float64(i)/steps)
			ys = append(ys, g.edge+(g.y1-d-2*g.edge)*float64(i)/steps)
		}
	}
	return tidySpots(xs, g.edge, g.x1-g.edge-l), tidySpots(ys, g.edge, g.y1-g.edge-d)
}

func tidySpots(v []float64, lo, hi float64) []float64 {
	sort.Float64s(v)
	out := v[:0]
	for _, x := range v {
		if x < lo-0.02 || x > hi+0.02 || (len(out) > 0 && x-out[len(out)-1] < 0.01) {
			continue
		}
		out = append(out, x)
	}
	return out
}

func reversed(v []float64) []float64 {
	for i, j := 0, len(v)-1; i < j; i, j = i+1, j-1 {
		v[i], v[j] = v[j], v[i]
	}
	return v
}

// put finds the free place nearest the road, or, for the sick pen and dung heap, furthest from it.
func (s *site) put(b PlanBlock) bool {
	far := b.Kind == "sick" || b.Kind == "manure"
	for i := range s.grounds {
		b.Piece = i
		xs, ys := s.spots(b)
		if (s.road == "south") != far {
			ys = reversed(ys)
		}
		if (s.road == "east") != far {
			xs = reversed(xs)
		}
		for _, y := range ys {
			for _, x := range xs {
				b.X, b.Y = x, y
				if s.free(&b) {
					s.blocks = append(s.blocks, b)
					return true
				}
			}
		}
	}
	return false
}

// kind is one kind of animal to house.
type kind struct {
	at    int // place in the farmer's list
	sp    catalog.Species
	way   catalog.HousingWay
	asked int
}

func (k kind) each() float64 { return k.way.CoveredM2 + k.way.OpenM2 }

// shed is one building for n animals, w metres deep.
func (k kind) shed(n int, w float64) PlanBlock {
	b := PlanBlock{Kind: "shed", SpeciesID: k.sp.ID, Icon: k.sp.Icon, Name: k.sp.Name, Count: n, WidthM: w, HeightM: k.way.HeightM, need: k.at,
		apart: k.sp.Category == "poultry" || k.sp.ID == "pig"}
	if k.way.Water {
		b.Kind = "pond"
	}
	b.LengthM = half(math.Max(1, float64(n)*k.way.CoveredM2/w))
	if k.way.OpenM2 > 0 {
		b.YardM = half(float64(n) * k.way.OpenM2 / b.LengthM)
	}
	return b
}

// depths are the widths worth trying for a shed of n animals, the best looking first.
func (k kind) depths(n int, longest float64) []float64 {
	area := float64(n) * k.way.CoveredM2
	most := k.way.MaxWidthM
	least := math.Max(1, math.Min(most*0.45, math.Sqrt(area))) // never a corridor
	out := []float64{}
	add := func(w float64) {
		w = half(w)
		if w < least-0.5 || w > most+eps {
			return
		}
		for _, x := range out {
			if x == w {
				return
			}
		}
		if b := k.shed(n, w); b.LengthM <= longest+eps {
			out = append(out, w)
		}
	}
	for _, f := range []float64{1, 0.9, 0.8, 0.7, 0.6, 0.5, 0.45} {
		add(most * f)
	}
	for _, f := range []float64{1, 1.5, 2.5} {
		add(math.Sqrt(area / f))
	}
	add(area / longest)
	// A shed about two and a half times as long as it is deep, yard and all, is cheap to build and airs well.
	off := func(w float64) float64 { b := k.shed(n, w); return math.Abs(math.Log(b.LengthM / b.depth() / 2.5)) }
	sort.SliceStable(out, func(i, j int) bool { return off(out[i]) < off(out[j]) })
	return out
}

// longest is the longest shed this land takes.
func (s *site) longest() float64 {
	m := 1.0
	for _, g := range s.grounds {
		m = math.Max(m, math.Min(maxShedM, g.x1-2*g.edge))
	}
	return m
}

// house puts n animals of a kind on the land and goes on with the rest: in as few sheds as it takes and extra more, all
// alike; with extra 3, in whatever sheds fill the land best. When the rest then finds no room, it tries the next way.
func (s *site) house(k kind, n, extra int, rest func() bool) bool {
	start := len(s.blocks)
	longest := s.longest()
	if extra == 3 {
		return s.fill(k, n, start, longest) && rest()
	}
	biggest := maxShedM * k.way.MaxWidthM
	if k.way.Water {
		biggest = math.Min(biggest, maxPondM2)
	}
	sheds := int(math.Max(1, math.Ceil(float64(n)*k.way.CoveredM2/biggest-eps))) + extra
	if sheds > min(maxPlanSheds, n) {
		return extra > 0 && s.house(k, n, extra-1, rest)
	}
	for _, w := range k.depths((n+sheds-1)/sheds, longest) {
		if s.tries--; s.tries < 0 {
			return false
		}
		ok := true
		for i := 0; ok && i < sheds; i++ {
			c := n / sheds
			if i < n%sheds {
				c++
			}
			ok = s.put(k.shed(c, w))
		}
		if ok && rest() {
			return true
		}
		s.blocks = s.blocks[:start]
	}
	return false
}

// fill builds the biggest shed that fits again and again, each its own size, until n are housed.
func (s *site) fill(k kind, n, start int, longest float64) bool {
	for left := n; left > 0; {
		if len(s.blocks)-start >= maxPlanSheds {
			s.blocks = s.blocks[:start]
			return false
		}
		most := min(left, int(maxShedM*k.way.MaxWidthM/k.way.CoveredM2))
		if k.way.Water {
			most = min(most, int(maxPondM2/k.way.CoveredM2))
		}
		placed := 0
		for _, f := range []float64{1, 0.85, 0.7, 0.57, 0.45, 0.36, 0.28, 0.2, 0.14, 0.09} { // never a shed for a handful
			c := int(math.Ceil(float64(most) * f))
			if c < left && float64(c) < 0.08*float64(n) {
				break
			}
			for _, w := range k.depths(c, longest) {
				if s.put(k.shed(c, w)) {
					placed = c
					break
				}
			}
			if placed > 0 {
				break
			}
		}
		if placed == 0 {
			s.blocks = s.blocks[:start]
			return false
		}
		left -= placed
	}
	return true
}

// supportBlocks are the feed store at the gate, and the sick pen and dung heap at the far end.
func supportBlocks(kinds []kind, counts []int) (front, back []PlanBlock) {
	feed, dung, land := 0.0, 0.0, false
	for i, k := range kinds {
		d, _, _ := feedDay(PlanAnimal{SpeciesID: k.sp.ID, Purpose: k.purpose()})
		feed += d * float64(counts[i])
		dung += catalog.Housing().Daily[k.sp.ID].ManureKg * float64(counts[i])
		land = land || (!k.way.Water && counts[i] > 0)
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

func (k kind) purpose() string {
	if len(k.way.Purposes) > 0 {
		return k.way.Purposes[0]
	}
	return ""
}

// lay tries to put these numbers of animals on the land, in a few different orders.
func lay(grounds []ground, road string, kinds []kind, counts []int) ([]PlanBlock, bool) {
	room, need := 0.0, 0.0
	for _, g := range grounds {
		room += g.area
	}
	order := []int{}
	for i, k := range kinds {
		need += float64(counts[i]) * k.each()
		if counts[i] > 0 {
			order = append(order, i)
		}
	}
	if need > room {
		return nil, false
	}
	size := func(i int) float64 { return float64(counts[i]) * kinds[i].each() }
	front, back := supportBlocks(kinds, counts)
	for extra := 0; extra <= 3; extra++ { // few sheds are cheaper to build than many
		for way := 0; way < 4; way++ {
			sort.SliceStable(order, func(a, b int) bool {
				if way&1 == 0 {
					return size(order[a]) > size(order[b])
				}
				return size(order[a]) < size(order[b])
			})
			s := site{grounds: grounds, road: road, tries: 40}
			put := func(l []PlanBlock) bool {
				for _, b := range l {
					if !s.put(b) { // the other way round, then
						b.LengthM, b.WidthM = b.WidthM, b.LengthM
						if !s.put(b) {
							return false
						}
					}
				}
				return true
			}
			var from func(i int) bool
			from = func(i int) bool {
				if i == len(order) {
					return way < 2 || put(back)
				}
				return s.house(kinds[order[i]], counts[order[i]], extra, func() bool { return from(i + 1) })
			}
			if put(front) && (way >= 2 || put(back)) && from(0) {
				return s.blocks, true
			}
		}
	}
	return nil, false
}

// layRoomy also tries sheds a little bigger than asked for: what holds 200 goats holds 180.
func layRoomy(grounds []ground, road string, kinds []kind, counts []int) ([]PlanBlock, bool) {
	for _, more := range []float64{1, 1.03, 1.06, 1.1, 1.15, 1.2, 1.3} {
		c := make([]int, len(counts))
		for i, n := range counts {
			c[i] = int(math.Ceil(float64(n)*more - eps))
		}
		b, ok := lay(grounds, road, kinds, c)
		if !ok {
			continue
		}
		over := map[int]int{}
		for i, k := range kinds {
			over[k.at] = c[i] - counts[i]
		}
		for changed := true; changed; { // one less in each shed in turn
			changed = false
			for i := range b {
				if (b[i].Kind == "shed" || b[i].Kind == "pond") && over[b[i].need] > 0 && b[i].Count > 1 {
					b[i].Count--
					over[b[i].need]--
					changed = true
				}
			}
		}
		return b, true
	}
	return nil, false
}

func tidyCount(n int) int {
	switch {
	case n > 1000:
		return n - n%100
	case n > 50:
		return n - n%10
	}
	return n
}

// settle decides how many of each kind there is room for. What was asked for comes first. If all of it doesn't fit, each
// kind gets the same share of the land, or less when it needs less: many hens never push out the five cows. Then
// what is left is shared by the kinds without a number, in the same way.
func settle(grounds []ground, road string, kinds []kind) (counts []int, blocks []PlanBlock, fits bool) {
	room := 0.0
	for _, g := range grounds {
		room += g.area
	}
	share := func(land float64, open bool) []int { // open: only the kinds without a number take what the land gives
		out := make([]int, len(kinds))
		for i, k := range kinds {
			n := tidyCount(int(land/k.each() + eps))
			switch {
			case k.asked > 0 && (open || n > k.asked):
				out[i] = k.asked
			case k.asked > 0 || open:
				out[i] = n
			}
		}
		return out
	}
	best := func(open bool) ([]int, []PlanBlock) {
		// Down from all the land in small even steps, always the same ones, so the answer doesn't depend on what was asked.
		// Five at a time first, then the four just above what fitted.
		const steps, stride = 200, 5
		try := func(i int) ([]int, []PlanBlock) {
			c := share(room*float64(i)/steps, open)
			if b, ok := lay(grounds, road, kinds, c); ok {
				return c, b
			}
			return nil, nil
		}
		for i := steps - stride; i > -stride; i -= stride {
			c, b := []int(nil), []PlanBlock(nil)
			if i > 0 {
				c, b = try(i)
			}
			if c == nil && i > 0 {
				continue
			}
			var last []int
			for n := i + stride - 1; n > max(i, 0); n-- {
				if next := share(room*float64(n)/steps, open); same(next, last) || same(next, c) {
					continue
				} else {
					last = next
				}
				if c2, b2 := try(n); c2 != nil {
					return c2, b2
				}
			}
			return c, b
		}
		return nil, nil
	}
	asked := share(0, true)
	blocks, fits = layRoomy(grounds, road, kinds, asked)
	if !fits {
		if counts, blocks = best(false); counts == nil {
			return make([]int, len(kinds)), []PlanBlock{}, false
		}
		return counts, blocks, false
	}
	for _, k := range kinds {
		if k.asked == 0 {
			if c, b := best(true); c != nil {
				return c, b, true
			}
			break
		}
	}
	return asked, blocks, true
}

func same(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// landNeeded is about how much land of this shape would hold everything asked for; 0 when even ten times isn't enough.
func landNeeded(pieces []PlanPiece, road string, kinds []kind) float64 {
	counts := make([]int, len(kinds))
	for i, k := range kinds {
		counts[i] = k.asked
	}
	total := 0.0
	for _, p := range pieces {
		total += p.AreaM2
	}
	fits := func(f float64) bool {
		by := math.Sqrt(f)
		grounds := []ground{}
		for _, p := range pieces {
			q := p
			q.AreaM2 *= f
			q.Points = make([]Point, len(p.Points))
			for i, c := range p.Points {
				q.Points[i] = Point{c[0] * by, c[1] * by}
			}
			grounds = append(grounds, newGround(q))
		}
		_, ok := lay(grounds, road, kinds, counts)
		return ok
	}
	for f := 1.3; f < 10; f *= 1.3 {
		if fits(f) {
			for g := f / 1.3 * 1.07; g < f*0.99; g *= 1.07 {
				if fits(g) {
					return round1(total * g)
				}
			}
			return round1(total * f)
		}
	}
	return 0
}
