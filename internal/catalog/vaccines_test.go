package catalog

import "testing"

func TestVaccineCatalog(t *testing.T) {
	ids := map[string]bool{}
	for _, sp := range All() {
		ids[sp.ID] = true
	}
	for _, c := range VaccineCountries() {
		s := VaccineSchedule(c, "")
		if !s.Builtin || len(s.Vaccines) == 0 {
			t.Fatalf("%s: empty schedule", c)
		}
		seen := map[string]bool{}
		for _, v := range s.Vaccines {
			if seen[v.ID] {
				t.Errorf("%s: duplicate vaccine id %s", c, v.ID)
			}
			seen[v.ID] = true
			if v.Name == "" || v.Disease == "" || v.Controls == "" || len(v.Sources) == 0 || v.FirstAge < 1 {
				t.Errorf("%s/%s: name, disease, what it controls, a source and a first age are required", c, v.ID)
			}
			for _, sp := range v.Species {
				if !ids[sp] {
					t.Errorf("%s/%s: unknown species %s", c, v.ID, sp)
				}
			}
			for _, m := range v.Months {
				if m < 1 || m > 12 {
					t.Errorf("%s/%s: bad month %d", c, v.ID, m)
				}
			}
			if v.UntilAge != 0 && v.UntilAge < v.FirstAge {
				t.Errorf("%s/%s: until age before first age", c, v.ID)
			}
		}
	}
}

func TestStateTiming(t *testing.T) {
	in := VaccineSchedule("IN", "")
	tn := VaccineSchedule("in", "Tamil Nadu")
	months := func(s Schedule, id string) []int {
		for _, v := range s.Vaccines {
			if v.ID == id {
				return v.Months
			}
		}
		return nil
	}
	if m := months(in, "hs"); len(m) != 2 || m[0] != 4 {
		t.Errorf("India HS before the southwest monsoon: %v", m)
	}
	if m := months(tn, "hs"); len(m) != 2 || m[0] != 8 || tn.State != "Tamil Nadu" || tn.StateNote == "" {
		t.Errorf("Tamil Nadu HS before the northeast monsoon: %v %+v", m, tn.State)
	}
	if m := months(in, "hs"); m[0] != 4 {
		t.Errorf("the state rule must not change the country schedule: %v", m)
	}
	if s := VaccineSchedule("ZZ", ""); s.Builtin || s.Vaccines == nil {
		t.Errorf("unknown country: %+v", s)
	}
}
