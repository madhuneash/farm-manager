package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type sent struct {
	path string
	head http.Header
	body string
}

// fakeCloud answers each request with the next reply (the last one repeats) and keeps what it was sent.
func fakeCloud(t *testing.T, provider string, status int, replies ...string) (*Client, *[]sent) {
	var got []sent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		got = append(got, sent{r.URL.Path, r.Header, string(raw)})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, replies[min(len(got), len(replies))-1])
	}))
	t.Cleanup(srv.Close)
	base := srv.URL
	if provider == "claude" {
		base += "/v1"
	}
	c, err := NewCloud(CloudConfig{Provider: provider, Key: "secret-test-key-123", BaseURL: base})
	if err != nil {
		t.Fatal(err)
	}
	c.chat.quick = true
	return c, &got
}

// wrap puts an answer in the service's own envelope, after a step of searching or thinking that isn't part of it.
func wrap(provider, text string) string {
	q, _ := json.Marshal(text)
	switch provider {
	case "openai":
		return `{"model":"m-1","status":"completed","output":[{"type":"web_search_call","status":"completed"},{"type":"reasoning"},{"type":"message","content":[{"type":"output_text","text":` + string(q) + `}]}]}`
	case "gemini":
		return `{"modelVersion":"m-1","candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"hidden thought","thought":true},{"text":` + string(q) + `}]}}]}`
	}
	return `{"id":"x","type":"message","role":"assistant","model":"m-1","stop_reason":"end_turn","content":[{"type":"text","text":` + string(q) + `}],"usage":{"input_tokens":1,"output_tokens":1}}`
}

// Every job a local model does must reach every cloud service, with the web search and the photo it needs.
func TestEveryCloudDoesEveryJob(t *testing.T) {
	photo := "aGVsbG8="
	ctx := context.Background()
	jobs := []struct {
		name       string
		web, photo bool
		do         func(c *Client) error
	}{
		{"crop advice", true, false, func(c *Client) error { _, err := c.Ask(ctx, Request{}); return err }},
		{"plant photo", true, true, func(c *Client) error {
			_, err := c.Plant(ctx, PlantRequest{ImageBase64: photo, MediaType: "image/jpeg"})
			return err
		}},
		{"outbreaks", true, false, func(c *Client) error { _, err := c.Watch(ctx, WatchRequest{}); return err }},
		{"free help", true, false, func(c *Client) error { _, err := c.Benefits(ctx, WatchRequest{}); return err }},
		{"crop details", true, false, func(c *Client) error { _, err := c.Crop(ctx, CropRequest{Name: "teak"}); return err }},
		{"produce", true, false, func(c *Client) error { _, err := c.Produce(ctx, ProduceRequest{Name: "coconut"}); return err }},
		{"where to sell", true, false, func(c *Client) error { _, err := c.MarketCheck(ctx, MarketCheckRequest{Name: "copra"}); return err }},
		{"product photo", true, true, func(c *Client) error {
			_, err := c.PhotoCheck(ctx, PhotoCheckRequest{Title: "copra", MediaType: "image/jpeg", Base64: photo})
			return err
		}},
		{"words", false, false, func(c *Client) error {
			_, err := c.Words(ctx, WordsRequest{Market: "amazon", Title: "Copra", TitleMax: 9, BodyMax: 9})
			return err
		}},
		{"feed prices", true, false, func(c *Client) error { _, err := c.FeedPrices(ctx, FeedRequest{}); return err }},
		{"market prices", true, false, func(c *Client) error {
			_, err := c.MarketPrices(ctx, MarketRequest{Items: []MarketThing{{ID: "egg", Name: "Egg", Unit: "egg"}}})
			return err
		}},
		{"photo question", true, true, func(c *Client) error {
			_, err := c.Help(ctx, HelpRequest{Language: "English", Question: "what is this?", Images: []HelpImage{{MediaType: "image/jpeg", Base64: photo}}})
			return err
		}},
		{"head", false, true, func(c *Client) error { _, err := c.Head(ctx, "image/jpeg", photo, "cow"); return err }},
		{"test", false, false, func(c *Client) error { _, err := c.Test(ctx); return err }},
	}
	search := map[string]string{"claude": `"web_search`, "openai": `"web_search"`, "gemini": `"googleSearch"`}
	auth := map[string]string{"openai": "Authorization", "gemini": "X-Goog-Api-Key"}
	for _, p := range []string{"claude", "openai", "gemini"} {
		for _, j := range jobs {
			c, got := fakeCloud(t, p, 200, wrap(p, `OK {"found":true,"x":0.1,"y":0.1,"w":0.5,"h":0.5,"is_plant":true,"matches":[{"common_name":"Tulsi","scientific_name":"Ocimum tenuiflorum"}],"summary":"fine","seen":"a leaf","photo_seen":true,"causes":[]}`))
			err := j.do(c)
			if len(*got) == 0 {
				t.Errorf("%s: %s never reached the service: %v", p, j.name, err)
				continue
			}
			if err != nil && strings.Contains(err.Error(), "local model") {
				t.Errorf("%s: %s blames a local model: %v", p, j.name, err)
			}
			last := (*got)[len(*got)-1]
			if strings.Contains(last.body, search[p]) != j.web {
				t.Errorf("%s: %s: web search should be %v", p, j.name, j.web)
			}
			if strings.Contains(last.body, photo) != j.photo {
				t.Errorf("%s: %s: photo should be %v", p, j.name, j.photo)
			}
			if h := auth[p]; h != "" && !strings.HasSuffix(last.head.Get(h), "secret-test-key-123") {
				t.Errorf("%s: no key in %s", p, h)
			}
			if strings.Contains(last.path+last.body, "secret-test-key") {
				t.Errorf("%s: the key is outside its header", p)
			}
		}
	}
}

func TestCloudAnswerAndRefusals(t *testing.T) {
	for _, p := range []string{"openai", "gemini"} {
		c, _ := fakeCloud(t, p, 200, wrap(p, "OK"))
		if m, err := c.Test(context.Background()); err != nil || m != "m-1" {
			t.Errorf("%s: %q %v", p, m, err)
		}
		if c.Cloud() == "" || !c.Local() || c.chat.label() != c.Cloud()+": " {
			t.Errorf("%s: %q", p, c.chat.label())
		}
		for code, want := range map[int]string{401: "refused the API key", 404: "choose another", 429: "busy", 500: "error (500)", 400: "another model"} {
			c, got := fakeCloud(t, p, code, `{"error":{"message":"you sent: private words"}}`)
			_, err := c.Test(context.Background())
			if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "private") {
				t.Errorf("%s %d: %v", p, code, err)
			}
			if code == 500 && len(*got) != 3 {
				t.Errorf("%s: tried %d times", p, len(*got))
			}
		}
	}
	for p, reply := range map[string]string{
		"openai": `{"status":"completed","output":[{"type":"message","content":[{"type":"refusal","refusal":"no"}]}]}`,
		"gemini": `{"promptFeedback":{"blockReason":"SAFETY"}}`,
	} {
		c, _ := fakeCloud(t, p, 200, reply)
		if _, err := c.Test(context.Background()); err == nil || !strings.Contains(err.Error(), "declined") {
			t.Errorf("%s: %v", p, err)
		}
	}
	if _, err := NewCloud(CloudConfig{Provider: "https://evil.example", Key: "k"}); err == nil {
		t.Error("only the known services")
	}
	if c, err := NewCloud(CloudConfig{Provider: "google"}); c != nil || err != nil {
		t.Error("no key, no client")
	}
}

// The key must never follow a redirect to somewhere else.
func TestCloudKeyStaysHome(t *testing.T) {
	away := 0
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { away++ }))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusTemporaryRedirect))
	defer srv.Close()
	for _, p := range []string{"openai", "gemini"} {
		c, _ := NewCloud(CloudConfig{Provider: p, Key: "secret-test-key-123", BaseURL: srv.URL})
		if _, err := c.Test(context.Background()); err == nil {
			t.Error("a redirect is an error")
		}
	}
	if away != 0 {
		t.Error("the key went to another address")
	}
}

func TestCloudModels(t *testing.T) {
	for p, reply := range map[string]string{
		"claude": `{"data":[{"id":"claude-b"},{"id":"claude-a"}]}`,
		"openai": `{"data":[{"id":"gpt-b"},{"id":"gpt-image-2"},{"id":"text-embedding-3"},{"id":"gpt-a"}]}`,
		"gemini": `{"models":[{"name":"models/gemini-b","supportedGenerationMethods":["generateContent"]},{"name":"models/gemini-a","supportedGenerationMethods":["generateContent"]},{"name":"models/aqa","supportedGenerationMethods":["generateAnswer"]}]}`,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, reply) }))
		list, err := CloudModels(context.Background(), p, "secret-test-key-123", srv.URL)
		srv.Close()
		if err != nil || len(list) != 2 || !strings.HasSuffix(list[0], "-a") {
			t.Errorf("%s: %v %v", p, list, err)
		}
	}
}

// A conversation with a look-up: what the model said, with its own marks, must go back exactly as it came.
func TestCloudTalks(t *testing.T) {
	call := map[string]string{
		"claude": `{"stop_reason":"tool_use","content":[{"type":"thinking","thinking":"","signature":"MARK"},{"type":"tool_use","id":"c1","name":"stock","input":{"item":"feed"}}]}`,
		"openai": `{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"stock","arguments":"{\"item\":\"feed\"}"}}],"note":"MARK"}}]}`,
		"gemini": `{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"c1","type":"function","extra_content":{"google":{"thought_signature":"MARK"}},"function":{"name":"stock","arguments":"{\"item\":\"feed\"}"}}]}}]}`,
	}
	end := map[string]string{"claude": `{"stop_reason":"end_turn","content":[{"type":"text","text":"40 kg left."}]}`}
	end["openai"] = `{"choices":[{"message":{"role":"assistant","content":"40 kg left."}}]}`
	end["gemini"] = end["openai"]
	for _, p := range []string{"claude", "openai", "gemini"} {
		c, got := fakeCloud(t, p, 200, call[p], end[p])
		file := filepath.Join(t.TempDir(), "u.json")
		b := c.Bare(file, 2)
		asked := ""
		talk := func() (string, error) {
			return b.Talk(context.Background(), "be brief", []Turn{{"user", "how much feed?"}}, []Tool{{Name: "stock", About: "stock", Params: map[string]any{"type": "object"}}}, 3,
				func(name string, args json.RawMessage) string { asked = name + string(args); return "RESULT-40" })
		}
		text, err := talk()
		if err != nil || text != "40 kg left." || asked != `stock{"item":"feed"}` {
			t.Errorf("%s: %q %q %v", p, text, asked, err)
			continue
		}
		if len(*got) != 2 || !strings.Contains((*got)[1].body, "MARK") || !strings.Contains((*got)[1].body, "RESULT-40") {
			t.Errorf("%s: the second request lacks the first turn", p)
		}
		if _, err := talk(); err == nil || !strings.Contains(err.Error(), "limit of 2") {
			t.Errorf("%s: its own monthly limit: %v", p, err)
		}
	}
	local, _ := NewChat("http://127.0.0.1:1/v1", "", "m", time.Second)
	if local.Bare("", 0) != nil {
		t.Error("the farmer's own agent must never be used as a bare model")
	}
}
