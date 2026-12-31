package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// ClaudeModel is the model used when none is set.
const ClaudeModel = "claude-opus-5-5"

// NewClaude returns a client that asks Claude through Anthropic's API with the farmer's own API key, using
// Claude's web search and page-reading tools. The same prompts, answer format and source checks as the
// local model are used, so the rest of the app can't tell the two apart. Each request is billed to the
// key's Anthropic account. baseURL is for tests; leave it empty.
func NewClaude(key, model, baseURL string, timeout time.Duration) (*Client, error) {
	return NewClaudeLimited(key, model, baseURL, timeout, "", 0)
}

// NewClaudeLimited is NewClaude with a monthly cap on paid requests, counted in usageFile (a small JSON
// file kept beside the database). limit 0 means no cap.
func NewClaudeLimited(key, model, baseURL string, timeout time.Duration, usageFile string, limit int) (*Client, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, nil
	}
	if model = strings.TrimSpace(model); model == "" {
		model = ClaudeModel
	}
	if timeout <= 0 {
		timeout = 20 * time.Minute
	}
	hc := &http.Client{Timeout: timeout}
	opts := []option.RequestOption{option.WithAPIKey(key), option.WithHTTPClient(hc), option.WithMaxRetries(2)}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	cl := anthropic.NewClient(opts...)
	c := &chat{base: "https://api.anthropic.com", cloud: &Providers[0], key: key, model: model, timeout: timeout, http: hc, fetch: publicFetcher(), claude: &cl, usage: &usage{path: usageFile, limit: limit}}
	return &Client{URL: "claude:" + model, HTTP: hc, chat: c}, nil
}

// claudeSend asks Claude one question (with any images) and returns its reply text. With web set,
// Claude may search the web and read pages; server tools can pause a long turn, which is resumed here.
func (c *chat) claudeSend(ctx context.Context, system, user string, web bool, imageDataURLs ...string) (string, string, error) {
	var blocks []anthropic.BetaContentBlockParamUnion
	for _, i := range imageDataURLs {
		mime, data, ok := splitDataURL(i)
		if !ok {
			return "", "", errors.New("the photo isn't in a format Claude reads (JPEG, PNG or WebP)")
		}
		blocks = append(blocks, anthropic.NewBetaImageBlock(anthropic.BetaBase64ImageSourceParam{Data: data, MediaType: anthropic.BetaBase64ImageSourceMediaType(mime)}))
	}
	blocks = append(blocks, anthropic.NewBetaTextBlock(user))
	params := anthropic.BetaMessageNewParams{
		Model:        anthropic.Model(c.model),
		MaxTokens:    16000,
		System:       []anthropic.BetaTextBlockParam{{Text: system}},
		Messages:     []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(blocks...)},
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortMedium},
		// If a safety check declines the request, Anthropic re-runs it on a suitable fallback model.
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	}
	if web {
		params.Tools = []anthropic.BetaToolUnionParam{
			{OfWebSearchTool20260318: &anthropic.BetaWebSearchTool20260318Param{MaxUses: anthropic.Int(8)}},
			{OfWebFetchTool20260318: &anthropic.BetaWebFetchTool20260318Param{MaxUses: anthropic.Int(8)}},
		}
	}
	if err := c.usage.take(time.Now()); err != nil {
		return "", "", err
	}
	for resumes := 0; ; resumes++ {
		resp, err := c.claude.Beta.Messages.New(ctx, params)
		if err != nil {
			return "", "", claudeError(err)
		}
		switch resp.StopReason {
		case anthropic.BetaStopReasonPauseTurn:
			if resumes >= 5 {
				return "", "", errors.New("Claude was still searching after several rounds; try again later")
			}
			params.Messages = append(params.Messages, resp.ToParam())
			if resp.Container.ID != "" {
				params.Container = anthropic.BetaMessageNewParamsContainerUnion{OfString: anthropic.String(resp.Container.ID)}
			}
			continue
		case anthropic.BetaStopReasonRefusal:
			return "", "", errors.New("Claude declined to answer this request")
		}
		var text strings.Builder
		for _, b := range resp.Content {
			if b.Type == "text" {
				text.WriteString(b.Text)
			}
		}
		if strings.TrimSpace(text.String()) == "" {
			return "", "", errors.New("Claude sent an empty answer")
		}
		return text.String(), string(resp.Model), nil
	}
}

func claudeError(err error) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			return errors.New("Claude refused the API key: check it in Settings → AI")
		case http.StatusTooManyRequests:
			return errors.New("Claude is busy or the account's limit is reached; it will be tried again later")
		case http.StatusPaymentRequired:
			return errors.New("the Anthropic account has no credit left")
		}
		return fmt.Errorf("Claude answered with an error (%d)", apiErr.StatusCode)
	}
	return fmt.Errorf("couldn't reach Claude: %w", err)
}

// splitDataURL turns "data:image/jpeg;base64,AAAA" into its type and base64 data.
func splitDataURL(s string) (mime, data string, ok bool) {
	head, data, found := strings.Cut(s, ",")
	if !found || !strings.HasPrefix(head, "data:") || !strings.HasSuffix(head, ";base64") {
		return "", "", false
	}
	mime = strings.TrimSuffix(strings.TrimPrefix(head, "data:"), ";base64")
	switch mime {
	case "image/jpeg", "image/png", "image/webp":
		return mime, data, data != ""
	}
	return "", "", false
}

// label names where an answer came from, shown beside it in the app.
func (c *chat) label() string {
	if c.cloud != nil {
		return c.cloud.Name + ": "
	}
	return "local: "
}

// HeadBox is where an animal's head is in a photo, as fractions of the width and height from the top left.
type HeadBox struct {
	Found bool    `json:"found"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
}

const headPrompt = "You find animals' heads in farm photos. Reply with one JSON object and nothing else: " +
	`{"found":true,"x":0.31,"y":0.08,"w":0.36,"h":0.40}` + " where the box loosely surrounds the head of the main " +
	"animal (face, ears and horns; for fish the whole fish; for a flock the nearest bird's head), measured as fractions " +
	"(0 to 1) of the picture's width and height from its top-left corner. If no animal is visible, reply " + `{"found":false}` + "."

// Head asks the model where the animal's head is, so the slideshow can show the face rather than a slice of
// the whole body. Only a cloud or local model can do this.
func (c *Client) Head(ctx context.Context, mime, imageBase64, animal string) (HeadBox, error) {
	var box HeadBox
	if c.chat == nil {
		return box, errors.New("framing needs a cloud or local model in Settings → AI")
	}
	img := "data:" + mime + ";base64," + imageBase64
	user := "The photo shows: " + clip(animal, 80) + "."
	var text string
	var err error
	if c.chat.cloud != nil {
		text, _, err = c.chat.ask(ctx, headPrompt, user, false, img)
	} else {
		text, _, err = c.chat.complete(ctx, headPrompt, user, img)
	}
	if err != nil {
		return box, err
	}
	if err := jsonObject(text, &box); err != nil {
		return box, errors.New("the answer didn't include a frame")
	}
	if !box.Found {
		return box, nil
	}
	// Keep the box inside the picture.
	clamp := func(v float64) float64 { return max(0, min(1, v)) }
	box.X, box.Y = clamp(box.X), clamp(box.Y)
	box.W, box.H = min(clamp(box.W), 1-box.X), min(clamp(box.H), 1-box.Y)
	if box.W < 0.05 || box.H < 0.05 {
		box.Found = false
	}
	return box, nil
}

// Test sends a tiny question to check the key or local model works. It doesn't search the web.
func (c *Client) Test(ctx context.Context) (string, error) {
	if c.chat == nil {
		return "", errors.New("only a cloud or local model can be tested here")
	}
	const sys = "Reply with the single word OK."
	var text, model string
	var err error
	if c.chat.cloud != nil {
		text, model, err = c.chat.ask(ctx, sys, "Connection test.", false)
	} else {
		text, model, err = c.chat.complete(ctx, sys, "Connection test.", "")
	}
	if err != nil {
		return "", err
	}
	if !strings.Contains(strings.ToUpper(text), "OK") {
		return model, errors.New("connected, but the answer was unexpected")
	}
	return model, nil
}

// usage counts paid Claude requests this month, so a monthly cap can stop surprise bills.
type usage struct {
	mu    sync.Mutex
	path  string
	limit int
}

type usageFile struct {
	Month    string `json:"month"`
	Requests int    `json:"requests"`
}

func (u *usage) read(now time.Time) usageFile {
	month := now.Format("2006-01")
	f := usageFile{Month: month}
	if u.path != "" {
		if b, err := os.ReadFile(u.path); err == nil {
			_ = json.Unmarshal(b, &f)
		}
	}
	if f.Month != month {
		f = usageFile{Month: month}
	}
	return f
}

// take counts one request, or refuses it when this month's cap is reached.
func (u *usage) take(now time.Time) error {
	if u == nil {
		return nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	f := u.read(now)
	if u.limit > 0 && f.Requests >= u.limit {
		return fmt.Errorf("this month's limit of %d AI requests is reached; raise it in Settings → AI", u.limit)
	}
	f.Requests++
	if u.path != "" {
		b, _ := json.Marshal(f)
		_ = os.WriteFile(u.path, b, 0o600)
	}
	return nil
}

// Usage reports how many paid requests were made this month and the cap (0 = none). ok is false when this
// client isn't using Claude.
func (c *Client) Usage() (requests, limit int, ok bool) {
	if c == nil || c.chat == nil || c.chat.cloud == nil {
		return 0, 0, false
	}
	u := c.chat.usage
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.read(time.Now()).Requests, u.limit, true
}
