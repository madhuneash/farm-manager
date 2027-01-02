package agent

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAnAnswerThatRanOutOfRoomEndsWhole(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			fmt.Fprint(w, `{"data":[{"id":"small"}]}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		asked = string(b)
		fmt.Fprint(w, `{"choices":[{"finish_reason":"length","message":{"role":"assistant","content":"Give 2.5 ml first. Then call the vet.\n\nNever give more than"}}]}`)
	}))
	defer srv.Close()
	b, err := NewBare(srv.URL, "", "", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.Talk(context.Background(), "", []Turn{{"user", "dose?"}}, nil, 0, nil)
	if err != nil || !strings.HasPrefix(got, "Give 2.5 ml first. Then call the vet.\n\n(") || strings.Contains(got, "more than") {
		t.Errorf("%q %v", got, err)
	}
	if !strings.Contains(asked, `"max_tokens":1600`) {
		t.Error(asked)
	}
}
