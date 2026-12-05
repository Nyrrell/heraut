package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/nyrrell/heraut/internal/media"
)

// imageRefusal is why an image URL cannot be used, as an error code
// (image_<reason>) the client explains.
type imageRefusal struct {
	reason  string
	message string
}

// checkImage downloads an image URL like a message's, so that a token's
// default avatar is known to work before it is saved, and can be shown:
// it returns the path of the copy.
func (h *Handler) checkImage(ctx context.Context, url string) (string, *imageRefusal) {
	sha, err := h.media.Fetch(ctx, url)
	if err == nil {
		return media.Path(sha), nil
	}
	refusal := classify(err)
	h.log.Info("image refused", "url", media.LogURL(url), "reason", refusal.reason, "error", err)
	return "", refusal
}

func classify(err error) *imageRefusal {
	var status *media.StatusError
	switch {
	case errors.Is(err, media.ErrForbiddenAddress):
		return &imageRefusal{"private_address", "the address is not public"}
	case errors.Is(err, media.ErrNotImage) && (strings.Contains(err.Error(), "svg") || strings.Contains(err.Error(), "xml")):
		return &imageRefusal{"svg", "SVG images are refused"}
	case errors.Is(err, media.ErrNotImage):
		return &imageRefusal{"not_image", "not a PNG, JPEG, GIF, WebP, BMP or ICO image"}
	case errors.Is(err, media.ErrStorageFull):
		return &imageRefusal{"storage_full", "the image storage is full (HERAUT_MEDIA_MAX_SIZE)"}
	case errors.Is(err, media.ErrTooLarge):
		return &imageRefusal{"too_large", "the image is larger than 5 MB"}
	case errors.As(err, &status):
		return &imageRefusal{"status", fmt.Sprintf("the site answered %d", status.Code)}
	case errors.Is(err, media.ErrBadURL):
		return &imageRefusal{"bad_url", "not an http(s) URL"}
	}
	return &imageRefusal{"unreachable", "the site could not be reached"}
}

func writeRefusal(w http.ResponseWriter, field string, r *imageRefusal) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": map[string]string{
		"code": "image_" + r.reason, "message": r.message, "field": field,
	}})
}

// handleCheckImage serves POST /api/v1/images/check {"url"}: 200
// {"path"} with the copy to show, or 422 with the reason (image_…).
func (h *Handler) handleCheckImage(w http.ResponseWriter, r *http.Request) {
	var b struct {
		URL string `json:"url"`
	}
	if !decodeBody(w, r, &b) {
		return
	}
	if h.media == nil {
		writeError(w, http.StatusNotFound, "not_found", "images are not downloaded")
		return
	}
	path, refused := h.checkImage(r.Context(), strings.TrimSpace(b.URL))
	if refused != nil {
		writeRefusal(w, "url", refused)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": path})
}

// checkAvatarImage downloads a token's default avatar when it is an image
// URL; false: refused, the answer is written.
func (h *Handler) checkAvatarImage(w http.ResponseWriter, r *http.Request, avatar string) bool {
	avatar = strings.TrimSpace(avatar)
	if h.media == nil || !(strings.HasPrefix(avatar, "http://") || strings.HasPrefix(avatar, "https://")) {
		return true
	}
	if _, refused := h.checkImage(r.Context(), avatar); refused != nil {
		writeRefusal(w, "default_avatar", refused)
		return false
	}
	return true
}
