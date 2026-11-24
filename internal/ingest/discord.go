package ingest

import (
	"encoding/json"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/tokens"
)

// Discord's own limit for "content".
const maxDiscordContent = 2000

type discordRequest struct {
	Content   string  `json:"content"`
	Username  string  `json:"username"`
	AvatarURL string  `json:"avatar_url"`
	Embeds    []Embed `json:"embeds"`
	// Ignored like the rest of Discord's fields: tts, components,
	// allowed_mentions, thread_id, flags...
}

// writeDiscordError writes an error shaped like Discord's
// ({"message", "code"}), which webhook libraries print.
func writeDiscordError(w http.ResponseWriter, e *apiError) {
	msg := e.message
	if e.field != "" {
		msg = e.field + ": " + msg
	}
	body := map[string]any{"message": msg, "code": 0, "heraut_code": e.code}
	if e.retryAfter > 0 {
		body["retry_after"] = e.retryAfter.Seconds()
	}
	writeError(w, e, body)
}

// handleDiscord serves POST /api/webhooks/{id}/{token}.
//
// Heraut extensions in the query string: ?channel=slug, ?priority=, ?tone=.
// Without ?wait=true the answer is 204, as with Discord.
func (h *Handler) handleDiscord(w http.ResponseWriter, r *http.Request) {
	id, secret := r.PathValue("id"), r.PathValue("token")
	tok, err := h.store.TokenByWebhook(r.Context(), id, tokens.Hash(secret))
	tok, aerr := h.checkToken(tok, err, "discord")
	if aerr != nil {
		writeDiscordError(w, aerr)
		return
	}

	if mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); strings.HasPrefix(mediaType, "multipart/") {
		writeDiscordError(w, &apiError{status: http.StatusUnsupportedMediaType, code: "unsupported_media_type",
			message: "file uploads are not supported: send a JSON body"})
		return
	}
	limitBody(w, r)
	var req discordRequest
	if aerr := decodeJSON(r, &req); aerr != nil {
		writeDiscordError(w, aerr)
		return
	}

	q := r.URL.Query()
	created, ch, aerr := h.accept(r.Context(), tok, submission{
		channel: q.Get("channel"), priority: q.Get("priority"), tone: q.Get("tone"),
		content: req.Content, maxContent: maxDiscordContent, embeds: req.Embeds,
		authorName: req.Username, senderField: "username", authorIcon: req.AvatarURL,
	})
	if aerr != nil {
		writeDiscordError(w, aerr)
		return
	}
	if wait, _ := strconv.ParseBool(q.Get("wait")); !wait {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	m := created.Message
	// Discord ids are strings (snowflakes do not fit in a JS number).
	writeJSON(w, http.StatusOK, map[string]any{
		"id":         strconv.FormatInt(m.ID, 10),
		"channel_id": strconv.FormatInt(ch.ID, 10),
		"webhook_id": tok.WebhookID,
		"content":    m.Content,
		"embeds":     json.RawMessage(m.Embeds),
		"timestamp":  m.CreatedAt.UTC().Format(time.RFC3339Nano),
	})
}
