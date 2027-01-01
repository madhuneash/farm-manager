package agent

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCutOut(t *testing.T) {
	for id, want := range map[string]struct{ path, reply string }{
		"openai": {"/images/edits", `{"data":[{"b64_json":"aGVsbG8="}]}`},
		"gemini": {"/interactions", `{"steps":[{"type":"model_output","content":[{"type":"image","data":"aGVsbG8="}]}]}`},
		"claude": {},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			if r.URL.Path != want.path || !json.Valid(raw) || !strings.Contains(string(raw), `"transparent"`) || !strings.Contains(string(raw), "anBn") || strings.Contains(string(raw), "k-1") {
				t.Error(id, r.URL.Path, string(raw))
			}
			if id == "gemini" && (r.Header.Get("Api-Revision") == "" || r.Header.Get("x-goog-api-key") != "k-1") {
				t.Error("headers", r.Header)
			}
			_, _ = w.Write([]byte(want.reply))
		}))
		c, err := NewCloud(CloudConfig{Provider: id, Key: "k-1", BaseURL: srv.URL})
		if err != nil {
			t.Fatal(err)
		}
		got, err := c.CutOut(t.Context(), []byte("jpg"))
		if able := want.path != ""; able != c.CanCutOut() || able != (err == nil) || able && string(got) != "hello" {
			t.Error(id, string(got), err)
		}
		srv.Close()
	}
}
