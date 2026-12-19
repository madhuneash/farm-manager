// Package agent talks to a local advice agent: a separate program, run by whoever runs the server, that
// researches crop care for the farm's area (for example with web search) and answers in a fixed JSON shape.
//
// Protocol: POST {URL}/v1/advice with a Request as JSON and "Authorization: Bearer {token}" when a token is
// set. The agent answers 200 with a Result as JSON. See docs/AGENT.md.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/advisor"
	"github.com/madhuneash/farm-manager/internal/catalog"
	"github.com/madhuneash/farm-manager/internal/weather"
)

// Request is what the farm sends. It holds no names, emails or exact location: only the
// country/region, a location rounded to about 1 km, the plot and the built-in plan.
type Request struct {
	Question string           `json:"question,omitempty"`
	Today    string           `json:"today"`
	Farm     FarmInfo         `json:"farm"`
	Plot     PlotInfo         `json:"plot"`
	Herd     map[string]int   `json:"herd"` // species id -> head count
	Weather  *weather.Summary `json:"weather,omitempty"`
	Builtin  advisor.Plan     `json:"builtin_plan"`
}

// FarmInfo is the farm's general setting.
type FarmInfo struct {
	Country   string   `json:"country"`
	Region    string   `json:"region,omitempty"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
	Units     string   `json:"units"`
	Currency  string   `json:"currency"`
	Soil      string   `json:"soil,omitempty"`
	Water     string   `json:"water_source,omitempty"`
}

// PlotInfo is the plot being asked about.
type PlotInfo struct {
	Crop       string  `json:"crop"`
	CropID     string  `json:"crop_id"`
	Variety    string  `json:"variety,omitempty"`
	AreaM2     float64 `json:"area_m2"`
	Status     string  `json:"status"`
	PlantedOn  string  `json:"planted_on,omitempty"`
	DayOfCrop  int     `json:"day_of_crop"`
	Stage      string  `json:"stage"`
	Method     string  `json:"method"` // organic | inorganic | mixed
	Irrigation string  `json:"irrigation"`
	Soil       string  `json:"soil,omitempty"`
}

// Result is the agent's answer.
type Result struct {
	Summary         string       `json:"summary"`
	LocalConditions string       `json:"local_conditions,omitempty"`
	Watering        *Watering    `json:"watering,omitempty"`
	Fertilizer      []FertStep   `json:"fertilizer,omitempty"`
	FarmMade        []FarmRecipe `json:"farm_made,omitempty"`
	Care            []string     `json:"care,omitempty"`
	Warnings        []string     `json:"warnings,omitempty"`
	Sources         []Source     `json:"sources,omitempty"`
	Model           string       `json:"model,omitempty"`
}

// Watering is the agent's watering advice.
type Watering struct {
	Advice       string  `json:"advice"`
	IntervalDays float64 `json:"interval_days,omitempty"`
	LitresPerM2  float64 `json:"litres_per_m2,omitempty"`
}

// FertStep is one fertilizer step.
type FertStep struct {
	When   string `json:"when"`
	What   string `json:"what"`
	Amount string `json:"amount,omitempty"`
	Type   string `json:"type,omitempty"` // organic | inorganic
	How    string `json:"how,omitempty"`
}

// FarmRecipe is a fertilizer the farm can make itself.
type FarmRecipe struct {
	Name string `json:"name"`
	From string `json:"from,omitempty"`
	How  string `json:"how,omitempty"`
	Use  string `json:"use,omitempty"`
}

// Source is a web page the advice is based on.
type Source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Client calls the agent.
type Client struct {
	URL   string
	Token string
	HTTP  *http.Client
}

// New returns a client, or nil when no agent URL is set.
func New(rawURL, token string) (*Client, error) {
	rawURL = strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if rawURL == "" {
		return nil, nil
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("agent URL must look like http://127.0.0.1:8090")
	}
	return &Client{URL: rawURL, Token: token, HTTP: &http.Client{Timeout: 5 * time.Minute}}, nil
}

// Ask sends a request and returns the cleaned-up answer.
func (c *Client) Ask(ctx context.Context, req Request) (Result, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return Result{}, err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/v1/advice", bytes.NewReader(body))
	if err != nil {
		return Result{}, err
	}
	hr.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		hr.Header.Set("Authorization", "Bearer "+c.Token)
	}
	res, err := c.HTTP.Do(hr)
	if err != nil {
		return Result{}, fmt.Errorf("couldn't reach the local agent: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 512<<10))
	if err != nil {
		return Result{}, err
	}
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Error == "" {
			e.Error = res.Status
		}
		return Result{}, fmt.Errorf("the local agent answered: %s", clip(e.Error, 300))
	}
	var out Result
	if err := json.Unmarshal(raw, &out); err != nil {
		return Result{}, errors.New("the local agent sent an answer that isn't valid advice JSON")
	}
	return Clean(out), nil
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > n {
		return string([]rune(s)[:n]) + "…"
	}
	return s
}

func clipList(list []string, items, n int) []string {
	out := []string{}
	for _, s := range list {
		if s = clip(s, n); s != "" && len(out) < items {
			out = append(out, s)
		}
	}
	return out
}

// Clean bounds every field and keeps only http(s) source links, so a misbehaving agent can't flood the page.
func Clean(r Result) Result {
	r.Summary = clip(r.Summary, 2000)
	r.LocalConditions = clip(r.LocalConditions, 1500)
	r.Model = clip(r.Model, 60)
	if r.Watering != nil {
		r.Watering.Advice = clip(r.Watering.Advice, 1500)
		if r.Watering.IntervalDays < 0 || r.Watering.IntervalDays > 60 {
			r.Watering.IntervalDays = 0
		}
		if r.Watering.LitresPerM2 < 0 || r.Watering.LitresPerM2 > 500 {
			r.Watering.LitresPerM2 = 0
		}
	}
	if len(r.Fertilizer) > 20 {
		r.Fertilizer = r.Fertilizer[:20]
	}
	for i := range r.Fertilizer {
		f := &r.Fertilizer[i]
		f.When, f.What, f.Amount, f.How = clip(f.When, 120), clip(f.What, 200), clip(f.Amount, 120), clip(f.How, 600)
		if f.Type != "organic" && f.Type != "inorganic" {
			f.Type = ""
		}
	}
	if len(r.FarmMade) > 12 {
		r.FarmMade = r.FarmMade[:12]
	}
	for i := range r.FarmMade {
		f := &r.FarmMade[i]
		f.Name, f.From, f.How, f.Use = clip(f.Name, 120), clip(f.From, 200), clip(f.How, 1000), clip(f.Use, 400)
	}
	r.Care = clipList(r.Care, 15, 500)
	r.Warnings = clipList(r.Warnings, 10, 500)
	var src []Source
	for _, s := range r.Sources {
		u, err := url.Parse(strings.TrimSpace(s.URL))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(s.URL) > 500 || len(src) >= 15 {
			continue
		}
		title := clip(s.Title, 200)
		if title == "" {
			title = u.Host
		}
		src = append(src, Source{Title: title, URL: u.String()})
	}
	r.Sources = src
	return r
}

// ---------- Plant identification and look-up ----------
//
// Protocol: POST {URL}/v1/plant with a PlantRequest. With an image the agent identifies the plant in it;
// with only a name it looks the plant up. Either way it answers with a PlantResult.

// PlantRequest asks about one plant. The image is a re-encoded JPEG/PNG/WebP with no location metadata.
type PlantRequest struct {
	ImageBase64 string `json:"image_base64,omitempty"`
	MediaType   string `json:"media_type,omitempty"`
	Name        string `json:"name,omitempty"`
	Note        string `json:"note,omitempty"` // e.g. "it has yellow spots"
	Country     string `json:"country"`
	Season      string `json:"season"` // growing | rest | tropical
	Units       string `json:"units"`
	Today       string `json:"today"`
}

// PlantMatch is one candidate species.
type PlantMatch struct {
	CommonName     string  `json:"common_name"`
	ScientificName string  `json:"scientific_name"`
	Confidence     float64 `json:"confidence"` // 0–1
	Why            string  `json:"why,omitempty"`
}

// PlantResult is the agent's answer. Care uses the same shape as the built-in catalog.
type PlantResult struct {
	IsPlant bool                `json:"is_plant"`
	Matches []PlantMatch        `json:"matches"`
	Health  string              `json:"health,omitempty"` // problems visible in the photo
	Care    *catalog.HousePlant `json:"care,omitempty"`
	Sources []Source            `json:"sources,omitempty"`
	Model   string              `json:"model,omitempty"`
}

// Plant sends an identification or look-up.
func (c *Client) Plant(ctx context.Context, req PlantRequest) (PlantResult, error) {
	var out PlantResult
	if err := c.post(ctx, "/v1/plant", req, &out); err != nil {
		return out, err
	}
	out.Health = clip(out.Health, 1000)
	out.Model = clip(out.Model, 60)
	if len(out.Matches) > 5 {
		out.Matches = out.Matches[:5]
	}
	for i := range out.Matches {
		m := &out.Matches[i]
		m.CommonName, m.ScientificName, m.Why = clip(m.CommonName, 80), clip(m.ScientificName, 120), clip(m.Why, 300)
		m.Confidence = math.Max(0, math.Min(1, m.Confidence))
	}
	out.Sources = Clean(Result{Sources: out.Sources}).Sources
	return out, nil
}

func (c *Client) post(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	hr.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		hr.Header.Set("Authorization", "Bearer "+c.Token)
	}
	res, err := c.HTTP.Do(hr)
	if err != nil {
		return fmt.Errorf("couldn't reach the local agent: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 512<<10))
	if err != nil {
		return err
	}
	if res.StatusCode == http.StatusNotFound {
		return errors.New("the local agent doesn't support this yet (update it to a version with /v1/plant)")
	}
	if res.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		if e.Error == "" {
			e.Error = res.Status
		}
		return fmt.Errorf("the local agent answered: %s", clip(e.Error, 300))
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New("the local agent sent an answer in the wrong format")
	}
	return nil
}
