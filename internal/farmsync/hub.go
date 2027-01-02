package farmsync

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"github.com/madhuneash/farm-manager/internal/weather"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// DefaultPort is where the laptop listens for its phones.
const DefaultPort = 8445

// PageSize is how many changes travel in one request.
const PageSize = 1000

// Hub is the laptop's end of the link: it pairs phones and answers their syncs.
type Hub struct {
	Store *Store
	Cert  tls.Certificate
	Log   *slog.Logger
	// Ask answers a paired phone's request for work only the laptop can do ("plant-id": its local agent
	// identifies a photo). It gets the phone's account and the request body and returns a status and JSON.
	Ask func(ctx context.Context, userID, kind string, body []byte) (int, []byte)
	// Weather is the laptop's, sent along so that both plan the watering by the same forecast. May be nil.
	Weather *weather.Client

	mu       sync.Mutex
	pairing  *pairing
	loopback bool // listening only on this computer: phones reach it only through a USB forward
}

type pairing struct {
	codeHash [32]byte
	user     string
	expires  time.Time
	tries    int
}

// Fingerprint is the SHA-256 of a certificate, grouped for reading aloud: 3F2A 9C01 ...
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	h := strings.ToUpper(hex.EncodeToString(sum[:]))
	var parts []string
	for i := 0; i < len(h); i += 4 {
		parts = append(parts, h[i:i+4])
	}
	return strings.Join(parts, " ")
}

// Fingerprint of the hub's certificate.
func (h *Hub) Fingerprint() string { return Fingerprint(h.Cert.Certificate[0]) }

// LoadOrCreateCert keeps the link's self-signed certificate next to the database. Phones pin its
// fingerprint at pairing, so it must stay the same: back up the two files with the database.
func LoadOrCreateCert(dir string) (tls.Certificate, error) {
	certFile, keyFile := filepath.Join(dir, "link-cert.pem"), filepath.Join(dir, "link-key.pem")
	if c, err := tls.LoadX509KeyPair(certFile, keyFile); err == nil {
		return c, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "Farm Manager phone link"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(30, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return tls.Certificate{}, err
	}
	return tls.LoadX509KeyPair(certFile, keyFile)
}

// PairCode is shown on the laptop for the person to type on the phone.
type PairCode struct {
	Code        string    `json:"code"`
	ExpiresAt   time.Time `json:"expires_at"`
	Fingerprint string    `json:"fingerprint"`
	Addresses   []string  `json:"addresses"`
	Port        int       `json:"port"`
}

// NewPairCode starts a pairing window of ten minutes for a user; it replaces any earlier code.
func (h *Hub) NewPairCode(userID string, port int) PairCode {
	n, _ := rand.Int(rand.Reader, big.NewInt(100000000))
	code := fmt.Sprintf("%08d", n.Int64())
	h.mu.Lock()
	h.pairing = &pairing{codeHash: sha256.Sum256([]byte(code)), user: userID, expires: time.Now().Add(10 * time.Minute)}
	h.mu.Unlock()
	return PairCode{Code: code, ExpiresAt: h.pairing.expires, Fingerprint: h.Fingerprint(), Addresses: h.Addresses(), Port: port}
}

// checkCode spends one attempt; five wrong codes end the window.
func (h *Hub) checkCode(code string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.pairing
	if p == nil || time.Now().After(p.expires) {
		h.pairing = nil
		return "", false
	}
	sum := sha256.Sum256([]byte(code))
	if subtle.ConstantTimeCompare(sum[:], p.codeHash[:]) != 1 {
		p.tries++
		if p.tries >= 5 {
			h.pairing = nil
		}
		return "", false
	}
	h.pairing = nil // a code pairs one phone
	return p.user, true
}

// Handler serves the link: /link/v1/hello, /link/v1/pair and /link/v1/sync.
func (h *Hub) Handler() http.Handler {
	if h.Log == nil {
		h.Log = slog.Default()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /link/v1/hello", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"app": "farm-manager", "schema": SchemaVersion, "node": h.Store.Node})
	})
	mux.HandleFunc("POST /link/v1/pair", h.pair)
	mux.HandleFunc("POST /link/v1/sync", h.sync)
	mux.HandleFunc("POST /link/v1/ask/{kind}", h.ask)
	return privateOnly(mux)
}

// privateOnly answers only devices on a home network, Tailscale or this computer.
func privateOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		if err != nil || ip == nil || !IsPrivate(ip) {
			http.Error(w, "only devices on your own network can sync", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

var cgnat = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)} // Tailscale

// IsPrivate reports addresses of home networks, Tailscale and this computer.
func IsPrivate(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || cgnat.Contains(ip)
}

// Addresses lists the addresses a phone can pair with: only this computer when the hub listens
// only here (a phone then needs a USB forward), else the home-network and Tailscale addresses.
func (h *Hub) Addresses() []string {
	h.mu.Lock()
	lb := h.loopback
	h.mu.Unlock()
	if lb {
		return []string{"127.0.0.1"}
	}
	return LocalAddresses()
}

// IsTailscale reports a Tailscale address, which a phone reaches at home and away alike.
func IsTailscale(addr string) bool {
	ip := net.ParseIP(addr)
	return ip != nil && cgnat.Contains(ip)
}

// LoopbackOnly reports that phones can reach the hub only through a USB forward.
func (h *Hub) LoopbackOnly() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.loopback
}

// LocalAddresses lists this computer's home-network and Tailscale addresses, for the pairing screen.
func LocalAddresses() []string {
	var out []string
	ifaces, _ := net.Interfaces()
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok || ipn.IP.To4() == nil {
				continue
			}
			ip := ipn.IP.To4()
			if ip.IsPrivate() || cgnat.Contains(ip) {
				// WSL and Hyper-V adapters are private too but no phone can reach them; skip the usual one.
				if strings.Contains(strings.ToLower(ifc.Name), "vethernet") {
					continue
				}
				out = append(out, ip.String())
			}
		}
	}
	// Tailscale first: it works at home and away, so it is the address to pair with.
	sort.SliceStable(out, func(i, j int) bool { return IsTailscale(out[i]) && !IsTailscale(out[j]) })
	return out
}

type pairRequest struct {
	Code string `json:"code"`
	Node string `json:"node"`
	Name string `json:"name"`
}

// PairReply gives the phone its token and the account it will use.
type PairReply struct {
	Token   string `json:"token"`
	HubNode string `json:"hub_node"`
	Schema  string `json:"schema"`
	User    Row    `json:"user"`
}

func (h *Hub) pair(w http.ResponseWriter, r *http.Request) {
	var req pairRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || req.Node == "" {
		writeErr(w, 400, "bad request")
		return
	}
	userID, ok := h.checkCode(strings.TrimSpace(req.Code))
	if !ok {
		h.Log.Warn("phone link: wrong or expired pairing code", "from", r.RemoteAddr)
		writeErr(w, 403, "that pairing code is wrong or has expired: make a new one on the laptop")
		return
	}
	ctx := r.Context()
	token := randomHex(32)
	sum := sha256.Sum256([]byte(token))
	name := strings.TrimSpace(req.Name)
	if len(name) > 60 {
		name = name[:60]
	}
	if _, err := h.Store.DB.ExecContext(ctx, `INSERT INTO sync_peers(id,user_id,name,node,token_hash,created_at) VALUES (?,?,?,?,?,?)`,
		randomHex(8), userID, name, req.Node, hex.EncodeToString(sum[:]), h.Store.stamp()); err != nil {
		writeErr(w, 500, "could not save the phone")
		return
	}
	user, err := h.Store.userRow(ctx, userID)
	if err != nil {
		writeErr(w, 500, "could not read the account")
		return
	}
	h.Log.Info("phone link: phone paired", "name", name)
	writeJSON(w, 200, PairReply{Token: token, HubNode: h.Store.Node, Schema: SchemaVersion, User: user})
}

// userRow is the account record with its sync stamp, sent to a phone at pairing.
func (s *Store) userRow(ctx context.Context, userID string) (Row, error) {
	t, _ := tableByName("users")
	data, err := load(ctx, s.DB, t, []any{userID})
	if err != nil {
		return Row{}, err
	}
	pk, _ := pkJSON([]any{userID})
	r := Row{Table: "users", PK: []any{userID}, Data: data}
	err = s.DB.QueryRowContext(ctx, `SELECT version, node FROM sync_rows WHERE tbl='users' AND pk=?`, pk).Scan(&r.Version, &r.Node)
	return r, err
}

// SyncRequest is one page of a phone's changes.
type SyncRequest struct {
	Node      string     `json:"node"`
	Schema    string     `json:"schema"`
	Since     int64      `json:"since"` // the laptop's changes the phone already has
	Rows      []Row      `json:"rows"`
	Sequences []Sequence `json:"sequences"`
}

// SyncReply is one page of the laptop's changes.
type SyncReply struct {
	Node      string             `json:"node"`
	Rows      []Row              `json:"rows"`
	Upto      int64              `json:"upto"`
	More      bool               `json:"more"`
	Sequences []Sequence         `json:"sequences"`
	Weather   []*weather.Summary `json:"weather,omitempty"`
	Result    Result             `json:"result"` // what the laptop did with the phone's page
}

type peer struct{ id, user, node string }

func (h *Hub) peerFor(ctx context.Context, r *http.Request) (peer, error) {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		return peer{}, errors.New("no token")
	}
	sum := sha256.Sum256([]byte(strings.TrimPrefix(auth, "Bearer ")))
	var p peer
	err := h.Store.DB.QueryRowContext(ctx, `SELECT id, user_id, node FROM sync_peers WHERE token_hash=?`, hex.EncodeToString(sum[:])).Scan(&p.id, &p.user, &p.node)
	return p, err
}

// AskTimeout is how long a phone's request for the laptop's work may take, end to end.
const AskTimeout = 6 * time.Minute

func (h *Hub) ask(w http.ResponseWriter, r *http.Request) {
	p, err := h.peerFor(r.Context(), r)
	if err != nil {
		writeErr(w, 401, "this phone is not paired with the laptop any more: pair it again")
		return
	}
	if h.Ask == nil {
		writeErr(w, 404, "the laptop can't do this")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		writeErr(w, 400, "bad request")
		return
	}
	// The answer can take minutes (a local model reading the web): hold the reply open past the usual limit.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(AskTimeout))
	code, reply := h.Ask(r.Context(), p.user, r.PathValue("kind"), body)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	w.Write(reply)
}

func (h *Hub) sync(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, err := h.peerFor(ctx, r)
	if err != nil {
		writeErr(w, 401, "this phone is not paired with the laptop any more: pair it again")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		writeErr(w, 400, "bad request")
		return
	}
	var req SyncRequest
	if err := DecodeRows(raw, &req); err != nil {
		writeErr(w, 400, "bad request")
		return
	}
	if req.Schema != SchemaVersion {
		writeErr(w, 409, fmt.Sprintf("the phone and laptop run different versions (%s and %s): update both", req.Schema, SchemaVersion))
		return
	}
	normalize(req.Rows)
	scope, err := h.Store.scopeFor(ctx, p.user)
	if err != nil {
		writeErr(w, 500, "could not read the farms")
		return
	}
	res, err := h.Store.Apply(ctx, req.Rows, req.Sequences, AsHub, h.Store.acceptFrom(ctx, p.user, scope, req.Rows), req.Since)
	if err != nil {
		h.Log.Error("phone link: apply", "err", err)
		writeErr(w, 500, "the laptop could not save the phone's changes: "+err.Error())
		return
	}
	// New farms made on the phone are now in scope.
	if scope, err = h.Store.scopeFor(ctx, p.user); err != nil {
		writeErr(w, 500, "could not read the farms")
		return
	}
	scope.SkipNode = req.Node
	rows, upto, more, err := h.Store.Export(ctx, req.Since, PageSize, scope)
	if err != nil {
		writeErr(w, 500, "could not read the changes")
		return
	}
	seqs, err := h.Store.Sequences(ctx, scope)
	if err != nil {
		writeErr(w, 500, "could not read the counters")
		return
	}
	_, _ = h.Store.DB.ExecContext(ctx, `UPDATE sync_peers SET last_seen_at=?, node=? WHERE id=?`, h.Store.stamp(), req.Node, p.id)
	if res.Applied > 0 || len(rows) > 0 {
		h.Log.Info("phone link: synced", "received", res.Applied, "sent", len(rows), "refused", res.Refused, "renumbered", len(res.Renumber))
	}
	writeJSON(w, 200, SyncReply{Node: h.Store.Node, Rows: rows, Upto: upto, More: more, Sequences: seqs, Result: res, Weather: h.weather(r.Context(), p.user)})
}

// scopeFor is what a phone paired by this user receives: the farms they own or manage.
// weather is the forecast the laptop has now for the farms this account can open.
func (h *Hub) weather(ctx context.Context, userID string) []*weather.Summary {
	if h.Weather == nil {
		return nil
	}
	rows, err := h.Store.DB.QueryContext(ctx, `SELECT DISTINCT l.latitude, l.longitude FROM land l JOIN farm_members m ON m.farm_id=l.farm_id WHERE m.user_id=? AND l.latitude IS NOT NULL AND l.longitude IS NOT NULL LIMIT 5`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []*weather.Summary
	for rows.Next() {
		var lat, lon float64
		if rows.Scan(&lat, &lon) == nil {
			if s := h.Weather.Cached(lat, lon); s != nil {
				out = append(out, s)
			}
		}
	}
	return out
}

func (s *Store) scopeFor(ctx context.Context, userID string) (*Scope, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT farm_id FROM farm_members WHERE user_id=? AND role IN ('owner','manager')`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sc := &Scope{Farms: map[string]bool{}, User: userID}
	for rows.Next() {
		var f string
		if err := rows.Scan(&f); err != nil {
			return nil, err
		}
		sc.Farms[f] = true
	}
	return sc, rows.Err()
}

// acceptFrom is the laptop's check of a phone's page: the phone may change the farms its user owns or
// manages, add new farms of its own, and change its own account record, nothing else.
func (s *Store) acceptFrom(ctx context.Context, userID string, sc *Scope, page []Row) Accept {
	newFarms := map[string]bool{}
	for _, r := range page {
		if r.Table == "farms" && !r.Deleted && len(r.PK) == 1 {
			id := str(r.PK[0])
			var n int
			if s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM farms WHERE id=?`, id).Scan(&n) == nil && n == 0 {
				newFarms[id] = true
			}
		}
	}
	return func(r Row) bool {
		switch r.Table {
		case "users":
			return len(r.PK) == 1 && str(r.PK[0]) == userID && !r.Deleted
		case "farms":
			id := str(r.PK[0])
			return sc.Farms[id] || newFarms[id]
		}
		farmID := r.Farm
		if r.Data != nil {
			farmID = str(r.Data["farm_id"])
		}
		if r.Table == "farm_members" && newFarms[farmID] {
			return true
		}
		return sc.Farms[farmID] || newFarms[farmID]
	}
}

// Phone is a paired phone, for the laptop's settings page.
type Phone struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	PairedAt   string  `json:"paired_at"`
	LastSeenAt *string `json:"last_seen_at"`
}

// Phones lists the phones a user paired.
func (s *Store) Phones(ctx context.Context, userID string) ([]Phone, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, created_at, last_seen_at FROM sync_peers WHERE user_id=? ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Phone{}
	for rows.Next() {
		var p Phone
		var seen sql.NullString
		if err := rows.Scan(&p.ID, &p.Name, &p.PairedAt, &seen); err != nil {
			return nil, err
		}
		if seen.Valid {
			p.LastSeenAt = &seen.String
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ForgetPhone unpairs a phone: its token stops working at once.
func (s *Store) ForgetPhone(ctx context.Context, userID, id string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM sync_peers WHERE id=? AND user_id=?`, id, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// Serve listens for phones until ctx ends.
func (h *Hub) Serve(ctx context.Context, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	if host, _, err := net.SplitHostPort(addr); err == nil {
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() || host == "localhost" {
			h.mu.Lock()
			h.loopback = true
			h.mu.Unlock()
		}
	}
	srv := &http.Server{
		Handler:           h.Handler(),
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{h.Cert}, MinVersion: tls.VersionTLS13},
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		WriteTimeout:      2 * time.Minute,
	}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	err = srv.ServeTLS(ln, "", "")
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
