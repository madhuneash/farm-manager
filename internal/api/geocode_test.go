package api

import (
	"context"
	"testing"
)

func TestPointIn(t *testing.T) {
	s := &Server{}
	cases := map[string][2]float64{
		"10.8773, 79.0943": {10.8773, 79.0943},
		"10.8773 79.0943":  {10.8773, 79.0943},
		"https://www.google.com/maps/place/Thiruvaiyaru/@10.87,79.09,15z/data=!3m1!4b1!4m6!3m5!1s0x0:0x0!8m2!3d10.8773!4d79.0943": {10.8773, 79.0943},
		"https://maps.google.com/?q=10.8773,79.0943":                    {10.8773, 79.0943},
		"https://www.google.com/maps/search/10.8773,+79.0943?entry=tts": {10.8773, 79.0943},
		"https://www.google.com/maps/@10.8773,79.0943,17z":              {10.8773, 79.0943},
	}
	for in, want := range cases {
		lat, lon, ok := s.pointIn(context.Background(), in)
		if !ok || lat != want[0] || lon != want[1] {
			t.Errorf("%q: %v %v %v", in, lat, lon, ok)
		}
	}
	for _, in := range []string{"Thiruvaiyaru", "Thanjavur 613204", "95.1, 77.5", "0, 0", "https://example.com/?q=10.8,79.0"} {
		if _, _, ok := s.pointIn(context.Background(), in); ok {
			t.Errorf("%q should not be read as a point", in)
		}
	}
}
