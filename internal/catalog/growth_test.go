package catalog

import "testing"

func TestGrowthPlans(t *testing.T) {
	p, ok := Growth("chicken", "breeder")
	if !ok || p.Stages[0].ID != "chick" {
		t.Fatalf("breeder plan: %+v", p)
	}
	now, next := p.StageAt(70) // 10 weeks
	if now.ID != "grower" || next == nil || next.ID != "prelay" || next.FromDays != 126 {
		t.Errorf("10 weeks: %v then %v", now, next)
	}
	if b, _ := Growth("chicken", "broiler"); b.Stages[1].ID != "starter" {
		t.Errorf("broiler plan: %+v", b)
	}
	if now, next := p.StageAt(500); now.ID != "laying" || next != nil {
		t.Errorf("old hens: %v %v", now, next)
	}
	// Every livestock species with an age has a plan, ages ascend and every stage names a feed.
	for _, sp := range []string{"cow", "buffalo", "goat", "sheep", "pig", "horse", "rabbit", "dog", "duck", "quail"} {
		g, ok := Growth(sp, "")
		if !ok || len(g.Stages) < 2 {
			t.Errorf("%s: no plan", sp)
			continue
		}
		for i, st := range g.Stages {
			if st.Feed == "" || (i > 0 && st.FromDays <= g.Stages[i-1].FromDays) {
				t.Errorf("%s stage %d: %+v", sp, i, st)
			}
		}
	}
	f, ok := Growth("nile_tilapia", "")
	if !ok || !f.FromStage || f.Stages[0].ID != "fry" || f.Stages[1].FromDays != 30 || f.Stages[1].Feed == "" {
		t.Errorf("tilapia: %+v", f)
	}
	if f.Index("fingerling") != 1 || f.Index("nope") != -1 {
		t.Errorf("index")
	}
}
