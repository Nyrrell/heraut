package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/password"
)

// TestPasswordLogin: with a password set, a browser logs in without the
// provider; changing the password logs the other browsers out.
func TestPasswordLogin(t *testing.T) {
	e := newEnv(t)
	a, b := e.browser(), e.browser()
	login := func(br *browser, pw string) *httptest.ResponseRecorder {
		return br.do(http.MethodPost, "/api/v1/auth/password-login", `{"password":"`+pw+`"}`, sameOrigin)
	}
	e.secrets = append(e.secrets, "first password", "second password")

	// No password yet: refused, and the provider endpoint says so.
	if rec := a.get("/api/v1/auth/provider"); !strings.Contains(rec.Body.String(), `"password":false`) {
		t.Errorf("provider: %s", rec.Body)
	}
	hash, _ := password.Hash("first password")
	if _, err := e.st.SetPassword(context.Background(), hash, false, 0); err != nil {
		t.Fatal(err)
	}
	if rec := a.get("/api/v1/auth/provider"); !strings.Contains(rec.Body.String(), `"password":true`) {
		t.Errorf("provider with a password: %s", rec.Body)
	}

	if rec := login(a, "wrong password"); rec.Code != http.StatusUnauthorized || len(a.cookies) != 0 {
		t.Errorf("wrong password: %d %s", rec.Code, rec.Body)
	}
	for _, br := range []*browser{a, b} {
		if rec := login(br, "first password"); rec.Code != http.StatusNoContent {
			t.Fatalf("login: %d %s", rec.Code, rec.Body)
		}
		if rec := br.get("/api/v1/auth/session"); rec.Code != 200 {
			t.Fatalf("session after login: %d", rec.Code)
		}
	}

	change := func(current, next string) *httptest.ResponseRecorder {
		return a.do(http.MethodPut, "/api/v1/auth/password", `{"current":"`+current+`","new":"`+next+`"}`, sameOrigin)
	}
	if rec := change("not it", "second password"); rec.Code != http.StatusForbidden {
		t.Errorf("change with a wrong current password: %d %s", rec.Code, rec.Body)
	}
	if rec := change("first password", "second password"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"sessions_closed":1`) {
		t.Fatalf("change: %d %s", rec.Code, rec.Body)
	}
	if rec := a.get("/api/v1/auth/session"); rec.Code != 200 {
		t.Errorf("the session that changed it was closed: %d", rec.Code)
	}
	if rec := b.get("/api/v1/auth/session"); rec.Code != http.StatusUnauthorized {
		t.Errorf("the other browser stays logged in: %d", rec.Code)
	}
}

// TestPasswordLoginCrossOrigin: the form only works from heraut's own page.
func TestPasswordLoginCrossOrigin(t *testing.T) {
	e := newEnv(t)
	hash, _ := password.Hash("first password")
	_, _ = e.st.SetPassword(context.Background(), hash, false, 0)
	rec := e.browser().do(http.MethodPost, "/api/v1/auth/password-login", `{"password":"first password"}`,
		map[string]string{"Origin": "https://evil.example", "Content-Type": "application/json"})
	if rec.Code != http.StatusForbidden {
		t.Errorf("cross-origin login: %d", rec.Code)
	}
}

// TestUntrustedProxyWarning: X-Forwarded-For from a peer that is not a
// trusted proxy is reported once in the logs.
func TestUntrustedProxyWarning(t *testing.T) {
	e := newEnv(t)
	br := e.browser()
	hdr := map[string]string{"Origin": publicURL, "X-Forwarded-For": "198.51.100.9"}
	br.do(http.MethodPost, "/api/v1/auth/password-login", `{"password":"x"}`, hdr)
	br.do(http.MethodPost, "/api/v1/auth/password-login", `{"password":"x"}`, hdr)
	if n := strings.Count(e.logs.String(), "not a trusted proxy"); n != 1 {
		t.Errorf("warnings: %d, want 1\n%s", n, e.logs.String())
	}
}
