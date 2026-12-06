package api

import (
	"net/http"
	"time"
)

// The home page: messages put aside (store/todo.go), quiet channels and
// threads, problems of the last day, unread previews, the latest messages
// (store/home.go); and
// the rhythms declared from the app.

func (h *Handler) registerHome(route func(string, http.HandlerFunc)) {
	route("GET /api/v1/home", h.handleHome)
	route("GET /api/v1/expectations", h.handleExpectations)
	route("PUT /api/v1/expectations", h.handleSetExpectation)
	route("GET /api/v1/thread-modes", h.handleThreadModes)
	route("PUT /api/v1/thread-modes", h.handleSetThreadMode)
}

func (h *Handler) handleHome(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	quiet, err := h.store.QuietSeries(r.Context(), now)
	if err != nil {
		h.fail(w, "home", err)
		return
	}
	problems, err := h.store.Problems(r.Context(), now.Add(-24*time.Hour))
	if err != nil {
		h.fail(w, "home", err)
		return
	}
	unread, err := h.store.UnreadPreviews(r.Context())
	if err != nil {
		h.fail(w, "home", err)
		return
	}
	todo, err := h.store.Todos(r.Context())
	if err != nil {
		h.fail(w, "home", err)
		return
	}
	recent, err := h.store.Recent(r.Context())
	if err != nil {
		h.fail(w, "home", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"todo": todo, "quiet": quiet, "problems": problems, "unread": unread, "recent": recent})
}

func (h *Handler) handleExpectations(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.Expectations(r.Context())
	if err != nil {
		h.fail(w, "expectations", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"expectations": list})
}

// handleSetExpectation sets the rhythm of a channel or thread: every an
// interval, "none" (never watched, "Ignorer"), or "" with grace "" to
// learn it again.
func (h *Handler) handleSetExpectation(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ChannelID int64  `json:"channel_id"`
		ThreadKey string `json:"thread_key"`
		Every     string `json:"every"`
		Grace     string `json:"grace"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := h.store.SetExpectation(r.Context(), body.ChannelID, body.ThreadKey, body.Every, body.Grace); err != nil {
		h.change(w, "channel", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleThreadModes(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.ThreadModes(r.Context())
	if err != nil {
		h.fail(w, "thread-modes", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"thread_modes": list})
}

// handleSetThreadMode sets the mode of a thread for every device: silent,
// mute, or "" (its channel's).
func (h *Handler) handleSetThreadMode(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ChannelID int64  `json:"channel_id"`
		ThreadKey string `json:"thread_key"`
		Mode      string `json:"mode"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := h.store.SetThreadMode(r.Context(), body.ChannelID, body.ThreadKey, body.Mode); err != nil {
		h.change(w, "channel", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
