package ingest

import (
	"encoding/json"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/store"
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
// Without ?tone=, the first embed's color gives it (ToneOfColor).
// ?tone=auto gives success to a message that resolves the alert of its
// thread, and otherwise leaves the color or the token decide.
// ?thread=KEY links the message to the earlier ones with that key;
// ?thread_from= takes the key from the message itself (DeriveThreadKey).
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
	threadKey, stateText := q.Get("thread"), ""
	if spec := q.Get("thread_from"); threadKey == "" && spec != "" {
		var verr *validationError
		if stateText, verr = threadText(spec, req.Content, req.Embeds); verr != nil {
			writeDiscordError(w, errInvalid(verr))
			return
		}
		threadKey, _ = DeriveThreadKey(spec, req.Content, req.Embeds)
	}
	created, ch, aerr := h.accept(r.Context(), tok, submission{
		threadKey: threadKey, stateText: stateText,
		channel: q.Get("channel"), priority: q.Get("priority"), tone: q.Get("tone"), colorTone: embedsTone(req.Embeds),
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

// embedsTone is the tone of the first embed that has a color.
func embedsTone(embeds []Embed) string {
	for _, e := range embeds {
		if e.Color != nil {
			return ToneOfColor(int(*e.Color))
		}
	}
	return ""
}

// ToneOfColor maps an embed color to a tone, the way monitoring tools use
// colors: red → error, orange and yellow → warning, green → success, blue →
// info. Greys, very dark colors, purples and pinks give none.
func ToneOfColor(c int) string {
	r := float64((c>>16)&0xFF) / 255
	g := float64((c>>8)&0xFF) / 255
	b := float64(c&0xFF) / 255
	hi, lo := max(r, g, b), min(r, g, b)
	if hi < 0.25 || hi-lo < 0.2*hi || hi-lo < 0.1 { // dark or unsaturated
		return ""
	}
	var hue float64 // degrees
	switch d := hi - lo; hi {
	case r:
		hue = 60 * (g - b) / d
	case g:
		hue = 60 * (2 + (b-r)/d)
	default:
		hue = 60 * (4 + (r-g)/d)
	}
	if hue < 0 {
		hue += 360
	}
	switch {
	case hue < 18 || hue >= 340:
		return store.ToneError
	case hue < 65:
		return store.ToneWarning
	case hue < 170:
		return store.ToneSuccess
	case hue < 255:
		return store.ToneInfo
	}
	return ""
}
