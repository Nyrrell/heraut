package api

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"time"
)

// ContentSecurityPolicy applies to the web client. No inline script or
// style: Vite emits files and Svelte sets dynamic styles through the
// CSSOM. Images are heraut's own copies (step 8): no remote image.
const ContentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; " +
	"img-src 'self'; connect-src 'self'; font-src 'self'; manifest-src 'self'; worker-src 'self'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// SPA serves the web client: index.html for the client routes, and the
// static files next to it.
type SPA struct {
	files    fs.FS
	index    []byte
	modTime  time.Time
	fallback http.HandlerFunc
}

// NewSPA serves files (a Vite build). Without index.html in it, client
// routes go to fallback.
func NewSPA(files fs.FS, fallback http.HandlerFunc) *SPA {
	s := &SPA{files: files, fallback: fallback}
	if b, err := fs.ReadFile(files, "index.html"); err == nil {
		s.index = b
		s.modTime = time.Now()
	}
	return s
}

// Built reports whether the web client is present.
func (s *SPA) Built() bool { return s.index != nil }

// Register adds the client routes. Only known paths serve index.html, so
// unknown URLs (old paths, typos) stay 404.
func (s *SPA) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", s.serveIndex)
	mux.HandleFunc("GET /c/{slug}", s.serveIndex)
	mux.HandleFunc("GET /c/{slug}/m/{id}", s.serveIndex) // message link (notifications)
	mux.HandleFunc("GET /c/{slug}/t/{id}", s.serveIndex) // open thread
	mux.HandleFunc("GET /accueil", s.serveIndex)         // home page (phone)
	mux.HandleFunc("GET /settings", s.serveIndex)
	mux.HandleFunc("GET /settings/{tab}", s.serveIndex)
	mux.HandleFunc("GET /settings/{tab}/{item}", s.serveIndex) // a channel's or a token's form
	mux.HandleFunc("GET /demo", s.serveIndex)                  // reference rendering, no data
	mux.HandleFunc("GET /assets/{file...}", s.serveAsset)
	mux.HandleFunc("GET /favicon.svg", s.serveFile)
	mux.HandleFunc("GET /icons/{file}", s.serveFile)
	mux.HandleFunc("GET /manifest.webmanifest", s.serveManifest)
	mux.HandleFunc("GET /sw.js", s.serveWorker)
}

// serveWorker serves the service worker. At the root, its scope is the
// whole site. Always revalidated: browsers check it for updates.
func (s *SPA) serveWorker(w http.ResponseWriter, r *http.Request) {
	if !s.exists("sw.js") {
		http.NotFound(w, r)
		return
	}
	securityHeaders(w.Header()) // the CSP also applies to the worker's fetches
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFileFS(w, r, s.files, "sw.js")
}

func (s *SPA) serveManifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	s.serveFile(w, r)
}

func securityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", ContentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin") // see auth.writePage
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
}

func (s *SPA) serveIndex(w http.ResponseWriter, r *http.Request) {
	if s.index == nil {
		s.fallback(w, r)
		return
	}
	securityHeaders(w.Header())
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Always revalidate: a new version changes the asset names.
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "index.html", s.modTime, bytes.NewReader(s.index))
}

// serveAsset serves hashed files: they never change, cache them for good.
func (s *SPA) serveAsset(w http.ResponseWriter, r *http.Request) {
	name := path.Join("assets", r.PathValue("file"))
	if !s.exists(name) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFileFS(w, r, s.files, name)
}

func (s *SPA) serveFile(w http.ResponseWriter, r *http.Request) {
	name := path.Clean(r.URL.Path)[1:]
	if !s.exists(name) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFileFS(w, r, s.files, name)
}

func (s *SPA) exists(name string) bool {
	if !fs.ValidPath(name) {
		return false
	}
	st, err := fs.Stat(s.files, name)
	return err == nil && !st.IsDir()
}
