package farmsync

import (
	"bytes"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/madhuneash/farm-manager/internal/weather"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Client is a phone's end of the link.
type Client struct {
	Store *Store
	Name  string // shown on the laptop, e.g. the phone's model
	// Weather takes in the laptop's forecast. May be nil.
	Weather *weather.Client

	mu sync.Mutex // one sync at a time
}

// Link is the pairing as the phone sees it.
type Link struct {
	URL         string  `json:"url"`
	Fingerprint string  `json:"fingerprint"`
	UserID      string  `json:"user_id"`
	LastSyncAt  *string `json:"last_sync_at"`
	LastError   string  `json:"last_error"`
	token       string
	hubNode     string
	lastSent    int64
	lastRecv    int64
}

// ErrNotPaired means the phone has no laptop yet.
var ErrNotPaired = errors.New("this phone is not paired with a laptop")

// NormalizeURL accepts "192.168.1.20", "192.168.1.20:8445" or a full https:// address.
func NormalizeURL(in string) (string, error) {
	in = strings.TrimSpace(in)
	if in == "" {
		return "", errors.New("type the laptop's address")
	}
	if !strings.Contains(in, "://") {
		in = "https://" + in
	}
	u, err := url.Parse(in)
	if err != nil || u.Hostname() == "" {
		return "", errors.New("that address doesn't look right")
	}
	if u.Scheme != "https" {
		return "", errors.New("the phone link always uses https")
	}
	if u.Port() == "" {
		u.Host = net.JoinHostPort(u.Hostname(), fmt.Sprint(DefaultPort))
	}
	return "https://" + u.Host, nil
}

// httpClient trusts exactly one certificate: the laptop's, by fingerprint. An empty pin records the
// fingerprint it meets instead (used once, so the person can compare it with the laptop's screen).
func httpClient(pin string, seen *string) *http.Client {
	cfg := &tls.Config{
		MinVersion:         tls.VersionTLS13,
		InsecureSkipVerify: true, // a self-signed certificate: checked by fingerprint below instead
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("no certificate")
			}
			fp := Fingerprint(cs.PeerCertificates[0].Raw)
			if seen != nil {
				*seen = fp
			}
			if pin != "" && fp != pin {
				return fmt.Errorf("the laptop's certificate has changed (%s): if you did not reinstall Farm Manager there, someone may be in the way", fp)
			}
			return nil
		},
	}
	// An unreachable laptop fails within seconds; a reachable one gets time to send a big first sync.
	dial := &net.Dialer{Timeout: 8 * time.Second}
	return &http.Client{Timeout: 90 * time.Second, Transport: &http.Transport{TLSClientConfig: cfg, Proxy: nil, DialContext: dial.DialContext, TLSHandshakeTimeout: 8 * time.Second}}
}

// Probe connects to a laptop and returns its certificate's fingerprint, to show before pairing.
func (c *Client) Probe(ctx context.Context, addr string) (string, string, error) {
	u, err := NormalizeURL(addr)
	if err != nil {
		return "", "", err
	}
	var seen string
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u+"/link/v1/hello", nil)
	resp, err := httpClient("", &seen).Do(req)
	if err != nil {
		return "", "", fmt.Errorf("could not reach the laptop at %s: is Farm Manager running there, and the phone on the same Wi-Fi or Tailscale?", u)
	}
	defer resp.Body.Close()
	var hello map[string]string
	_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&hello)
	if hello["app"] != "farm-manager" {
		return "", "", errors.New("that address answers, but it isn't Farm Manager's phone link")
	}
	if hello["schema"] != SchemaVersion {
		return "", "", fmt.Errorf("the laptop runs another version of Farm Manager (%s, this phone %s): update both", hello["schema"], SchemaVersion)
	}
	return u, seen, nil
}

// Pair joins the laptop with the code shown there. The laptop's account replaces any account made
// on the phone, and everything made on the phone so far is kept and sent at the first sync.
func (c *Client) Pair(ctx context.Context, addr, fingerprint, code string) (Link, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	u, err := NormalizeURL(addr)
	if err != nil {
		return Link{}, err
	}
	body, _ := json.Marshal(pairRequest{Code: strings.TrimSpace(code), Node: c.Store.Node, Name: c.Name})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, u+"/link/v1/pair", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient(fingerprint, nil).Do(req)
	if err != nil {
		return Link{}, fmt.Errorf("pairing failed: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return Link{}, errors.New(errorText(raw, resp.Status))
	}
	var reply PairReply
	if err := DecodeRows(raw, &reply); err != nil || reply.Token == "" || reply.User.Data == nil {
		return Link{}, errors.New("the laptop's answer was not understood")
	}
	rows := []Row{reply.User}
	normalize(rows)
	userID := str(reply.User.PK[0])
	if err := c.Store.adopt(ctx, rows[0]); err != nil {
		return Link{}, err
	}
	if _, err := c.Store.DB.ExecContext(ctx, `INSERT INTO sync_link(id,url,fingerprint,token,hub_node,user_id,created_at) VALUES (1,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET url=excluded.url, fingerprint=excluded.fingerprint, token=excluded.token, hub_node=excluded.hub_node,
		user_id=excluded.user_id, last_sent=0, last_recv=0, last_error='', created_at=excluded.created_at`,
		u, fingerprint, reply.Token, reply.HubNode, userID, c.Store.stamp()); err != nil {
		return Link{}, err
	}
	return c.Store.link(ctx)
}

// adopt puts the laptop's account on the phone. Records made under an account created on the phone
// move to the laptop's account, and the phone's own account is removed.
func (s *Store) adopt(ctx context.Context, user Row) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return err
	}
	userID := str(user.PK[0])
	email := str(user.Data["email"])
	var locals []string
	rows, err := tx.QueryContext(ctx, `SELECT id FROM users WHERE id<>?`, userID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		locals = append(locals, id)
	}
	rows.Close()
	// The same email may already be used by the phone's own account; free it first.
	if _, err := tx.ExecContext(ctx, `UPDATE users SET email = id || '@replaced.invalid' WHERE email=? COLLATE NOCASE AND id<>?`, email, userID); err != nil {
		return err
	}
	t, _ := tableByName("users")
	data := map[string]any{}
	for k, v := range user.Data {
		if s.cols["users"][k] {
			data[k] = v
		}
	}
	if err := setApply(ctx, tx, user.Version, user.Node); err != nil {
		return err
	}
	if err := upsert(ctx, tx, t, data); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sync_apply`); err != nil {
		return err
	}
	for _, old := range locals {
		for _, ref := range userColumns {
			q := `UPDATE ` + ref[0] + ` SET ` + ref[1] + `=? WHERE ` + ref[1] + `=?`
			if ref[0] == "farm_members" {
				q = `UPDATE OR IGNORE farm_members SET user_id=? WHERE user_id=?`
			}
			if _, err := tx.ExecContext(ctx, q, userID, old); err != nil {
				return fmt.Errorf("moving records to the laptop's account: %w", err)
			}
		}
		for _, q := range []string{`DELETE FROM farm_members WHERE user_id=?`, `DELETE FROM sessions WHERE user_id=?`, `DELETE FROM users WHERE id=?`} {
			if _, err := tx.ExecContext(ctx, q, old); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// userColumns are the columns that name a user, as table and column.
var userColumns = [][2]string{
	{"farm_members", "user_id"}, {"sessions", "user_id"}, {"audit_log", "user_id"},
	{"events", "created_by"}, {"money_entries", "created_by"}, {"stock_moves", "created_by"},
	{"water_logs", "created_by"}, {"plot_logs", "created_by"}, {"advice", "created_by"},
	{"houseplant_logs", "created_by"}, {"plant_ids", "created_by"}, {"help_requests", "created_by"},
	{"workers", "created_by"}, {"work_days", "created_by"}, {"worker_payments", "created_by"}, {"orders", "created_by"},
	{"order_payments", "created_by"}, {"market_prices", "created_by"}, {"market_runs", "created_by"}, {"crop_history", "created_by"},
}

func (s *Store) link(ctx context.Context) (Link, error) {
	var l Link
	var last sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT url, fingerprint, token, hub_node, user_id, last_sent, last_recv, last_sync_at, last_error FROM sync_link WHERE id=1`).
		Scan(&l.URL, &l.Fingerprint, &l.token, &l.hubNode, &l.UserID, &l.lastSent, &l.lastRecv, &last, &l.LastError)
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNotPaired
	}
	if last.Valid {
		l.LastSyncAt = &last.String
	}
	return l, err
}

// Status returns the pairing, or ErrNotPaired.
func (c *Client) Status(ctx context.Context) (Link, error) { return c.Store.link(ctx) }

// Unpair forgets the laptop. The farm stays on the phone.
func (c *Client) Unpair(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, err := c.Store.DB.ExecContext(ctx, `DELETE FROM sync_link`)
	return err
}

// Summary says what one sync did.
type Summary struct {
	Sent       int      `json:"sent"`
	Received   int      `json:"received"`
	Renumbered []string `json:"renumbered,omitempty"`
	At         string   `json:"at"`
}

// Sync sends the phone's changes and brings the laptop's, page by page, until both are level.
func (c *Client) Sync(ctx context.Context) (Summary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, err := c.Store.link(ctx)
	if err != nil {
		return Summary{}, err
	}
	sum, err := c.run(ctx, l)
	msg := ""
	if err != nil {
		err = plainNetError(err, l.URL)
		msg = err.Error()
	}
	if err == nil {
		_, _ = c.Store.DB.ExecContext(ctx, `UPDATE sync_link SET last_sync_at=?, last_error='' WHERE id=1`, c.Store.stamp())
	} else {
		_, _ = c.Store.DB.ExecContext(ctx, `UPDATE sync_link SET last_error=? WHERE id=1`, msg)
	}
	return sum, err
}

func (c *Client) run(ctx context.Context, l Link) (Summary, error) {
	sum := Summary{At: c.Store.stamp()}
	hc := httpClient(l.Fingerprint, nil)
	for page := 0; page < 10000; page++ {
		rows, sentUpto, moreHere, err := c.Store.Export(ctx, l.lastSent, PageSize, &Scope{SkipNode: l.hubNode})
		if err != nil {
			return sum, err
		}
		seqs, err := c.Store.Sequences(ctx, nil)
		if err != nil {
			return sum, err
		}
		body, err := json.Marshal(SyncRequest{Node: c.Store.Node, Schema: SchemaVersion, Since: l.lastRecv, Rows: rows, Sequences: seqs})
		if err != nil {
			return sum, err
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, l.URL+"/link/v1/sync", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+l.token)
		resp, err := hc.Do(req)
		if err != nil {
			return sum, fmt.Errorf("could not reach the laptop: %w", err)
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		resp.Body.Close()
		if err != nil {
			return sum, err
		}
		if resp.StatusCode != 200 {
			return sum, errors.New(errorText(raw, resp.Status))
		}
		var reply SyncReply
		if err := DecodeRows(raw, &reply); err != nil {
			return sum, errors.New("the laptop's answer was not understood")
		}
		if reply.Node != l.hubNode {
			return sum, errors.New("a different laptop answered: pair again")
		}
		normalize(reply.Rows)
		res, err := c.Store.Apply(ctx, reply.Rows, reply.Sequences, AsSpoke, nil, -1)
		if err != nil {
			return sum, err
		}
		sum.Sent += reply.Result.Applied
		sum.Received += res.Applied
		sum.Renumbered = append(sum.Renumbered, reply.Result.Renumber...)
		for _, w := range reply.Weather {
			c.Weather.Put(w.Latitude, w.Longitude, w)
		}
		l.lastSent, l.lastRecv = sentUpto, reply.Upto
		if _, err := c.Store.DB.ExecContext(ctx, `UPDATE sync_link SET last_sent=?, last_recv=? WHERE id=1`, l.lastSent, l.lastRecv); err != nil {
			return sum, err
		}
		if !moreHere && !reply.More {
			return sum, nil
		}
	}
	return sum, errors.New("the sync did not finish")
}

func errorText(raw []byte, status string) string {
	var e map[string]string
	if json.Unmarshal(raw, &e) == nil && e["error"] != "" {
		return e["error"]
	}
	return "the laptop answered " + status
}

// Ask sends work only the laptop can do (kind "plant-id") and returns the laptop's status and JSON answer.
func (c *Client) Ask(ctx context.Context, kind string, body []byte) (int, []byte, error) {
	l, err := c.Store.link(ctx)
	if err != nil {
		return 0, nil, err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, l.URL+"/link/v1/ask/"+url.PathEscape(kind), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+l.token)
	hc := httpClient(l.Fingerprint, nil)
	hc.Timeout = AskTimeout // the laptop holds the request open until its answer is ready
	resp, err := hc.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("could not reach the laptop: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, raw, err
}

// plainNetError turns a failed connection into words a farmer can act on; other errors pass through.
func plainNetError(err error, url string) error {
	var ne net.Error
	var op *net.OpError
	if errors.As(err, &op) || (errors.As(err, &ne) && ne.Timeout()) {
		return fmt.Errorf("can't reach the laptop at %s: check that Farm Manager is running there and that the phone is on the same Wi-Fi or Tailscale", url)
	}
	return err
}

// MoveTo points the pairing at another address of the same laptop, such as its Tailscale address in
// place of its Wi-Fi one. The laptop must show the certificate paired with, so no other computer can
// take its place.
func (c *Client) MoveTo(ctx context.Context, addr string) (Link, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, err := c.Store.link(ctx)
	if err != nil {
		return l, err
	}
	u, fp, err := c.Probe(ctx, addr)
	if err != nil {
		return l, err
	}
	if !sameFingerprint(fp, l.Fingerprint) {
		return l, errors.New("that address answers, but it isn't the laptop this phone is paired with (its certificate differs)")
	}
	if _, err := c.Store.DB.ExecContext(ctx, `UPDATE sync_link SET url=?, last_error='' WHERE id=1`, u); err != nil {
		return l, err
	}
	return c.Store.link(ctx)
}

func sameFingerprint(a, b string) bool {
	norm := func(s string) string { return strings.ToUpper(strings.NewReplacer(" ", "", ":", "").Replace(s)) }
	return norm(a) != "" && norm(a) == norm(b)
}
