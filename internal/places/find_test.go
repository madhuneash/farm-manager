package places

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = string(b) + " | " + r.Header.Get("X-Goog-FieldMask")
		w.Write([]byte(`{"places":[{"displayName":{"text":"Thiruvaiyaru"},"formattedAddress":"9H9W+28J, Thiruvaiyaru, Tamil Nadu 613204, India",
			"location":{"latitude":10.8773,"longitude":79.0943},
			"addressComponents":[{"longText":"Thiruvaiyaru","shortText":"Thiruvaiyaru","types":["locality","political"]},
			{"longText":"Thanjavur","shortText":"Thanjavur","types":["administrative_area_level_3","political"]},
			{"longText":"Tamil Nadu","shortText":"TN","types":["administrative_area_level_1","political"]},
			{"longText":"India","shortText":"IN","types":["country","political"]}]}]}`))
	}))
	defer srv.Close()
	spots, err := New("k", srv.URL).Find(context.Background(), "Thiruvaiyaru", "in")
	if err != nil || len(spots) != 1 {
		t.Fatalf("%v %v", spots, err)
	}
	s := spots[0]
	if s.Address != "Thiruvaiyaru, Tamil Nadu 613204, India" || s.Name != "Thiruvaiyaru" || s.District != "Thanjavur" || s.State != "Tamil Nadu" || s.Country != "IN" || s.Latitude != 10.8773 {
		t.Errorf("%+v", s)
	}
	if !strings.Contains(got, `"regionCode":"IN"`) || strings.Contains(got, "rating") || strings.Contains(got, "reviews") {
		t.Errorf("request: %s", got)
	}
}
