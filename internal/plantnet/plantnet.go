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
	if mediaType != "image/jpeg" && mediaType != "image/png" {
		return Result{}, fmt.Errorf("Pl@ntNet takes JPEG or PNG photos, not %s", mediaType)
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	h := textproto.MIMEHeader{}
	ext := ".jpg"
	if mediaType == "image/png" {
		ext = ".png"
	}
	h.Set("Content-Disposition", `form-data; name="images"; filename="plant`+ext+`"`)
	h.Set("Content-Type", mediaType)
	part, err := mw.CreatePart(h)
	if err != nil {
		return Result{}, err
	}
	if _, err := part.Write(img); err != nil {
		return Result{}, err
	}
	if err := mw.WriteField("organs", "auto"); err != nil {
		return Result{}, err
	}
	if err := mw.Close(); err != nil {
		return Result{}, err
	}
	if lang == "" {
		lang = "en"
	}
	q := url.Values{"api-key": {c.key}, "lang": {lang}, "nb-results": {"3"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v2/identify/all?"+q.Encode(), &body)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil {
		// The URL carries the key: never pass the raw error (which includes it) on.
		return Result{}, errors.New("couldn't reach Pl@ntNet; check the internet connection")
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return Result{}, ErrNotFound
	case resp.StatusCode == http.StatusTooManyRequests:
		return Result{}, ErrQuota
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return Result{}, ErrKey
	case resp.StatusCode != http.StatusOK:
		return Result{}, fmt.Errorf("Pl@ntNet answered %d", resp.StatusCode)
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
