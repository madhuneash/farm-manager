package farm

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/weather"
)

func TestYoungOnesNeedLessRoom(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	today := s.today(f)
	shed, err := s.CreateLocation(ctx, f, u, Location{Kind: "shed", SpeciesID: "chicken", LengthM: 2, WidthM: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", Purpose: "layer", Stage: "growing", LocationID: &shed.ID, StartDate: addDays(today, -10), LiveCount: shed.Fits * 2}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetLocation(ctx, f, shed.ID); got.State != "room" || got.Count != shed.Fits*2 || got.Need >= shed.Fits {
		t.Errorf("chicks: %+v", got)
	}
	if _, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", Purpose: "layer", Stage: "growing", LocationID: &shed.ID, StartDate: addDays(today, -300), LiveCount: shed.Fits}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetLocation(ctx, f, shed.ID); got.State != "over" {
		t.Errorf("hens and chicks: %+v", got)
	}
}

func TestCageTiers(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	l, err := s.CreateLocation(ctx, f, u, Location{Kind: "cage", SpeciesID: "quail", System: "cages", LengthM: 2, WidthM: 1})
	if err != nil {
		t.Fatal(err)
	}
	usual := l.Fits
	l.Tiers = 1
	if l, err = s.UpdateLocation(ctx, f, u, l.ID, l); err != nil || l.Tiers != 1 || l.Fits >= usual || l.Fits < usual/3-1 {
		t.Errorf("one tier %d, usually %d, %v", l.Fits, usual, err)
	}
	l.Tiers = 11
	if _, err = s.UpdateLocation(ctx, f, u, l.ID, l); err == nil {
		t.Error("11 tiers were taken")
	}
}

func TestMarekIsNotChasedLater(t *testing.T) {
	var v catalog.Vaccine
	for _, x := range catalog.VaccineSchedule("IN", "").Vaccines {
		if x.ID == "marek" {
			v = x
		}
	}
	if d := nextDose(v, "2026-12-01", "2026-12-03", nil); d.Status != "overdue" {
		t.Errorf("at two days: %s", d.Status)
	}
	if d := nextDose(v, "2026-12-01", "2026-12-29", nil); d.Status != "not_recorded" {
		t.Errorf("at four weeks: %s", d.Status)
	}
}

func TestOneWateringReminderForAField(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	today := s.today(f)
	lat, lon := 11.0, 77.0
	if _, err := s.SetLand(ctx, f, u, Land{TotalAreaM2: 20000, AreaUnit: "acre", Latitude: &lat, Longitude: &lon, Soil: "loam"}); err != nil {
		t.Fatal(err)
	}
	s.Weather = weather.New()
	sum := &weather.Summary{Latitude: lat, Longitude: lon, Today: today, FetchedAt: time.Now().UTC().Format(time.RFC3339)}
	for i := -14; i < 7; i++ {
		d := weather.Day{Date: addDays(today, i), TMaxC: 36, TMinC: 25, ET0MM: 6}
		if i < 0 {
			sum.Past = append(sum.Past, d)
		} else {
			sum.Forecast = append(sum.Forecast, d)
		}
	}
	s.Weather.Put(lat, lon, sum)
	on := addDays(today, -40)
	p, err := s.CreatePlot(ctx, f, u, Plot{Name: "Mixed field", AreaM2: 4000, CropID: "chilli", PlantedOn: &on, Status: "growing", Irrigation: "drip"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"onion", "tomato"} {
		if _, err := s.AddPlotCrop(ctx, f, u, p.ID, PlotCrop{CropID: c, ShareM2: 1000, PlantedOn: &on, Status: "growing"}); err != nil {
			t.Fatal(err)
		}
	}
	list, err := s.Reminders(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range list {
		if r.Kind == "water_due" && r.SubjectID == p.ID {
			n++
			if !strings.Contains(r.Title, "Mixed field") || !strings.Contains(r.Detail, "litres, ") {
				t.Errorf("%q %q", r.Title, r.Detail)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d reminders to water one field", n)
	}
}

func TestTheOnlyBuckIsKeptToBreed(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	today := s.today(f)
	dob := addDays(today, -900)
	add := func() string {
		a, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "goat", Sex: "male", DOB: &dob, Source: "bought"}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.RecordEvent(ctx, f, u, "INR", Event{SubjectType: "animal", SubjectID: a.ID, Type: "weigh", Date: today, Data: map[string]any{"weight_kg": 45.0}}); err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	add()
	if l, err := s.TimeToSell(ctx, f, "INR"); err != nil || len(l) != 0 {
		t.Errorf("one buck: %+v %v", l, err)
	}
	add()
	if l, _ := s.TimeToSell(ctx, f, "INR"); len(l) != 2 {
		t.Errorf("two bucks: %d", len(l))
	}
}
