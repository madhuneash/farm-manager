package places

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSearch(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "k" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.URL.Path != "/v1/places:searchText" || r.Header.Get("X-Goog-FieldMask") == "" {
			t.Errorf("request %s mask %q", r.URL.Path, r.Header.Get("X-Goog-FieldMask"))
		}
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"places":[
		 {"id":"far","displayName":{"text":"Far feeds"},"location":{"latitude":11.6,"longitude":77.7},"rating":4.1,"userRatingCount":20},
		 {"id":"near","displayName":{"text":"Near agro"},"formattedAddress":"Main Rd, Thanjavur","nationalPhoneNumber":"04362 222 333",
		  "rating":4.6,"userRatingCount":88,"googleMapsUri":"https://maps.google.com/?cid=1","location":{"latitude":10.86,"longitude":79.22},
		  "reviews":[{"rating":5,"relativePublishTimeDescription":"a month ago","text":{"text":"Good stock of layer feed"}}]},
		 {"id":"shut","displayName":{"text":"Closed shop"},"businessStatus":"CLOSED_PERMANENTLY","location":{"latitude":10.85,"longitude":79.22}}]}`))
	}))
	defer srv.Close()
	c := New("k", srv.URL)
	shops, err := c.Search(context.Background(), "poultry feed shop", 10.85, 79.22, 30)
	if err != nil {
		t.Fatal(err)
	}
	if got["textQuery"] != "poultry feed shop" {
		t.Errorf("body %v", got)
	}
	all := Merge(shops, shops[:1])
	if len(all) != 3 || all[0].ID != "near" || all[1].ID != "far" || all[2].ID != "shut" {
		t.Fatalf("order: %+v", all)
	}
	n := all[0]
	if n.Phone != "04362 222 333" || n.Rating != 4.6 || n.Reviews != 88 || len(n.Said) != 1 || n.DistanceKm <= 0 || n.DistanceKm > 3 {
		t.Errorf("near: %+v", n)
	}
	if _, err := New("bad", srv.URL).Search(context.Background(), "x", 0, 0, 10); !errors.Is(err, ErrKey) {
		t.Errorf("bad key: %v", err)
	}
}
