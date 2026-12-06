// Package api serves the client API: the data the web client (and later
// the native app) reads, the read markers, and the real-time stream.
//
// Every route needs a device session (cookie or Bearer). The real-time
// model is the event log: the client loads /bootstrap, which gives the
// current seq, then follows /stream (or polls /events) from that seq.
// Events may repeat what the bootstrap already contains; applying them is
// idempotent (messages by id, read markers as absolute values).
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/nyrrell/heraut/internal/actions"
	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/hub"
	"github.com/nyrrell/heraut/internal/icons"
	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/update"
)

const (
	defaultMessages = 50
	maxMessages     = 200
	defaultEvents   = 500
	maxEvents       = 1000
)

// Handler serves the client API.
type Handler struct {
	store *store.Store
	auth  *auth.Service
	hub   *hub.Hub
	log   *slog.Logger
	// pingEvery is the SSE heartbeat period, also how often a stream
	// checks that its session is still valid.
	pingEvery time.Duration
	media     *media.Fetcher
	icons     *icons.Service
	push      *Push
	version   string // build version, given to the client
	updates   *update.Checker
	actions   *actions.Runner
}

// New returns the client API handler.
func New(st *store.Store, a *auth.Service, h *hub.Hub, logger *slog.Logger) *Handler {
	return &Handler{store: st, auth: a, hub: h, log: logger, pingEvery: 25 * time.Second}
}

// SetPingInterval changes the SSE heartbeat (tests).
func (h *Handler) SetPingInterval(d time.Duration) { h.pingEvery = d }

// SetVersion sets the build version that the bootstrap gives.
func (h *Handler) SetVersion(v string) { h.version = v }

// SetUpdates sets where the bootstrap learns of a newer release (nil:
// never).
func (h *Handler) SetUpdates(c *update.Checker) { h.updates = c }

// Register adds the client API routes to mux.
func (h *Handler) Register(mux *http.ServeMux) {
	route := func(pattern string, fn http.HandlerFunc) { mux.Handle(pattern, h.auth.Require(fn)) }
	route("GET /api/v1/bootstrap", h.handleBootstrap)
	route("GET /api/v1/channels/{id}/messages", h.handleChannelMessages)
	route("GET /api/v1/channels/{id}/timeline", h.handleTimeline)
	route("GET /api/v1/messages/{id}", h.handleMessage)
	route("GET /api/v1/messages/{id}/thread", h.handleThread)
	route("GET /api/v1/search", h.handleSearch)
	route("GET /api/v1/search/senders", h.handleSenders)
	route("DELETE /api/v1/messages/{id}", h.handleDeleteMessage)
	route("PUT /api/v1/messages/{id}/resolved", h.handleResolveMessage)
	route("PUT /api/v1/messages/{id}/todo", h.handleTodoMessage)
	route("POST /api/v1/messages/{id}/actions/{index}", h.handleRunAction)
	route("PUT /api/v1/channels/{id}/read", h.handleMarkRead)
	route("POST /api/v1/read-all", h.handleReadAll)
	route("GET /api/v1/events", h.handleEvents)
	route("GET /api/v1/stream", h.handleStream)
	route("GET /api/v1/devices/{id}/channel-settings", h.handleGetChannelSettings)
	route("PUT /api/v1/devices/{id}/channel-settings", h.handlePutChannelSettings)
	h.registerManage(route)
	h.registerHome(route)
	h.registerPush(route)
	// Session or signature: checked by the handler.
	mux.HandleFunc("GET /api/v1/blobs/{sha}", h.handleBlob)
	mux.HandleFunc("GET /api/v1/icons/{ref}", h.handleIcon)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

// fail answers a store error: not found as 404, anything else as 500.
func (h *Handler) fail(w http.ResponseWriter, what string, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", what+" not found")
		return
	}
	h.log.Error(what, "error", err)
	writeError(w, http.StatusInternalServerError, "internal", "internal error")
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// queryInt reads a non-negative integer parameter, with a default.
func queryInt(r *http.Request, name string, def int64) (int64, bool) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	return v, err == nil && v >= 0
}

func (h *Handler) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	ctx := r.Context()
	// seq first: events after it may repeat state read below, never miss
	// any.
	seq, err := h.store.CurrentSeq(ctx)
	if err != nil {
		h.fail(w, "bootstrap", err)
		return
	}
	cats, err := h.store.Categories(ctx)
	if err != nil {
		h.fail(w, "bootstrap", err)
		return
	}
	chans, err := h.store.ChannelStates(ctx)
	if err != nil {
		h.fail(w, "bootstrap", err)
		return
	}
	modes, err := h.store.DeviceChannelModes(ctx, p.Device.ID)
	if err != nil {
		h.fail(w, "bootstrap", err)
		return
	}
	threadModes, err := h.store.ThreadModes(ctx)
	if err != nil {
		h.fail(w, "bootstrap", err)
		return
	}
	if cats == nil {
		cats = []store.Category{}
	}
	if chans == nil {
		chans = []store.ChannelState{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"seq":        seq,
		"device":     map[string]any{"id": p.Device.ID, "name": p.Device.Name, "kind": p.Device.Kind},
		"categories": cats,
		"channels":   chans,
		// The current device's overrides; other channels use default_mode.
		"channel_settings": modesJSON(modes),
		// The threads quieted for every device (thread_mode.updated after).
		"thread_modes": threadModes,
		"version":      h.version,
		// A newer release, if one is out ("" otherwise).
		"latest_version": h.updates.Latest(),
	})
}

func (h *Handler) handleChannelMessages(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "channel not found")
		return
	}
	before, ok1 := queryInt(r, "before", 0)
	after, ok2 := queryInt(r, "after", 0)
	limit, ok3 := queryInt(r, "limit", defaultMessages)
	if !ok1 || !ok2 || !ok3 || limit == 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "before, after and limit must be positive integers")
		return
	}
	msgs, more, err := h.store.ChannelMessages(r.Context(), id,
		store.Page{Before: before, After: after, Limit: int(min(limit, maxMessages))})
	if err != nil {
		h.fail(w, "channel", err)
		return
	}
	if msgs == nil {
		msgs = []store.Message{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs, "more": more})
}

// handleTimeline returns the number of messages per day of a channel
// (?tz=<UTC offset in minutes>, the client's days), for its date scroller.
func (h *Handler) handleTimeline(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "channel not found")
		return
	}
	tz := 0
	if v := r.URL.Query().Get("tz"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < -14*60 || n > 14*60 {
			writeError(w, http.StatusBadRequest, "invalid_request", "tz must be a UTC offset in minutes")
			return
		}
		tz = n
	}
	days, err := h.store.Timeline(r.Context(), id, tz)
	if err != nil {
		h.fail(w, "channel", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days})
}

func (h *Handler) handleMessage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "message not found")
		return
	}
	m, err := h.store.MessageByID(r.Context(), id)
	if err != nil {
		h.fail(w, "message", err)
		return
	}
	// read: the service worker drops a late push for a message read elsewhere.
	lastRead, err := h.store.LastReadID(r.Context(), m.ChannelID)
	if err != nil {
		h.fail(w, "message", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": m, "read": m.ID <= lastRead})
}

// handleThread returns the thread of a message, oldest first.
func (h *Handler) handleThread(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "message not found")
		return
	}
	msgs, more, err := h.store.ThreadMessages(r.Context(), id)
	if err != nil {
		h.fail(w, "message", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs, "more": more})
}

func (h *Handler) handleDeleteMessage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "message not found")
		return
	}
	if err := h.store.DeleteMessage(r.Context(), id); err != nil {
		h.fail(w, "message", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleResolveMessage marks a problem as resolved by hand, {"resolved":
// true}, or reopens it.
func (h *Handler) handleResolveMessage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "message not found")
		return
	}
	var body struct {
		Resolved bool `json:"resolved"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	m, err := h.store.ResolveMessage(r.Context(), id, body.Resolved)
	if err != nil {
		h.fail(w, "message", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": m})
}

// handleTodoMessage puts a message aside to deal with later, {"todo":
// true}, or takes it back.
func (h *Handler) handleTodoMessage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "message not found")
		return
	}
	var body struct {
		Todo bool `json:"todo"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	m, err := h.store.SetTodo(r.Context(), id, body.Todo)
	if err != nil {
		h.fail(w, "message", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": m})
}

func (h *Handler) handleMarkRead(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", "channel not found")
		return
	}
	var req struct {
		LastReadID *int64 `json:"last_read_id"`
		Force      bool   `json:"force"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || req.LastReadID == nil {
		writeError(w, http.StatusBadRequest, "invalid_request", `body must be {"last_read_id": <id>[, "force": true]}`)
		return
	}
	st, err := h.store.MarkRead(r.Context(), id, *req.LastReadID, req.Force)
	if err != nil {
		h.fail(w, "channel", err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *Handler) handleReadAll(w http.ResponseWriter, r *http.Request) {
	states, err := h.store.MarkAllRead(r.Context())
	if err != nil {
		h.fail(w, "read-all", err)
		return
	}
	if states == nil {
		states = []store.ReadState{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": states})
}

// eventJSON is the form of an event in /events.
func eventJSON(e store.Event) map[string]any {
	return map[string]any{"seq": e.Seq, "type": e.Type, "data": e.Payload, "created_at": e.CreatedAt.UnixMilli()}
}

func writeResync(w http.ResponseWriter) {
	writeError(w, http.StatusGone, "resync_required", "events since this position are no longer available: reload with /bootstrap")
}

// handleEvents serves GET /api/v1/events?since=&limit= for clients coming
// back online without a stream.
func (h *Handler) handleEvents(w http.ResponseWriter, r *http.Request) {
	since, ok1 := queryInt(r, "since", -1)
	limit, ok2 := queryInt(r, "limit", defaultEvents)
	if !ok1 || !ok2 || since < 0 || limit == 0 {
		writeError(w, http.StatusBadRequest, "invalid_request", "since is required; since and limit must be positive integers")
		return
	}
	events, more, err := h.store.EventsAfter(r.Context(), since, int(min(limit, maxEvents)))
	if errors.Is(err, store.ErrResync) {
		writeResync(w)
		return
	}
	if err != nil {
		h.fail(w, "events", err)
		return
	}
	next := since
	out := make([]map[string]any, len(events))
	for i, e := range events {
		out[i] = eventJSON(e)
		next = e.Seq
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out, "next": next, "more": more})
}
