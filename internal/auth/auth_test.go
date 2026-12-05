package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/logging"
	"github.com/nyrrell/heraut/internal/server"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

const (
	publicURL = "https://heraut.example.org"
	ownerSub  = "1b1c7f42-owner"
)

type env struct {
	t    *testing.T
	h    http.Handler
	st   *store.Store
	op   *fakeOP
	logs *bytes.Buffer
	// secrets must never appear in the logs.
	secrets []string
}

func newEnv(t *testing.T, issuer ...string) *env {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	op := newFakeOP(t)
	u, _ := url.Parse(publicURL)
	cfg := config.Config{PublicURL: u, OIDC: config.OIDC{
		Issuer: op.srv.URL, ClientID: op.clientID, ClientSecret: op.secret, AllowedSubject: ownerSub,
	}}
	if len(issuer) > 0 {
		cfg.OIDC.Issuer = issuer[0]
	}
	logs := &bytes.Buffer{}
	e := &env{t: t, st: st, op: op, logs: logs, secrets: []string{op.secret},
		h: server.New(cfg, logging.New(logs, slog.LevelDebug), st)}
	t.Cleanup(func() {
		for _, s := range e.secrets {
			if s != "" && strings.Contains(logs.String(), s) {
				t.Errorf("logs contain the secret %q:\n%s", s, logs.String())
			}
		}
	})
	return e
}

// browser keeps cookies between requests, like a real one.
type browser struct {
	e       *env
	cookies map[string]*http.Cookie
}

func (e *env) browser() *browser { return &browser{e: e, cookies: map[string]*http.Cookie{}} }

func (b *browser) do(method, target string, body string, header map[string]string) *httptest.ResponseRecorder {
	b.e.t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	for _, c := range b.cookies {
		r.AddCookie(c)
	}
	for k, v := range header {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	b.e.h.ServeHTTP(rec, r)
	for _, c := range rec.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c
			b.e.secrets = append(b.e.secrets, c.Value)
		}
	}
	return rec
}

func (b *browser) get(target string) *httptest.ResponseRecorder {
	return b.do(http.MethodGet, target, "", nil)
}

var sameOrigin = map[string]string{"Origin": publicURL, "Content-Type": "application/json"}

// startLogin calls /login and returns the authorization request sent to
// the provider.
func (b *browser) startLogin(query string) url.Values {
	b.e.t.Helper()
	rec := b.get("/api/v1/auth/login" + query)
	if rec.Code != http.StatusFound {
		b.e.t.Fatalf("login: status %d: %s", rec.Code, rec.Body)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || !strings.HasPrefix(loc.String(), b.e.op.srv.URL+"/authorize") {
		b.e.t.Fatalf("login redirects to %q", rec.Header().Get("Location"))
	}
	q := loc.Query()
	b.e.secrets = append(b.e.secrets, q.Get("state"), q.Get("nonce"))
	return q
}

func (b *browser) callback(code, state string) *httptest.ResponseRecorder {
	b.e.secrets = append(b.e.secrets, code)
	return b.get("/api/v1/auth/callback?code=" + url.QueryEscape(code) + "&state=" + url.QueryEscape(state))
}

// login runs the whole OIDC flow for the owner.
func (b *browser) login() {
	b.e.t.Helper()
	q := b.startLogin("?device_name=PC+bureau")
	code := b.e.op.grantCode(grant{sub: ownerSub, nonce: q.Get("nonce"), challenge: q.Get("code_challenge")})
	if rec := b.callback(code, q.Get("state")); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/" {
		b.e.t.Fatalf("callback: status %d, location %q: %s", rec.Code, rec.Header().Get("Location"), rec.Body)
	}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("not JSON (%d): %s", rec.Code, rec.Body)
	}
	return m
}

func TestOIDCLogin(t *testing.T) {
	e := newEnv(t)
	b := e.browser()

	q := b.startLogin("?device_name=PC+bureau")
	for k, want := range map[string]string{
		"client_id": "heraut", "response_type": "code", "code_challenge_method": "S256",
		"redirect_uri": publicURL + "/api/v1/auth/callback",
	} {
		if q.Get(k) != want {
			t.Errorf("authorize %s = %q, want %q", k, q.Get(k), want)
		}
	}
	if !strings.Contains(q.Get("scope"), "openid") || q.Get("state") == "" || q.Get("nonce") == "" || q.Get("code_challenge") == "" {
		t.Errorf("authorize request = %v", q)
	}
	login := b.cookies["__Host-heraut_login"]
	if login == nil || !login.Secure || !login.HttpOnly || login.Path != "/" || login.SameSite != http.SameSiteLaxMode {
		t.Fatalf("login cookie = %+v", login)
	}

	code := e.op.grantCode(grant{sub: ownerSub, nonce: q.Get("nonce"), challenge: q.Get("code_challenge")})
	rec := b.callback(code, q.Get("state"))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/" {
		t.Fatalf("callback: %d %s", rec.Code, rec.Body)
	}
	sess := b.cookies["__Host-heraut_session"]
	if sess == nil || !sess.Secure || !sess.HttpOnly || sess.MaxAge != 90*24*3600 || sess.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie = %+v", sess)
	}
	if _, ok := b.cookies["__Host-heraut_login"]; ok {
		t.Error("login cookie not cleared")
	}
	if e.op.exchange != 1 {
		t.Errorf("token exchanges = %d, want 1", e.op.exchange)
	}

	rec = b.get("/api/v1/auth/session")
	if rec.Code != 200 {
		t.Fatalf("session: %d %s", rec.Code, rec.Body)
	}
	dev := decode(t, rec)["device"].(map[string]any)
	if dev["name"] != "PC bureau" || dev["kind"] != "web" || dev["current"] != true {
		t.Errorf("device = %v", dev)
	}
	// The state is single-use.
	code = e.op.grantCode(grant{sub: ownerSub, nonce: q.Get("nonce"), challenge: q.Get("code_challenge")})
	b.cookies["__Host-heraut_login"] = &http.Cookie{Name: "__Host-heraut_login", Value: q.Get("state")}
	if rec := b.callback(code, q.Get("state")); rec.Code != http.StatusBadRequest {
		t.Errorf("replayed state: status %d", rec.Code)
	}
}

func TestOIDCLoginRefused(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(q url.Values, g *grant, b *browser) (code, state string)
		status int
	}{
		{"other account", func(q url.Values, g *grant, b *browser) (string, string) {
			g.sub = "someone-else"
			return "", q.Get("state")
		}, http.StatusForbidden},
		{"nonce mismatch", func(q url.Values, g *grant, b *browser) (string, string) {
			g.nonce = "nc_forged"
			return "", q.Get("state")
		}, http.StatusBadGateway},
		{"pkce mismatch", func(q url.Values, g *grant, b *browser) (string, string) {
			g.challenge = "another-challenge"
			return "", q.Get("state")
		}, http.StatusBadGateway},
		{"token for another client", func(q url.Values, g *grant, b *browser) (string, string) {
			g.audience = "other-client"
			return "", q.Get("state")
		}, http.StatusBadGateway},
		{"unknown code", func(q url.Values, g *grant, b *browser) (string, string) {
			return "forged-code", q.Get("state")
		}, http.StatusBadGateway},
		{"state of another browser", func(q url.Values, g *grant, b *browser) (string, string) {
			delete(b.cookies, "__Host-heraut_login")
			return "", q.Get("state")
		}, http.StatusBadRequest},
		{"wrong state", func(q url.Values, g *grant, b *browser) (string, string) {
			return "", "st_forged"
		}, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			b := e.browser()
			q := b.startLogin("")
			g := grant{sub: ownerSub, nonce: q.Get("nonce"), challenge: q.Get("code_challenge")}
			code, state := tt.mutate(q, &g, b)
			if code == "" {
				code = e.op.grantCode(g)
			}
			rec := b.callback(code, state)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.status, rec.Body)
			}
			if _, ok := b.cookies["__Host-heraut_session"]; ok {
				t.Error("a session was opened")
			}
			if devices, _ := e.st.Devices(context.Background()); len(devices) != 0 {
				t.Errorf("devices created: %v", devices)
			}
		})
	}
}

func TestRefusedSubjectIsLogged(t *testing.T) {
	e := newEnv(t)
	b := e.browser()
	q := b.startLogin("")
	b.callback(e.op.grantCode(grant{sub: "uuid-of-someone", nonce: q.Get("nonce"), challenge: q.Get("code_challenge")}), q.Get("state"))
	if !strings.Contains(e.logs.String(), `"sub":"uuid-of-someone"`) {
		t.Errorf("refused sub not logged:\n%s", e.logs)
	}
}

func TestProviderError(t *testing.T) {
	e := newEnv(t)
	b := e.browser()
	q := b.startLogin("")
	rec := b.get("/api/v1/auth/callback?error=access_denied&state=" + q.Get("state"))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "access_denied") {
		t.Errorf("status %d: %s", rec.Code, rec.Body)
	}
}

// TestProviderErrorForged: an error sent to someone without the login's
// cookie and state shows nothing of its text.
func TestProviderErrorForged(t *testing.T) {
	e := newEnv(t)
	rec := e.browser().get("/api/v1/auth/callback?error=Your+account+is+suspended.+Call+us")
	if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "suspended") {
		t.Errorf("forged error: %d %s", rec.Code, rec.Body)
	}
	b := e.browser()
	q := b.startLogin("")
	rec = b.get("/api/v1/auth/callback?error=Call+us+now&state=" + q.Get("state"))
	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "Call us") {
		t.Errorf("free text shown: %d %s", rec.Code, rec.Body)
	}
}

// TestAutheliaDown: heraut starts, the login says the provider is
// unreachable, and existing sessions keep working.
func TestAutheliaDown(t *testing.T) {
	e := newEnv(t, "http://127.0.0.1:1")
	token := tokens.NewSecret("hs")
	if _, _, err := e.st.CreateDeviceSession(context.Background(), store.NewSession{
		DeviceName: "Pixel", DeviceKind: store.DeviceWeb, TokenHash: tokens.Hash(token), Kind: store.SessionCookie,
	}); err != nil {
		t.Fatal(err)
	}
	b := e.browser()
	if rec := b.get("/api/v1/auth/login"); rec.Code != http.StatusBadGateway {
		t.Errorf("login with provider down: %d", rec.Code)
	}
	b.cookies["__Host-heraut_session"] = &http.Cookie{Name: "__Host-heraut_session", Value: token}
	if rec := b.get("/api/v1/auth/session"); rec.Code != 200 {
		t.Errorf("existing session with provider down: %d", rec.Code)
	}
}

func TestOIDCDisabled(t *testing.T) {
	st, _ := store.Open(context.Background(), filepath.Join(t.TempDir(), store.FileName))
	defer st.Close()
	u, _ := url.Parse(publicURL)
	h := server.New(config.Config{PublicURL: u}, logging.New(&bytes.Buffer{}, slog.LevelInfo), st)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/login", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "login-link") {
		t.Errorf("status %d: %s", rec.Code, rec.Body)
	}
	// The page speaks the browser's language: English by default, French
	// when the browser prefers it.
	if body := rec.Body.String(); !strings.Contains(body, `lang="en"`) || !strings.Contains(body, "Login unavailable") {
		t.Errorf("default page: %s", body)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/login", nil)
	req.Header.Set("Accept-Language", "fr-FR,fr;q=0.9,en;q=0.8")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if body := rec.Body.String(); !strings.Contains(body, `lang="fr"`) || !strings.Contains(body, "Connexion indisponible") {
		t.Errorf("French page: %s", body)
	}
}

// TestProviderName: the login button names the provider only when
// HERAUT_OIDC_NAME gives it.
func TestProviderName(t *testing.T) {
	st, _ := store.Open(context.Background(), filepath.Join(t.TempDir(), store.FileName))
	defer st.Close()
	u, _ := url.Parse(publicURL)
	for name, want := range map[string]string{"": "the identity provider", "Pocket ID": "Pocket ID"} {
		cfg := config.Config{PublicURL: u}
		cfg.OIDC.Name = name
		h := server.New(cfg, logging.New(&bytes.Buffer{}, slog.LevelInfo), st)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/provider", nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"name":"`+name+`"`) {
			t.Errorf("provider %q: %d %s", name, rec.Code, rec.Body)
		}
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/login-link?code=x", nil))
		if !strings.Contains(rec.Body.String(), "without going through "+want+".") {
			t.Errorf("rescue page with provider %q: %s", name, rec.Body)
		}
	}
}

func TestSessionRequired(t *testing.T) {
	e := newEnv(t)
	b := e.browser()
	for _, target := range []string{"/api/v1/auth/session", "/api/v1/devices"} {
		if rec := b.get(target); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without session: %d", target, rec.Code)
		}
	}
	b.cookies["__Host-heraut_session"] = &http.Cookie{Name: "__Host-heraut_session", Value: "hs_forged"}
	if rec := b.get("/api/v1/auth/session"); rec.Code != http.StatusUnauthorized {
		t.Errorf("forged cookie: %d", rec.Code)
	}
	if _, ok := b.cookies["__Host-heraut_session"]; ok {
		t.Error("invalid cookie not cleared")
	}
}

func TestLogoutAndCSRF(t *testing.T) {
	e := newEnv(t)
	b := e.browser()
	b.login()

	for name, h := range map[string]map[string]string{
		"no origin":    nil,
		"other origin": {"Origin": "https://evil.example"},
	} {
		if rec := b.do(http.MethodPost, "/api/v1/auth/logout", "", h); rec.Code != http.StatusForbidden {
			t.Errorf("logout with %s: %d", name, rec.Code)
		}
	}
	if rec := b.get("/api/v1/auth/session"); rec.Code != 200 {
		t.Fatalf("session closed by a refused request: %d", rec.Code)
	}
	if rec := b.do(http.MethodPost, "/api/v1/auth/logout", "", sameOrigin); rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d %s", rec.Code, rec.Body)
	}
	if _, ok := b.cookies["__Host-heraut_session"]; ok {
		t.Error("session cookie not cleared")
	}
	if rec := b.get("/api/v1/auth/session"); rec.Code != http.StatusUnauthorized {
		t.Errorf("after logout: %d", rec.Code)
	}
}

func TestDevicesAndRevocation(t *testing.T) {
	e := newEnv(t)
	pc, phone := e.browser(), e.browser()
	pc.login()
	phone.login()

	rec := pc.get("/api/v1/devices")
	devices := decode(t, rec)["devices"].([]any)
	if len(devices) != 2 {
		t.Fatalf("devices = %v", devices)
	}
	var phoneID string
	for _, d := range devices {
		if d.(map[string]any)["current"] != true {
			phoneID = jsonNumber(d.(map[string]any)["id"])
		}
	}
	if rec := pc.do(http.MethodDelete, "/api/v1/devices/"+phoneID, "", sameOrigin); rec.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	if rec := phone.get("/api/v1/auth/session"); rec.Code != http.StatusUnauthorized {
		t.Errorf("revoked device still has access: %d", rec.Code)
	}
	if rec := pc.get("/api/v1/auth/session"); rec.Code != 200 {
		t.Errorf("other device lost access: %d", rec.Code)
	}
	if rec := pc.do(http.MethodDelete, "/api/v1/devices/999", "", sameOrigin); rec.Code != http.StatusNotFound {
		t.Errorf("unknown device: %d", rec.Code)
	}
}

func jsonNumber(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestBearerSessions(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	device := tokens.NewSecret("hd")
	cookieToken := tokens.NewSecret("hs")
	_, _, _ = e.st.CreateDeviceSession(ctx, store.NewSession{DeviceName: "Phone", DeviceKind: store.DeviceAndroid,
		TokenHash: tokens.Hash(device), Kind: store.SessionBearer})
	_, _, _ = e.st.CreateDeviceSession(ctx, store.NewSession{DeviceName: "PC", DeviceKind: store.DeviceWeb,
		TokenHash: tokens.Hash(cookieToken), Kind: store.SessionCookie})
	e.secrets = append(e.secrets, device, cookieToken)

	b := e.browser()
	if rec := b.do(http.MethodGet, "/api/v1/auth/session", "", map[string]string{"Authorization": "Bearer " + device}); rec.Code != 200 {
		t.Errorf("device token as Bearer: %d", rec.Code)
	}
	// Bearer requests carry no ambient credential: no Origin needed.
	if rec := b.do(http.MethodPost, "/api/v1/auth/pairing-codes", `{"kind":"native"}`,
		map[string]string{"Authorization": "Bearer " + device}); rec.Code != http.StatusCreated {
		t.Errorf("mutating Bearer request: %d", rec.Code)
	}
	if rec := b.do(http.MethodGet, "/api/v1/auth/session", "", map[string]string{"Authorization": "Bearer " + cookieToken}); rec.Code != http.StatusUnauthorized {
		t.Errorf("cookie token as Bearer: %d", rec.Code)
	}
	b.cookies["__Host-heraut_session"] = &http.Cookie{Name: "__Host-heraut_session", Value: device}
	if rec := b.get("/api/v1/auth/session"); rec.Code != http.StatusUnauthorized {
		t.Errorf("device token as cookie: %d", rec.Code)
	}
}

func TestPairingCodes(t *testing.T) {
	e := newEnv(t)
	b := e.browser()
	b.login()

	rec := b.do(http.MethodPost, "/api/v1/auth/pairing-codes", `{"kind":"native","device_name":"Pixel"}`, sameOrigin)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	body := decode(t, rec)
	code, _ := body["code"].(string)
	if !regexp.MustCompile(`^[0-9A-Z]{4}(-[0-9A-Z]{4}){3}$`).MatchString(code) || body["expires_at"] == nil {
		t.Fatalf("body = %v", body)
	}
	e.secrets = append(e.secrets, code)

	svc := auth.New(config.Config{}, e.st, slog.New(slog.DiscardHandler))
	if _, err := svc.ConsumePairingCode(context.Background(), store.CodeLoginLink, code); err == nil {
		t.Error("pairing code accepted as a login link")
	}
	name, err := svc.ConsumePairingCode(context.Background(), store.CodePairNative, strings.ToLower(strings.ReplaceAll(code, "-", " ")))
	if err != nil || name != "Pixel" {
		t.Errorf("consume = %q, %v", name, err)
	}
	if _, err := svc.ConsumePairingCode(context.Background(), store.CodePairNative, code); err == nil {
		t.Error("code accepted twice")
	}

	for _, bad := range []string{`{"kind":"tv"}`, `{"kind":"gotify"}`, `not json`} {
		if rec := b.do(http.MethodPost, "/api/v1/auth/pairing-codes", bad, sameOrigin); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, rec.Code)
		}
	}
}

func TestLoginLink(t *testing.T) {
	e := newEnv(t)
	code, _, err := auth.CreateLoginLink(context.Background(), e.st, "Secours")
	if err != nil {
		t.Fatal(err)
	}
	e.secrets = append(e.secrets, code)
	b := e.browser()

	// GET only shows a confirmation: a link preview must not use the code.
	for range 2 {
		rec := b.get("/api/v1/auth/login-link?code=" + code)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `method="post"`) {
			t.Fatalf("page: %d %s", rec.Code, rec.Body)
		}
		if rec.Header().Get("Content-Security-Policy") == "" {
			t.Error("no CSP on the page")
		}
	}
	form := map[string]string{"Origin": publicURL, "Content-Type": "application/x-www-form-urlencoded"}
	if rec := b.do(http.MethodPost, "/api/v1/auth/login-link", "code="+code,
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}); rec.Code != http.StatusForbidden {
		t.Errorf("POST without Origin: %d", rec.Code)
	}
	rec := b.do(http.MethodPost, "/api/v1/auth/login-link", "code="+code, form)
	if rec.Code != http.StatusSeeOther || b.cookies["__Host-heraut_session"] == nil {
		t.Fatalf("POST: %d %s", rec.Code, rec.Body)
	}
	if dev := decode(t, b.get("/api/v1/auth/session"))["device"].(map[string]any); dev["name"] != "Secours" {
		t.Errorf("device = %v", dev)
	}
	other := e.browser()
	if rec := other.do(http.MethodPost, "/api/v1/auth/login-link", "code="+code, form); rec.Code != http.StatusUnauthorized {
		t.Errorf("code used twice: %d", rec.Code)
	}
}

func TestAttemptsAreRateLimited(t *testing.T) {
	e := newEnv(t)
	b := e.browser()
	form := map[string]string{"Origin": publicURL, "Content-Type": "application/x-www-form-urlencoded"}
	var last int
	for range 6 {
		last = b.do(http.MethodPost, "/api/v1/auth/login-link", "code=ll_guess", form).Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("6th attempt: %d, want 429", last)
	}
}
