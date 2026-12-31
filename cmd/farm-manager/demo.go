package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/madhuneash/farm-manager/internal/demo"
	"github.com/madhuneash/farm-manager/web"
)

// noCalls refuses every request to another computer.
type noCalls struct{}

func (noCalls) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("the demo never contacts other services")
}

// runDemo serves the public showcase until it is told to stop. It opens no farm database of its own and reads no keys.
func runDemo(log *slog.Logger) error {
	http.DefaultTransport = noCalls{} // the demo already leaves these services out; this makes sure
	addr := envOr("FARM_ADDR", "127.0.0.1:8080")
	if port := os.Getenv("PORT"); port != "" { // hosts such as Render say where to listen
		addr = ":" + port
	}
	dir, err := os.MkdirTemp("", "farm-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	h := &demo.Host{Pages: web.Files(), ShopPages: web.Shop(), Dir: dir, Max: 30, Idle: 45 * time.Minute, Log: log, Now: func() time.Time { return time.Now().UTC() }, // the day the app itself goes by

		Base: strings.TrimRight(envOr("FARM_DEMO_URL", envOr("RENDER_EXTERNAL_URL", "http://"+addr)), "/")}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	closed := make(chan struct{})
	go func() { h.Run(ctx); close(closed) }()
	site := &http.Server{Addr: addr, Handler: h.Handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 2 * time.Minute, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = site.Shutdown(end)
	}()
	log.Info("Farm Manager demo running", "addr", addr, "url", h.Base)
	if err := site.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		stop()
		<-closed
		return err
	}
	<-closed
	return nil
}
