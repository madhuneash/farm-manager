package farm

import (
	"context"
	"errors"
	"testing"
)

// A medicine with no name can't hold back milk, eggs or meat, so the app asks first.
func TestAsksWhenNoMedicineIsNamed(t *testing.T) {
	s, f, u := setup(t)
	a, err := s.CreateAnimal(context.Background(), f, u, "GBP", NewAnimal{Animal: Animal{SpeciesID: "sheep", Sex: "male"}})
	if err != nil {
		t.Fatal(err)
	}
	give := func(data map[string]any) error {
		_, err := s.RecordEvent(WithQuestions(context.Background(), nil), f, u, "GBP", Event{SubjectType: "animal", SubjectID: a.ID, Type: "deworming", Date: s.Today(f), Data: data})
		return err
	}
	var q *Unsure
	if err := give(map[string]any{}); !errors.As(err, &q) {
		t.Fatal("no name:", err)
	}
	if err := give(map[string]any{"product_name": "Ivermectin"}); err != nil {
		t.Fatal("named:", err)
	}
}

// A crop that is only planned can't have been harvested yet, so the app asks.
func TestAsksAboutAHarvestFromAnUnsownPlot(t *testing.T) {
	s, f, u := setup(t)
	p, err := s.CreatePlot(context.Background(), f, u, Plot{Name: "Lower strip", AreaM2: 2000, CropID: "carrot", CropName: "Carrot", Status: "planned", Irrigation: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	l := PlotLog{PlotID: p.ID, Type: "harvest", Data: map[string]any{"qty_kg": 40.0}}
	var q *Unsure
	if _, err = s.AddPlotLog(WithQuestions(context.Background(), nil), f, u, "GBP", l); !errors.As(err, &q) {
		t.Fatal("not asked:", err)
	}
	if _, err = s.AddPlotLog(WithQuestions(context.Background(), []string{q.Code}), f, u, "GBP", l); err != nil {
		t.Fatal("after yes:", err)
	}
}

// An animal still in a medicine's waiting time may leave for someone's table only after a yes.
func TestAsksBeforeSellingDuringAMedicinesWait(t *testing.T) {
	s, f, u := setup(t)
	ctx := WithQuestions(context.Background(), nil)
	for _, c := range []struct {
		species string
		asks    bool
	}{{"sheep", true}, {"dog", false}} {
		a, err := s.CreateAnimal(context.Background(), f, u, "GBP", NewAnimal{Animal: Animal{SpeciesID: c.species, Sex: "male"}})
		if err != nil {
			t.Fatal(err)
		}
		e := Event{SubjectType: "animal", SubjectID: a.ID, Type: "deworming", Date: s.Today(f), Data: map[string]any{"product_name": "Ivermectin", "wait_meat": 14.0}}
		if _, err := s.RecordEvent(ctx, f, u, "GBP", e); err != nil {
			t.Fatal(err)
		}
		e.Type, e.Data = "sale", map[string]any{"price_minor": 18000.0}
		_, err = s.RecordEvent(ctx, f, u, "GBP", e)
		var q *Unsure
		if errors.As(err, &q) != c.asks {
			t.Fatal(c.species, err)
		}
	}
}

// Ninety tonnes of onions from 0.4 hectares is a slip of the finger, and so is one more tonne on a full year's harvest.
func TestAsksAboutMoreThanAPlotCanGive(t *testing.T) {
	s, f, u := setup(t)
	sown := addDays(s.Today(f), -90)
	p, err := s.CreatePlot(context.Background(), f, u, Plot{Name: "West", AreaM2: 4000, CropID: "onion", CropName: "Onion", Status: "growing", PlantedOn: &sown, Irrigation: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		kg   float64
		asks bool
	}{{90000, true}, {12000, false}, {50000, true}} {
		_, err := s.AddPlotLog(WithQuestions(context.Background(), nil), f, u, "GBP", PlotLog{PlotID: p.ID, Type: "harvest", Data: map[string]any{"qty_kg": c.kg}})
		var q *Unsure
		if errors.As(err, &q) != c.asks {
			t.Fatal(c.kg, err)
		}
	}
}
