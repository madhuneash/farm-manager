package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/assistant"
	"github.com/madhuneash/farm-manager/internal/farmsync"
)

// "Ask your farm": a conversation about the farm's own records. A phone with no AI of its own asks the laptop's.

type farmAsk struct {
	FarmID string       `json:"farm_id,omitempty"`
	Turns  []agent.Turn `json:"turns"`
}

const askWait = 4 * time.Minute // a model of the farmer's own may have to finish another job first

// asking keeps one person's questions one at a time: each can cost money or hold the only model.
var asking sync.Map

// farmAsk: POST /ask {turns}.
func (s *Server) farmAsk(w http.ResponseWriter, r *http.Request, u account.User, f account.Farm) {
	var in farmAsk
	if !decode(w, r, &in) {
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(askWait + 20*time.Second)); err != nil {
		s.Log.Warn("couldn't hold the reply open for an answer", "err", err)
	}
	ctx, cancel := context.WithTimeout(r.Context(), askWait)
	defer cancel()
	if s.Talker == nil {
		s.askLaptopFarm(ctx, w, f, in)
		return
	}
	code, out := s.answerFarm(ctx, u, f, in.Turns)
	writeJSON(w, code, out)
}

func (s *Server) answerFarm(ctx context.Context, u account.User, f account.Farm, turns []agent.Turn) (int, any) {
	if _, busy := asking.LoadOrStore(u.ID, true); busy {
		return http.StatusTooManyRequests, map[string]string{"error": "your last question is still being answered"}
	}
	defer asking.Delete(u.ID)
	tools := &assistant.Server{Accounts: s.Accounts, Farms: s.Farms, Shop: s.Shop, User: u.Email}
	out, err := tools.Ask(ctx, s.Talker, f, turns)
	if err != nil {
		s.Log.Warn("ask your farm", "err", err)
		msg := err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			msg = "no answer came in 4 minutes. The AI does one job at a time, so it may be busy with another one: try again in a few minutes"
		}
		return http.StatusBadGateway, map[string]string{"error": msg}
	}
	return http.StatusOK, out
}

func (s *Server) askLaptopFarm(ctx context.Context, w http.ResponseWriter, f account.Farm, in farmAsk) {
	const none = "answers need an AI: add a key in Settings, or pair this phone with a laptop that has one"
	if s.LinkClient == nil || !s.linkPaired(ctx) {
		writeErr(w, http.StatusConflict, none)
		return
	}
	if _, err := s.LinkClient.Sync(ctx); err != nil { // what was logged on the phone a minute ago must count
		s.Log.Warn("sync before a question", "err", err)
	}
	in.FarmID = f.ID
	body, _ := json.Marshal(in)
	code, reply, err := s.LinkClient.Ask(ctx, "farm-ask", body)
	if errors.Is(err, farmsync.ErrNotPaired) {
		writeErr(w, http.StatusConflict, none)
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadGateway, "your laptop answers this, and it can't be reached now. Check that it is on, or add an AI key in Settings")
		return
	}
	var out assistant.Answer
	if code == http.StatusOK && json.Unmarshal(reply, &out) == nil && out.Added {
		if _, err := s.LinkClient.Sync(ctx); err != nil { // brings the new reminder over
			s.Log.Warn("sync after a question", "err", err)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(reply)
}

// linkFarmAsk answers a paired phone, as the person who paired it.
func (s *Server) linkFarmAsk(ctx context.Context, userID string, body []byte) (int, []byte) {
	reply := func(code int, v any) (int, []byte) {
		b, _ := json.Marshal(v)
		return code, b
	}
	var in farmAsk
	if err := json.Unmarshal(body, &in); err != nil || in.FarmID == "" {
		return reply(http.StatusBadRequest, map[string]string{"error": "the request is malformed"})
	}
	if s.Talker == nil {
		return reply(http.StatusConflict, map[string]string{"error": "the laptop has no AI that can answer this: see docs/AGENT.md"})
	}
	f, err := s.Accounts.GetFarm(ctx, userID, in.FarmID)
	if err != nil {
		return reply(http.StatusNotFound, map[string]string{"error": "this farm isn't on the laptop yet: sync first"})
	}
	u, err := s.Accounts.GetUser(ctx, userID)
	if err != nil {
		return reply(http.StatusNotFound, map[string]string{"error": "the account isn't on the laptop"})
	}
	ctx, cancel := context.WithTimeout(ctx, askWait)
	defer cancel()
	code, out := s.answerFarm(ctx, u, f, in.Turns)
	return reply(code, out)
}
