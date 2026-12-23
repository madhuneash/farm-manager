// Package plantnet asks the Pl@ntNet identification service which plant is in a photo.
//
// Pl@ntNet is a plant-recognition service run by French research institutes. It is trained on
// millions of botanist-checked photos, so it names plants from pictures far better than a general
// chat model. Anyone can get a free key at https://my.plantnet.org (500 identifications a day).
// Its terms say photos are kept only in memory while they are identified, not stored.
package plantnet

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"time"
)

// DefaultURL is the public Pl@ntNet API.
const DefaultURL = "https://my-api.plantnet.org"

var (
	// ErrNotFound means Pl@ntNet saw no plant it could name in the photo.
	ErrNotFound = errors.New("Pl@ntNet couldn't recognise a plant in this photo")
	// ErrQuota means the key's daily allowance is used up.
	ErrQuota = errors.New("the Pl@ntNet key has used up today's identifications; it resets at midnight UTC")
	// ErrKey means Pl@ntNet refused the key.
	ErrKey = errors.New("Pl@ntNet refused the key; check it at my.plantnet.org")
)

// Client calls Pl@ntNet with one key.
type Client struct {
	key  string
	base string
	http *http.Client
}

// New makes a client; base may be empty for the public service.
func New(key, base string) *Client {
	if base == "" {
		base = DefaultURL
	}
	return &Client{key: key, base: base, http: &http.Client{Timeout: 60 * time.Second}}
}

// Match is one species Pl@ntNet thinks the plant may be.
type Match struct {
	Scientific string   `json:"scientific"`
	Common     []string `json:"common"`
	Family     string   `json:"family"`
	Score      float64  `json:"score"` // 0–1
}

// Result is Pl@ntNet's answer, best match first.
type Result struct {
	Matches   []Match
	Remaining int // identifications left today, or -1 when not reported
}

type apiResult struct {
	Results []struct {
		Score   float64 `json:"score"`
		Species struct {
			Name        string   `json:"scientificNameWithoutAuthor"`
			CommonNames []string `json:"commonNames"`
			Family      struct {
				Name string `json:"scientificNameWithoutAuthor"`
			} `json:"family"`
		} `json:"species"`
	} `json:"results"`
	Remaining *int `json:"remainingIdentificationRequests"`
}

// Identify sends one JPEG or PNG photo and returns up to three likely species.
func (c *Client) Identify(ctx context.Context, img []byte, mediaType, lang string) (Result, error) {
	if lang == "" {
		lang = "en"
	}
	raw, err := c.send(ctx, "/v2/identify/all", url.Values{"lang": {lang}, "nb-results": {"3"}}, []Photo{{img, mediaType}})
	if err != nil {
		return Result{}, err
	}
	var a apiResult
	if err := json.Unmarshal(raw, &a); err != nil {
		return Result{}, errors.New("Pl@ntNet's answer couldn't be read")
	}
	out := Result{Remaining: -1}
	if a.Remaining != nil {
		out.Remaining = *a.Remaining
	}
	for _, r := range a.Results {
		if r.Species.Name == "" {
			continue
		}
		out.Matches = append(out.Matches, Match{Scientific: r.Species.Name, Common: r.Species.CommonNames, Family: r.Species.Family.Name, Score: r.Score})
		if len(out.Matches) == 3 {
			break
		}
	}
	if len(out.Matches) == 0 {
		return out, ErrNotFound
	}
	return out, nil
}

// Species is one entry of Pl@ntNet's species list.
type Species struct {
	Scientific string
	Common     []string
}

// ByName lists species whose scientific name starts with the given text. Pl@ntNet's list can't be searched by
// common name and says nothing about how a plant is grown.
func (c *Client) ByName(ctx context.Context, prefix string) ([]Species, error) {
	q := url.Values{"api-key": {c.key}, "lang": {"en"}, "prefix": {prefix}, "pageSize": {"5"}, "page": {"1"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/v2/species?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, errors.New("couldn't reach Pl@ntNet; check the internet connection") // the raw error carries the key
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Pl@ntNet answered %d", resp.StatusCode)
	}
	var list []struct {
		Name   string   `json:"scientificNameWithoutAuthor"`
		Common []string `json:"commonNames"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&list); err != nil {
		return nil, errors.New("Pl@ntNet's answer couldn't be read")
	}
	var out []Species
	for _, s := range list {
		out = append(out, Species{s.Name, s.Common})
	}
	return out, nil
}

// Photo is one picture to send.
type Photo struct {
	Data []byte
	Mime string
}

// send uploads photos of one plant and returns Pl@ntNet's raw answer.
func (c *Client) send(ctx context.Context, path string, q url.Values, photos []Photo) ([]byte, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for _, p := range photos {
		ext := ".jpg"
		switch p.Mime {
		case "image/jpeg":
		case "image/png":
			ext = ".png"
		default:
			return nil, fmt.Errorf("Pl@ntNet takes JPEG or PNG photos, not %s", p.Mime)
		}
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="images"; filename="plant`+ext+`"`)
		h.Set("Content-Type", p.Mime)
		part, err := mw.CreatePart(h)
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(p.Data); err != nil {
			return nil, err
		}
		if err := mw.WriteField("organs", "auto"); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	q.Set("api-key", c.key)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path+"?"+q.Encode(), &body)
	if err != nil {
		return nil, errors.New("couldn't make the request to Pl@ntNet") // the raw error carries the key
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil {
		// The URL carries the key: never pass the raw error (which includes it) on.
		return nil, errors.New("couldn't reach Pl@ntNet; check the internet connection")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, ErrQuota
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, ErrKey
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("Pl@ntNet answered %d", resp.StatusCode)
	}
	return raw, nil
}

// Disease is one disease or pest Pl@ntNet thinks a photo shows.
type Disease struct {
	Code  string  // its EPPO code
	Name  string  // e.g. "Aphis sp."
	Score float64 // 0-1
}

// Diseases sends up to five photos of one plant and returns up to three likely diseases or pests, best
// first. Pl@ntNet knows a limited list of crops and problems, and says nothing about treating them.
func (c *Client) Diseases(ctx context.Context, photos []Photo) ([]Disease, error) {
	raw, err := c.send(ctx, "/v2/diseases/identify", url.Values{"lang": {"en"}, "nb-results": {"3"}}, photos)
	if err != nil {
		return nil, err
	}
	var a struct {
		Results []struct {
			Name        string  `json:"name"`
			Description string  `json:"description"`
			Score       float64 `json:"score"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errors.New("Pl@ntNet's answer couldn't be read")
	}
	var out []Disease
	for _, r := range a.Results {
		if r.Description == "" {
			r.Description = r.Name
		}
		if r.Description != "" && len(out) < 3 {
			out = append(out, Disease{r.Name, r.Description, r.Score})
		}
	}
	if len(out) == 0 {
		return nil, ErrNotFound
	}
	return out, nil
}
