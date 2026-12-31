package shop

import (
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/farm"
)

func (r *rig) plot(crop, cat string) farm.Plot {
	r.Helper()
	p, err := r.s.Farms.CreatePlot(r.ctx, "f1", "u1", farm.Plot{Name: "East", AreaM2: 100, CropID: "custom", CropName: crop, CropInfo: &catalog.CropInfo{Name: crop, Category: cat}})
	r.must(err)
	return p
}

func TestPlantSales(t *testing.T) {
	r := newRig(t)
	p := r.plot("Coconut", "plantation")
	got, err := r.s.PlantSales(r.ctx, "f1", p.ID, "")
	r.must(err)
	by := map[string]Choice{}
	for _, c := range got.Choices {
		by[c.Name] = c
	}
	if c := by["Coconut"]; got.Choices[0].Name != "Coconut" || c.ByHand || c.Sold[0] != (SoldUnit{Label: "each", Unit: "g", Qty: 600}) || c.Title != "Coconut" || c.Usual == nil || c.Usual.Days != 60 {
		t.Errorf("nuts come from the logged harvest: %+v", c)
	}
	if c := by["Coir pith"]; !c.ByHand || c.Category != "compost" || c.Needs == "" || c.Sold[0] != (SoldUnit{Label: "5 kg", Unit: "g", Qty: 5000}) || c.Sold[2] != (SoldUnit{Label: "block", Unit: "piece", Qty: 1}) || c.Usual != nil || c.Title != "Coconut, coir pith" {
		t.Errorf("coir is counted by hand: %+v", c)
	}
	if got.Status != "" {
		t.Errorf("never asked: %q", got.Status)
	}
	if o, _ := r.s.PlantSales(r.ctx, "f1", r.plot("Orchid", "flower").ID, ""); !o.Choices[0].ByHand || o.Choices[0].Sold[0] != (SoldUnit{Label: "stem", Unit: "piece", Qty: 1}) || o.Choices[0].Usual == nil {
		t.Errorf("stems are counted: %+v", o.Choices[0])
	}
	if o, _ := r.s.PlantSales(r.ctx, "f1", r.plot("Spinach", "vegetable").ID, ""); o.Choices[0].Title != "Spinach, whole plants" || o.Choices[0].ByHand {
		t.Errorf("spinach: %+v", o.Choices[0])
	}
	if o, _ := r.s.PlantSales(r.ctx, "f1", r.plot("Casuarina", "timber").ID, ""); o.Choices[0].Usual != nil || o.Choices[0].Title != "Casuarina, timber logs" || o.Choices[0].Sold[0].Qty != 1_000_000 {
		t.Errorf("timber doesn't go off: %+v", o.Choices[0])
	}
	if _, err := r.s.PlantSales(r.ctx, "f2", p.ID, ""); err == nil {
		t.Error("another farm's plot was shown")
	}
}

func TestPlantIsLookedUpOnce(t *testing.T) {
	r := newRig(t)
	p, other := r.plot("Coconut", "plantation"), r.plot("Coconut", "plantation")
	look := func(id string, again bool) (string, bool) {
		key, req, start, err := r.s.StartLook(r.ctx, "f1", id, "", again)
		r.must(err)
		if req.Name != "Coconut" {
			t.Errorf("asked about %q", req.Name)
		}
		return key, start
	}
	status := func() PlantSales {
		v, err := r.s.PlantSales(r.ctx, "f1", other.ID, "")
		r.must(err)
		return v
	}
	key, start := look(p.ID, false)
	if _, twice := look(other.ID, true); !start || twice || status().Status != "looking" {
		t.Fatal("two searches for one plant at a time")
	}
	r.must(r.s.FinishLook(r.ctx, "f1", key, agent.ProduceResult{Found: true, Items: catalog.CleanProduce([]catalog.Produce{{Name: "Coir mats", Category: "other", Units: []catalog.SoldAs{{Label: "each"}}}}), Sources: []agent.Source{{Title: "a", URL: "https://example.org"}}}, ""))
	v := status()
	if v.Status != "done" || v.Choices[0].Name != "Coconut" || v.Choices[1].Name != "Coir mats" || !v.Choices[1].Found || v.Choices[0].Found || len(v.Sources) != 1 {
		t.Fatalf("the answer isn't kept: %+v", v)
	}
	if _, start := look(p.ID, false); start {
		t.Error("looked up again without being asked")
	}
	if _, start := look(p.ID, true); !start {
		t.Error("couldn't look again")
	}
	r.must(r.s.FinishLook(r.ctx, "f1", key, agent.ProduceResult{}, "no answer"))
	if v = status(); v.Status != "failed" || v.Error != "no answer" || v.Choices[1].Name != "Coir mats" {
		t.Errorf("a failure lost the earlier answer: %+v", v)
	}
	look(p.ID, true)
	now := r.s.Now()
	r.s.Now = func() time.Time { return now.Add(2 * time.Hour) }
	if v = status(); v.Status != "failed" {
		t.Errorf("a broken-off search still runs: %q", v.Status)
	}
	if _, start := look(p.ID, false); !start {
		t.Error("a broken-off search can't be started again")
	}
}
