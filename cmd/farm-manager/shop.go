package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/madhuneash/farm-manager/internal/api"
	"github.com/madhuneash/farm-manager/internal/shop"
	"github.com/madhuneash/farm-manager/web"
)

// startShop runs the customers' website on an address of its own, and the agent that follows its orders.
// The shop shows nothing until the farmer opens it in Farm Manager. A port in use only turns the website off.
func startShop(ctx context.Context, srv *api.Server, addr string, log *slog.Logger) error {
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
	site := &http.Server{Handler: (&shop.Web{S: s, Pages: web.Shop(), Shared: web.Files(), TrustProxy: os.Getenv("FARM_SHOP_TRUST_PROXY") == "1"}).Handler(),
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
