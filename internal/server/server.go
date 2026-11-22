// Package server assembles heraut's HTTP handler: routes and the
// middleware shared by every route.
package server

import (
	"log/slog"
	"net/http"

	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/ingest"
	"github.com/nyrrell/heraut/internal/store"
)

// New returns the root HTTP handler.
func New(cfg config.Config, logger *slog.Logger, st *store.Store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	ingest.New(st, logger).Register(mux)
	authSvc := auth.New(cfg, st, logger)
	authSvc.Register(mux)
	mux.HandleFunc("GET /{$}", authSvc.HandleHome)

	var h http.Handler = mux
	h = logRequests(logger, h)
	h = recoverPanics(logger, h)
	return h
}

// handleHealth reports that the process serves HTTP. It reveals nothing
// else (no version) because it is reachable from the Internet.
func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
