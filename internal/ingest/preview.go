package ingest

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/store"
)

// PreviewHandler serves POST /api/v1/preview?format=native|discord[&token=ID]:
// the body is a message as one of the two APIs takes it, validated and
// turned into the message the clients would show, without storing anything
// (no rate limit, no image download). With a token, its defaults apply and
// its channel rules are checked; it is never used to send.
//
// The caller (a web session) wraps it with its authentication. Answers:
// 200 {"message", "channel", "resolve_tone", "ignored"} for a valid
// message, 200 {"error": {"code", "message", "field", "message_fr"},
// "ignored"} for one
// the API would refuse, 400 for a bad query. ignored lists the top-level
// fields the API does not read.
func (h *Handler) PreviewHandler() http.Handler {
	return http.HandlerFunc(h.handlePreview)
}

func (h *Handler) handlePreview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	format := q.Get("format")
	if format != "native" && format != "discord" {
		writeHerautError(w, &apiError{status: http.StatusBadRequest, code: "invalid_request",
			message: "format must be native or discord", field: "format"})
		return
	}
	var tokenID int64
	if raw := q.Get("token"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeHerautError(w, &apiError{status: http.StatusBadRequest, code: "invalid_request",
				message: "token must be a token id", field: "token"})
			return
		}
		tokenID = id
	}
	limitBody(w, r)
	ignored := []string{}
	verdict := func(e *apiError) {
		writeJSON(w, http.StatusOK, map[string]any{"error": map[string]string{
			"code": e.code, "message": e.message, "field": e.field, "message_fr": e.french(),
		}, "ignored": ignored})
	}

	var sub submission
	switch format {
	case "native":
		var req nativeRequest
		unknown, aerr := decodePreview(r, &req)
		if aerr != nil {
			verdict(aerr)
			return
		}
		ignored = append(ignored, unknown...)
		sub = submission{
			channel: req.Channel, priority: req.Priority, tone: req.Tone, title: req.Title, content: req.Content,
			authorName: req.Sender, avatar: req.Avatar,
			embeds: req.Embeds, clickURL: req.ClickURL, dedupeKey: req.DedupeKey, threadKey: req.ThreadKey,
			threadFrom: req.ThreadFrom, actions: req.Actions,
		}
	case "discord":
		var req discordRequest
		unknown, aerr := decodePreview(r, &req)
		if aerr != nil {
			verdict(aerr)
			return
		}
		ignored = append(ignored, unknown...)
		sub = submission{
			colorTone: embedsTone(req.Embeds),
			content:   req.Content, maxContent: maxDiscordContent, embeds: req.Embeds,
			authorName: req.Username, senderField: "username", authorIcon: req.AvatarURL,
		}
	}

	var tok store.IngestToken
	if tokenID != 0 {
		found, aerr := h.previewToken(r, tokenID, format)
		if aerr != nil {
			verdict(aerr)
			return
		}
		tok = found
	}
	nm, aerr := h.prepare(sub, tok.Defaults)
	if aerr != nil {
		verdict(aerr)
		return
	}
	var channel any
	if tok.ID != 0 {
		ch, aerr := h.resolveChannel(r.Context(), tok, sub.channel)
		if aerr != nil {
			verdict(aerr)
			return
		}
		nm.ChannelID = ch.ID
		channel = map[string]any{"id": ch.ID, "slug": ch.Slug, "name": ch.Name}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"message":      previewMessage(nm, time.Now()),
		"channel":      channel,
		"resolve_tone": nm.ResolveTone,
		"ignored":      ignored,
	})
}

// previewToken finds the token whose defaults the preview applies. It must
// be active and of the kind of the format, as for a real send.
func (h *Handler) previewToken(r *http.Request, id int64, format string) (store.IngestToken, *apiError) {
	all, err := h.store.Tokens(r.Context())
	if err != nil {
		h.log.Error("tokens", "error", err)
		return store.IngestToken{}, errInternal
	}
	for _, t := range all {
		if t.ID != id {
			continue
		}
		switch {
		case t.Revoked():
			return store.IngestToken{}, errRevoked
		case t.Kind != format:
			return store.IngestToken{}, errWrongKind(t.Kind)
		}
		return t, nil
	}
	return store.IngestToken{}, errBadToken
}

// decodePreview decodes the body into v like the API does, and lists the
// top-level fields v does not know: the API ignores them, the preview
// tells (a typo, or a Discord field heraut does not use).
func decodePreview(r *http.Request, v any) ([]string, *apiError) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, decodeError(err)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return nil, decodeError(err)
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(body, &fields) != nil {
		return nil, nil
	}
	known := map[string]bool{}
	t := reflect.TypeOf(v).Elem()
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		known[name] = true
	}
	var unknown []string
	for k := range fields {
		if !known[k] {
			unknown = append(unknown, k)
		}
	}
	slices.Sort(unknown)
	return unknown, nil
}

// previewMessage is nm as the clients receive a stored message.
func previewMessage(nm store.NewMessage, now time.Time) store.Message {
	m := store.Message{
		ChannelID: nm.ChannelID, Priority: nm.Priority, Tone: nm.Tone, Title: nm.Title, Content: nm.Content,
		ContentFormat: nm.ContentFormat, Embeds: nm.Embeds, AuthorName: nm.AuthorName, AuthorIcon: nm.AuthorIcon,
		AuthorEmoji: nm.AuthorEmoji, ClickURL: nm.ClickURL, ThreadKey: nm.ThreadKey,
		CreatedAt: now, CreatedAtMs: now.UnixMilli(),
	}
	if m.ContentFormat == "" {
		m.ContentFormat = store.FormatMarkdown
	}
	if len(m.Embeds) == 0 {
		m.Embeds = json.RawMessage("[]")
	}
	for _, a := range nm.Actions {
		m.Actions = append(m.Actions, a.View())
	}
	return m
}
