// Package auth authenticates the owner's devices.
//
// A browser logs in through an OpenID Connect provider (OIDC, authorization code + PKCE),
// or with a rescue link made by "heraut admin login-link". Either way,
// heraut then opens its own session for the device: an opaque 256-bit
// token in the __Host-heraut_session cookie, hashed in the database, with a
// sliding 90-day expiry. Heraut never asks the provider again while the session
// is valid, so devices keep working when the provider is down.
//
// Apps without a browser (the Android app) use a Bearer
// device token obtained with a one-time pairing code.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/lang"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

const (
	sessionCookie = "__Host-heraut_session"
	loginCookie   = "__Host-heraut_login"

	sessionTTL   = 90 * 24 * time.Hour
	touchEvery   = time.Hour // last_seen and the sliding expiry are written at most this often
	loginTTL     = 10 * time.Minute
	pairingTTL   = 10 * time.Minute
	loginLinkTTL = 5 * time.Minute

	// LoginLinkTTL is exported for the admin command.
	LoginLinkTTL = loginLinkTTL
)

// Service holds the authentication routes and middleware.
type Service struct {
	store     *store.Store
	log       *slog.Logger
	publicURL *url.URL
	trusted   []netip.Prefix
	oidc      *oidcClient // nil when OIDC is not configured
	// provider names the identity provider on the login pages
	// (HERAUT_OIDC_NAME), empty when it is not given.
	provider string
	// language names new devices ("Browser - Android"), as the other
	// texts heraut stores (HERAUT_LANGUAGE).
	language lang.Lang
	pending  *pendingLogins
	ipLimit  *ipLimiter
	now      func() time.Time
}

// New returns the authentication service.
func New(cfg config.Config, st *store.Store, logger *slog.Logger) *Service {
	s := &Service{
		store: st, log: logger, publicURL: cfg.PublicURL, trusted: cfg.TrustedProxies,
		pending: newPendingLogins(), ipLimit: newIPLimiter(time.Now), now: time.Now,
		provider: cfg.OIDC.Name, language: cfg.Language,
	}
	if cfg.OIDC.Enabled() {
		s.oidc = newOIDCClient(cfg.OIDC, cfg.PublicURL.String()+"/api/v1/auth/callback")
	} else {
		logger.Warn("OIDC is not configured: only rescue login links (heraut admin login-link) can open a session")
	}
	return s
}

// Register adds the authentication routes to mux.
func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("GET /api/v1/auth/provider", s.handleProvider)
	mux.HandleFunc("POST /api/v1/auth/password-login", s.handlePasswordLogin)
	mux.Handle("PUT /api/v1/auth/password", s.Require(http.HandlerFunc(s.handleChangePassword)))
	mux.HandleFunc("GET /api/v1/auth/callback", s.handleCallback)
	mux.HandleFunc("GET /api/v1/auth/login-link", s.handleLoginLinkPage)
	mux.HandleFunc("POST /api/v1/auth/login-link", s.handleLoginLink)
	mux.Handle("POST /api/v1/auth/logout", s.Require(http.HandlerFunc(s.handleLogout)))
	mux.Handle("GET /api/v1/auth/session", s.Require(http.HandlerFunc(s.handleSession)))
	mux.Handle("POST /api/v1/auth/pairing-codes", s.Require(http.HandlerFunc(s.handlePairingCode)))
	mux.Handle("GET /api/v1/devices", s.Require(http.HandlerFunc(s.handleDevices)))
	mux.Handle("DELETE /api/v1/devices/{id}", s.Require(http.HandlerFunc(s.handleRevokeDevice)))
	mux.Handle("PATCH /api/v1/devices/{id}", s.Require(http.HandlerFunc(s.handleRenameDevice)))
}

// Principal is the authenticated device of a request.
type Principal struct {
	Session store.Session
	Device  store.Device
}

type principalKey struct{}

// FromContext returns the principal set by Require.
func FromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// Require lets a request through only with a valid session cookie or
// device Bearer token. Mutating requests authenticated by cookie must come
// from heraut's own origin (CSRF protection on top of SameSite=Lax).
func (s *Service) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, viaCookie, ok := s.lookup(w, r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "log in first")
			return
		}
		if viaCookie && isMutating(r.Method) && !s.sameOrigin(r) {
			writeError(w, http.StatusForbidden, "bad_origin", "cross-origin request refused")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	})
}

// Lookup returns the principal of a request, if any, without rejecting it.
func (s *Service) Lookup(w http.ResponseWriter, r *http.Request) (Principal, bool) {
	p, _, ok := s.lookup(w, r)
	return p, ok
}

func (s *Service) lookup(w http.ResponseWriter, r *http.Request) (Principal, bool, bool) {
	token, viaCookie := "", false
	if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
		token, viaCookie = c.Value, true
	} else if b := bearer(r); b != "" {
		token = b
	}
	if token == "" {
		return Principal{}, false, false
	}
	sess, dev, err := s.store.SessionByTokenHash(r.Context(), tokens.Hash(token))
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Error("session lookup", "error", err)
		}
		if viaCookie {
			s.clearCookie(w, sessionCookie)
		}
		return Principal{}, false, false
	}
	// A cookie token is only valid as a cookie, a device token only as a
	// Bearer header.
	if viaCookie != (sess.Kind == store.SessionCookie) {
		return Principal{}, false, false
	}
	s.touch(w, r, sess, token)
	return Principal{Session: sess, Device: dev}, viaCookie, true
}

// touch records activity and slides the cookie expiry, at most once per
// touchEvery so that reads do not turn into writes.
func (s *Service) touch(w http.ResponseWriter, r *http.Request, sess store.Session, token string) {
	now := s.now()
	if sess.LastSeenAt != nil && now.Sub(*sess.LastSeenAt) < touchEvery {
		return
	}
	var expiry *time.Time
	if sess.Kind == store.SessionCookie {
		e := now.Add(sessionTTL)
		expiry = &e
		s.setSessionCookie(w, token)
	}
	if err := s.store.TouchSession(r.Context(), sess, expiry); err != nil {
		s.log.Error("touch session", "error", err)
	}
}

func isMutating(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

// sameOrigin checks the Origin header against HERAUT_PUBLIC_URL. Browsers
// send Origin on every POST, PUT, PATCH and DELETE.
func (s *Service) sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return origin != "" && s.publicURL != nil && origin == s.publicURL.Scheme+"://"+s.publicURL.Host
}

func bearer(r *http.Request) string {
	scheme, value, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(value)
}

// --- cookies ---

// Cookies use the __Host- prefix: Secure, Path=/, no Domain, so no other
// site or subdomain can set or read them. Browsers accept Secure cookies on
// http://localhost, which keeps local development working.
func (s *Service) setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: int(maxAge.Seconds()),
		Secure: true, HttpOnly: true,
		// Lax, not Strict: the cookie must be sent on the redirect back
		// from the provider, which is a cross-site top-level navigation.
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Service) setSessionCookie(w http.ResponseWriter, token string) {
	s.setCookie(w, sessionCookie, token, sessionTTL)
}

func (s *Service) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, Secure: true, HttpOnly: true,
		SameSite: http.SameSiteLaxMode})
}

// openWebSession creates a web device and its cookie session.
func (s *Service) openWebSession(w http.ResponseWriter, r *http.Request, deviceName, oidcSub string) (store.Device, error) {
	token := tokens.NewSecret("hs")
	expires := s.now().Add(sessionTTL)
	dev, _, err := s.store.CreateDeviceSession(r.Context(), store.NewSession{
		DeviceName: deviceName, DeviceKind: store.DeviceWeb, TokenHash: tokens.Hash(token),
		Kind: store.SessionCookie, ExpiresAt: &expires, UserAgent: r.UserAgent(), OIDCSub: oidcSub,
	})
	if err != nil {
		return store.Device{}, err
	}
	s.setSessionCookie(w, token)
	return dev, nil
}

// AppCookie is a session cookie for the Android app to set in its WebView.
type AppCookie struct {
	Name   string
	Value  string
	MaxAge time.Duration
}

// OpenAppWebSession gives a paired Android device a cookie session, so the
// web client in the app's WebView runs as that same device (its channel
// settings, its revocation). It replaces the device's previous one.
func (s *Service) OpenAppWebSession(ctx context.Context, deviceID int64, userAgent string) (AppCookie, error) {
	token := tokens.NewSecret("hs")
	if _, err := s.store.ReplaceCookieSession(ctx, deviceID, tokens.Hash(token), s.now().Add(sessionTTL), userAgent); err != nil {
		return AppCookie{}, err
	}
	return AppCookie{Name: sessionCookie, Value: token, MaxAge: sessionTTL}, nil
}

// defaultDeviceName names a browser from its User-Agent, roughly: the
// owner renames it later in the device list.
func defaultDeviceName(userAgent string, l lang.Lang) string {
	ua := strings.ToLower(userAgent)
	browser := l.Pick("Browser", "Navigateur")
	for _, b := range []struct{ token, name string }{
		{"firefox", "Firefox"}, {"edg/", "Edge"}, {"chrome", "Chrome"}, {"safari", "Safari"},
	} {
		if strings.Contains(ua, b.token) {
			browser = b.name
			break
		}
	}
	for _, o := range []struct{ token, name string }{
		{"android", "Android"}, {"iphone", "iPhone"}, {"ipad", "iPad"},
		{"windows", "Windows"}, {"mac os", "macOS"}, {"linux", "Linux"},
	} {
		if strings.Contains(ua, o.token) {
			return browser + " - " + o.name
		}
	}
	return browser
}

// --- responses ---

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

// The login flow happens in the browser, before the web client exists:
// its pages are minimal server-rendered HTML.
var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="{{.Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} - Héraut</title>
<style>body{font-family:system-ui,sans-serif;max-width:32rem;margin:4rem auto;padding:0 1rem;line-height:1.5}
button,a.button{font:inherit;padding:.5rem 1rem;cursor:pointer}</style></head>
<body><h1>{{.Title}}</h1><p>{{.Message}}</p>
{{if .Code}}<form method="post" action="/api/v1/auth/login-link"><input type="hidden" name="code" value="{{.Code}}">
<button type="submit">{{.Lang.Pick "Open a session" "Ouvrir une session"}}</button></form>{{end}}
{{if .Link}}<p><a class="button" href="{{.Link}}">{{.LinkText}}</a></p>{{end}}
</body></html>`))

// page is a page of the login flow, in the browser's language (lang.FromRequest).
type page struct {
	Lang           lang.Lang
	Title, Message string
	Code           string // rescue login: confirmation form
	Link, LinkText string
}

// providerName is the identity provider in a sentence: its name, or
// "the identity provider" (capitalised at the start of a sentence).
func (s *Service) providerName(l lang.Lang, start bool) string {
	switch {
	case s.provider != "":
		return s.provider
	case start:
		return l.Pick("The identity provider", "Le fournisseur d'identité")
	}
	return l.Pick("the identity provider", "le fournisseur d'identité")
}

// loginText is the text of the login button.
func (s *Service) loginText(l lang.Lang) string {
	if s.provider == "" {
		return l.Pick("Log in", "Se connecter")
	}
	return l.Pick("Log in with ", "Se connecter avec ") + s.provider
}

// handleProvider tells the web client how to log in: GET
// /api/v1/auth/provider (no session needed). name: the OIDC provider's
// name for its button ("" when not given); oidc: whether OIDC is
// configured; password: whether a password is set.
func (s *Service) handleProvider(w http.ResponseWriter, r *http.Request) {
	_, hasPassword, err := s.store.PasswordHash(r.Context())
	if err != nil {
		s.log.Error("password", "error", err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": s.provider, "oidc": s.oidc != nil, "password": hasPassword})
}

func writePage(w http.ResponseWriter, r *http.Request, status int, p page) {
	p.Lang = lang.FromRequest(r)
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	// same-origin, not no-referrer: with no-referrer, browsers send
	// "Origin: null" on form posts and the origin check refuses them.
	h.Set("Referrer-Policy", "same-origin")
	w.WriteHeader(status)
	_ = pageTemplate.Execute(w, p)
}

// HandleHome is a placeholder for "/" until the web client (step 6).
func (s *Service) HandleHome(w http.ResponseWriter, r *http.Request) {
	l := lang.FromRequest(r)
	if p, ok := s.Lookup(w, r); ok {
		writePage(w, r, http.StatusOK, page{Title: l.Pick("Logged in", "Connecté"),
			Message: l.Pick("Session open on the device “"+p.Device.Name+"”.", "Session ouverte sur l'appareil « "+p.Device.Name+" ».")})
		return
	}
	writePage(w, r, http.StatusOK, page{Title: "Héraut", Message: l.Pick("No session open.", "Aucune session ouverte."),
		Link: "/api/v1/auth/login", LinkText: s.loginText(l)})
}
