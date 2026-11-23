package api

import (
	"errors"
	"net/http"
	"os"

	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
)

// SetMedia enables GET /api/v1/blobs/{sha256}. Without it the route
// answers 404.
func (h *Handler) SetMedia(f *media.Fetcher, s *media.Signer) {
	h.media = f
	h.signer = s
}

// handleBlob serves a downloaded image. It needs a session, or a valid
// ?sig= for clients that load images on their own (the Gotify app).
func (h *Handler) handleBlob(w http.ResponseWriter, r *http.Request) {
	sha := r.PathValue("sha")
	if h.media == nil || !media.ValidHash(sha) {
		writeError(w, http.StatusNotFound, "not_found", "no such image")
		return
	}
	if sig := r.URL.Query().Get("sig"); sig != "" {
		if h.signer == nil || !h.signer.Verify(sha, sig) {
			writeError(w, http.StatusForbidden, "bad_signature", "invalid signature")
			return
		}
		h.serveBlob(w, r, sha)
		return
	}
	h.auth.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.serveBlob(w, r, sha)
	})).ServeHTTP(w, r)
}

func (h *Handler) serveBlob(w http.ResponseWriter, r *http.Request, sha string) {
	b, err := h.store.BlobByHash(r.Context(), sha)
	if err != nil {
		h.fail(w, "image", err)
		return
	}
	f, err := os.Open(h.media.FilePath(sha))
	if errors.Is(err, os.ErrNotExist) {
		h.fail(w, "image", store.ErrNotFound)
		return
	}
	if err != nil {
		h.fail(w, "image", err)
		return
	}
	defer f.Close()
	hd := w.Header()
	// The type checked at download, never guessed again from the content.
	hd.Set("Content-Type", b.MIME)
	hd.Set("X-Content-Type-Options", "nosniff")
	// Opened directly, the image runs nothing and embeds nothing.
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hd.Set("Cross-Origin-Resource-Policy", "same-origin")
	// The content never changes for a given hash.
	hd.Set("Cache-Control", "private, max-age=31536000, immutable")
	hd.Set("ETag", `"`+sha+`"`)
	http.ServeContent(w, r, "", b.CreatedAt, f)
}
