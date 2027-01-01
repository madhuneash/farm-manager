package markets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Posting to a market through its own official interface, with the farmer's own account. Errors never hold a token or
// the address that was called, because Instagram takes its token in the address.

// Problem is what a market answered, in words the farmer can act on.
type Problem struct {
	Code   int    // the HTTP status; 0 when nothing came back
	Say    string // what it said
	Signed bool   // the account has to be connected again
}

func (p *Problem) Error() string { return p.Say }

// Unclear tells whether a request may have been carried out although no good answer came back.
func Unclear(err error) bool {
	var p *Problem
	return errors.As(err, &p) && (p.Code == 0 || p.Code >= 500)
}

var poster = &http.Client{Timeout: 40 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// send makes one request and decodes the JSON answer. say reads the market's own error out of a refusal.
func send(ctx context.Context, name, method, address string, head map[string]string, body io.Reader, out any, say func([]byte) (string, bool)) error {
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return &Problem{Say: name + "'s address isn't right"}
	}
	for k, v := range head {
		req.Header.Set(k, v)
	}
	res, err := poster.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return &Problem{Say: name + " took too long to answer"}
		}
		return &Problem{Say: name + " can't be reached: check the internet connection"}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 20<<20))
	if err != nil {
		return &Problem{Say: name + "'s answer was cut off"}
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		p := &Problem{Code: res.StatusCode, Signed: res.StatusCode == http.StatusUnauthorized}
		words, signed := say(raw)
		p.Signed = p.Signed || signed
		switch {
		case res.StatusCode == http.StatusTooManyRequests:
			p.Say = name + " asks you to wait a while before trying again"
		case words != "":
			p.Say = name + " says: " + words
		default:
			p.Say = fmt.Sprintf("%s refused it (%d)", name, res.StatusCode)
		}
		return p
	}
	if out != nil && json.Unmarshal(raw, out) != nil {
		return &Problem{Code: 502, Say: name + "'s answer couldn't be read"}
	}
	return nil
}

func cut(s string, n int) string {
	if r := []rune(strings.Join(strings.Fields(s), " ")); len(r) > n {
		return string(r[:n-1]) + "…"
	} else {
		return string(r)
	}
}

// ---------------------------------------------------------------- Instagram

// InstagramBase is Instagram's own interface for professional accounts.
const InstagramBase = "https://graph.instagram.com"

const instagramVersion = "/v27.0"

// Instagram posts to the farmer's own professional account.
type Instagram struct {
	Base  string // InstagramBase; a stand-in in tests
	Token string
}

func (i Instagram) call(ctx context.Context, method, path string, q url.Values, out any) error {
	q.Set("access_token", i.Token)
	address, head, body := i.Base+path, map[string]string{"Accept": "application/json"}, io.Reader(nil)
	if method == http.MethodGet {
		address += "?" + q.Encode()
	} else {
		head["Content-Type"], body = "application/x-www-form-urlencoded", strings.NewReader(q.Encode())
	}
	return send(ctx, "Instagram", method, address, head, body, out, func(raw []byte) (string, bool) {
		var e struct {
			Error struct {
				Message string `json:"message"`
				User    string `json:"error_user_msg"`
				Code    int    `json:"code"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &e)
		words := e.Error.User
		if words == "" {
			words = e.Error.Message
		}
		return cut(strings.ReplaceAll(words, i.Token, "…"), 240), e.Error.Code == 190 // 190: the token has ended
	})
}

// Me tells whose account the token is for.
func (i Instagram) Me(ctx context.Context) (id, name string, err error) {
	type me struct {
		ID   string `json:"user_id"`
		Name string `json:"username"`
	}
	var r struct {
		me
		Data []me `json:"data"`
	}
	if err := i.call(ctx, http.MethodGet, instagramVersion+"/me", url.Values{"fields": {"user_id,username"}}, &r); err != nil {
		return "", "", err
	}
	if r.ID == "" && len(r.Data) > 0 {
		r.me = r.Data[0]
	}
	if r.ID == "" {
		return "", "", &Problem{Code: 502, Say: "Instagram didn't say which account this is"}
	}
	return r.ID, r.Name, nil
}

// Renew gives a token that lasts another 60 days. The old one must be a day old.
func (i Instagram) Renew(ctx context.Context) (token string, lasts time.Duration, err error) {
	var r struct {
		Token string `json:"access_token"`
		Secs  int64  `json:"expires_in"`
	}
	if err := i.call(ctx, http.MethodGet, "/refresh_access_token", url.Values{"grant_type": {"ig_refresh_token"}}, &r); err != nil {
		return "", 0, err
	}
	if r.Token == "" {
		return "", 0, &Problem{Code: 502, Say: "Instagram didn't renew the connection"}
	}
	return r.Token, time.Duration(r.Secs) * time.Second, nil
}

// Draft hands Instagram the photo's address and the words. Nothing shows yet.
func (i Instagram) Draft(ctx context.Context, account, image, caption, alt string) (string, error) {
	return i.made(ctx, "/"+url.PathEscape(account)+"/media", url.Values{"image_url": {image}, "caption": {caption}, "alt_text": {alt}})
}

// Publish shows a finished draft to everyone.
func (i Instagram) Publish(ctx context.Context, account, draft string) (string, error) {
	return i.made(ctx, "/"+url.PathEscape(account)+"/media_publish", url.Values{"creation_id": {draft}})
}

func (i Instagram) made(ctx context.Context, path string, q url.Values) (string, error) {
	var r struct {
		ID string `json:"id"`
	}
	if err := i.call(ctx, http.MethodPost, instagramVersion+path, q, &r); err != nil {
		return "", err
	}
	if r.ID == "" {
		return "", &Problem{Code: 502, Say: "Instagram's answer couldn't be read"}
	}
	return r.ID, nil
}

// Draft states.
const (
	DraftReady = "FINISHED"
	DraftShown = "PUBLISHED"
)

// State says how far a draft is: IN_PROGRESS, FINISHED, PUBLISHED, ERROR or EXPIRED.
func (i Instagram) State(ctx context.Context, draft string) (string, error) {
	var r struct {
		Code string `json:"status_code"`
	}
	err := i.call(ctx, http.MethodGet, instagramVersion+"/"+url.PathEscape(draft), url.Values{"fields": {"status_code"}}, &r)
	return r.Code, err
}

// Link is the post's own page.
func (i Instagram) Link(ctx context.Context, post string) (string, error) {
	var r struct {
		Link string `json:"permalink"`
	}
	err := i.call(ctx, http.MethodGet, instagramVersion+"/"+url.PathEscape(post), url.Values{"fields": {"permalink"}}, &r)
	return r.Link, err
}

// Caption joins the title and the description, which Instagram shows as one text.
func Caption(title, body string) string {
	if strings.HasPrefix(strings.ToLower(body), strings.ToLower(title)) {
		return body
	}
	return title + "\n\n" + body
}

// CaptionStop says why Instagram wouldn't take a text, or "".
func CaptionStop(text string) string {
	tags, names := 0, 0
	for _, w := range strings.Fields(text) {
		if len(w) > 1 && w[0] == '#' {
			tags++
		}
		if len(w) > 1 && w[0] == '@' {
			names++
		}
	}
	switch {
	case len([]rune(text)) > 2200:
		return "Instagram takes at most 2200 letters: make the description shorter"
	case tags > 30:
		return "Instagram takes at most 30 hashtags"
	case names > 20:
		return "Instagram takes at most 20 @names"
	}
	return ""
}

func jsonBody(v any) (io.Reader, error) {
	raw, err := json.Marshal(v)
	return bytes.NewReader(raw), err
}
