package server

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/logging"
	"github.com/nyrrell/heraut/internal/store"
)

func newTestServer(t *testing.T) (http.Handler, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	logger := logging.New(&logs, slog.LevelDebug)
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return New(config.Config{}, logger, st), &logs
}

func TestHealthz(t *testing.T) {
	h, _ := newTestServer(t)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if body["status"] != "ok" {
		t.Errorf("status field = %q, want ok", body["status"])
	}
}

func TestHealthzRejectsOtherMethods(t *testing.T) {
	h, _ := newTestServer(t)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", rec.Code)
	}
}

// TestLogsNeverContainSecrets sends requests carrying credentials in every
// place senders put them, and checks that none reaches the logs.
func TestLogsNeverContainSecrets(t *testing.T) {
	h, logs := newTestServer(t)
	const secret = "S3cr3tT0k3n"

	requests := []*http.Request{
		httptest.NewRequest(http.MethodPost, "/message?token="+secret, nil),
		httptest.NewRequest(http.MethodPost, "/api/webhooks/42/"+secret+"?wait=true", nil),
		httptest.NewRequest(http.MethodPost, "/api/v1/messages", nil),
		httptest.NewRequest(http.MethodPost, "/message", nil),
	}
	requests[2].Header.Set("Authorization", "Bearer "+secret)
	requests[3].Header.Set("X-Gotify-Key", secret)

	for _, r := range requests {
		h.ServeHTTP(httptest.NewRecorder(), r)
	}

	if strings.Contains(logs.String(), secret) {
		t.Fatalf("logs contain the secret:\n%s", logs.String())
	}
	if got := strings.Count(logs.String(), `"msg":"request"`); got != len(requests) {
		t.Errorf("logged %d requests, want %d", got, len(requests))
	}
}

func TestRecoverPanics(t *testing.T) {
	var logs bytes.Buffer
	logger := logging.New(&logs, slog.LevelInfo)
	h := recoverPanics(logger, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x?token=secret", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if !strings.Contains(logs.String(), "panic in handler") {
		t.Errorf("panic not logged: %s", logs.String())
	}
	if strings.Contains(logs.String(), "token=secret") {
		t.Errorf("panic log contains the secret: %s", logs.String())
	}
}

func TestUnknownPageIsAPage(t *testing.T) {
	h, _ := newTestServer(t)
	for _, p := range []string{"/nowhere", "/c/a/b/c"} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req.Header.Set("Accept-Language", "fr")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") ||
			!strings.Contains(rec.Body.String(), "Page introuvable") {
			t.Errorf("%s = %d %q", p, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
	// The API keeps its own answers.
	for _, c := range []struct {
		method, path string
		code         int
	}{{http.MethodGet, "/api/v1/nowhere", http.StatusNotFound}, {http.MethodPost, "/healthz", http.StatusMethodNotAllowed}} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if rec.Code != c.code || strings.Contains(rec.Body.String(), "<html") {
			t.Errorf("%s %s = %d", c.method, c.path, rec.Code)
		}
	}
}
