package pictures

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
)

// ErrNoProduct is returned when an outline holds next to nothing, or the whole photo.
var ErrNoProduct = errors.New("the product couldn't be told apart from its background; try a photo with only the product in it")

// ErrRedrawn is returned when a service drew something else instead of cutting out what was there.
var ErrRedrawn = errors.New("the service changed the product instead of cutting it out, so its picture wasn't used")

// Cut lifts the product out of a photo and puts it in the middle of a white square. outline is a grey PNG of the
// same shape as the photo: white is product. Every pixel of the product comes from the photo itself. off says that
// the product runs off the edge of the photo, which no edit can put right.
func Cut(raw, outline []byte, e Edit) (out []byte, off bool, err error) {
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, false, errors.New("the photo isn't readable")
	}
	mask, err := png.Decode(bytes.NewReader(outline))
	if err != nil {
		return nil, false, errors.New("the outline isn't readable")
	}
	img := scale(src, Side)
	if e.Bright {
		brighten(img)
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	m := scale(mask, Side)
	if d := m.Rect.Dy() - h; d > 8 || d < -8 || m.Rect.Dx()-w > 8 || w-m.Rect.Dx() > 8 {
		return nil, false, errors.New("the outline doesn't fit the photo")
	}
	box, held, edge := image.Rectangle{}, 0, 0
	for y := range h {
		for x := range w {
			// Faint mist around the product is dropped, and its edge stays soft.
			a := (float64(m.Pix[m.PixOffset(min(x, m.Rect.Dx()-1), min(y, m.Rect.Dy()-1))])/255 - 0.15) / 0.7
			a = max(0, min(1, a))
			p := img.Pix[img.PixOffset(x, y):]
			for k := range 3 {
				p[k] = uint8(float64(p[k])*a + 255*(1-a) + 0.5)
			}
			if a > 0.5 {
				held++
				box = box.Union(image.Rect(x, y, x+1, y+1))
				if x < 3 || y < 3 || x >= w-3 || y >= h-3 {
					edge++
				}
			}
		}
	}
	if share := held * 100 / (w * h); share < 2 || share > 97 {
		return nil, false, ErrNoProduct
	}
	off = edge > (w+h)/10
	if e.Square {
		img = frame(img, box)
	}
	out, err = encode(img, 90)
	return out, off, err
}

const askSide = 1024

// Ask is the photo as a service is asked about it: whole, on a square.
func Ask(raw []byte) ([]byte, error) {
	sq, _, err := squared(raw)
	if err != nil {
		return nil, err
	}
	return encode(sq, 92)
}

func squared(raw []byte) (*image.RGBA, image.Rectangle, error) {
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, image.Rectangle{}, errors.New("the photo isn't readable")
	}
	in := scale(src, askSide)
	at := image.Rect(0, 0, in.Rect.Dx(), in.Rect.Dy()).Add(image.Pt((askSide-in.Rect.Dx())/2, (askSide-in.Rect.Dy())/2))
	sq := image.NewRGBA(image.Rect(0, 0, askSide, askSide))
	for i := range sq.Pix {
		sq.Pix[i] = 255
	}
	for y := range in.Rect.Dy() {
		copy(sq.Pix[sq.PixOffset(at.Min.X, at.Min.Y+y):], in.Pix[in.PixOffset(0, y):in.PixOffset(0, y)+in.Rect.Dx()*4])
	}
	return sq, at, nil
}

// Outline takes only the shape from a service's see-through picture of what Ask gave it. Its colours are compared
// with the photo's, and a picture that doesn't lie exactly over the photo is refused.
func Outline(raw, answer []byte) ([]byte, error) {
	sq, at, err := squared(raw)
	if err != nil {
		return nil, err
	}
	got, _, err := image.Decode(bytes.NewReader(answer))
	if err != nil {
		return nil, errors.New("the service's picture isn't readable")
	}
	b := got.Bounds()
	if d := b.Dx() - b.Dy(); d > b.Dx()/50 || -d > b.Dx()/50 {
		return nil, ErrRedrawn
	}
	mask := image.NewGray(image.Rect(0, 0, at.Dx(), at.Dy()))
	apartSum, n := 0, 0
	for y := range at.Dy() {
		for x := range at.Dx() {
			sx, sy := x+at.Min.X, y+at.Min.Y
			c := color.NRGBAModel.Convert(got.At(b.Min.X+sx*b.Dx()/askSide, b.Min.Y+sy*b.Dy()/askSide)).(color.NRGBA)
			mask.SetGray(x, y, color.Gray{Y: c.A})
			if c.A > 200 {
				p := sq.Pix[sq.PixOffset(sx, sy):]
				apartSum += gap(c.R, p[0]) + gap(c.G, p[1]) + gap(c.B, p[2])
				n += 3
			}
		}
	}
	if n == 0 {
		return nil, ErrNoProduct
	}
	if apartSum/n > 26 {
		return nil, ErrRedrawn
	}
	var out bytes.Buffer
	err = png.Encode(&out, mask)
	return out.Bytes(), err
}

func gap(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
