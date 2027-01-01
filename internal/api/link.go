package api

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farmsync"
)

// Phone link routes. On the laptop: make a pairing code, list and forget phones. On a phone, where the
// app runs Farm Manager itself: the app's own routes to pair, sync and sign in, guarded by a token
// only the app can read.

func (s *Server) linkRoutes(mux *http.ServeMux) {
	if s.Hub != nil {
		mux.Handle("POST /api/link/pair-code", s.auth(s.pairCode))
		mux.Handle("GET /api/link/phones", s.auth(s.listPhones))
		mux.Handle("DELETE /api/link/phones/{id}", s.auth(s.forgetPhone))
	}
	if s.LocalToken != "" && s.LinkClient != nil {
		mux.Handle("GET /api/local/status", s.local(s.localStatus))
		mux.Handle("POST /api/local/session", s.local(s.localSession))
		mux.Handle("POST /api/local/account", s.local(s.localAccount))
		mux.Handle("POST /api/local/probe", s.local(s.localProbe))
		mux.Handle("POST /api/local/pair", s.local(s.localPair))
		mux.Handle("DELETE /api/local/pair", s.local(s.localUnpair))
		mux.Handle("PUT /api/local/address", s.local(s.localMove))
		mux.Handle("POST /api/local/sync", s.local(s.localSync))
	}
}

func (s *Server) pairCode(w http.ResponseWriter, r *http.Request, u account.User) {
	writeJSON(w, http.StatusOK, s.Hub.NewPairCode(u.ID, s.HubPort))
}

func (s *Server) listPhones(w http.ResponseWriter, r *http.Request, u account.User) {
	phones, err := s.Hub.Store.Phones(r.Context(), u.ID)
	if phones == nil {
		phones = []farmsync.Phone{}
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"phones": phones, "fingerprint": s.Hub.Fingerprint(), "port": s.HubPort, "addresses": s.Hub.Addresses(), "usb_only": s.Hub.LoopbackOnly()})
}

func (s *Server) forgetPhone(w http.ResponseWriter, r *http.Request, u account.User) {
	err := s.Hub.Store.ForgetPhone(r.Context(), u.ID, r.PathValue("id"))
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "no such phone")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// local admits only the phone app, which passes the token it gave this engine at start.
func (s *Server) local(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Local-Token")
		if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(s.LocalToken)) != 1 {
			writeErr(w, http.StatusForbidden, "only the Farm Manager app may do this")
			return
		}
		h(w, r)
	})
}

func (s *Server) localStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var users int
	if err := s.Accounts.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE password_hash<>'!'`).Scan(&users); err != nil {
		s.fail(w, r, err)
		return
	}
	out := map[string]any{"has_account": users > 0, "link": nil}
	if l, err := s.LinkClient.Status(ctx); err == nil {
		out["link"] = l
	} else if !errors.Is(err, farmsync.ErrNotPaired) {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// localSession signs the app in as the phone's account: the paired laptop's, or the one made here.
func (s *Server) localSession(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := ""
	if l, err := s.LinkClient.Status(ctx); err == nil {
		userID = l.UserID
	} else {
		rows, err := s.Accounts.DB.QueryContext(ctx, `SELECT id FROM users WHERE password_hash<>'!' LIMIT 2`)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		var ids []string
		for rows.Next() {
			var id string
			rows.Scan(&id)
			ids = append(ids, id)
		}
		rows.Close()
		if len(ids) != 1 {
			writeErr(w, http.StatusNotFound, "no account on this phone yet")
			return
		}
		userID = ids[0]
	}
	token, err := s.Accounts.NewSessionFor(ctx, userID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}

// localAccount starts a farm on a phone without an email or password: the phone's own lock guards it.
func (s *Server) localAccount(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !decode(w, r, &in) {
		return
	}
	var users int
	if err := s.Accounts.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM users`).Scan(&users); err != nil {
		s.fail(w, r, err)
		return
	}
	if users > 0 {
		writeErr(w, http.StatusConflict, "this phone already has an account")
		return
	}
	u, err := s.Accounts.RegisterLocal(r.Context(), in.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, u)
}

func (s *Server) localProbe(w http.ResponseWriter, r *http.Request) {
	var in struct{ Address string }
	if !decode(w, r, &in) {
		return
	}
	url, fp, err := s.LinkClient.Probe(r.Context(), in.Address)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": url, "fingerprint": fp})
}

func (s *Server) localPair(w http.ResponseWriter, r *http.Request) {
	var in struct{ URL, Fingerprint, Code string }
	if !decode(w, r, &in) {
		return
	}
	ctx := r.Context()
	if _, err := s.LinkClient.Pair(ctx, in.URL, strings.TrimSpace(in.Fingerprint), in.Code); err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	sum, err := s.LinkClient.Sync(ctx)
	l, _ := s.LinkClient.Status(ctx)
	out := map[string]any{"link": l, "summary": sum}
	if err != nil {
		out["sync_error"] = err.Error()
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) localMove(w http.ResponseWriter, r *http.Request) {
	var in struct{ Address string }
	if !decode(w, r, &in) {
		return
	}
	l, err := s.LinkClient.MoveTo(r.Context(), in.Address)
	if errors.Is(err, farmsync.ErrNotPaired) {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"link": l})
}

func (s *Server) localUnpair(w http.ResponseWriter, r *http.Request) {
	if err := s.LinkClient.Unpair(r.Context()); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) localSync(w http.ResponseWriter, r *http.Request) {
	sum, err := s.LinkClient.Sync(r.Context())
	if errors.Is(err, farmsync.ErrNotPaired) {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sum)
}
