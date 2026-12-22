// Package croplookup finds a plant by the name a farmer types: the exact species, its family and a short
// description. Wikipedia finds the page, Wikidata gives the scientific name on it, and the GBIF backbone
// confirms that it is a plant and names its family. All three are free and need no key. Only the typed
// name is sent.
package croplookup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/catalog"
)

// Client looks plants up on the web.
type Client struct {
	Wikipedia, Wikidata, GBIF string
	HTTP                      *http.Client
}

// New makes a client for the public services.
func New() *Client {
	return &Client{Wikipedia: "https://en.wikipedia.org/w/api.php", Wikidata: "https://www.wikidata.org/w/api.php", GBIF: "https://api.gbif.org/v1",
		HTTP: &http.Client{Timeout: 12 * time.Second}}
}

func (c *Client) get(ctx context.Context, link string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "FarmManager-crop-lookup/1.0")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return errors.New("couldn't reach the plant look-up; check the internet connection")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return errors.New("the plant look-up is busy; try again in a minute")
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the plant look-up answered %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out)
}

type page struct {
	Title   string `json:"title"`
	Index   int    `json:"index"`
	Extract string `json:"extract"`
	Props   struct {
		Item string `json:"wikibase_item"`
	} `json:"pageprops"`
}

// Find returns up to three plants for a typed name, best first. An empty list means no plant was found.
func (c *Client) Find(ctx context.Context, name string) ([]catalog.CropInfo, error) {
	if name = strings.TrimSpace(name); name == "" {
		return nil, nil
	}
	q := url.Values{"action": {"query"}, "format": {"json"}, "generator": {"search"}, "gsrsearch": {name + " plant"}, "gsrlimit": {"6"},
		"prop": {"extracts|pageprops"}, "exintro": {"1"}, "explaintext": {"1"}, "exsentences": {"3"}, "exlimit": {"6"}, "ppprop": {"wikibase_item"}, "redirects": {"1"}}
	var res struct {
		Query struct {
			Pages map[string]page `json:"pages"`
		} `json:"query"`
	}
	if err := c.get(ctx, c.Wikipedia+"?"+q.Encode(), &res); err != nil {
		return nil, err
	}
	pages := make([]page, 0, len(res.Query.Pages))
	var ids []string
	for i := 1; i <= 6; i++ { // in search order
		for _, p := range res.Query.Pages {
			if p.Index == i && p.Props.Item != "" {
				pages = append(pages, p)
				ids = append(ids, p.Props.Item)
			}
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	taxa, err := c.taxa(ctx, ids)
	if err != nil {
		return nil, err
	}
	var out []catalog.CropInfo
	seen := map[string]bool{}
	var lastErr error
	for _, p := range pages {
		sci := taxa[p.Props.Item]
		if sci == "" || seen[sci] || len(out) == 3 {
			continue
		}
		seen[sci] = true
		family, plant, err := c.family(ctx, sci)
		if err != nil {
			lastErr = err
			continue
		}
		if !plant {
			continue
		}
		title := p.Title
		if strings.EqualFold(title, sci) { // the page is under the scientific name: keep what the farmer calls it
			if len(out) == 0 {
				n := []rune(strings.TrimSpace(name))
				title = strings.ToUpper(string(n[:1])) + string(n[1:])
			}
		}
		out = append(out, catalog.CleanCropInfo(catalog.CropInfo{Name: title, Scientific: sci, Family: family, About: p.Extract, Origin: "web",
			Sources: []string{"https://en.wikipedia.org/wiki/" + url.PathEscape(strings.ReplaceAll(p.Title, " ", "_"))}}))
	}
	if len(out) == 0 && lastErr != nil {
		return nil, lastErr
	}
	return out, nil
}

// taxa returns the scientific name of each Wikidata item that is about a species or genus.
func (c *Client) taxa(ctx context.Context, ids []string) (map[string]string, error) {
	q := url.Values{"action": {"wbgetentities"}, "format": {"json"}, "props": {"claims"}, "ids": {strings.Join(ids, "|")}}
	var res struct {
		Entities map[string]struct {
			Claims map[string][]struct {
				Mainsnak struct {
					Datavalue struct {
						Value json.RawMessage `json:"value"`
					} `json:"datavalue"`
				} `json:"mainsnak"`
			} `json:"claims"`
		} `json:"entities"`
	}
	if err := c.get(ctx, c.Wikidata+"?"+q.Encode(), &res); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for id, e := range res.Entities {
		for _, cl := range e.Claims["P225"] { // P225: taxon name
			var v string
			if json.Unmarshal(cl.Mainsnak.Datavalue.Value, &v) == nil && v != "" {
				out[id] = v
				break
			}
		}
	}
	return out, nil
}

func (c *Client) family(ctx context.Context, sci string) (family string, plant bool, err error) {
	var m struct {
		Kingdom   string `json:"kingdom"`
		Family    string `json:"family"`
		Rank      string `json:"rank"`
		MatchType string `json:"matchType"`
	}
	if err := c.get(ctx, c.GBIF+"/species/match?"+url.Values{"name": {sci}, "kingdom": {"Plantae"}}.Encode(), &m); err != nil {
		return "", false, err
	}
	low := m.Rank == "SPECIES" || m.Rank == "GENUS" || m.Rank == "SUBSPECIES" || m.Rank == "VARIETY"
	return m.Family, m.Kingdom == "Plantae" && low && m.MatchType != "NONE", nil
}
