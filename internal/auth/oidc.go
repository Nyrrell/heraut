package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/lang"
	"github.com/nyrrell/heraut/internal/tokens"
)

// oidcClient discovers the provider on first use rather than at startup:
// heraut must start, and existing sessions must work, while the provider is
// down. A failed discovery is retried on the next login.
type oidcClient struct {
	cfg         config.OIDC
	redirectURL string
	httpClient  *http.Client

	mu       sync.Mutex
	oauth    *oauth2.Config
	verifier *oidc.IDTokenVerifier
}

func newOIDCClient(cfg config.OIDC, redirectURL string) *oidcClient {
	return &oidcClient{cfg: cfg, redirectURL: redirectURL, httpClient: &http.Client{Timeout: 10 * time.Second}}
}

func (c *oidcClient) setup(ctx context.Context) (*oauth2.Config, *oidc.IDTokenVerifier, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.oauth != nil {
		return c.oauth, c.verifier, nil
	}
	// The provider keeps this context to fetch signing keys later: it must
	// not be the request's, which ends with the request.
	providerCtx := oidc.ClientContext(context.Background(), c.httpClient)
	discoverCtx, cancel := context.WithTimeout(providerCtx, 10*time.Second)
	defer cancel()
	provider, err := oidc.NewProvider(discoverCtx, c.cfg.Issuer)
	if err != nil {
		return nil, nil, fmt.Errorf("OIDC discovery at %s: %w", c.cfg.Issuer, err)
	}
	c.oauth = &oauth2.Config{
		ClientID: c.cfg.ClientID, ClientSecret: c.cfg.ClientSecret,
		Endpoint: provider.Endpoint(), RedirectURL: c.redirectURL,
		Scopes: []string{oidc.ScopeOpenID, "profile"},
	}
	// The verifier checks the signature, iss, aud (= client id) and exp.
	c.verifier = provider.VerifierContext(providerCtx, &oidc.Config{ClientID: c.cfg.ClientID})
	return c.oauth, c.verifier, nil
}

// maxDeviceNameLen bounds the device name a login takes from the query
// (it travels in the login cookie).
const maxDeviceNameLen = 100

// handleLogin starts the OIDC flow: GET /api/v1/auth/login?device_name=
func (s *Service) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.oidc == nil {
		l := lang.FromRequest(r)
		writePage(w, r, http.StatusServiceUnavailable, page{Title: l.Pick("Login unavailable", "Connexion indisponible"),
			Message: l.Pick("OIDC is not configured. Use a rescue link: heraut admin login-link.",
				"OIDC n'est pas configuré. Utilise un lien de secours : heraut admin login-link.")})
		return
	}
	oauth, _, err := s.oidc.setup(r.Context())
	if err != nil {
		s.log.Error("oidc setup", "error", err)
		l := lang.FromRequest(r)
		writePage(w, r, http.StatusBadGateway, page{Title: l.Pick(s.providerName(l, true)+" unreachable", s.providerName(l, true)+" injoignable"),
			Message: l.Pick("The identity provider does not answer. Try again later, or use a rescue link.",
				"Le fournisseur d'identité ne répond pas. Réessaie plus tard, ou utilise un lien de secours.")})
		return
	}
	name := r.URL.Query().Get("device_name")
	if name == "" {
		name = defaultDeviceName(r.UserAgent(), s.language)
	}
	if r := []rune(name); len(r) > maxDeviceNameLen {
		name = string(r[:maxDeviceNameLen])
	}
	l := pendingLogin{
		State: tokens.NewSecret("st"), Verifier: oauth2.GenerateVerifier(), Nonce: tokens.NewSecret("nc"),
		DeviceName: name, Expires: s.now().Add(loginTTL).Unix(),
	}
	// The login travels in a sealed cookie: the callback checks that it
	// comes back to the browser that started it (login CSRF) and finds
	// the verifier and nonce there.
	s.setCookie(w, loginCookie, s.logins.seal(l), loginTTL)
	http.Redirect(w, r, oauth.AuthCodeURL(l.State, oidc.Nonce(l.Nonce), oauth2.S256ChallengeOption(l.Verifier)), http.StatusFound)
}

var errLoginRefused = errors.New("login refused")

// oauthErrorCode is the shape of an OAuth error code ("access_denied").
var oauthErrorCode = regexp.MustCompile(`^[a-z_]{1,40}$`)

// handleCallback ends the OIDC flow: GET /api/v1/auth/callback?code=&state=
func (s *Service) handleCallback(w http.ResponseWriter, r *http.Request) {
	if s.oidc == nil {
		http.NotFound(w, r)
		return
	}
	if !s.allowAttempt(w, r) {
		return
	}
	q := r.URL.Query()
	cookie, _ := r.Cookie(loginCookie)
	s.clearCookie(w, loginCookie)

	state := q.Get("state")
	var l pendingLogin
	err := errBadLoginCookie
	if cookie != nil {
		l, err = s.logins.open(cookie.Value, s.now())
	}
	if err != nil || state == "" || subtle.ConstantTimeCompare([]byte(l.State), []byte(state)) != 1 {
		s.log.Warn("login callback with a state that does not match the browser")
		s.loginFailed(w, r, http.StatusBadRequest)
		return
	}

	// After the state check: a link forged elsewhere cannot get its text
	// shown on this page. Only an error code is shown (RFC 6749: a few
	// lowercase words); the provider's description goes to the logs.
	if e := q.Get("error"); e != "" {
		s.log.Warn("login refused by the provider", "error", e, "description", q.Get("error_description"))
		if !oauthErrorCode.MatchString(e) {
			e = "error"
		}
		l := lang.FromRequest(r)
		writePage(w, r, http.StatusForbidden, page{Title: l.Pick("Login refused", "Connexion refusée"),
			Message: l.Pick(s.providerName(l, true)+" refused the login ("+e+").", s.providerName(l, true)+" a refusé la connexion ("+e+")."),
			Link:    "/api/v1/auth/login", LinkText: l.Pick("Try again", "Réessayer")})
		return
	}

	sub, err := s.exchange(r.Context(), q.Get("code"), l)
	if errors.Is(err, errLoginRefused) {
		l := lang.FromRequest(r)
		writePage(w, r, http.StatusForbidden, page{Title: l.Pick("Account not allowed", "Compte non autorisé"),
			Message: l.Pick("This account has no access to Héraut.", "Ce compte n'a pas accès à Héraut.")})
		return
	}
	if err != nil {
		s.log.Warn("login failed", "error", err)
		s.loginFailed(w, r, http.StatusBadGateway)
		return
	}

	dev, err := s.openWebSession(w, r, l.DeviceName, sub)
	if err != nil {
		s.log.Error("open session", "error", err)
		s.loginFailed(w, r, http.StatusInternalServerError)
		return
	}
	s.log.Info("login", "method", "oidc", "device", dev.ID, "device_name", dev.Name, "ip", ClientIP(r, s.trusted).String())
	http.Redirect(w, r, "/", http.StatusFound)
}

// exchange trades the code for tokens, verifies the ID token and its
// nonce, and checks that the subject is the owner.
func (s *Service) exchange(ctx context.Context, code string, l pendingLogin) (string, error) {
	oauth, verifier, err := s.oidc.setup(ctx)
	if err != nil {
		return "", err
	}
	ctx = oidc.ClientContext(ctx, s.oidc.httpClient)
	tok, err := oauth.Exchange(ctx, code, oauth2.VerifierOption(l.Verifier))
	if err != nil {
		return "", fmt.Errorf("code exchange: %w", err)
	}
	raw, ok := tok.Extra("id_token").(string)
	if !ok || raw == "" {
		return "", errors.New("no id_token in the token response")
	}
	idt, err := verifier.Verify(ctx, raw)
	if err != nil {
		return "", fmt.Errorf("id_token: %w", err)
	}
	if subtle.ConstantTimeCompare([]byte(idt.Nonce), []byte(l.Nonce)) != 1 {
		return "", errors.New("id_token: nonce mismatch")
	}
	if idt.Subject != s.oidc.cfg.AllowedSubject {
		// Logged so the owner can read their own sub at the first login
		// and put it in HERAUT_OIDC_ALLOWED_SUBJECT.
		s.log.Warn("login refused: subject not allowed", "sub", idt.Subject)
		return "", errLoginRefused
	}
	return idt.Subject, nil
}

func (s *Service) loginFailed(w http.ResponseWriter, r *http.Request, status int) {
	l := lang.FromRequest(r)
	writePage(w, r, status, page{Title: l.Pick("Login failed", "Connexion échouée"),
		Message: l.Pick("The login did not go through or has expired.", "La connexion n'a pas abouti ou a expiré."),
		Link:    "/api/v1/auth/login", LinkText: l.Pick("Start again", "Recommencer")})
}
