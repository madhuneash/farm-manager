package farm

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

func doseOf(t *testing.T, sv SubjectVaccines, id string) VaccineDose {
	t.Helper()
	for _, d := range sv.Doses {
		if d.VaccineID == id {
			return d
		}
	}
	t.Fatalf("%s has no %s dose: %+v", sv.Tag, id, sv.Doses)
	return VaccineDose{}
}

func subjectOf(t *testing.T, p VaccinePlan, id string) SubjectVaccines {
	t.Helper()
	for _, s := range p.Subjects {
		if s.SubjectID == id {
			return s
		}
	}
	t.Fatalf("%s not in the plan", id)
	return SubjectVaccines{}
}

// Today in the tests is 2026-06-01, the farm is in India.
func TestVaccinePlanFromBirth(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	// A heifer calf born 2026-02-01: 120 days old today, so the first FMD dose (4 months) is due today,
	// brucellosis (female calves 4 to 8 months) too, HS and BQ at 6 months later.
	calf, err := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", DOB: str("2026-02-01")}})
	if err != nil {
		t.Fatal(err)
	}
	bull, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "male", DOB: str("2026-02-01")}})
	noDOB, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female"}})
	plan, err := s.VaccinePlan(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Schedule.Country != "IN" || !plan.Schedule.Builtin {
		t.Fatalf("the Indian schedule applies: %+v", plan.Schedule.Country)
	}
	c := subjectOf(t, plan, calf.ID)
	if d := doseOf(t, c, "fmd"); d.Due != "2026-06-01" || d.Status != "due" || d.Dose != "first dose" || !strings.Contains(d.Disease, "Foot-and-mouth") {
		t.Errorf("FMD first dose: %+v", d)
	}
	if d := doseOf(t, c, "brucella"); d.Status != "due" {
		t.Errorf("brucellosis for a heifer calf: %+v", d)
	}
	if d := doseOf(t, c, "hs"); d.Due != "2026-07-31" || d.Status != "upcoming" {
		t.Errorf("HS at 6 months: %+v", d)
	}
	for _, d := range subjectOf(t, plan, bull.ID).Doses {
		if d.VaccineID == "brucella" {
			t.Error("brucellosis vaccine is for females only")
		}
	}
	if len(plan.NoBirthDate) != 1 || plan.NoBirthDate[0] != noDOB.Tag {
		t.Errorf("animals with no birth date are listed: %v", plan.NoBirthDate)
	}
	// Anthrax is only where the risk is: off until the farm turns it on.
	for _, d := range c.Doses {
		if d.VaccineID == "anthrax" {
			t.Error("risk-based vaccines start switched off")
		}
	}

	// Record the FMD dose today: next is the booster a month later, then every 6 months.
	if n, err := s.RecordVaccination(ctx, f, u, "INR", "fmd", "2026-06-01", "", "", []string{"animal|" + calf.ID, "animal|" + bull.ID}); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	plan, _ = s.VaccinePlan(ctx, f)
	if d := doseOf(t, subjectOf(t, plan, calf.ID), "fmd"); d.Dose != "booster" || d.Due != "2026-07-01" || len(d.Given) != 1 {
		t.Errorf("FMD booster: %+v", d)
	}
	now := s.Now
	s.Now = func() time.Time { return time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC) }
	s.RecordVaccination(ctx, f, u, "INR", "fmd", "2026-07-01", "", "", []string{"animal|" + calf.ID})
	s.Now = now
	plan, _ = s.VaccinePlan(ctx, f)
	if d := doseOf(t, subjectOf(t, plan, calf.ID), "fmd"); d.Dose != "repeat" || d.Due != "2026-12-28" {
		t.Errorf("FMD every 6 months: %+v", d)
	}
	// Brucellosis is once in a lifetime.
	s.RecordVaccination(ctx, f, u, "INR", "brucella", "2026-06-01", "", "", []string{"animal|" + calf.ID})
	plan, _ = s.VaccinePlan(ctx, f)
	if d := doseOf(t, subjectOf(t, plan, calf.ID), "brucella"); d.Status != "done" {
		t.Errorf("brucellosis done: %+v", d)
	}
}

func TestVaccineTimingRules(t *testing.T) {
	v := catalog.Vaccine{ID: "x", Name: "X", Disease: "X disease", FirstAge: 180, Repeat: 365, Months: []int{4, 5}}
	// Seasonal repeat: the next campaign month after 3/4 of a year.
	if d := nextDose(v, "2024-01-01", "2026-06-01", []string{"2025-04-20"}); d.Due != "2026-04-01" || d.Status != "overdue" {
		t.Errorf("seasonal repeat: %+v", d)
	}
	// A one-off dose missed long ago is "not recorded", not overdue.
	once := catalog.Vaccine{ID: "m", Name: "Marek", Disease: "Marek's", FirstAge: 1}
	if d := nextDose(once, "2025-01-01", "2026-06-01", nil); d.Status != "not_recorded" {
		t.Errorf("old one-off dose: %+v", d)
	}
	if d := nextDose(once, "2026-05-20", "2026-06-01", nil); d.Status != "overdue" {
		t.Errorf("recent one-off dose: %+v", d)
	}
	// Too old for a vaccine with an age limit.
	b := catalog.Vaccine{ID: "b", Name: "S19", Disease: "Brucellosis", FirstAge: 120, UntilAge: 240}
	if d := nextDose(b, "2025-01-01", "2026-06-01", nil); d.Status != "too_old" {
		t.Errorf("past the age limit: %+v", d)
	}
}

func TestBatchVaccinesFollowHatchDate(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	// Chicks hatched 2026-05-10 and bought 2026-05-12: the Ranikhet (LaSota) dose at day 5 is overdue,
	// Gumboro at 3 weeks (2026-05-31) is overdue too, fowl pox at 7 weeks comes within the month.
	b, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 200, StartDate: "2026-05-12", BornOn: str("2026-05-10")}})
	if err != nil {
		t.Fatal(err)
	}
	if b.BornOn == nil || *b.BornOn != "2026-05-10" {
		t.Fatalf("hatch date stored: %+v", b.BornOn)
	}
	if _, err := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 5, StartDate: "2026-05-12", BornOn: str("2026-05-20")}}); err == nil {
		t.Error("a hatch date after the start date is refused")
	}
	plan, _ := s.VaccinePlan(ctx, f)
	sv := subjectOf(t, plan, b.ID)
	if sv.BornAssumed || sv.Count != 200 {
		t.Errorf("batch subject: %+v", sv)
	}
	if d := doseOf(t, sv, "nd_lasota"); d.Due != "2026-05-15" || d.Status != "overdue" {
		t.Errorf("Ranikhet LaSota: %+v", d)
	}
	if d := doseOf(t, sv, "fowlpox"); d.Due != "2026-06-28" || d.Status != "soon" {
		t.Errorf("fowl pox: %+v", d)
	}
	// Reminders name the vaccine and the disease.
	rem, err := s.Reminders(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rem {
		if r.Kind == "vaccine_due" && r.DaysLeft < -14 {
			t.Errorf("a long-missed dose should show as due today: %+v", r)
		}
		if r.Kind == "vaccine_due" && strings.Contains(r.Title, "Ranikhet (ND) F1 or LaSota vaccine overdue for "+b.Tag) && strings.Contains(r.Title, "protects against Ranikhet disease") {
			found = true
			if r.SubjectID != b.ID || r.Level != "warn" {
				t.Errorf("reminder links to the batch: %+v", r)
			}
		}
	}
	if !found {
		t.Errorf("no vaccine reminder in %+v", rem)
	}
	// Changing the hatch date later moves the plan.
	if _, err := s.UpdateBatch(ctx, f, u, b.ID, BatchPatch{BornOn: str("")}); err != nil {
		t.Fatal(err)
	}
	plan, _ = s.VaccinePlan(ctx, f)
	if sv := subjectOf(t, plan, b.ID); !sv.BornAssumed || sv.Born != "2026-05-12" {
		t.Errorf("no hatch date: the start date is used: %+v", sv)
	}
}

func TestFarmVaccineChanges(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	if err := s.SetFarmVaccine(ctx, f, u, "anthrax", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFarmVaccine(ctx, f, u, "lsd", false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFarmVaccine(ctx, f, u, "nope", true); err != ErrNotFound {
		t.Errorf("unknown vaccine: %v", err)
	}
	own, err := s.AddFarmVaccine(ctx, f, u, "custom", catalog.Vaccine{Name: "Theileria vaccine", Disease: "Theileriosis", Controls: "Tick fever", Species: []string{"cow", "zebra"}, FirstAge: 90})
	if err != nil {
		t.Fatal(err)
	}
	if len(own.Species) != 1 || !own.Enabled {
		t.Errorf("unknown species dropped, own vaccines start on: %+v", own)
	}
	sug, _ := s.AddFarmVaccine(ctx, f, u, "agent", catalog.Vaccine{Name: "Suggested", Disease: "Something", Species: []string{"cow"}, FirstAge: 30})
	if sug.Enabled || sug.Status != "suggested" {
		t.Errorf("agent suggestions wait for a manager: %+v", sug)
	}
	if _, err := s.AddFarmVaccine(ctx, f, u, "custom", catalog.Vaccine{Name: "Bad", Disease: "Bad", Species: []string{"cow"}, FirstAge: 0}); err == nil {
		t.Error("a first age is required")
	}
	_, list, _ := s.FarmVaccines(ctx, f)
	state := map[string]bool{}
	for _, v := range list {
		state[v.ID] = v.Enabled
	}
	if !state["anthrax"] || state["lsd"] || !state[own.ID] || state[sug.ID] {
		t.Errorf("farm changes: %v", state)
	}
	s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", DOB: str("2026-02-01")}})
	plan, _ := s.VaccinePlan(ctx, f)
	ids := map[string]bool{}
	for _, d := range plan.Subjects[0].Doses {
		ids[d.VaccineID] = true
	}
	if !ids["anthrax"] || ids["lsd"] || !ids[own.ID] || ids[sug.ID] {
		t.Errorf("plan uses the farm's changes: %v", ids)
	}
	if err := s.RemoveFarmVaccine(ctx, f, u, "fmd"); err != ErrNotFound {
		t.Errorf("built-in vaccines can't be removed, only turned off: %v", err)
	}
	if err := s.RemoveFarmVaccine(ctx, f, u, own.ID); err != nil {
		t.Error(err)
	}
}

func TestSpreadSigns(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	var goats []Animal
	for i := 0; i < 6; i++ {
		g, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "goat", Sex: "female"}})
		goats = append(goats, g)
	}
	// One death is a loss, not a pattern.
	rec := func(e Event) {
		t.Helper()
		if _, err := s.RecordEvent(ctx, f, u, "INR", e); err != nil {
			t.Fatal(err)
		}
	}
	rec(Event{SubjectType: "animal", SubjectID: goats[0].ID, Type: "death", Date: "2026-05-30"})
	signs, _ := s.SpreadSigns(ctx, f)
	if len(signs) != 0 {
		t.Fatalf("one death: %+v", signs)
	}
	// A second death and a sick goat within the week: possible spread.
	rec(Event{SubjectType: "animal", SubjectID: goats[1].ID, Type: "treatment", Date: "2026-05-31", Data: map[string]any{"notes": "fever"}})
	rec(Event{SubjectType: "animal", SubjectID: goats[2].ID, Type: "death", Date: "2026-06-01"})
	signs, _ = s.SpreadSigns(ctx, f)
	if len(signs) != 1 || signs[0].Level != "alert" || !strings.Contains(signs[0].Summary, "2 deaths and 1 animal sick or treated") {
		t.Fatalf("goat signs: %+v", signs)
	}
	// Poultry batch: 6 deaths of 200 this week.
	b, _ := s.CreateBatch(ctx, f, u, "INR", NewBatch{Batch: Batch{SpeciesID: "chicken", LiveCount: 200, StartDate: "2026-04-01"}})
	rec(Event{SubjectType: "batch", SubjectID: b.ID, Type: "death", Date: "2026-05-29", Data: map[string]any{"count": 2}})
	rec(Event{SubjectType: "batch", SubjectID: b.ID, Type: "death", Date: "2026-05-31", Data: map[string]any{"count": 4}})
	alerts, err := s.DiseaseAlerts(ctx, f, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(alerts) != 2 {
		t.Fatalf("two signs: %+v", alerts)
	}
	var flock DiseaseAlert
	for _, a := range alerts {
		if a.Place != "Your farm" {
			flock = a
		}
	}
	if flock.Level != "alert" || !strings.Contains(flock.Summary, "6 deaths") || !strings.Contains(flock.Advice, "notifiable") {
		t.Errorf("flock sign: %+v", flock)
	}
	// Dismissed signs stay hidden until they change.
	if err := s.DismissAlert(ctx, f, u, flock.Key); err != nil {
		t.Fatal(err)
	}
	alerts, _ = s.DiseaseAlerts(ctx, f, false)
	if len(alerts) != 1 {
		t.Errorf("dismissed sign hidden: %+v", alerts)
	}
	rec(Event{SubjectType: "batch", SubjectID: b.ID, Type: "death", Date: "2026-06-01", Data: map[string]any{"count": 3}})
	alerts, _ = s.DiseaseAlerts(ctx, f, false)
	if len(alerts) != 2 {
		t.Errorf("more deaths bring it back: %+v", alerts)
	}
}

func TestOutbreakWatchStore(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	g, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "goat", Sex: "female", DOB: str("2025-01-01")}})
	g2, _ := s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "goat", Sex: "female", DOB: str("2025-01-01")}})
	s.RecordVaccination(ctx, f, u, "INR", "ppr", "2026-01-10", "", "", []string{"animal|" + g2.ID})

	night := time.Date(2026, 6, 1, 2, 0, 0, 0, time.UTC)
	ids, err := s.FarmsDueForCheck(ctx, night)
	if err != nil || len(ids) != 1 {
		t.Fatalf("farm with animals is due: %v %v", ids, err)
	}
	run, err := s.StartWatch(ctx, f, u)
	if err != nil {
		t.Fatal(err)
	}
	if ids, _ := s.FarmsDueForCheck(ctx, night); len(ids) != 0 {
		t.Errorf("checked since last night: %v", ids)
	}
	if _, err := s.StartWatch(ctx, f, u); err == nil {
		t.Error("only one check at a time")
	}
	found := []WatchFinding{{Disease: "PPR", Species: []string{"goat", "unicorn"}, Level: "alert", Place: "Coimbatore district", Scope: "district",
		ReportedOn: "2026-05-25", Summary: "Outbreak in two villages", Advice: "Vaccinate goats", VaccineIDs: []string{"ppr", "made_up"},
		Sources: []AlertSource{{Title: "Dept", URL: "https://example.gov/ppr"}, {Title: "bad", URL: "javascript:alert(1)"}}}}
	if err := s.FinishWatch(ctx, f, run.ID, "Checked the state department", []AlertSource{{Title: "Dept", URL: "https://example.gov"}}, found, ""); err != nil {
		t.Fatal(err)
	}
	alerts, _ := s.DiseaseAlerts(ctx, f, false)
	if len(alerts) != 1 {
		t.Fatalf("one outbreak: %+v", alerts)
	}
	a := alerts[0]
	if len(a.Species) != 1 || len(a.Sources) != 1 || len(a.VaccineIDs) != 1 {
		t.Errorf("unknown species, vaccines and bad links dropped: %+v", a)
	}
	if len(a.Unprotected) != 1 || a.Unprotected[0] != g.Tag {
		t.Errorf("the unvaccinated goat is listed: %v", a.Unprotected)
	}
	if !strings.Contains(a.Headline(), "PPR reported in Coimbatore district (25 May): 1 of your animals") {
		t.Errorf("headline: %s", a.Headline())
	}
	// Found again: updated, not repeated, and it keeps the day it was first published.
	run2, _ := s.StartWatch(ctx, f, u)
	found[0].ReportedOn = "2026-05-30"
	s.FinishWatch(ctx, f, run2.ID, "again", nil, found, "")
	alerts, _ = s.DiseaseAlerts(ctx, f, false)
	if len(alerts) != 1 || alerts[0].ReportedOn != "2026-05-25" || alerts[0].UpdatedAt == "" || alerts[0].Key != a.Key {
		t.Errorf("updated alert: %+v", alerts)
	}
	last, _ := s.LastWatch(ctx, f)
	if last == nil || last.Status != "done" || last.Summary != "again" {
		t.Errorf("last check: %+v", last)
	}
	rem, _ := s.Reminders(ctx, f)
	hit := false
	for _, r := range rem {
		if r.Kind == "disease" && strings.Contains(r.Title, "PPR") {
			hit = true
		}
	}
	if !hit {
		t.Error("outbreak shows in reminders")
	}
	// A failed check is recorded.
	run3, _ := s.StartWatch(ctx, f, u)
	s.FinishWatch(ctx, f, run3.ID, "", nil, nil, "agent down")
	if last, _ := s.LastWatch(ctx, f); last.Status != "failed" || last.Error != "agent down" {
		t.Errorf("failed check: %+v", last)
	}
}

func TestBenefitsStore(t *testing.T) {
	s, f, u := setup(t) // today is 2026-06-01
	ctx := context.Background()
	s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "goat", Sex: "female", DOB: str("2025-01-01")}})
	run, err := s.StartWatch(ctx, f, u)
	if err != nil {
		t.Fatal(err)
	}
	src := []AlertSource{{Title: "District", URL: "https://example.gov/camp"}}
	found := []BenefitFinding{
		{Title: "Free PPR vaccination camp", Kind: "vaccination_camp", Species: []string{"goat", "unicorn"}, Place: "Coimbatore",
			StartsOn: "2026-06-05", EndsOn: "2026-06-20", ReportedOn: "2026-05-28", Summary: "Goats over 4 months", HowTo: "Go to the dispensary", Sources: src},
		{Title: "Livestock insurance scheme", Kind: "made_up", Deadline: "2026-06-04", Sources: src},
		{Title: "Old fodder seed handout", Kind: "input_supply", EndsOn: "2026-05-01", Sources: src},
		{Title: "No source scheme", Kind: "scheme"},
	}
	if err := s.SaveBenefits(ctx, f, run.ID, "Found two", found, ""); err != nil {
		t.Fatal(err)
	}
	items, err := s.Benefits(ctx, f, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("expired and unsourced items left out: %+v", items)
	}
	// Running or closing soonest first: the insurance deadline is this week, the camp starts later.
	if items[0].Title != "Livestock insurance scheme" || items[0].Kind != "other" {
		t.Errorf("first: %+v", items[0])
	}
	camp := items[1]
	if len(camp.Species) != 1 || camp.Headline("2026-06-01") != "Free PPR vaccination camp (Coimbatore): from 5 Jun to 20 Jun" {
		t.Errorf("camp: %+v %q", camp, camp.Headline("2026-06-01"))
	}
	if got := items[0].Headline("2026-06-01"); got != "Livestock insurance scheme, apply by 4 Jun" {
		t.Errorf("insurance headline %q", got)
	}
	last, _ := s.LastWatch(ctx, f)
	if last.BenefitsSummary != "Found two" || last.Status != "pending" {
		t.Errorf("run keeps going until the disease part is done: %+v", last)
	}
	rem, _ := s.Reminders(ctx, f)
	n := 0
	for _, r := range rem {
		if r.Kind == "benefit" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("both new items on the dashboard, got %d", n)
	}
	// Dismissed for good: finding the same camp again does not bring it back.
	if err := s.DismissBenefit(ctx, f, u, camp.Key); err != nil {
		t.Fatal(err)
	}
	if items, _ := s.Benefits(ctx, f, false); len(items) != 1 {
		t.Errorf("dismissed: %+v", items)
	}
	found[0].ReportedOn = "2026-05-31"
	s.SaveBenefits(ctx, f, run.ID, "again", found[:1], "")
	if items, _ := s.Benefits(ctx, f, false); len(items) != 1 {
		t.Errorf("the same camp came back: %+v", items)
	}
	// A failure is kept on the run.
	s.SaveBenefits(ctx, f, run.ID, "", nil, "agent down")
	if last, _ := s.LastWatch(ctx, f); last.BenefitsError != "agent down" {
		t.Errorf("failure: %+v", last)
	}
}

func TestLastScheduled(t *testing.T) {
	loc := time.Local
	at := func(h, m int) time.Time { return time.Date(2026, 6, 1, h, m, 0, 0, loc) }
	if got, _ := LastScheduled(at(1, 30), "02:00"); !got.Equal(time.Date(2026, 5, 31, 2, 0, 0, 0, loc)) {
		t.Errorf("before 2 am: %v", got)
	}
	if got, _ := LastScheduled(at(9, 0), "02:00"); !got.Equal(at(2, 0)) {
		t.Errorf("after 2 am: %v", got)
	}
	if _, err := LastScheduled(at(9, 0), "2am"); err == nil {
		t.Error("bad time accepted")
	}
}

func TestFindingKeyIgnoresWording(t *testing.T) {
	a := findingKey("watch", "Lumpy skin disease (LSD)", "Tamil Nadu statewide, worst impact reported in Madurai district")
	b := findingKey("watch", "Lumpy skin disease", "Tamil Nadu statewide; worst impact reported in Madurai district")
	if a != b {
		t.Errorf("%q != %q", a, b)
	}
	if findingKey("watch", "PPR", "Coimbatore district (district-wide drive)") != findingKey("watch", "PPR", "Coimbatore district") {
		t.Error("bracketed note should not matter")
	}
	if findingKey("watch", "Avian influenza", "Coimbatore district") == findingKey("watch", "Avian influenza", "Cuddalore district") {
		t.Error("different places stay apart")
	}
}

func TestRekeyMergesOldDuplicates(t *testing.T) {
	s, f, u := setup(t)
	ctx := context.Background()
	s.CreateAnimal(ctx, f, u, "INR", NewAnimal{Animal: Animal{SpeciesID: "cow", Sex: "female", DOB: str("2024-01-01")}})
	for i, place := range []string{"Tamil Nadu statewide, worst in Madurai", "Tamil Nadu statewide; worst in Madurai"} {
		if _, err := s.DB.Exec(`INSERT INTO disease_alerts(id,farm_id,origin,key,disease,species,level,place,scope,reported_on,summary,advice,sources,found_at,updated_at)
			VALUES (?,?,'watch',?,'Lumpy skin disease','["cow"]','warn',?,'state','2026-05-20','','','{}','now',?)`,
			NewID(), f, "watch|lumpy skin disease|"+strings.ToLower(place), place, []string{"a", "b"}[i]); err != nil {
			t.Fatal(err)
		}
	}
	run, _ := s.StartWatch(ctx, f, u)
	if err := s.FinishWatch(ctx, f, run.ID, "ok", nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	alerts, _ := s.DiseaseAlerts(ctx, f, false)
	if len(alerts) != 1 {
		t.Errorf("old duplicates merged: %d", len(alerts))
	}
}
