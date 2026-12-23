package farm

import "testing"

func TestCalled(t *testing.T) {
	for _, c := range [][3]string{{"Brown layers", "CHK-26-B001", "Brown layers (CHK-26-B001)"}, {"", "CHK-26-B001", "CHK-26-B001"}, {"PLT-01", "PLT-01", "PLT-01"}} {
		if got := called(c[0], c[1]); got != c[2] {
			t.Errorf("called(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
