package pictures

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// answer is what a service sends back: the jar moved by some pixels, on nothing.
func answer(t *testing.T, move int) []byte {
	sq, _, err := squared(jar(t, true))
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewNRGBA(sq.Rect)
	for y := 348; y < 708; y++ {
		for x := 432; x < 592; x++ {
			p := sq.Pix[sq.PixOffset(x, y):]
			if p[0] > 130 {
				out.SetNRGBA(x+move, y, color.NRGBA{p[0], p[1], p[2], 255})
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, out); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// A product on a busy table ends up alone on white, in its own colours.
func TestCut(t *testing.T) {
	raw := jar(t, true)
	if _, err := Tidy(raw, Edit{White: true}); !errors.Is(err, ErrBusy) {
		t.Fatal("the table should be too busy for plain whitening", err)
	}
	line, err := Outline(raw, answer(t, 0))
	if err != nil {
		t.Fatal(err)
	}
	got, off, err := Cut(raw, line, Edit{Square: true, White: true})
	if err != nil || off {
		t.Fatal(off, err)
	}
	img := open(t, got)
	if b := img.Bounds(); b.Dx() != Side || b.Dy() != Side {
		t.Error(b)
	}
	if r, g, b, _ := img.At(60, Side/2).RGBA(); r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Error("the side isn't white")
	}
	if r, g, b, _ := img.At(Side/2, Side/2).RGBA(); r>>8 < 140 || r>>8 > 160 || g>>8 < 80 || b>>8 > 25 {
		t.Error("the product's own colour changed", r>>8, g>>8, b>>8)
	}
	if _, err := Outline(raw, answer(t, 90)); !errors.Is(err, ErrRedrawn) {
		t.Error("a product drawn somewhere else was taken", err)
	}
	all := image.NewGray(image.Rect(0, 0, 600, 400))
	var b bytes.Buffer
	_ = png.Encode(&b, all)
	if _, _, err := Cut(raw, b.Bytes(), Edit{}); !errors.Is(err, ErrNoProduct) {
		t.Error(err)
	}
	b.Reset()
	for y := 100; y < 400; y++ {
		for x := range 400 {
			all.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	_ = png.Encode(&b, all)
	if _, off, err := Cut(raw, b.Bytes(), Edit{}); err != nil || !off {
		t.Error("it runs off the edge", off, err)
	}
}
