package ingest

import (
	"net/http"
)

type nativeRequest struct {
	Channel    string  `json:"channel"`
	Priority   string  `json:"priority"`
	Tone       string  `json:"tone"`
	Title      string  `json:"title"`
	Sender     string  `json:"sender"`
	Avatar     string  `json:"avatar"`
	Content    string  `json:"content"`
	Embeds     []Embed `json:"embeds"`
	ClickURL   string  `json:"click_url"`
	DedupeKey  string  `json:"dedupe_key"`
	ThreadKey  string  `json:"thread_key"`
	ThreadFrom string  `json:"thread_from"`
	// Actions are buttons: requests heraut makes (to the hosts of
	// HERAUT_ACTION_HOSTS), or links to open.
	Actions []actionRequest `json:"actions"`
}

// handleNative serves POST /api/v1/messages.
//
// 201 {"id", "seq", "channel"} for a new message, 200 {"id", "channel",
// "duplicate": true} when the dedupe_key was already used by this token.
func (h *Handler) handleNative(w http.ResponseWriter, r *http.Request) {
	tok, aerr := h.authenticate(r.Context(), "native", bearer(r))
	if aerr != nil {
		writeHerautError(w, aerr)
		return
	}
	limitBody(w, r)
	var req nativeRequest
	if aerr := decodeJSON(r, &req); aerr != nil {
		writeHerautError(w, aerr)
		return
	}
	created, ch, aerr := h.accept(r.Context(), tok, submission{
		channel: req.Channel, priority: req.Priority, tone: req.Tone, title: req.Title, content: req.Content,
		authorName: req.Sender, avatar: req.Avatar,
		embeds: req.Embeds, clickURL: req.ClickURL, dedupeKey: req.DedupeKey, threadKey: req.ThreadKey,
		threadFrom: req.ThreadFrom, actions: req.Actions,
	})
	if aerr != nil {
		writeHerautError(w, aerr)
		return
	}
	if created.Duplicate {
		writeJSON(w, http.StatusOK, map[string]any{"id": created.Message.ID, "channel": ch.Slug, "duplicate": true})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": created.Message.ID, "seq": created.Seq, "channel": ch.Slug})
}
