package api

import "testing"

// TestCsvSafe checks that a cell which could run as a spreadsheet formula is defused.
func TestCsvSafe(t *testing.T) {
	danger := []string{"=1+1", "+1", "-1", "@SUM(A1)", "\t=cmd", "\r=cmd"}
	for _, d := range danger {
		if got := csvSafe(d); got == d || got[0] != '\'' {
			t.Errorf("%q was not defused, got %q", d, got)
		}
	}
	safe := []string{"", "Feed", "Sold 2 hens", "Ravi Kumar", "1.50"}
	for _, s := range safe {
		if got := csvSafe(s); got != s {
			t.Errorf("%q should be unchanged, got %q", s, got)
		}
	}
}
