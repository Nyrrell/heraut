package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/nyrrell/heraut/internal/icons"
	"github.com/nyrrell/heraut/internal/store"
)

// SetIcons enables icon names (mdi-server, sh-sonarr…): checked when a
// channel or a category is saved, and served by GET /api/v1/icons/{ref}.
// Without it they are stored as given and the route answers 404.
func (h *Handler) SetIcons(s *icons.Service) { h.icons = s }

// checkIcon returns the icon field to store: an icon name in its canonical
// form, downloaded now so that an unknown name is refused; anything else
// (an emoji) unchanged. ok false: the answer is written.
func (h *Handler) checkIcon(ctx context.Context, w http.ResponseWriter, icon string) (string, bool) {
	ref, isRef := icons.Parse(icon)
	if !isRef {
		return icons.Normalize(icon), true
	}
	if h.icons == nil {
		return ref.String(), true
	}
	err := h.icons.Ensure(ctx, ref)
	switch {
	case err == nil:
		return ref.String(), true
	case errors.Is(err, icons.ErrUnknown):
		writeError(w, http.StatusBadRequest, "unknown_icon", "no icon named "+ref.String())
	case errors.Is(err, icons.ErrUnavailable):
		h.log.Warn("icon not downloaded", "icon", ref.String(), "error", err)
		writeError(w, http.StatusBadGateway, "icon_unavailable", "the icon set could not be reached")
	default:
		h.fail(w, "icon", err)
	}
	return "", false
}

// handleIcon serves an icon, to a session: the SVG of a path icon (black,
// for a mask) or the PNG of a logo. One not kept yet is downloaded now
// (declared in a file, or kept before a database restore).
func (h *Handler) handleIcon(w http.ResponseWriter, r *http.Request) {
	ref, ok := icons.Parse(r.PathValue("ref"))
	if h.icons == nil || !ok {
		writeError(w, http.StatusNotFound, "not_found", "no such icon")
		return
	}
	h.auth.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ic, err := h.icons.Get(r.Context(), ref)
		if errors.Is(err, icons.ErrUnknown) || errors.Is(err, icons.ErrUnavailable) {
			writeError(w, http.StatusNotFound, "not_found", "no such icon")
			return
		}
		if err != nil {
			h.fail(w, "icon", err)
			return
		}
		hd := w.Header()
		body := ic.Data
		if ic.Kind == store.IconPath {
			hd.Set("Content-Type", "image/svg+xml")
			body = icons.SVG(ic.Data)
		} else {
			hd.Set("Content-Type", "image/png")
		}
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		hd.Set("Cross-Origin-Resource-Policy", "same-origin")
		// An icon name keeps its drawing; a week spares the requests.
		hd.Set("Cache-Control", "private, max-age=604800")
		w.Write(body)
	})).ServeHTTP(w, r)
}
