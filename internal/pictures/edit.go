// Package pictures tidies product photos and finds openly licensed ones.
package pictures

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png" // farmers upload both
	"math"
	"sort"
)

// Edit says what to do to a photo.
type Edit struct {
	Square bool `json:"square"`
	Bright bool `json:"bright"`
	White  bool `json:"white"`
}

// Side is the longest side of a tidied photo. Markets ask for 1000 pixels or more, so that buyers can zoom in.
const Side = 1400

// ErrBusy is returned when a background can't be taken away cleanly.
var ErrBusy = errors.New("the background isn't plain enough to whiten cleanly; take the photo on a plain sheet or wall")

// Tidy returns an edited copy as a JPEG. The product itself is never redrawn: nothing is made up.
func Tidy(raw []byte, e Edit) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("the photo isn't readable")
	}
	img := scale(src, Side)
	if e.Bright {
		brighten(img)
	}
	if e.White {
		box, err := whiten(img)
		if err != nil {
			return nil, err
		}
		if e.Square {
			img = frame(img, box)
		}
	} else if e.Square {
		b := img.Bounds()
		n := min(b.Dx(), b.Dy())
		x, y := (b.Dx()-n)/2, (b.Dy()-n)/2
		img = scale(img.SubImage(image.Rect(x, y, x+n, y+n)), Side)
	}
	return encode(img, 88)
}

// Small is a copy for a model to look at.
func Small(raw []byte, side int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("the photo isn't readable")
	}
	if b := src.Bounds(); max(b.Dx(), b.Dy()) < side {
		side = max(b.Dx(), b.Dy())
	}
	return encode(scale(src, side), 82)
}

func encode(img image.Image, q int) ([]byte, error) {
	var b bytes.Buffer
	err := jpeg.Encode(&b, img, &jpeg.Options{Quality: q})
	return b.Bytes(), err
}

// scale makes the longest side that many pixels, averaging when it shrinks.
func scale(src image.Image, side int) *image.RGBA {
	b := src.Bounds()
	f := float64(side) / float64(max(b.Dx(), b.Dy()))
	w, h := max(1, int(math.Round(float64(b.Dx())*f))), max(1, int(math.Round(float64(b.Dy())*f)))
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	n := max(1, min(4, int(math.Ceil(1/f)))) // samples each way
	for y := range h {
		for x := range w {
			var r, g, bl float64
			for j := range n {
				for i := range n {
					sx := (float64(x)+(float64(i)+0.5)/float64(n))/f - 0.5
					sy := (float64(y)+(float64(j)+0.5)/float64(n))/f - 0.5
					cr, cg, cb := bilinear(src, b, sx, sy)
					r, g, bl = r+cr, g+cg, bl+cb
				}
			}
			d := float64(n * n)
			out.SetRGBA(x, y, color.RGBA{byte(r/d + 0.5), byte(g/d + 0.5), byte(bl/d + 0.5), 255})
		}
	}
	return out
}

func bilinear(src image.Image, b image.Rectangle, x, y float64) (r, g, bl float64) {
	x, y = math.Max(0, math.Min(x, float64(b.Dx()-1))), math.Max(0, math.Min(y, float64(b.Dy()-1)))
	x0, y0 := int(x), int(y)
	for _, p := range [4][3]float64{{0, 0, (1 - x + float64(x0)) * (1 - y + float64(y0))}, {1, 0, (x - float64(x0)) * (1 - y + float64(y0))}, {0, 1, (1 - x + float64(x0)) * (y - float64(y0))}, {1, 1, (x - float64(x0)) * (y - float64(y0))}} {
		if p[2] == 0 {
			continue
		}
		cr, cg, cb, ca := src.At(b.Min.X+min(x0+int(p[0]), b.Dx()-1), b.Min.Y+min(y0+int(p[1]), b.Dy()-1)).RGBA()
		rest := float64(0xffff-ca) / 257 // see-through parts become white
		r, g, bl = r+p[2]*(float64(cr)/257+rest), g+p[2]*(float64(cg)/257+rest), bl+p[2]*(float64(cb)/257+rest)
	}
	return r, g, bl
}

func light(p []uint8) int { return (int(p[0])*299 + int(p[1])*587 + int(p[2])*114) / 1000 }

// brighten stretches the light from the darkest to the lightest hundredth, and never so far that colours turn false.
func brighten(img *image.RGBA) {
	var hist [256]int
	n := len(img.Pix) / 4
	for i := 0; i < len(img.Pix); i += 4 {
		hist[light(img.Pix[i:])]++
	}
	at := func(share float64) int {
		sum := 0
		for v, c := range hist {
			if sum += c; float64(sum) >= share*float64(n) {
				return v
			}
		}
		return 255
	}
	lo, hi, mid := float64(min(at(0.01), 40)), float64(at(0.99)), float64(at(0.5))
	gain := math.Min(1.8, 250/math.Max(1, hi-lo))
	gamma := 1.0
	if m := (mid - lo) * gain / 255; m > 0 && m < 0.45 { // the middle is still dark
		gamma = math.Max(0.65, math.Log(0.45)/math.Log(m))
	}
	var table [256]uint8
	for v := range table {
		x := math.Max(0, math.Min(1, (float64(v)-lo)*gain/255))
		table[v] = uint8(math.Round(255 * math.Pow(x, gamma)))
	}
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2] = table[img.Pix[i]], table[img.Pix[i+1]], table[img.Pix[i+2]]
	}
}

func apart(p []uint8, c [3]int) int {
	d := 0
	for k := range 3 {
		v := int(p[k]) - c[k]
		d += v * v
	}
	return d
}

// whiten turns a plain background white, working in from the edges, and returns the box around what is left.
func whiten(img *image.RGBA) (image.Rectangle, error) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	edge := []int{}
	for x := range w {
		edge = append(edge, x, (h-1)*w+x)
	}
	for y := range h {
		edge = append(edge, y*w, y*w+w-1)
	}
	var mid [3]int
	for k := range 3 {
		v := make([]int, len(edge))
		for i, p := range edge {
			v[i] = int(img.Pix[p*4+k])
		}
		sort.Ints(v)
		mid[k] = v[len(v)/2]
	}
	const far = 55 * 55
	near := 0
	for _, p := range edge {
		if apart(img.Pix[p*4:], mid) < far {
			near++
		}
	}
	if near*100 < len(edge)*85 {
		return image.Rectangle{}, ErrBusy
	}
	gone := make([]bool, w*h)
	stack := []int{}
	visit := func(p int) {
		if !gone[p] && apart(img.Pix[p*4:], mid) < far {
			gone[p] = true
			stack = append(stack, p)
		}
	}
	for _, p := range edge {
		visit(p)
	}
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if x := p % w; x > 0 {
			visit(p - 1)
		}
		if p%w < w-1 {
			visit(p + 1)
		}
		if p >= w {
			visit(p - w)
		}
		if p < w*(h-1) {
			visit(p + w)
		}
	}
	box, left := image.Rectangle{}, 0
	for p, g := range gone {
		if !g {
			left++
			box = box.Union(image.Rect(p%w, p/w, p%w+1, p/w+1))
		}
	}
	if left*100 < w*h*3 { // the product went too
		return box, ErrBusy
	}
	for p, g := range gone {
		if g {
			img.Pix[p*4], img.Pix[p*4+1], img.Pix[p*4+2] = 255, 255, 255
		}
	}
	return box, nil
}

// frame puts the product in the middle of a white square, filling most of it.
func frame(img *image.RGBA, box image.Rectangle) *image.RGBA {
	n := max(box.Dx(), box.Dy())
	n += n / 8
	sq := image.NewRGBA(image.Rect(0, 0, n, n))
	for i := range sq.Pix {
		sq.Pix[i] = 255
	}
	dx, dy := (n-box.Dx())/2, (n-box.Dy())/2
	for y := range box.Dy() {
		copy(sq.Pix[sq.PixOffset(dx, dy+y):], img.Pix[img.PixOffset(box.Min.X, box.Min.Y+y):img.PixOffset(box.Min.X, box.Min.Y+y)+box.Dx()*4])
	}
	return scale(sq, Side)
}

// Post is a copy a market will take: a JPEG no larger than Side, neither very tall nor very wide. Nothing is cut off;
// a photo of an odd shape gets white beside it.
func Post(raw []byte) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, errors.New("the photo isn't readable")
	}
	img := scale(src, Side)
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w*5 < h*4 { // taller than 4:5
		w = (h*4 + 4) / 5
	}
	if w*100 > h*190 { // wider than 1.9:1
		h = (w*100 + 189) / 190
	}
	if w != b.Dx() || h != b.Dy() {
		wide := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(wide, wide.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(wide, b.Add(image.Pt((w-b.Dx())/2, (h-b.Dy())/2)), img, b.Min, draw.Src)
		img = wide
	}
	return encode(img, 88)
}
