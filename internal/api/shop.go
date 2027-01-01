package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/madhuneash/farm-manager/internal/account"
	"github.com/madhuneash/farm-manager/internal/farm"
	"github.com/madhuneash/farm-manager/internal/shop"
)

// The website shop, from the farm's side: what is listed, its stock, the orders and the order agent.
// Workers see it and move orders along; managers change listings, stock and prices, and give refunds.

type shopHandler func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error)

func (s *Server) shopRoutes(f func(pattern, role string, h farmHandler)) {
	on := func(pattern, role string, fn shopHandler) {
		f(pattern, role, func(w http.ResponseWriter, r *http.Request, u account.User, fm account.Farm) {
			if s.Shop == nil {
				s.shopOnLaptop(w, r, fm)
				return
			}
			sh, err := s.Shop.Load(r.Context(), fm.ID)
			var v any
			if err == nil {
				v, err = fn(w, r, u, sh)
			}
			var much shop.OverLogged
			if errors.As(err, &much) {
				writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "over_logged", "most": much.Most})
			} else if err != nil {
				s.fail(w, r, err)
			} else if v != nil {
				writeJSON(w, http.StatusOK, v)
			}
		})
	}
	ok := map[string]bool{"ok": true}
	const at = " /api/farms/{farm}/shop"

	on("GET"+at, "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		ctx := r.Context()
		if s.Shop.Locked() {
			return map[string]any{"locked": true, "name": sh.Name}, nil
		}
		keySaved, err := s.Shop.KeyIsSaved(ctx)
		if err != nil {
			return nil, err
		}
		list, err := s.Shop.Listings(ctx, sh, false)
		if err != nil {
			return nil, err
		}
		alerts, err := s.Shop.Alerts(ctx, sh.FarmID)
		if err != nil {
			return nil, err
		}
		orders, err := s.Shop.FarmOrders(ctx, sh.FarmID, "open")
		if err != nil {
			return nil, err
		}
		zones, err := s.Shop.Zones(ctx, sh.FarmID)
		if err != nil {
			return nil, err
		}
		slots, err := s.Shop.Slots(ctx, sh.FarmID)
		if err != nil {
			return nil, err
		}
		fresh := []map[string]any{} // paid and not started: what a phone tells the farmer about
		for _, o := range orders {
			if o.Status == "paid" {
				fresh = append(fresh, map[string]any{"id": o.ID, "number": o.Number, "name": o.Name, "total_minor": o.Total, "currency": o.Currency, "items": len(o.Items)})
			}
		}
		out := map[string]any{"new_orders": fresh}
		if f, err := s.Accounts.GetFarm(ctx, u.ID, sh.FarmID); err == nil && f.Role != "worker" {
			sales, err := s.Shop.Sales(ctx, sh.FarmID, 30)
			if err != nil {
				return nil, err
			}
			out["sales"] = sales
		}
		for k, v := range map[string]any{"key_saved": keySaved, "name": sh.Name, "open": sh.Open, "settings": sh.Settings, "url": s.Shop.BaseURL, "listings": list, "alerts": alerts, "open_orders": len(orders), "chat_model": s.Shop.Chat != nil, "zones": zones, "slots": slots,
			"categories": shop.Categories, "stages": shop.AnyStages(), "payments": s.Shop.Pay.Name(), "email_ready": s.Shop.Mail != nil, "google": s.Shop.Google != nil, "instagram": s.Shop.Instagram != nil, "running": s.ShopRunning, "local": s.ShopLocal} {
			out[k] = v
		}
		return out, nil
	})
	on("PUT"+at+"/settings", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Name     string        `json:"name"`
			Open     bool          `json:"open"`
			Settings shop.Settings `json:"settings"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		if in.Open && s.Shop.Pay.Name() == "sandbox" && !s.ShopLocal {
			return nil, farm.Invalid("set up a payment service before opening the shop on the internet: test payments would give everything away")
		}
		_, err := s.Shop.SaveSettings(r.Context(), sh.FarmID, u.ID, in.Name, in.Open, in.Settings)
		return ok, err
	})
	// The recovery key: shown to the owner only, and only after their password.
	on("POST"+at+"/recovery-key", "owner", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Password string `json:"password"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		right, err := s.Accounts.CheckPassword(r.Context(), u.ID, in.Password)
		if err != nil {
			return nil, err
		}
		if !right {
			return nil, farm.Invalid("that isn't your password")
		}
		key, err := s.Shop.RecoveryKey(r.Context(), sh.FarmID, u.ID)
		return map[string]string{"key": key}, err
	})
	on("POST"+at+"/recovery-key/saved", "owner", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		return ok, s.Shop.KeySaved(r.Context())
	})
	on("POST"+at+"/unlock", "owner", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Key string `json:"key"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		return ok, s.Shop.Recover(r.Context(), sh.FarmID, u.ID, in.Key)
	})
	on("GET"+at+"/nutrition", "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		return s.Shop.NutritionList(r.Context(), sh)
	})
	on("PUT"+at+"/listings/{id}/nutrition", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Hide bool `json:"hide"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		return ok, s.Shop.SetNutrition(r.Context(), sh, u.ID, r.PathValue("id"), in.Hide)
	})
	on("PUT"+at+"/delivery", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Zones []shop.Zone `json:"zones"`
			Slots []shop.Slot `json:"slots"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		return ok, s.Shop.SaveDelivery(r.Context(), sh, u.ID, in.Zones, in.Slots)
	})
	on("GET"+at+"/waiting", "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		return s.Shop.Waiting(r.Context(), sh.FarmID)
	})
	on("GET"+at+"/candidates", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		return s.Shop.Candidates(r.Context(), sh)
	})
	on("GET"+at+"/plants/{plot}", "manager", s.plantSales)
	on("POST"+at+"/plants/{plot}", "manager", s.findPlantSales)
	s.marketRoutes(on, at)
	on("POST"+at+"/listings", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Listing   shop.Listing  `json:"listing"`
			From      []shop.Source `json:"from"`
			Stock     int64         `json:"stock"`
			FarmPhoto string        `json:"farm_photo"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		l, err := s.Shop.Create(r.Context(), sh, u.ID, in.Listing, in.From, in.Stock)
		if err == nil && in.FarmPhoto != "" {
			if err := s.Shop.AddPhoto(r.Context(), sh.FarmID, u.ID, l.ID, "", in.FarmPhoto); err != nil {
				s.Log.Warn("copy the farm's photo to the shop", "err", err) // the listing itself is fine
			}
		}
		return l, err
	})
	on("PUT"+at+"/listings/{id}", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		cur, err := s.Shop.Listing(r.Context(), sh, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		in := shop.Listing{Purpose: cur.Purpose, Stage: cur.Stage, PerKg: cur.PerKg, UnitG: cur.UnitG} // kept when an older phone app doesn't send them
		if !decode(w, r, &in) {
			return nil, nil
		}
		in.ID = r.PathValue("id")
		return s.Shop.Update(r.Context(), sh, u.ID, in)
	})
	on("DELETE"+at+"/listings/{id}", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		return ok, s.Shop.Remove(r.Context(), sh.FarmID, u.ID, r.PathValue("id"))
	})
	on("PUT"+at+"/listings/{id}/stock", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Units  *int64 `json:"units"` // null = follow the farm's own count
			Note   string `json:"note"`
			MadeOn string `json:"made_on"` // for what is counted by hand
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		return ok, s.Shop.SetStock(r.Context(), sh.FarmID, u.ID, r.PathValue("id"), in.Units, in.Note, in.MadeOn)
	})
	on("PUT"+at+"/listings/{id}/shelf", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Days int `json:"days"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		return ok, s.Shop.SetShelf(r.Context(), sh.FarmID, u.ID, r.PathValue("id"), in.Days)
	})
	on("POST"+at+"/listings/{id}/out", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Qty     int64  `json:"qty"` // pieces, grams or millilitres
			Why     string `json:"why"`
			Expired bool   `json:"expired"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		return ok, s.Shop.TakeOut(r.Context(), sh.FarmID, u.ID, r.PathValue("id"), in.Qty, in.Why, in.Expired)
	})
	on("POST"+at+"/listings/{id}/photos", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
		var in struct {
			Data      string `json:"data"`
			FarmPhoto string `json:"farm_photo"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, farm.Invalid("the photo is too large or isn't readable")
		}
		err := s.Shop.AddPhoto(r.Context(), sh.FarmID, u.ID, r.PathValue("id"), in.Data, in.FarmPhoto)
		s.photoAdded()
		return ok, err
	})
	on("GET"+at+"/photos/{id}", "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		raw, err := s.Shop.Photo(r.Context(), sh.FarmID, r.PathValue("id"))
		if err == nil {
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("Cache-Control", "private, max-age=86400")
			_, _ = w.Write(raw)
		}
		return nil, err
	})
	on("DELETE"+at+"/photos/{id}", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		return ok, s.Shop.RemovePhoto(r.Context(), sh.FarmID, r.PathValue("id"))
	})
	on("GET"+at+"/orders", "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		return s.Shop.FarmOrders(r.Context(), sh.FarmID, r.URL.Query().Get("status"))
	})
	on("GET"+at+"/orders/{id}", "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		return s.Shop.FarmOrder(r.Context(), sh.FarmID, r.PathValue("id"))
	})
	on("GET"+at+"/orders/{id}/invoice", "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		o, err := s.Shop.FarmOrder(r.Context(), sh.FarmID, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return nil, s.Shop.WriteInvoice(w, r, sh, o)
	})
	on("GET"+at+"/orders/{id}/label", "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		o, err := s.Shop.FarmOrder(r.Context(), sh.FarmID, r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return nil, s.Shop.WriteLabel(w, r, sh, o)
	})
	on("POST"+at+"/orders/{id}/step", "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in shop.Step
		if !decode(w, r, &in) {
			return nil, nil
		}
		return s.Shop.Advance(r.Context(), sh, u.ID, u.Name, r.PathValue("id"), in)
	})
	on("PUT"+at+"/orders/{id}/shipping", "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in shop.Shipment
		if !decode(w, r, &in) {
			return nil, nil
		}
		return s.Shop.SetShipment(r.Context(), sh, u.ID, u.Name, r.PathValue("id"), in)
	})
	on("POST"+at+"/orders/{id}/weigh", "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Items []shop.Scale `json:"items"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		return s.Shop.Weigh(r.Context(), sh, u.ID, u.Name, r.PathValue("id"), in.Items)
	})
	on("POST"+at+"/orders/{id}/balance", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Method string `json:"method"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		return s.Shop.TakeBalance(r.Context(), sh, u.ID, u.Name, r.PathValue("id"), in.Method)
	})
	on("POST"+at+"/orders/{id}/refund", "manager", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		var in struct {
			Amount  int64  `json:"amount_minor"`
			Restock bool   `json:"restock"`
			Reason  string `json:"reason"`
		}
		if !decode(w, r, &in) {
			return nil, nil
		}
		return s.Shop.Refund(r.Context(), sh, u.ID, u.Name, r.PathValue("id"), in.Amount, in.Restock, in.Reason)
	})
	on("GET"+at+"/log", "worker", func(w http.ResponseWriter, r *http.Request, u account.User, sh shop.Shop) (any, error) {
		log, mails, err := s.Shop.AgentLog(r.Context(), sh.FarmID)
		if err != nil {
			return nil, err
		}
		alerts, err := s.Shop.Alerts(r.Context(), sh.FarmID)
		return map[string]any{"events": log, "emails": mails, "alerts": alerts, "email_ready": s.Shop.Mail != nil}, err
	})
}
