package weather

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGeocode(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.RawQuery
		w.Write([]byte(`{"results":[{"name":"Pollachi","admin1":"Tamil Nadu","admin2":"Coimbatore district","country":"India","latitude":10.66,"longitude":77.01}]}`))
	}))
	defer srv.Close()
	old := GeocodeURL
	GeocodeURL = srv.URL
	defer func() { GeocodeURL = old }()
	p, err := Geocode(context.Background(), "Pollachi", "in")
	if err != nil || len(p) != 1 || p[0].District != "Coimbatore" || p[0].State != "Tamil Nadu" {
		t.Fatalf("%v %v", p, err)
	}
	if want := "countryCode=IN"; !contains(got, want) {
		t.Errorf("query %q lacks %q", got, want)
	}
	if _, err := Geocode(context.Background(), "a", ""); err == nil {
		t.Error("one letter must be refused")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
