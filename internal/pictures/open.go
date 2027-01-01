package pictures

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Open is an openly licensed picture on Wikimedia Commons that may be sold with and changed.
type Open struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Thumb   string `json:"thumb"`
	Page    string `json:"page"`
	Credit  string `json:"credit"` // what has to be shown beside it
	Licence string `json:"licence"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	file    string
}

var errBusy = errors.New("the open picture library is busy; try again in a few minutes")

// Finder looks for openly licensed pictures. Only the product's name is sent.
type Finder struct {
	API  string
	Host string // pictures are fetched from this site only
	HTTP *http.Client
	// Pause is how long to wait before asking a busy search again.
	Pause time.Duration
}

// NewFinder uses Wikimedia Commons, which needs no key.
func NewFinder() *Finder {
	return &Finder{API: "https://commons.wikimedia.org/w/api.php", Host: "wikimedia.org", HTTP: &http.Client{Timeout: 15 * time.Second}, Pause: 4 * time.Second}
}

var (
	tags = regexp.MustCompile(`<[^>]*>`)
	// Only the public domain and plain "with credit" licences: "share alike" would bind the farmer's own listing picture too.
	free = regexp.MustCompile(`(?i)^(public domain|pd\b.*|cc0( 1\.0)?|cc by [1-4]\.[05]( [a-z]{2,4})?)$`)
)

func text(s string) string {
	return strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(s, " "))), " ")
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (f *Finder) get(ctx context.Context, link string, most int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "FarmManager-open-pictures/1.0")
	res, err := f.HTTP.Do(req)
	if err != nil {
		return nil, errors.New("couldn't reach the open picture library; check the internet connection")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return nil, errBusy
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the open picture library answered %d; try again later", res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, most+1))
	if err == nil && int64(len(raw)) > most {
		err = errors.New("the picture is too large")
	}
	return raw, err
}

func (f *Finder) ask(ctx context.Context, width string, q url.Values) ([]Open, error) {
	for k, v := range map[string]string{"action": "query", "format": "json", "prop": "imageinfo", "iiprop": "url|size|mime|extmetadata", "iiurlwidth": width, "iiextmetadatafilter": "LicenseShortName|LicenseUrl|Artist|Restrictions"} {
		q.Set(k, v)
	}
	raw, err := f.get(ctx, f.API+"?"+q.Encode(), 4<<20)
	if err != nil {
		return nil, err
	}
	var res struct {
		Error *struct{} `json:"error"`
		Query struct {
			Pages map[string]struct {
				ID    int    `json:"pageid"`
				Title string `json:"title"`
				Index int    `json:"index"`
				Info  []struct {
					Thumb  string `json:"thumburl"`
					Page   string `json:"descriptionurl"`
					Mime   string `json:"mime"`
					Width  int    `json:"width"`
					Height int    `json:"height"`
					Meta   map[string]struct {
						Value any `json:"value"`
					} `json:"extmetadata"`
				} `json:"imageinfo"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, errors.New("the open picture library gave an answer that can't be read")
	}
	if res.Error != nil { // it refuses this way too, with a 200
		return nil, errBusy
	}
	type ranked struct {
		Open
		at int
	}
	var list []ranked
	for _, p := range res.Query.Pages {
		if len(p.Info) == 0 {
			continue
		}
		i := p.Info[0]
		meta := func(k string) string { return text(fmt.Sprint(i.Meta[k].Value)) }
		licence := meta("LicenseShortName")
		if i.Mime != "image/jpeg" && i.Mime != "image/png" || min(i.Width, i.Height) < 500 || !free.MatchString(licence) {
			continue
		}
		if _, ok := i.Meta["Restrictions"]; ok && meta("Restrictions") != "" { // trademarks, people's rights
			continue
		}
		u, err := url.Parse(i.Thumb)
		if err != nil || u.Scheme != "https" || u.Host != f.Host && !strings.HasSuffix(u.Host, "."+f.Host) {
			continue
		}
		who := meta("Artist")
		if _, ok := i.Meta["Artist"]; !ok || who == "" {
			who = "unknown"
		}
		name := strings.TrimPrefix(p.Title, "File:")
		if dot := strings.LastIndex(name, "."); dot > 0 {
			name = name[:dot]
		}
		o := Open{ID: strconv.Itoa(p.ID), Title: cut(name, 90), Thumb: i.Thumb, Page: i.Page, Licence: licence, Width: i.Width, Height: i.Height, file: i.Thumb}
		o.Credit = "Photo: " + cut(who, 80) + ", " + licence + ", via Wikimedia Commons"
		list = append(list, ranked{o, p.Index})
	}
	sort.Slice(list, func(a, b int) bool { return list[a].at < list[b].at })
	out := []Open{}
	for _, r := range list {
		out = append(out, r.Open)
	}
	return out, nil
}

// Find returns up to 8 pictures for a product's name, best first.
func (f *Finder) Find(ctx context.Context, name string) ([]Open, error) {
	if name = strings.TrimSpace(name); name == "" {
		return []Open{}, nil
	}
	q := url.Values{"generator": {"search"}, "gsrnamespace": {"6"}, "gsrlimit": {"30"}, "gsrsearch": {name + " haslicense:attribution|unrestricted filetype:bitmap"}}
	out, err := f.ask(ctx, "330", q)
	for range 2 { // its search is often busy for a moment
		if !errors.Is(err, errBusy) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, errBusy
		case <-time.After(f.Pause):
		}
		out, err = f.ask(ctx, "330", q)
	}
	if err != nil {
		return nil, err
	}
	return f.previews(ctx, out[:min(len(out), 8)]), nil
}

// Fetch downloads one picture that Find offered. Its licence is looked up again, so nothing else can be fetched by this way.
func (f *Finder) Fetch(ctx context.Context, id string) (Open, []byte, error) {
	if _, err := strconv.Atoi(id); err != nil {
		return Open{}, nil, errors.New("choose one of the pictures")
	}
	list, err := f.ask(ctx, "1280", url.Values{"pageids": {id}})
	if err != nil {
		return Open{}, nil, err
	}
	if len(list) != 1 {
		return Open{}, nil, errors.New("that picture can't be used for selling")
	}
	raw, err := f.get(ctx, list[0].file, 12<<20)
	return list[0], raw, err
}

// previews fetches the small pictures, so that neither the page nor the phone has to ask another site.
func (f *Finder) previews(ctx context.Context, list []Open) []Open {
	var wg sync.WaitGroup
	turn := make(chan struct{}, 3)
	for i := range list {
		wg.Go(func() {
			turn <- struct{}{}
			defer func() { <-turn }()
			raw, err := f.get(ctx, list[i].file, 2<<20)
			if err != nil {
				list[i].Thumb = ""
				return
			}
			small, err := Small(raw, 320)
			if err != nil {
				list[i].Thumb = ""
				return
			}
			list[i].Thumb = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(small)
		})
	}
	wg.Wait()
	return slices.DeleteFunc(list, func(o Open) bool { return o.Thumb == "" })
}
