// Package server assembles notifier's HTTP handler: routes and the
// middleware shared by every route.
package server

import (
	"log/slog"
	"net/http"

	"github.com/nyrrell/notifier/internal/config"
)

// New returns the root HTTP handler.
func New(cfg config.Config, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)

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
