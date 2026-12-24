package farm

import (
	"math"
	"testing"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

func TestBreedingPlanEveryKind(t *testing.T) {
	for _, k := range catalog.Breeding().Kinds {
		if _, ok := catalog.Get(k.Species); !ok {
			t.Fatalf("%s: unknown species", k.ID)
		}
		for _, way := range []string{k.ParentWay, k.GrowWay} {
			if w, ok := catalog.GetHousing(k.Species, way); !ok || w.ID != way {
				t.Errorf("%s: no housing %q", k.ID, way)
			}
		}
		last := 0
		for _, n := range []int{1, 7, 20, 100, 1000} {
			p, err := WorkOutBreeding(BreedingInput{Kind: k.ID, SellMonth: n, FeedRate: 3000})
			if err != nil {
				t.Fatal(k.ID, err)
			}
			// Work forwards again from the parents: they must give what was asked for.
			in, live := p.Input, 1-p.Input.LossPct/100
			born := float64(p.Parents.Females) * in.LittersYear * in.YoungBorn / 12
			if p.Hatching {
				born = float64(p.Parents.Females) * in.EggsYear / 12 * k.GoodEggsPct / 100 * in.HatchPct / 100
			}
			if born*live < float64(n) || p.Parents.CanSell < n || p.Parents.Females < last {
				t.Errorf("%s %d: %d mothers give %.1f young, can sell %d", k.ID, n, p.Parents.Females, born, p.Parents.CanSell)
			}
			last = p.Parents.Females
			if p.Parents.Males*in.FemalesPerMale < p.Parents.Females || float64(p.Cycle.YoungMonth)*live < float64(n) {
				t.Errorf("%s %d: %+v %+v", k.ID, n, p.Parents, p.Cycle)
			}
			if p.Hatching && (p.Cycle.EggsMonth < p.Cycle.YoungMonth || p.Cycle.IncubatorEggs < p.Cycle.EggsWeek*k.CarryDays/7) {
				t.Errorf("%s %d: eggs %+v", k.ID, n, p.Cycle)
			}
			// The chart ends at the plan's own steady figures.
			end := p.Months[len(p.Months)-1]
			if end.Sold != n || p.Months[0].Sold != 0 {
				t.Errorf("%s %d: sells %d in month %d", k.ID, n, end.Sold, end.Month)
			}
			if math.Abs(end.FeedKg-p.Totals.FeedKgMonth) > 0.02*p.Totals.FeedKgMonth+0.2 {
				t.Errorf("%s %d: feed %.1f in the chart, %.1f in the totals", k.ID, n, end.FeedKg, p.Totals.FeedKgMonth)
			}
			sum := p.Totals.ParentsKg
			for i, s := range p.Stages {
				sum += s.MonthKg
				if s.ToDays <= s.FromDays || i > 0 && s.FromDays != p.Stages[i-1].ToDays {
					t.Errorf("%s: stages %+v", k.ID, p.Stages)
				}
			}
			if math.Abs(sum-p.Totals.FeedKgMonth) > 0.5 || p.Totals.FeedCostMonth <= 0 || p.Totals.CoveredM2 <= 0 {
				t.Errorf("%s %d: totals %+v, stages add up to %.1f", k.ID, n, p.Totals, sum)
			}
		}
	}
}

// The farmer's own example: 20 country chickens a month, sold at 6 months, five hens to a cock.
func TestBreedingPlanCountryChicken(t *testing.T) {
	p, err := WorkOutBreeding(BreedingInput{Kind: "chicken", SellMonth: 20})
	if err != nil {
		t.Fatal(err)
	}
	if p.Input.SaleDays != 182 || p.Parents.Sets != 2 || p.Parents.Females != 10 || p.Parents.Males != 2 || p.Cycle.EggsWeek < 7 || p.Cycle.EggsWeek > 10 || p.Totals.FullMonth != 8 {
		t.Errorf("%+v %+v %+v", p.Parents, p.Cycle, p.Totals)
	}
	better, _ := WorkOutBreeding(BreedingInput{Kind: "chicken", SellMonth: 20, EggsYear: 100, HatchPct: 85, LossPct: 5})
	if better.Parents.Needed >= p.Parents.Needed/2 || better.Cycle.EggsMonth >= p.Cycle.EggsMonth {
		t.Errorf("better hens: %+v", better.Parents)
	}
	for _, bad := range []BreedingInput{{Kind: "chicken"}, {Kind: "dragon", SellMonth: 5}, {Kind: "chicken", SellMonth: 5, FemalesPerMale: 40}, {Kind: "chicken", SellMonth: 5, SaleDays: 5}, {Kind: "chicken", SellMonth: 5, HatchPct: 200},
		{Kind: "chicken", SellMonth: 5, LossPct: 99}, {Kind: "chicken", SellMonth: 5, EggsYear: math.NaN()}, {Kind: "goat", SellMonth: 5, LittersYear: 0.3, YoungBorn: 0.5, LossPct: 80}, {Kind: "chicken", SellMonth: 5, FeedRate: -1}} {
		if _, err := WorkOutBreeding(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}
