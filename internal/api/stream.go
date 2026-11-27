package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/store"
)

// handleStream serves GET /api/v1/stream as Server-Sent Events.
//
// The stream starts after the Last-Event-ID header (sent by EventSource
// when it reconnects), else after ?since=, else at the current position.
// Each event's id is its seq. When the position cannot be served (purged
// events, restored backup), the stream sends a resync_required event and
// continues from the current position: the client reloads /bootstrap.
// Closing the connection instead would make EventSource reconnect in a
// loop with the same Last-Event-ID. Each connection starts with a hello
// event, {"version"}, without id.
func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	ctx := r.Context()
	rc := http.NewResponseController(w)

	since, ok := streamStart(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "Last-Event-ID and since must be positive integers")
		return
	}

	// Subscribe before reading, so that an event committed in between
	// wakes the loop instead of being missed.
	wake, unsubscribe := h.hub.Subscribe()
	defer unsubscribe()

	cur, err := h.store.CurrentSeq(ctx)
	if err != nil {
		h.fail(w, "stream", err)
		return
	}
	if since < 0 {
		since = cur
	}

	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Accel-Buffering", "no") // proxies must not buffer the stream
	w.WriteHeader(http.StatusOK)
	// Ask EventSource to wait 5 s before reconnecting after a cut.
	fmt.Fprint(w, "retry: 5000\n\n")
	if err := rc.Flush(); err != nil {
		return
	}

	// The server's version, at each connection: after a redeployment, an
	// open page sees it changed and offers to reload (no id: the position
	// of the stream does not move).
	hello, _ := json.Marshal(map[string]string{"version": h.version})
	if _, err := fmt.Fprintf(w, "event: hello\ndata: %s\n\n", hello); err != nil {
		return
	}
	ping := time.NewTicker(h.pingEvery)
	defer ping.Stop()
	for {
		var err error
		since, err = h.sendEvents(w, r, since)
		if err != nil {
			return
		}
		if err := rc.Flush(); err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-h.hub.Done():
			return // server shutting down; the client reconnects elsewhere/later
		case <-wake:
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		}
		// A revoked device or a closed session loses its stream right away:
		// revocation and logout wake the hub too.
		if valid, err := h.store.SessionValid(ctx, p.Session.ID); err != nil || !valid {
			return
		}
	}
}

// streamStart returns the position to start after, or -1 for "now".
func streamStart(r *http.Request) (int64, bool) {
	raw := strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	if raw == "" {
		raw = r.URL.Query().Get("since")
	}
	if raw == "" {
		return -1, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	return v, err == nil && v >= 0
}

// sendEvents writes every event after since and returns the new position.
func (h *Handler) sendEvents(w http.ResponseWriter, r *http.Request, since int64) (int64, error) {
	for {
		events, more, err := h.store.EventsAfter(r.Context(), since, defaultEvents)
		if errors.Is(err, store.ErrResync) {
			cur, err := h.store.CurrentSeq(r.Context())
			if err != nil {
				return since, err
			}
			// The id moves the client's Last-Event-ID to the current
			// position, so a reconnection does not trigger it again.
			if _, err := fmt.Fprintf(w, "id: %d\nevent: resync_required\ndata: {}\n\n", cur); err != nil {
				return since, err
			}
			return cur, nil
		}
		if err != nil {
			h.log.Error("stream events", "error", err)
			return since, err
		}
		for _, e := range events {
			// Payloads are compact JSON (one line), as SSE data requires.
			if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", e.Seq, e.Type, e.Payload); err != nil {
				return since, err
			}
			since = e.Seq
		}
		if !more {
			return since, nil
		}
	}
}
