package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nyrrell/heraut/internal/api"
)

func spaMux(files fstest.MapFS) *http.ServeMux {
	mux := http.NewServeMux()
	api.NewSPA(files, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("placeholder"))
	}).Register(mux)
	return mux
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}

func TestSPA(t *testing.T) {
	mux := spaMux(fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><title>Héraut</title>")},
		"assets/index-abc.js":  {Data: []byte("console.log(1)")},
		"favicon.svg":          {Data: []byte("<svg/>")},
		"assets/sub/inner.css": {Data: []byte("a{}")},
	})
	for _, p := range []string{"/", "/c/backups", "/demo", "/settings", "/settings/tokens"} {
		rec := get(mux, p)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Héraut") {
			t.Errorf("%s = %d %q", p, rec.Code, rec.Body.String())
		}
		if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe") {
			t.Errorf("%s CSP = %q", p, csp)
		}
		if rec.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s cache = %q", p, rec.Header().Get("Cache-Control"))
		}
	}
	rec := get(mux, "/assets/index-abc.js")
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") ||
		!strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") {
		t.Errorf("asset = %d %v", rec.Code, rec.Header())
	}
	if rec := get(mux, "/assets/sub/inner.css"); rec.Code != 200 {
		t.Errorf("nested asset = %d", rec.Code)
	}
	if rec := get(mux, "/favicon.svg"); rec.Code != 200 {
		t.Errorf("favicon = %d", rec.Code)
	}
	for _, p := range []string{"/assets/missing.js", "/assets/../index.html", "/assets/", "/c/a/b", "/application", "/version"} {
		if rec := get(mux, p); rec.Code != 404 && rec.Code/100 != 3 {
			t.Errorf("%s = %d, want 404 or a redirect", p, rec.Code)
		}
	}
}

func TestSPAFallbackWithoutBuild(t *testing.T) {
	mux := spaMux(fstest.MapFS{".gitkeep": {}})
	if rec := get(mux, "/"); rec.Body.String() != "placeholder" {
		t.Errorf("/ = %q", rec.Body.String())
	}
	if rec := get(mux, "/favicon.svg"); rec.Code != 404 {
		t.Errorf("favicon = %d", rec.Code)
	}
}
