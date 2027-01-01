package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Cloud models, paid for with the farmer's own key: Claude, OpenAI and Gemini. Each does every job the local model does, with the
// same prompts, answer format and source checks. Their addresses are fixed here, so no setting can send a key anywhere else.

// Provider is one of the services.
type Provider struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Model string `json:"model"` // used when none is chosen
	Keys  string `json:"keys"`  // where a key is made
	base  string
	talk  string // where a conversation with look-ups goes, in OpenAI's format; "" = Anthropic's own
}

// Providers in the order they are offered.
var Providers = []Provider{
	{ID: "claude", Name: "Claude", Model: ClaudeModel, Keys: "console.anthropic.com", base: "https://api.anthropic.com/v1"},
	{ID: "openai", Name: "OpenAI", Model: "gpt-6.3-astra", Keys: "platform.openai.com", base: "https://api.openai.com/v1", talk: "/chat/completions"},
	{ID: "gemini", Name: "Gemini", Model: "gemini-3.8-flash", Keys: "aistudio.google.com", base: "https://generativelanguage.googleapis.com/v1beta", talk: "/openai/chat/completions"},
}

// ProviderByID finds a service. "anthropic" and "google" are accepted too.
func ProviderByID(id string) (Provider, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	switch id {
	case "anthropic":
		id = "claude"
	case "google":
		id = "gemini"
	}
	for _, p := range Providers {
		if p.ID == id {
			return p, true
		}
	}
	return Provider{}, false
}

// CloudConfig is the farmer's choice.
type CloudConfig struct {
	Provider, Key, Model string
	BaseURL              string // for tests; leave empty
	Timeout              time.Duration
	UsageFile            string // counts paid requests, beside the database
	Limit                int    // most a month; 0 = no cap
}

// NewCloud returns a client for the chosen service, or nil when no key is given.
func NewCloud(cfg CloudConfig) (*Client, error) {
	p, ok := ProviderByID(cfg.Provider)
	if !ok {
		return nil, fmt.Errorf("unknown AI provider %q: use claude, openai or gemini", clip(cfg.Provider, 30))
	}
	key := strings.TrimSpace(cfg.Key)
	if key == "" {
		return nil, nil
	}
	if p.ID == "claude" {
		c, err := NewClaudeLimited(key, cfg.Model, strings.TrimSuffix(cfg.BaseURL, "/v1"), cfg.Timeout, cfg.UsageFile, cfg.Limit)
		if c != nil {
			c.chat.key = key
			if cfg.BaseURL != "" {
				p.base = cfg.BaseURL
			}
			c.chat.cloud = &p
		}
		return c, err
	}
	if cfg.BaseURL != "" {
		p.base = strings.TrimRight(cfg.BaseURL, "/")
	}
	model := strings.TrimPrefix(strings.TrimSpace(cfg.Model), "models/")
	if model == "" {
		model = p.Model
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 20 * time.Minute
	}
	c := &chat{base: p.base, key: key, model: model, timeout: cfg.Timeout, http: noRedirect(cfg.Timeout), fetch: publicFetcher(), cloud: &p, usage: &usage{path: cfg.UsageFile, limit: cfg.Limit}}
	return &Client{URL: p.ID + ":" + model, HTTP: c.http, chat: c}, nil
}

// noRedirect never follows a redirect: the key would go with it.
func noRedirect(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Cloud names the service this client pays for, or "".
func (c *Client) Cloud() string {
	if c == nil || c.chat == nil || c.chat.cloud == nil {
		return ""
	}
	return c.chat.cloud.Name
}

var notForThis = regexp.MustCompile(`(?i)embed|tts|whisper|dall-e|image|audio|realtime|moderation|transcri|sora|veo|imagen|aqa|babbage|davinci|instruct|lyria|robotics|live`)

// CloudModels lists the models a key may use, without those that only draw, speak or listen. It also proves the key works, for free.
func CloudModels(ctx context.Context, provider, key, baseURL string) ([]string, error) {
	p, ok := ProviderByID(provider)
	if !ok {
		return nil, errors.New("unknown AI provider")
	}
	if baseURL != "" {
		p.base = baseURL
	}
	c := &chat{base: p.base, key: strings.TrimSpace(key), http: noRedirect(20 * time.Second), cloud: &p}
	path := map[string]string{"claude": "/models?limit=100", "openai": "/models", "gemini": "/models?pageSize=200"}[p.ID]
	raw, err := c.call(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			Name string   `json:"name"`
			Does []string `json:"supportedGenerationMethods"`
		} `json:"models"`
	}
	if json.Unmarshal(raw, &list) != nil {
		return nil, fmt.Errorf("%s gave an unexpected reply", p.Name)
	}
	var out []string
	for _, m := range list.Data {
		out = append(out, m.ID)
	}
	for _, m := range list.Models {
		if slices.Contains(m.Does, "generateContent") {
			out = append(out, strings.TrimPrefix(m.Name, "models/"))
		}
	}
	out = slices.DeleteFunc(out, func(s string) bool { return notForThis.MatchString(s) })
	slices.Sort(out)
	if out = slices.Compact(out); len(out) == 0 {
		return nil, fmt.Errorf("%s listed no models for this key", p.Name)
	}
	return out, nil
}

// cloudStatus is a refusal by the service.
type cloudStatus struct {
	code int
	says string
}

func (e cloudStatus) Error() string { return e.says }

// call sends one request with the key in its header. What the service says is left out of errors: it can repeat what was sent.
func (c *chat) call(ctx context.Context, method, path string, body any) ([]byte, error) {
	var send []byte
	if body != nil {
		var err error
		if send, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	who := c.cloud.Name
	for try := 0; ; try++ {
		req, err := http.NewRequestWithContext(ctx, method, c.cloud.base+path, bytes.NewReader(send))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		switch {
		case c.cloud.ID == "claude":
			req.Header.Set("x-api-key", c.key)
			req.Header.Set("anthropic-version", "2023-06-01")
		case c.cloud.ID == "gemini" && !strings.HasPrefix(path, "/openai/"):
			req.Header.Set("x-goog-api-key", c.key)
			if path == "/interactions" {
				req.Header.Set("Api-Revision", "2026-05-20")
			}
		default:
			req.Header.Set("Authorization", "Bearer "+c.key)
		}
		res, err := c.http.Do(req)
		if err != nil {
			var u *url.Error
			if errors.As(err, &u) {
				err = u.Err
			}
			return nil, fmt.Errorf("couldn't reach %s: %w", who, err)
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
		res.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("the connection to %s was lost", who)
		}
		switch code := res.StatusCode; {
		case code == http.StatusOK:
			return raw, nil
		case code >= 500 && try < 2: // often over in seconds
			select {
			case <-time.After(time.Duration(try*2+1) * c.pause()):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			continue
		case code == http.StatusUnauthorized || code == http.StatusForbidden || code == http.StatusBadRequest && bytes.Contains(raw, []byte("API_KEY_INVALID")):
			return nil, cloudStatus{code, who + " refused the API key: check it in Settings → AI"}
		case code == http.StatusPaymentRequired:
			return nil, cloudStatus{code, "the " + who + " account has no credit left"}
		case code == http.StatusNotFound:
			return nil, cloudStatus{code, who + " doesn't know this model: choose another in Settings → AI"}
		case code == http.StatusTooManyRequests:
			return nil, cloudStatus{code, who + " is busy, or the account's limit or credit is used up; it will be tried again later"}
		case code == http.StatusBadRequest:
			return nil, cloudStatus{code, who + " couldn't do this with the chosen model: another model may work (Settings → AI)"}
		default:
			return nil, cloudStatus{code, fmt.Sprintf("%s answered with an error (%d)", who, code)}
		}
	}
}

func (c *chat) pause() time.Duration {
	if c.quick {
		return time.Millisecond
	}
	return 2 * time.Second
}

// ask sends one question to the cloud service, with any photos. With web set it may search the web and read pages.
func (c *chat) ask(ctx context.Context, system, user string, web bool, images ...string) (string, string, error) {
	if c.claude != nil {
		return c.claudeSend(ctx, system, user, web, images...)
	}
	for _, i := range images {
		if _, _, ok := splitDataURL(i); !ok {
			return "", "", errors.New("the photo isn't in a format the model reads (JPEG, PNG or WebP)")
		}
	}
	if err := c.usage.take(time.Now()); err != nil {
		return "", "", err
	}
	if c.cloud.ID == "gemini" {
		return c.askGemini(ctx, system, user, web, images)
	}
	return c.askOpenAI(ctx, system, user, web, images)
}

func (c *chat) askOpenAI(ctx context.Context, system, user string, web bool, images []string) (string, string, error) {
	var parts []map[string]any
	for _, i := range images {
		parts = append(parts, map[string]any{"type": "input_image", "image_url": i})
	}
	parts = append(parts, map[string]any{"type": "input_text", "text": user})
	// store: not kept in the account's log of calls.
	ask := map[string]any{"model": c.model, "instructions": system, "input": []any{map[string]any{"role": "user", "content": parts}},
		"max_output_tokens": 16000, "store": false, "reasoning": map[string]any{"effort": "medium"}}
	if web {
		ask["tools"] = []any{map[string]any{"type": "web_search"}}
		ask["max_tool_calls"] = 16
	}
	raw, err := c.call(ctx, http.MethodPost, "/responses", ask)
	var no cloudStatus
	if errors.As(err, &no) && no.code == http.StatusBadRequest { // a model that doesn't reason refuses to be told how much
		delete(ask, "reasoning")
		raw, err = c.call(ctx, http.MethodPost, "/responses", ask)
	}
	if err != nil {
		return "", "", err
	}
	var out struct {
		Model      string `json:"model"`
		Status     string `json:"status"`
		Incomplete *struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return "", "", errors.New("OpenAI gave an unexpected reply")
	}
	text, refused := "", false
	for _, o := range out.Output {
		for _, p := range o.Content {
			if o.Type == "message" && p.Type == "output_text" {
				text += p.Text
			}
			refused = refused || p.Type == "refusal"
		}
	}
	switch {
	case refused, out.Incomplete != nil && out.Incomplete.Reason == "content_filter":
		return "", "", errors.New("OpenAI declined to answer this request")
	case out.Status == "incomplete":
		return "", "", errors.New("OpenAI stopped before the answer was finished; try again")
	case out.Status == "failed" || strings.TrimSpace(text) == "":
		return "", "", errors.New("OpenAI sent an empty answer")
	}
	if out.Model == "" {
		out.Model = c.model
	}
	return text, out.Model, nil
}

func (c *chat) askGemini(ctx context.Context, system, user string, web bool, images []string) (string, string, error) {
	var parts []map[string]any
	for _, i := range images {
		mime, data, _ := splitDataURL(i)
		parts = append(parts, map[string]any{"inlineData": map[string]string{"mimeType": mime, "data": data}})
	}
	parts = append(parts, map[string]any{"text": user})
	ask := map[string]any{"systemInstruction": map[string]any{"parts": []any{map[string]string{"text": system}}},
		"contents": []any{map[string]any{"role": "user", "parts": parts}}, "generationConfig": map[string]any{"maxOutputTokens": 24000}}
	if web {
		ask["tools"] = []any{map[string]any{"googleSearch": map[string]any{}}, map[string]any{"urlContext": map[string]any{}}}
	}
	path := "/models/" + url.PathEscape(c.model) + ":generateContent"
	raw, err := c.call(ctx, http.MethodPost, path, ask)
	var no cloudStatus
	if web && errors.As(err, &no) && no.code == http.StatusBadRequest { // a model that can search but not open pages
		ask["tools"] = []any{map[string]any{"googleSearch": map[string]any{}}}
		raw, err = c.call(ctx, http.MethodPost, path, ask)
	}
	if err != nil {
		return "", "", err
	}
	var out struct {
		Version string `json:"modelVersion"`
		Prompt  struct {
			Block string `json:"blockReason"`
		} `json:"promptFeedback"`
		Candidates []struct {
			Finish  string `json:"finishReason"`
			Content struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return "", "", errors.New("Gemini gave an unexpected reply")
	}
	if out.Prompt.Block != "" || len(out.Candidates) == 0 {
		return "", "", errors.New("Gemini declined to answer this request")
	}
	text := ""
	for _, p := range out.Candidates[0].Content.Parts {
		if !p.Thought {
			text += p.Text
		}
	}
	switch f := out.Candidates[0].Finish; {
	case f == "MAX_TOKENS":
		return "", "", errors.New("Gemini stopped before the answer was finished; try again")
	case f == "SAFETY" || f == "PROHIBITED_CONTENT" || f == "BLOCKLIST" || f == "SPII":
		return "", "", errors.New("Gemini declined to answer this request")
	case strings.TrimSpace(text) == "":
		return "", "", errors.New("Gemini sent an empty answer")
	}
	if out.Version == "" {
		out.Version = c.model
	}
	return text, out.Version, nil
}
