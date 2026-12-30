package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farmsync"
)

// The shop lives on the laptop, because only one place may decide who gets the last one. A paired phone works it live:
// its own engine passes each shop request over the phone link, and the laptop answers as if it were asked there, with the
// same checks on who may do what.

type shopAsk struct {
	FarmID string          `json:"farm_id"`
	Method string          `json:"method"`
	Path   string          `json:"path"` // after /shop, with its query
	Body   json.RawMessage `json:"body,omitempty"`
}

// shopOnLaptop passes a phone's shop request to its laptop.
func (s *Server) shopOnLaptop(w http.ResponseWriter, r *http.Request, f account.Farm) {
	refuse := func(status int, code, msg string) {
		writeJSON(w, status, map[string]string{"error": msg, "code": code})
	}
	if s.LinkClient == nil || !s.linkPaired(r.Context()) {
		refuse(http.StatusConflict, "not_paired", "the website shop runs on your laptop: pair this phone with it first, in Settings")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
	if err != nil {
		refuse(http.StatusRequestEntityTooLarge, "too_large", "the photo is too large")
		return
	}
	in := shopAsk{FarmID: f.ID, Method: r.Method, Path: strings.TrimPrefix(r.URL.EscapedPath(), "/api/farms/"+url.PathEscape(f.ID)+"/shop"), Body: raw}
	if len(raw) == 0 {
		in.Body = nil
	}
	if r.URL.RawQuery != "" {
		in.Path += "?" + r.URL.RawQuery
	}
	body, err := json.Marshal(in)
	if err != nil {
		refuse(http.StatusBadRequest, "bad", "the request is malformed")
		return
	}
	change := r.Method != http.MethodGet
	if change || strings.HasPrefix(in.Path, "/candidates") {
		// Eggs logged on the phone a minute ago must count.
		if _, err := s.LinkClient.Sync(r.Context()); err != nil {
			s.Log.Warn("sync before a shop change", "err", err)
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	code, reply, err := s.LinkClient.Ask(ctx, "shop", body)
	if errors.Is(err, farmsync.ErrNotPaired) {
		refuse(http.StatusConflict, "not_paired", "the website shop runs on your laptop: pair this phone with it first, in Settings")
		return
	}
	if err != nil {
		s.Log.Warn("shop on the laptop", "err", err)
		refuse(http.StatusBadGateway, "laptop_away", "the shop runs on your laptop, which can't be reached now. Check that it is on, and that the phone is on the same Wi-Fi or Tailscale")
		return
	}
	if change && code < 300 {
		if _, err := s.LinkClient.Sync(r.Context()); err != nil { // orders, money and sold animals come over
			s.Log.Warn("sync after a shop change", "err", err)
		}
	}
	kind := "application/json"
	if len(reply) > 0 && reply[0] != '{' && reply[0] != '[' {
		kind = http.DetectContentType(reply) // a photo or an invoice
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(code)
	_, _ = w.Write(reply)
}

// linkShop answers one, on the laptop. Only the shop's own routes can be reached this way.
func (s *Server) linkShop(ctx context.Context, userID string, body []byte) (int, []byte) {
	fail := func(code int, msg string) (int, []byte) {
		b, _ := json.Marshal(map[string]string{"error": msg})
		return code, b
	}
	var in shopAsk
	if err := json.Unmarshal(body, &in); err != nil || in.FarmID == "" || in.Path != "" && in.Path[0] != '/' && in.Path[0] != '?' {
		return fail(http.StatusBadRequest, "the request is malformed")
	}
	if s.Shop == nil || s.shopMux == nil {
		return fail(http.StatusNotFound, "the laptop has no website shop")
	}
	r, err := http.NewRequestWithContext(context.WithValue(ctx, linkUserKey{}, userID), in.Method, "/api/farms/"+url.PathEscape(in.FarmID)+"/shop"+in.Path, bytes.NewReader(in.Body))
	if err != nil {
		return fail(http.StatusBadRequest, "the request is malformed")
	}
	rec := &reply{head: http.Header{}, code: http.StatusOK}
	s.shopMux.ServeHTTP(rec, r)
	return rec.code, rec.body.Bytes()
}

type linkUserKey struct{}

// reply keeps a handler's answer to send over the link.
type reply struct {
	head http.Header
	code int
	body bytes.Buffer
}

func (r *reply) Header() http.Header         { return r.head }
func (r *reply) WriteHeader(code int)        { r.code = code }
func (r *reply) Write(b []byte) (int, error) { return r.body.Write(b) }
