// Package server assembles heraut's HTTP handler: routes and the
// middleware shared by every route.
package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/nyrrell/heraut/internal/api"
	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/hub"
	"github.com/nyrrell/heraut/internal/ingest"
	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/transport/gotifyws"
	"github.com/nyrrell/heraut/internal/transport/native"
	"github.com/nyrrell/heraut/web"
)

type options struct {
	hub     *hub.Hub
	ping    time.Duration
	version string
	media   *media.Fetcher
	signer  *media.Signer
	push    *api.Push
}

// Option changes how New builds the handler.
type Option func(*options)

// WithHub uses h as the real-time hub (the caller closes it at shutdown).
// Without it, New makes its own.
func WithHub(h *hub.Hub) Option { return func(o *options) { o.hub = h } }

// WithPingInterval changes the SSE heartbeat (tests).
func WithPingInterval(d time.Duration) Option { return func(o *options) { o.ping = d } }

// WithMedia downloads the images of incoming messages with f and serves
// them; s signs the image URLs given to the Gotify app. Without it, image
// URLs are stored as sent (tests).
func WithMedia(f *media.Fetcher, s *media.Signer) Option {
	return func(o *options) { o.media, o.signer = f, s }
}

// WithPush enables Web Push (subscriptions, presence, test sends).
func WithPush(p *api.Push) Option { return func(o *options) { o.push = p } }

// WithVersion sets the build version, shown in the client's settings and
// by the Gotify GET /version.
func WithVersion(v string) Option { return func(o *options) { o.version = v } }

// New returns the root HTTP handler. It registers the hub as the store's
// event notifier.
func New(cfg config.Config, logger *slog.Logger, st *store.Store, opts ...Option) http.Handler {
	o := options{version: "dev"}
	for _, opt := range opts {
		opt(&o)
	}
	if o.hub == nil {
		o.hub = hub.New()
	}
	st.SetNotifier(o.hub.Notify)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", handleHealth)
	ingest.New(st, logger, o.media).Register(mux)
	authSvc := auth.New(cfg, st, logger)
	authSvc.Register(mux)
	clientAPI := api.New(st, authSvc, o.hub, logger)
	if o.ping > 0 {
		clientAPI.SetPingInterval(o.ping)
	}
	clientAPI.SetMedia(o.media, o.signer)
	clientAPI.SetPush(o.push)
	clientAPI.SetVersion(o.version)
	clientAPI.Register(mux)
	nativeApp := native.New(st, authSvc, o.hub, logger, cfg.DataDir)
	if o.ping > 0 {
		nativeApp.SetPingInterval(o.ping)
	}
	nativeApp.Register(mux)
	if cfg.GotifyClientCompat {
		gotifyws.New(st, authSvc, o.hub, logger, cfg.PublicURL.String(), o.version, o.signer).Register(mux)
	}
	// The web client; without a build, "/" shows the session placeholder.
	api.NewSPA(web.Dist(), authSvc.HandleHome).Register(mux)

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
