// Package server assembles heraut's HTTP handler: routes and the
// middleware shared by every route.
package server

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/actions"
	"github.com/nyrrell/heraut/internal/api"
	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/htmlpage"
	"github.com/nyrrell/heraut/internal/hub"
	"github.com/nyrrell/heraut/internal/icons"
	"github.com/nyrrell/heraut/internal/ingest"
	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/transport/native"
	"github.com/nyrrell/heraut/internal/update"
	"github.com/nyrrell/heraut/web"
)

type options struct {
	hub     *hub.Hub
	ping    time.Duration
	version string
	media   *media.Fetcher
	icons   *icons.Service
	push    *api.Push
	updates *update.Checker
}

// Option changes how New builds the handler.
type Option func(*options)

// WithHub uses h as the real-time hub (the caller closes it at shutdown).
// Without it, New makes its own.
func WithHub(h *hub.Hub) Option { return func(o *options) { o.hub = h } }

// WithPingInterval changes the SSE heartbeat (tests).
func WithPingInterval(d time.Duration) Option { return func(o *options) { o.ping = d } }

// WithMedia downloads the images of incoming messages with f and serves
// them. Without it, image URLs are stored as sent (tests).
func WithMedia(f *media.Fetcher) Option {
	return func(o *options) { o.media = f }
}

// WithIcons resolves icon names with s. Without it, they are downloaded
// from jsDelivr with the media fetcher (none without one: tests).
func WithIcons(s *icons.Service) Option { return func(o *options) { o.icons = s } }

// WithPush enables Web Push (subscriptions, presence, test sends).
func WithPush(p *api.Push) Option { return func(o *options) { o.push = p } }

// WithVersion sets the build version, shown in the client's settings.
func WithVersion(v string) Option { return func(o *options) { o.version = v } }

// WithUpdates gives the newer release, if one is out, to the clients.
func WithUpdates(c *update.Checker) Option { return func(o *options) { o.updates = c } }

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
	ic := o.icons
	if ic == nil && o.media != nil {
		ic = icons.New(st, o.media, "")
	}
	in := ingest.New(st, logger, o.media)
	in.SetIcons(ic)
	in.SetActionHosts(cfg.ActionHosts)
	in.Register(mux)
	authSvc := auth.New(cfg, st, logger)
	authSvc.Register(mux)
	// The message preview of the web client: a session, never a token.
	mux.Handle("POST /api/v1/preview", authSvc.Require(in.PreviewHandler()))
	clientAPI := api.New(st, authSvc, o.hub, logger)
	if o.ping > 0 {
		clientAPI.SetPingInterval(o.ping)
	}
	clientAPI.SetMedia(o.media)
	clientAPI.SetIcons(ic)
	clientAPI.SetPush(o.push)
	clientAPI.SetVersion(o.version)
	clientAPI.SetUpdates(o.updates)
	clientAPI.SetActions(actions.NewRunner(cfg.ActionHosts, cfg.Language))
	clientAPI.Register(mux)
	nativeApp := native.New(st, authSvc, o.hub, logger, cfg.DataDir)
	if o.ping > 0 {
		nativeApp.SetPingInterval(o.ping)
	}
	nativeApp.Register(mux)
	// The web client; without a build, "/" shows the session placeholder.
	api.NewSPA(web.Dist(), authSvc.HandleHome).Register(mux)

	var h http.Handler = pageNotFound(mux)
	h = logRequests(logger, h)
	h = recoverPanics(logger, h)
	return h
}

// pageNotFound answers an address of no page (a typo, an old link) with
// the 404 page instead of plain text. The API and the endpoints of the app
// keep their own answers (404, 405).
func pageNotFound(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			p := r.URL.Path
			api := strings.HasPrefix(p, "/api/") || p == "/token" || p == "/jwks" || strings.HasPrefix(p, "/.well-known/")
			if _, pattern := mux.Handler(r); pattern == "" && !api {
				htmlpage.NotFound(w, r)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

// handleHealth reports that the process serves HTTP. It reveals nothing
// else (no version) because it is reachable from the Internet.
func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
