package agent

import (
	"strings"
	"testing"
)

func sickHens(cause, likely string) HelpResult {
	return HelpResult{Summary: "Call 03000 200 301 today.", Urgency: "soon", Causes: []HelpCause{{Name: cause, English: cause, Likelihood: likely}}, DoNow: []string{"Call APHA on 03000200301.", "Keep them in."},
		Organic: []Remedy{{Name: "Keep them dry"}, {Name: "Garlic", Amount: "5 g"}}, Inorganic: []Remedy{{Name: "Amprolium", Amount: "28 ml"}}}
}

func TestADiseaseToReportGetsACallAndNoMedicine(t *testing.T) {
	for region, want := range map[string]string{"England": "England 03000 200 301.", "Scotland": "Scotland 03000 600 704.", "Wales": "Wales 0300 303 8268.", "Northern Ireland": "Northern Ireland 0300 200 7840."} {
		out := sickHens("Highly pathogenic avian influenza (bird flu)", "high")
		reportFirst(&out, HelpRequest{Country: "GB", Region: region, Language: "English"})
		if !strings.HasSuffix(out.DoNow[0], want) || len(out.Inorganic) != 0 || len(out.Organic) != 1 || out.Urgency != "now" {
			t.Errorf("%s: %+v", region, out)
		}
		if all := out.Summary + strings.Join(out.DoNow, " "); region != "England" && strings.Contains(strings.ReplaceAll(all, " ", ""), "03000200301") {
			t.Errorf("%s is given England's number: %s", region, all)
		}
	}
	out := sickHens("Newcastle disease", "medium")
	reportFirst(&out, HelpRequest{Country: "GB", Region: "Norfolk", Language: "Tamil"})
	for _, l := range ukLines {
		if !strings.Contains(out.DoNow[0], l.number) {
			t.Errorf("without a known nation %s is missing: %s", l.nation, out.DoNow[0])
		}
	}
	out = sickHens("Newcastle disease (Ranikhet)", "high")
	reportFirst(&out, HelpRequest{Country: "IN", Language: "English"})
	if len(out.Inorganic) != 0 || strings.ContainsAny(out.DoNow[0], "0123456789") {
		t.Errorf("India: %+v", out)
	}
}

func TestOtherAnswersKeepTheirMedicines(t *testing.T) {
	for _, c := range []struct{ cause, likely, country string }{{"Coccidiosis", "high", "GB"}, {"Bird flu", "low", "GB"}, {"Foot-and-mouth disease", "high", "IN"}} {
		out := sickHens(c.cause, c.likely)
		reportFirst(&out, HelpRequest{Country: c.country, Region: "England", Language: "English"})
		if len(out.Inorganic) != 1 || len(out.DoNow) != 2 || out.Urgency != "soon" {
			t.Errorf("%+v was changed: %+v", c, out)
		}
	}
	out := sickHens("Foot-and-mouth disease", "high")
	if reportFirst(&out, HelpRequest{Country: "GB", Region: "Wales", Language: "English"}); len(out.Inorganic) != 0 {
		t.Error("foot-and-mouth disease in Britain kept a medicine")
	}
}

// A model sometimes closes its answer too early and writes on. Nothing after that may be lost.
func TestAnAnswerClosedTooEarlyIsReadToTheEnd(t *testing.T) {
	var out HelpResult
	if err := jsonObject(`{"summary": "s", "urgency": "now", "urgency_why": "w"}, "causes": [{"name": "Bird flu", "likelihood": "high"}], "do_now": ["Ring"]}`, &out); err != nil || len(out.Causes) != 1 || len(out.DoNow) != 1 {
		t.Errorf("%v: %+v", err, out)
	}
	var one struct{ A, B int }
	if err := jsonObject(`{"a": 1} {"b": 2}`, &one); err != nil || one.A != 1 || one.B != 0 {
		t.Errorf("a second object was taken for more of the first: %v %+v", err, one)
	}
	out = HelpResult{Summary: "These are signs of bird flu.", Urgency: "now"}
	if reportFirst(&out, HelpRequest{Country: "GB", Region: "Wales", Language: "English"}); len(out.DoNow) != 2 || !strings.Contains(out.DoNow[0], "0300 303 8268") {
		t.Errorf("without a list of causes the call is missing: %+v", out)
	}
}
