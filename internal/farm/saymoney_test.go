package farm

import (
	"context"
	"testing"
)

// The price is the money, in any currency, and never the number of eggs.
func TestSayReadsThePrice(t *testing.T) {
	s, f, _, _ := sayFarm(t)
	for text, want := range map[string]int64{
		"Sold 12 eggs yesterday for 3 pounds": 300,
		"Sold 12 eggs for £2.50":              250,
		"Sold 12 eggs for 3":                  300,
		"Sold 12 eggs for 3 yesterday":        300,
		"Sold 12 eggs for 2 pounds 50":        250,
		"Sold 6 eggs for 80p":                 80,
		"Sold 12 eggs for 60 rupees":          6000,
		"Bought medicine for 350":             35000,
		"Bought straw for 18 pounds 40 pence": 1840,
		"Bought wire for 9.99 dollars today":  999,
		"12 முட்டை விற்றேன் 60 ரூபாய்":        6000,
	} {
		d, err := s.Understand(context.Background(), f, text)
		if err != nil || d.AmountMinor != want {
			t.Errorf("%q: %d, want %d (%v, %+v)", text, d.AmountMinor, want, err, d.Kind)
		}
	}
}
