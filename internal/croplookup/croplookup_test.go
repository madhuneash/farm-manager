package croplookup

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFindKeepsPlantsOnly(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/wiki":
			w.Write([]byte(`{"query":{"pages":{"1":{"title":"Moringa oleifera","index":1,"extract":"A tree.","pageprops":{"wikibase_item":"Q1"}},
				"2":{"title":"Drum kit","index":2,"extract":"Drums.","pageprops":{"wikibase_item":"Q2"}},
				"3":{"title":"Drumstick beetle","index":3,"extract":"A beetle.","pageprops":{"wikibase_item":"Q3"}}}}}`))
		case r.URL.Path == "/data":
			w.Write([]byte(`{"entities":{"Q1":{"claims":{"P225":[{"mainsnak":{"datavalue":{"value":"Moringa oleifera"}}}]}},"Q2":{"claims":{}},
				"Q3":{"claims":{"P225":[{"mainsnak":{"datavalue":{"value":"Beetleus drummii"}}}]}}}}`))
		case q.Get("name") == "Moringa oleifera":
			w.Write([]byte(`{"kingdom":"Plantae","family":"Moringaceae","rank":"SPECIES","matchType":"EXACT"}`))
		default:
			w.Write([]byte(`{"matchType":"NONE"}`))
		}
	}))
	defer ts.Close()
	c := New()
	c.Wikipedia, c.Wikidata, c.GBIF = ts.URL+"/wiki", ts.URL+"/data", ts.URL
	for typed, want := range map[string]string{"drumstick": "Drumstick", "முருங்கை": "முருங்கை"} {
		got, err := c.Find(context.Background(), typed)
		if err != nil || len(got) != 1 {
			t.Fatal(got, err)
		}
		if g := got[0]; g.Name != want || g.Scientific != "Moringa oleifera" || g.Family != "Moringaceae" || g.Origin != "web" {
			t.Errorf("%+v", g)
		}
	}
}
