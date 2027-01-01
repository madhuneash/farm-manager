package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/madhuneash/farm-manager/internal/api"
)

// startPhotoDoor serves the product photos the farmer posts, and nothing else, on a port of its own. Online markets
// fetch photos from a public address; a tunnel may lead here without opening anything else of the farm.
func startPhotoDoor(ctx context.Context, srv *api.Server, addr string, log *slog.Logger) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	h := &http.Server{Handler: srv.OpenPhotoDoor(port), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	go func() {
		<-ctx.Done()
		_ = h.Close()
	}()
	go func() { _ = h.Serve(l) }()
	log.Info("photos for online markets", "addr", addr)
	return nil
}
