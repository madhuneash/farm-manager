package agent

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A local model is shown the picture directly, in one question without tools.
func TestPhotoCheckDirect(t *testing.T) {
	say, sent := "", ""
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = w.Write([]byte(`{"data":[{"id":"m"}]}`))
			return
		}
		var b bytes.Buffer
		_, _ = b.ReadFrom(r.Body)
		sent = b.String()
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":` + say + `}}]}`))
	}))
	defer ts.Close()
	b, err := NewBare(ts.URL+"/v1", "", "", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	req := PhotoCheckRequest{Title: "Country eggs", MediaType: "image/jpeg", Base64: "aGk="}
	say = `"{\"photo_seen\":true,\"shows\":\"a coil of rope\",\"match\":\"no\",\"fixes\":[\"white\",\"melt\"],\"compared\":\"made up\",\"sources\":[{\"title\":\"x\",\"url\":\"https://example.org\"}]}"`
	got, ok, err := b.PhotoCheck(t.Context(), req)
	if err != nil || !ok || got.Match != "no" || got.Shows != "a coil of rope" || len(got.Fixes) != 1 || got.Compared != "" || len(got.Sources) != 0 {
		t.Errorf("%+v %v %v", got, ok, err)
	}
	if !strings.Contains(sent, "data:image/jpeg;base64,aGk=") || strings.Contains(sent, `"tools"`) || strings.Contains(sent, "sold online, and say") {
		t.Errorf("sent %s", sent)
	}
	say = `"{\"photo_seen\":false,\"shows\":\"\",\"match\":\"yes\"}"`
	if got, ok, err = b.PhotoCheck(t.Context(), req); ok || err == nil {
		t.Errorf("no picture reached it: %+v", got)
	}
	var none *Bare
	if _, ok, err = none.PhotoCheck(t.Context(), req); ok || err != nil {
		t.Error("no model: the agent looks instead")
	}
}
