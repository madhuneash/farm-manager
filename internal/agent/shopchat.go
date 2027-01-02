package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ---------- Conversations with look-ups ----------
//
// Used by the website shop's assistant and by "Ask your farm". Anyone on the internet can write to the shop, so it talks to a bare model and never to the farmer's own assistant, which has tools
// and memories of its own. All it can do is call the look-ups it is handed.

// Bare is a model behind an OpenAI-compatible API, with no tools but those passed in.
type Bare struct {
	c *chat
}

// NewBare returns a client, or nil when no address is set.
func NewBare(base, key, model string, timeout time.Duration) (*Bare, error) {
	c, err := NewChat(base, key, model, timeout)
	if c == nil || err != nil {
		return nil, err
	}
	return &Bare{c: c.chat}, nil
}

// Bare lets a cloud model hold a conversation with look-ups. nil unless this client is a cloud one. Requests are counted in
// usageFile when one is given, so that strangers in the shop can't use up what the farm's own checks need.
func (c *Client) Bare(usageFile string, limit int) *Bare {
	if c.Cloud() == "" {
		return nil
	}
	b := chat{base: c.chat.base, key: c.chat.key, model: c.chat.model, timeout: c.chat.timeout, cloud: c.chat.cloud, quick: c.chat.quick, usage: c.chat.usage}
	if usageFile != "" {
		b.usage = &usage{path: usageFile, limit: limit}
	}
	b.http = noRedirect(90 * time.Second)
	return &Bare{c: &b}
}

// Turn is one message of a conversation. Role is user or assistant.
type Turn struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

// Tool is a look-up the model may call. Params is a JSON schema.
type Tool struct {
	Name, About string
	Params      map[string]any
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// Talk answers the last message. run does a look-up and returns what the model reads. It stops after the given rounds of look-ups.
func (b *Bare) Talk(ctx context.Context, system string, turns []Turn, tools []Tool, rounds int, run func(name string, args json.RawMessage) string) (string, error) {
	msgs := []any{}
	for _, t := range turns {
		msgs = append(msgs, map[string]any{"role": t.Role, "content": t.Text})
	}
	for round := 0; round <= rounds; round++ {
		turn, err := b.send(ctx, system, msgs, tools, round == rounds) // at the last round: enough looked up, answer now
		if err != nil {
			return "", err
		}
		if len(turn.calls) == 0 {
			text := answerOf(turn.text)
			if turn.short {
				text = lastWhole(text)
			}
			if text == "" {
				return "", errors.New("the model sent an empty answer")
			}
			return text, nil
		}
		// What the model said goes back unchanged: it can hold marks of its own thinking that the service checks.
		msgs = append(msgs, turn.back)
		var results []any
		for i, c := range turn.calls {
			out := `{"error":"too many look-ups at once"}`
			if i < 6 {
				out = run(c.Function.Name, json.RawMessage(c.Function.Arguments))
			}
			if b.native() {
				results = append(results, map[string]any{"type": "tool_result", "tool_use_id": c.ID, "content": out})
			} else {
				msgs = append(msgs, map[string]any{"role": "tool", "tool_call_id": c.ID, "content": out})
			}
		}
		if b.native() {
			msgs = append(msgs, map[string]any{"role": "user", "content": results})
		}
	}
	return "", errors.New("the model kept looking things up")
}

// lastWhole ends an answer that ran out of room at its last whole sentence, and says so: half a sentence about a dose or a
// poison is worse than none.
func lastWhole(text string) string {
	end := 0
	for i, r := range text {
		next := i + len(string(r))
		if r == '\n' || strings.ContainsRune(".!?।", r) && (next == len(text) || text[next] == ' ' || text[next] == '\n') {
			end = next
		}
	}
	whole := strings.TrimSpace(text[:end])
	if j := strings.LastIndexByte(whole, '\n'); j >= 0 && strings.HasSuffix(whole, ":") {
		whole = strings.TrimSpace(whole[:j]) // a heading with nothing under it
	}
	if whole == "" {
		return ""
	}
	return whole + "\n\n(The answer was too long to finish. Ask about one part to hear the rest.)"
}

// native: Anthropic's own message format rather than OpenAI's.
func (b *Bare) native() bool { return b.c.cloud != nil && b.c.cloud.talk == "" }

// Choose asks which of the numbered lines fits, and returns its place from 1, or 0 for none.
func (b *Bare) Choose(ctx context.Context, question string, lines []string) (int, error) {
	var s strings.Builder
	for i, l := range lines {
		fmt.Fprintf(&s, "%d. %s\n", i+1, l)
	}
	turn, err := b.send(ctx, question+` Answer with ONLY {"line": number}, or {"line": 0} when none fits.`, []any{map[string]any{"role": "user", "content": s.String()}}, nil, false)
	if err != nil {
		return 0, err
	}
	var out struct {
		Line int `json:"line"`
	}
	if err := jsonObject(turn.text, &out); err != nil {
		return 0, err
	}
	if out.Line < 0 || out.Line > len(lines) {
		return 0, nil
	}
	return out.Line, nil
}

// said is one turn of the model: its words, the look-ups it wants, the message to send back, and whether it ran out of room.
type said struct {
	text  string
	calls []toolCall
	back  any
	short bool
}

// answerTokens is the room a model of the farmer's own gets for one answer. Asked to be brief, it seldom needs it all.
const answerTokens = 1600

// send asks for the next turn.
func (b *Bare) send(ctx context.Context, system string, msgs []any, tools []Tool, stop bool) (said, error) {
	if b.native() {
		return b.sendClaude(ctx, system, msgs, tools, stop)
	}
	var list []map[string]any
	for _, t := range tools {
		list = append(list, map[string]any{"type": "function", "function": map[string]any{"name": t.Name, "description": t.About, "parameters": t.Params}})
	}
	all := append([]any{map[string]any{"role": "system", "content": system}}, msgs...)
	ask := map[string]any{"messages": all}
	if len(list) > 0 {
		ask["tools"] = list
		if stop {
			ask["tool_choice"] = "none"
		}
	}
	var raw []byte
	if b.c.cloud != nil {
		if err := b.c.usage.take(time.Now()); err != nil {
			return said{}, err
		}
		ask["model"] = b.c.model
		ask["reasoning_effort"] = "low" // looking up a figure needs little thought
		if b.c.cloud.ID == "openai" {
			ask["max_completion_tokens"], ask["store"] = 6000, false
		} else {
			ask["max_tokens"] = 6000
		}
		var err error
		raw, err = b.c.call(ctx, http.MethodPost, b.c.cloud.talk, ask)
		var no cloudStatus
		if errors.As(err, &no) && no.code == http.StatusBadRequest { // a model without that setting
			delete(ask, "reasoning_effort")
			raw, err = b.c.call(ctx, http.MethodPost, b.c.cloud.talk, ask)
		}
		if err != nil {
			return said{}, err
		}
	} else {
		model, err := b.c.modelName(ctx)
		if err != nil {
			return said{}, err
		}
		ask["model"], ask["stream"], ask["max_tokens"], ask["temperature"] = model, false, answerTokens, 0.2
		ask["chat_template_kwargs"] = map[string]any{"enable_thinking": false}
		if stop {
			delete(ask, "tools")
			delete(ask, "tool_choice")
		}
		if raw, err = b.post(ctx, ask); err != nil {
			return said{}, err
		}
	}
	var out struct {
		Choices []struct {
			Message json.RawMessage `json:"message"`
			Finish  string          `json:"finish_reason"`
		} `json:"choices"`
	}
	var msg struct {
		Content string     `json:"content"`
		Refusal string     `json:"refusal"`
		Calls   []toolCall `json:"tool_calls"`
	}
	if json.Unmarshal(raw, &out) != nil || len(out.Choices) == 0 || json.Unmarshal(out.Choices[0].Message, &msg) != nil {
		return said{}, errors.New("the model sent an answer in the wrong format")
	}
	if msg.Refusal != "" {
		return said{}, errors.New("the model declined to answer")
	}
	return said{msg.Content, msg.Calls, out.Choices[0].Message, out.Choices[0].Finish == "length"}, nil
}

func (b *Bare) sendClaude(ctx context.Context, system string, msgs []any, tools []Tool, stop bool) (said, error) {
	if err := b.c.usage.take(time.Now()); err != nil {
		return said{}, err
	}
	ask := map[string]any{"model": b.c.model, "system": system, "messages": msgs, "max_tokens": 6000, "output_config": map[string]any{"effort": "low"}}
	var list []map[string]any
	for _, t := range tools {
		list = append(list, map[string]any{"name": t.Name, "description": t.About, "input_schema": t.Params})
	}
	if len(list) > 0 {
		ask["tools"] = list
		if stop {
			ask["tool_choice"] = map[string]any{"type": "none"}
		}
	}
	raw, err := b.c.call(ctx, http.MethodPost, "/messages", ask)
	var no cloudStatus
	if errors.As(err, &no) && no.code == http.StatusBadRequest {
		delete(ask, "output_config")
		raw, err = b.c.call(ctx, http.MethodPost, "/messages", ask)
	}
	if err != nil {
		return said{}, err
	}
	var out struct {
		Stop    string          `json:"stop_reason"`
		Content json.RawMessage `json:"content"`
	}
	var blocks []struct {
		Type, Text, ID, Name string
		Input                json.RawMessage
	}
	if json.Unmarshal(raw, &out) != nil || json.Unmarshal(out.Content, &blocks) != nil {
		return said{}, errors.New("Claude sent an answer in the wrong format")
	}
	if out.Stop == "refusal" {
		return said{}, errors.New("Claude declined to answer")
	}
	text, calls := "", []toolCall{}
	for _, x := range blocks {
		switch x.Type {
		case "text":
			text += x.Text
		case "tool_use":
			c := toolCall{ID: x.ID, Type: "function"}
			c.Function.Name, c.Function.Arguments = x.Name, string(x.Input)
			calls = append(calls, c)
		}
	}
	return said{text, calls, map[string]any{"role": "assistant", "content": out.Content}, out.Stop == "max_tokens"}, nil
}

// post sends one request to a model of the farmer's own.
func (b *Bare) post(ctx context.Context, ask any) ([]byte, error) {
	body, err := json.Marshal(ask)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.c.base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if b.c.key != "" {
		req.Header.Set("Authorization", "Bearer "+b.c.key)
	}
	res, err := b.c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach the model: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the model answered %s", res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}
