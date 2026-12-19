package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeClaude stands in for Anthropic's Messages API. Its first reply is a turn paused mid-search (as the API
// sends when its server-side tool loop needs another round); the next one carries the answer, split over
// text blocks the way cited answers are.
func fakeClaude(t *testing.T, answer func() string, bodies *[]map[string]any) *httptest.Server {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("Authorization") != "Bearer sk-test" {
			w.WriteHeader(401)
			fmt.Fprint(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
			return
		}
		if !strings.Contains(r.Header.Get("Anthropic-Beta"), "server-side-fallback-2026-07-01") {
			t.Errorf("fallback beta missing: %q", r.Header.Get("Anthropic-Beta"))
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		*bodies = append(*bodies, body)
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			fmt.Fprint(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","stop_reason":"pause_turn",
				"container":{"id":"container_1","expires_at":"2026-12-19T12:00:00Z"},
				"content":[{"type":"server_tool_use","id":"srvtoolu_1","name":"web_search","input":{"query":"Coimbatore lumpy skin disease December 2026"}}],
				"usage":{"input_tokens":1200,"output_tokens":40}}`)
			return
		}
		a := answer()
		half := len(a) / 2
		out, _ := json.Marshal(map[string]any{"id": "msg_2", "type": "message", "role": "assistant", "model": "claude-opus-5-5",
			"stop_reason": "end_turn", "container": map[string]any{"id": "container_1", "expires_at": "2026-12-19T12:00:00Z"},
			"content": []any{
				map[string]any{"type": "web_search_tool_result", "tool_use_id": "srvtoolu_1", "content": []any{}},
				map[string]any{"type": "text", "text": a[:half]},
				map[string]any{"type": "text", "text": a[half:]},
			},
			"usage": map[string]any{"input_tokens": 9000, "output_tokens": 800}})
		w.Write(out)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestClaudeWatch(t *testing.T) {
	var bodies []map[string]any
	var pagesURL string
	c0, pages := testChat(t, nil)
	pagesURL = pages.URL
	srv := fakeClaude(t, func() string {
		return "I searched the state's news.\n```json\n" + fmt.Sprintf(`{"summary":"Checked Tamil Nadu news.","alerts":[
 {"disease":"Lumpy skin disease (LSD)","species":["cattle"],"level":"alert","place":"Coimbatore","scope":"district","reported_on":"2026-12-10","summary":"12 cases","advice":"Vaccinate","vaccine_ids":["lsd"],"sources":[{"title":"News","url":"%[1]s/lsd-news"}]},
 {"disease":"African swine fever","species":["pig"],"level":"warn","place":"Kerala","scope":"state","reported_on":"2026-12-01","summary":"x","advice":"y","sources":[{"title":"Wrong page","url":"%[1]s/unrelated"}]}],
 "checked":[{"title":"Dept","url":"%[1]s/lsd-news"}]}`, pagesURL) + "\n```"
	}, &bodies)
	c, err := NewClaude("sk-test", "", srv.URL, 0)
	if err != nil {
		t.Fatal(err)
	}
	c.chat.fetch = c0.chat.fetch
	res, err := c.Watch(context.Background(), WatchRequest{Country: "IN", State: "Tamil Nadu", District: "Coimbatore", Today: "2026-12-19"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Alerts) != 1 || res.Alerts[0].Disease != "Lumpy skin disease (LSD)" {
		t.Fatalf("want LSD kept and the unsupported ASF report dropped: %+v", res.Alerts)
	}
	if res.Model != "Claude: claude-opus-5-5" {
		t.Errorf("model label %q", res.Model)
	}
	if len(bodies) != 2 {
		t.Fatalf("want the paused turn resumed once, got %d requests", len(bodies))
	}
	first, second := bodies[0], bodies[1]
	if first["model"] != "claude-opus-5-5" || first["fallbacks"] != "default" {
		t.Errorf("request: model %v fallbacks %v", first["model"], first["fallbacks"])
	}
	tools, _ := first["tools"].([]any)
	if len(tools) != 2 || tools[0].(map[string]any)["type"] != "web_search_20260318" || tools[1].(map[string]any)["type"] != "web_fetch_20260318" {
		t.Errorf("tools: %v", first["tools"])
	}
	if oc, _ := first["output_config"].(map[string]any); oc["effort"] != "medium" {
		t.Errorf("effort: %v", first["output_config"])
	}
	if msgs, _ := second["messages"].([]any); len(msgs) != 2 || msgs[1].(map[string]any)["role"] != "assistant" || second["container"] != "container_1" {
		t.Errorf("resume should send the paused turn back with its container: %v", second)
	}
}

func TestClaudePlantAndBadKey(t *testing.T) {
	var bodies []map[string]any
	srv := fakeClaude(t, func() string {
		return `{"is_plant":true,"matches":[{"common_name":"Swiss cheese plant","scientific_name":"Monstera deliciosa","confidence":0.92,"why":"Split, heart-shaped leaves"}],"health":"Looks healthy"}`
	}, &bodies)
	c, _ := NewClaude("sk-test", "", srv.URL, 0)
	res, err := c.Plant(context.Background(), PlantRequest{ImageBase64: "/9j/4AAQ", MediaType: "image/jpeg", Country: "IN"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Matches) == 0 || res.Matches[0].ScientificName != "Monstera deliciosa" {
		t.Fatalf("plant: %+v", res)
	}
	content := bodies[0]["messages"].([]any)[0].(map[string]any)["content"].([]any)
	if img := content[0].(map[string]any); img["type"] != "image" || img["source"].(map[string]any)["media_type"] != "image/jpeg" {
		t.Errorf("photo not sent as an image block: %v", content[0])
	}
	bad, _ := NewClaude("wrong", "", srv.URL, 0)
	if _, err := bad.Plant(context.Background(), PlantRequest{ImageBase64: "/9j/4AAQ", MediaType: "image/jpeg"}); err == nil || !strings.Contains(err.Error(), "refused the API key") {
		t.Errorf("bad key: %v", err)
	}
	if c, _ := NewClaude("  ", "", "", 0); c != nil {
		t.Error("an empty key should mean no Claude client")
	}
}

func TestClaudeHead(t *testing.T) {
	var bodies []map[string]any
	srv := fakeClaude(t, func() string { return `{"found":true,"x":0.62,"y":0.10,"w":0.5,"h":0.35}` }, &bodies)
	c, _ := NewClaude("sk-test", "", srv.URL, 0)
	box, err := c.Head(context.Background(), "image/jpeg", "/9j/4AAQ", "a cow")
	if err != nil {
		t.Fatal(err)
	}
	if !box.Found || box.X != 0.62 || box.W > 0.381 || box.W < 0.379 {
		t.Fatalf("box should be kept inside the photo: %+v", box)
	}
	if _, ok := bodies[0]["tools"]; ok {
		t.Error("framing a photo shouldn't search the web")
	}
}

func TestClaudeMonthlyCapAndTest(t *testing.T) {
	var bodies []map[string]any
	srv := fakeClaude(t, func() string { return "OK" }, &bodies)
	file := t.TempDir() + "/usage.json"
	c, _ := NewClaudeLimited("sk-test", "", srv.URL, 0, file, 2)
	if _, err := c.Test(context.Background()); err != nil { // one paused turn, resumed: still one counted request
		t.Fatal(err)
	}
	if n, limit, ok := c.Usage(); !ok || n != 1 || limit != 2 {
		t.Fatalf("usage %d/%d %v", n, limit, ok)
	}
	if _, err := c.Test(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Test(context.Background()); err == nil || !strings.Contains(err.Error(), "limit of 2") {
		t.Fatalf("third request should be refused: %v", err)
	}
	again, _ := NewClaudeLimited("sk-test", "", srv.URL, 0, file, 2) // the count survives a restart
	if n, _, _ := again.Usage(); n != 2 {
		t.Errorf("count after restart: %d", n)
	}
}
