package farm

import (
	"testing"
	"time"
)

// A farm in India kept on a laptop in Britain: between midnight and 5:30 in India the laptop is a day behind.
func TestTodayIsTheFarmsDay(t *testing.T) {
	uk, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	s := &Store{Now: func() time.Time { return time.Date(2027, 1, 1, 20, 0, 0, 0, uk) }}
	s.SetZone("india", "", "IN")
	s.SetZone("britain", "Europe/London", "GB")
	s.SetZone("odd", "Not/AZone", "GB")
	for farm, want := range map[string]string{"india": "2027-01-02", "britain": "2027-01-01", "odd": "2027-01-01", "unknown": "2027-01-01"} {
		if got := s.Today(farm); got != want {
			t.Errorf("%s: %s, want %s", farm, got, want)
		}
	}
	s.SetZone("britain", "Asia/Kolkata", "GB") // moved
	if got := s.Today("britain"); got != "2027-01-02" {
		t.Errorf("after moving: %s", got)
	}
}
