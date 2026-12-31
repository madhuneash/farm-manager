package shop

import "testing"

// The weight on an order is of everything on the line, so it must never read as the weight of one.
func TestWeightReadsAsTheTotal(t *testing.T) {
	o := &Order{Currency: "INR"}
	i := OrderItem{Title: "Chicken", UnitLabel: "each", Qty: 3, Price: 100000, Rate: 50000, UnitG: 2000}
	for _, c := range []struct {
		change func(*OrderItem)
		want   string
	}{
		{func(*OrderItem) {}, "3 × Chicken (about 6 kg in total, weighed before it leaves, ₹500 a kg): ₹3,000"},
		{func(i *OrderItem) { i.Weighed = 5900 }, "3 × Chicken (5.9 kg weighed in total, ₹500 a kg): ₹2,950"},
		{func(i *OrderItem) { i.Qty = 1 }, "1 × Chicken (about 2 kg, weighed before it leaves, ₹500 a kg): ₹1,000"},
		{func(i *OrderItem) { i.Rate = 0 }, "3 × Chicken (each): ₹3,000"},
	} {
		x := i
		c.change(&x)
		if got := o.text(x); got != c.want {
			t.Errorf("got  %s\nwant %s", got, c.want)
		}
	}
}
