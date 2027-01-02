package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/agent"
	"github.com/madhuneash/farm-manager/internal/api"
	"github.com/madhuneash/farm-manager/internal/shop"
	"github.com/madhuneash/farm-manager/web"
)

// startShop runs the customers' website on an address of its own, and the agent that follows its orders.
// The shop shows nothing until the farmer opens it in Farm Manager. A port in use only turns the website off.
func startShop(ctx context.Context, srv *api.Server, dbPath, addr string, log *slog.Logger) error {
	s := shop.New(srv.Farms)
	s.Log = log
	base := strings.TrimRight(envOr("FARM_SHOP_URL", "http://"+addr), "/")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" || u.Path != "" {
		return errors.New("FARM_SHOP_URL must look like https://shop.example.com")
	}
	s.BaseURL = base
	host := u.Hostname()
	local := host == "localhost" || net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback()

	if id, secret := os.Getenv("FARM_RAZORPAY_KEY_ID"), readSecret("FARM_RAZORPAY_KEY_SECRET"); id != "" && secret != "" {
		s.Pay = &shop.Razorpay{KeyID: id, KeySecret: secret, WebhookSecret: readSecret("FARM_RAZORPAY_WEBHOOK_SECRET")}
		if readSecret("FARM_RAZORPAY_WEBHOOK_SECRET") == "" {
			log.Warn("shop: no Razorpay webhook secret, so a payment is missed when a customer closes the page too early")
		}
	} else if !local {
		log.Warn("shop: test payments only work on this computer; add Razorpay keys to take orders", "url", base)
	}
	s.Google = shop.GoogleOAuth(os.Getenv("FARM_GOOGLE_CLIENT_ID"), readSecret("FARM_GOOGLE_CLIENT_SECRET"))
	s.Instagram = shop.InstagramOAuth(os.Getenv("FARM_INSTAGRAM_CLIENT_ID"), readSecret("FARM_INSTAGRAM_CLIENT_SECRET"))
	if h := os.Getenv("FARM_SMTP_HOST"); h != "" {
		s.Mail = shop.SMTP{Host: h, Port: envOr("FARM_SMTP_PORT", "587"), User: os.Getenv("FARM_SMTP_USER"), Password: readSecret("FARM_SMTP_PASSWORD"), From: envOr("FARM_SMTP_FROM", os.Getenv("FARM_SMTP_USER"))}
	}
	s.Foods = shop.FoodData{Key: readSecret("FARM_USDA_KEY")}
	if s.Chat, err = agent.NewBare(os.Getenv("FARM_SHOP_CHAT_URL"), readSecret("FARM_SHOP_CHAT_KEY"), os.Getenv("FARM_SHOP_CHAT_MODEL"), 40*time.Second); err != nil {
		return errors.New("FARM_SHOP_CHAT_URL must look like http://127.0.0.1:8000/v1")
	}
	if s.Chat == nil && os.Getenv("FARM_SHOP_CHAT_CLOUD") == "1" {
		// Anyone can write to the shop and every answer is paid for, so it is asked for by name and has a limit of its own.
		limit := 500
		if n, err := strconv.Atoi(os.Getenv("FARM_SHOP_CHAT_MONTHLY_LIMIT")); err == nil && n >= 0 {
			limit = n
		}
		if s.Chat = srv.Agent.Bare(filepath.Join(filepath.Dir(dbPath), "ai-shop-usage.json"), limit); s.Chat == nil {
			log.Warn("shop: FARM_SHOP_CHAT_CLOUD needs FARM_AI_KEY; the assistant answers by fixed rules")
		}
	}
	if own := strings.TrimRight(os.Getenv("FARM_LOCAL_MODEL_URL"), "/"); s.Chat != nil && own != "" && os.Getenv("FARM_SEARCH_URL") == "" && own == strings.TrimRight(os.Getenv("FARM_SHOP_CHAT_URL"), "/") {
		log.Warn("shop: customers chat with the same address as your own assistant. If that is an agent with tools or memories, give the shop a bare model instead")
	}
	dir := filepath.Dir(dbPath)
	s.ArchiveDir = filepath.Join(dir, "shop-archive")
	if err := s.OpenVault(ctx, filepath.Join(dir, "shop-key.json"), readSecret("FARM_SHOP_KEY")); err != nil {
		// The farm goes on without the shop. Nothing is stored unencrypted and no key is replaced.
		log.Error("shop: customers' details are locked", "err", err)
	}
	srv.Shop, srv.ShopLocal = s, local
	go s.Run(ctx)

	if !local && s.Pay.Name() == "sandbox" {
		return nil // never give goods away for test payments on a public address
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Warn("the website shop is off: its address is in use", "addr", addr, "err", err)
		return nil
	}
	srv.ShopRunning = true
	hops, _ := strconv.Atoi(os.Getenv("FARM_SHOP_PROXY_HOPS"))
	site := &http.Server{Handler: (&shop.Web{S: s, Pages: web.Shop(), Shared: web.Files(), TrustProxy: os.Getenv("FARM_SHOP_TRUST_PROXY") == "1", ProxyHops: hops}).Handler(),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		_ = site.Close()
	}()
	go func() {
		log.Info("website shop listening", "addr", addr, "url", base, "payments", s.Pay.Name())
		if err := site.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("website shop stopped", "err", err)
		}
	}()
	return nil
}
