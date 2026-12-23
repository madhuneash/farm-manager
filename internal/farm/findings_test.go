package farm

import (
	"context"
	"testing"
	"time"
)

var src = []AlertSource{{Title: "News", URL: "https://example.org/news"}}

func TestSameOutbreakInOtherWords(t *testing.T) {
	flu := "Bird flu / Highly pathogenic avian influenza H5N1 (confirmed)"
	for _, c := range []struct {
		d1, p1, r1, d2, p2, r2 string
		want                   bool
	}{
		{flu, "Seaside district, Tamil Nadu (Northfield taluk)", "2026-11-14", "Avian influenza (H5N1), confirmed", "Seaside district (two villages)", "2026-11-13", true},
		{flu, "Seaside district", "2026-11-14", flu, "Riverbend district (neighbours Hillview)", "2026-11-28", false},
		{flu, "Lakeside district", "2026-12-03", "Ranikhet disease (Newcastle disease)", "Lakeside district", "2026-12-03", false},
		{flu, "Hillview district", "2026-11-01", flu, "Hillview district", "2026-12-12", false}, // weeks later: a new outbreak
		{flu, "Hillview district", "2026-12-12", flu, "Hillview", "", true},
		{"PPR", "Salem district", "", "Peste des petits ruminants (goat plague)", "Salem", "", true},
	} {
		if got := sameOutbreak(c.d1, c.p1, c.r1, c.d2, c.p2, c.r2); got != c.want {
			t.Errorf("%s in %s / %s in %s: same = %v", c.d1, c.p1, c.d2, c.p2, got)
		}
	}
}

func TestSameHelpInOtherWords(t *testing.T) {
	for _, c := range []struct {
		a, b helpID
		want bool
	}{
		{helpID{"Kisan Credit Card (KCC) for poultry farmers", "loan", "Hillview district", ""}, helpID{"Kisan Credit Card (KCC) for poultry rearing", "loan", "Bank branches in Hillview", ""}, true},
		{helpID{"Kisan Credit Card (KCC) for poultry farmers", "loan", "", ""}, helpID{"Kisan Credit Card (KCC) for poultry farmers - 7% interest, up to Rs 5 lakh", "loan", "", ""}, true},
		{helpID{"Tamil Nadu 50% subsidy for establishing a small-scale country chicken farm unit (250 birds/unit)", "subsidy", "", ""},
			helpID{"TN 50% subsidy for small-scale country chicken farm unit (250 birds/unit), 2026-27", "subsidy", "", ""}, true},
		{helpID{"Free FMD vaccination camp", "vaccination_camp", "Hillview district", ""}, helpID{"Free PPR vaccination camp", "vaccination_camp", "Hillview district", ""}, false},
		{helpID{"Free FMD vaccination camp", "vaccination_camp", "Hillview district", ""}, helpID{"Free FMD vaccination camp", "vaccination_camp", "Salem district", ""}, false},
		{helpID{"FMD vaccination round 5", "vaccination_camp", "Hillview", ""}, helpID{"FMD vaccination round 6", "vaccination_camp", "Hillview", ""}, false},
		{helpID{"Chicken unit subsidy 2026-27", "subsidy", "", ""}, helpID{"Chicken unit subsidy 2027-28", "subsidy", "", ""}, false},
		{helpID{"Free mobile veterinary service (dial 1962)", "other", "Hillview", ""}, helpID{"Bird flu (H5N1) response: free vet inspection and sample testing", "other", "Hillview", ""}, false},
		{helpID{"National Livestock Mission subsidy for goat farms", "subsidy", "", ""}, helpID{"National Livestock Mission subsidy for poultry farms", "subsidy", "", ""}, false},
		{helpID{"Subsidy for chicken feed", "subsidy", "", ""}, helpID{"Subsidy for chicken shed", "subsidy", "", ""}, false},
	} {
		if got := sameHelp(c.a, c.b); got != c.want {
			t.Errorf("%q / %q: same = %v", c.a.title, c.b.title, got)
		}
	}
}

// The same news on later nights, reworded, stays one alert: same key, first published date, still hidden once hidden.
func TestNightlyFindingsAreStoredOnce(t *testing.T) {
	s, _, _ := setup(t)
	ctx := context.Background()
	night := func(disease, place, reported, title string) {
		t.Helper()
		run, err := s.StartWatch(ctx, "f1", "")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.SaveBenefits(ctx, "f1", run.ID, "", []BenefitFinding{{Title: title, Kind: "loan", Place: "Hillview", ReportedOn: "2026-12-15", Sources: src}}, ""); err != nil {
			t.Fatal(err)
		}
		if err := s.FinishWatch(ctx, "f1", run.ID, "", nil, []WatchFinding{{Disease: disease, Level: "warn", Place: place, ReportedOn: reported, Species: []string{"chicken"}, Sources: src}}, ""); err != nil {
			t.Fatal(err)
		}
	}
	day := func(n int) string { return s.Now().AddDate(0, 0, n).Format(dateLayout) }
	night("Bird flu (H5N1)", "Seaside district, Tamil Nadu", day(-10), "Kisan Credit Card (KCC) for poultry farmers")
	first, _ := s.DiseaseAlerts(ctx, "f1", true)
	if len(first) != 1 {
		t.Fatalf("got %d alerts", len(first))
	}
	if err := s.DismissAlert(ctx, "f1", "u1", first[0].Key); err != nil {
		t.Fatal(err)
	}
	night("Avian influenza, confirmed", "Seaside district (Northfield taluk)", day(-9), "Kisan Credit Card (KCC) for poultry rearing")
	again, _ := s.DiseaseAlerts(ctx, "f1", true)
	if len(again) != 1 || again[0].Key != first[0].Key || again[0].ReportedOn != day(-10) || again[0].DismissedAt == nil {
		t.Fatalf("the same outbreak came back as new: %+v", again)
	}
	if help, _ := s.Benefits(ctx, "f1", true); len(help) != 1 {
		t.Fatalf("one scheme stored %d times", len(help))
	}
	// A report weeks newer at the same place is news.
	s.Now = func() time.Time { return time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC) }
	night("Bird flu (H5N1)", "Seaside district, Tamil Nadu", day(-1), "Free goat shed grant")
	if later, _ := s.DiseaseAlerts(ctx, "f1", false); len(later) != 1 || later[0].Key == first[0].Key {
		t.Fatalf("a new outbreak was missed: %+v", later)
	}
}

func TestOldDuplicatesAreJoined(t *testing.T) {
	s, _, _ := setup(t)
	ctx := context.Background()
	for i, title := range []string{"Kisan Credit Card (KCC) for poultry farmers", "Kisan Credit Card (KCC) for poultry rearing"} {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO farm_benefits(id,farm_id,key,title,kind,reported_on,found_at,updated_at) VALUES (?,?,?,?,'loan',?,?,?)`,
			title, "f1", title, title, []string{"2026-12-15", ""}[i], s.stamp()+string(rune('0'+i)), s.stamp()); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.MergeFindings(context.Background()); err != nil {
		t.Fatal(err)
	}
	help, _ := s.Benefits(ctx, "f1", true)
	if len(help) != 1 || help[0].Title != "Kisan Credit Card (KCC) for poultry farmers" || help[0].ReportedOn != "2026-12-15" {
		t.Fatalf("got %+v", help)
	}
	rem, err := s.Reminders(ctx, "f1")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rem {
		if r.Kind == "benefit" && (r.Group != GroupScheme || r.Published != "2026-12-15") {
			t.Errorf("scheme listed as %+v", r)
		}
	}
}
