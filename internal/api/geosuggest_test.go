package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/madhuneash/farm-manager/internal/places"
)

func TestPlaceSuggestions(t *testing.T) {
	var auto, search string
	g := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch {
		case r.URL.Path == "/v1/places:autocomplete":
			auto = string(b)
			w.Write([]byte(`{"suggestions":[{"placePrediction":{"placeId":"ChIJexampleKerala22","distanceMeters":142000,"structuredFormat":{"mainText":{"text":"Kanjikode"}}}},{"placePrediction":{"placeId":"ChIJexampleVillage1","distanceMeters":14000,"structuredFormat":{"mainText":{"text":"Thiruvaiyaru"},"secondaryText":{"text":"Tamil Nadu, India"}}}}]}`))
		case strings.HasPrefix(r.URL.Path, "/v1/places/ChIJexampleVillage1"):
			if r.URL.Query().Get("sessionToken") != "s1" {
				t.Errorf("details without the session: %s", r.URL)
			}
			w.Write([]byte(`{"displayName":{"text":"Thiruvaiyaru"},"location":{"latitude":10.8773,"longitude":79.0943},"addressComponents":[{"longText":"Thanjavur","types":["administrative_area_level_3"]},{"longText":"Tamil Nadu","types":["administrative_area_level_1"]},{"longText":"India","shortText":"IN","types":["country"]}]}`))
		case r.URL.Path == "/v1/places:searchText":
			search = string(b)
			w.Write([]byte(`{"places":[{"displayName":{"text":"Kandiyur"},"location":{"latitude":10.82,"longitude":79.12},"addressComponents":[{"longText":"Tiruvarur","types":["administrative_area_level_3"]},{"longText":"India","shortText":"IN","types":["country"]}]}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer g.Close()
	pin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/613204") {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`[{"Status":"Success","PostOffice":[{"Name":"Thiruvaiyaru","Block":"Papanasam","District":"Thanjavur","State":"Tamil Nadu","Pincode":"613204"},{"Name":"Kandiyur","Block":"Papanasam","District":"Thanjavur","State":"Tamil Nadu","Pincode":"613204"}]}]`))
	}))
	defer pin.Close()
	old := places.PinURL
	places.PinURL = pin.URL + "/"
	defer func() { places.PinURL = old }()

	s := &Server{Places: places.New("k", g.URL)}
	ctx := context.Background()
	q := url.Values{"q": {"thiruv"}, "country": {"IN"}, "session": {"s1"}, "near": {"10.85,79.22"}}
	code, out := s.geoDo(ctx, "suggest", q)
	list, _ := out.([]suggestion)
	if code != 200 || len(list) != 2 || list[0].Kind != "google" || list[0].Main != "Thiruvaiyaru" {
		t.Fatalf("suggest: %d %+v", code, out)
	}
	if !strings.Contains(auto, `"sessionToken":"s1"`) || !strings.Contains(auto, `"origin":{"latitude":10.85`) || !strings.Contains(auto, `"in"`) {
		t.Errorf("autocomplete request: %s", auto)
	}
	code, out = s.geoDo(ctx, "place", url.Values{"id": {list[0].ID}, "session": {"s1"}})
	if sp, _ := out.(spot); code != 200 || sp.District != "Thanjavur" || sp.Latitude != 10.8773 {
		t.Fatalf("place: %d %+v", code, out)
	}

	// A PIN code lists its villages; picking one keeps the PIN code's district.
	code, out = s.geoDo(ctx, "suggest", url.Values{"q": {"613 204"}, "country": {"IN"}})
	list, _ = out.([]suggestion)
	if code != 200 || len(list) != 2 || list[1].Kind != "pin" || list[1].Main != "Kandiyur" || !strings.Contains(list[1].Secondary, "Papanasam, Thanjavur") {
		t.Fatalf("pin: %d %+v", code, out)
	}
	p := list[1]
	code, out = s.geoDo(ctx, "place", url.Values{"name": {p.Main}, "taluk": {p.Taluk}, "district": {p.District}, "state": {p.State}, "pin": {p.Pin}})
	if sp, _ := out.(spot); code != 200 || sp.Name != "Kandiyur" || sp.District != "Thanjavur" || sp.Latitude != 10.82 {
		t.Fatalf("pin pick: %d %+v", code, out)
	}
	if !strings.Contains(search, "Kandiyur, Papanasam, Thanjavur, Tamil Nadu 613204") {
		t.Errorf("search for the village: %s", search)
	}

	// Short text and pasted points get no suggestions; without a key there are none either.
	for _, text := range []string{"ka", "10.8773, 79.0943"} {
		if _, out := s.geoDo(ctx, "suggest", url.Values{"q": {text}}); len(out.([]suggestion)) != 0 {
			t.Errorf("%q: %+v", text, out)
		}
	}
	if _, out := (&Server{}).geoDo(ctx, "suggest", url.Values{"q": {"thiruv"}}); len(out.([]suggestion)) != 0 {
		t.Errorf("no key: %+v", out)
	}

	// A phone asks the laptop the same way.
	c, b := s.linkGeocode(ctx, []byte(`{"op":"suggest","query":"q=613204&country=IN"}`))
	if c != 200 || !strings.Contains(string(b), "Thiruvaiyaru") {
		t.Errorf("link: %d %s", c, b)
	}
}
