package native

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/delivery"
	"github.com/nyrrell/heraut/internal/store"
)

// handleStream serves GET /api/v1/native/stream, an SSE stream for one
// paired app:
//
//	event: notify   data: the Web Push payload (delivery.Payload, full)
//	event: dismiss  data: {"cid", "up_to"} (channel read up to a message)
//	                   or {"cid", "mid"} (message deleted, or its button done)
//	event: pos      data: {} (position only, after skipped events)
//	event: resync   data: {} (the log was purged: notifications skipped)
//	event: app      data: {"version_code"} (at connection, when the server
//	                          offers the app: it updates itself if newer)
//	event: ping     data: {} (every 30 s, without id: the app reconnects
//	                          when it hears nothing for too long)
//
// Each event has the log position as id. The app reconnects with
// Last-Event-ID and gets what it missed; without it, the stream starts
// now.
func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	if p.Device.Kind != store.DeviceAndroid || p.Session.Kind != store.SessionBearer {
		writeError(w, http.StatusForbidden, "not_native", "this stream is for the paired Android app")
		return
	}
	ctx := r.Context()
	rc := http.NewResponseController(w)

	since := int64(-1)
	raw := strings.TrimSpace(r.Header.Get("Last-Event-ID"))
	if raw == "" {
		raw = r.URL.Query().Get("since")
	}
	if raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 0 {
			writeError(w, http.StatusBadRequest, "invalid_request", "Last-Event-ID must be a positive integer")
			return
		}
		since = n
	}

	wake, unsubscribe := h.hub.Subscribe()
	defer unsubscribe()
	if since < 0 {
		cur, err := h.store.CurrentSeq(ctx)
		if err != nil {
			h.internal(w, "native stream", err)
			return
		}
		since = cur
	}

	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("Cache-Control", "no-store")
	hd.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "retry: 5000\nid: %d\nevent: pos\ndata: {}\n\n", since)
	if v, _, err := h.app(); err == nil {
		fmt.Fprintf(w, "event: app\ndata: {\"version_code\":%d}\n\n", v.VersionCode)
	}
	if err := rc.Flush(); err != nil {
		return
	}
	h.log.Info("android app connected", "device", p.Device.ID)
	defer h.log.Info("android app disconnected", "device", p.Device.ID)

	ping := time.NewTicker(h.ping)
	defer ping.Stop()
	for {
		var err error
		since, err = h.send(ctx, w, p.Device.ID, since)
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				h.log.Warn("native stream", "device", p.Device.ID, "error", err)
			}
			return
		}
		if err := rc.Flush(); err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-h.hub.Done():
			return
		case <-wake:
		case <-ping.C:
			if _, err := fmt.Fprint(w, "event: ping\ndata: {}\n\n"); err != nil {
				return
			}
		}
		if valid, err := h.store.SessionValid(ctx, p.Session.ID); err != nil || !valid {
			// Revoked: the app gets a 401 when it reconnects and stops.
			return
		}
	}
}

// send writes the events after since and returns the new position.
func (h *Handler) send(ctx context.Context, w http.ResponseWriter, deviceID, since int64) (int64, error) {
	for {
		events, more, err := h.store.EventsAfter(ctx, since, 500)
		if errors.Is(err, store.ErrResync) {
			cur, err := h.store.CurrentSeq(ctx)
			if err != nil {
				return since, err
			}
			_, err = fmt.Fprintf(w, "id: %d\nevent: resync\ndata: {}\n\n", cur)
			return cur, err
		}
		if err != nil {
			return since, err
		}
		start := since
		lastSent := since
		for _, e := range events {
			since = e.Seq
			name, data, err := h.translate(ctx, deviceID, e)
			if err != nil {
				return start, err
			}
			if name == "" {
				continue
			}
			if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", e.Seq, name, data); err != nil {
				return since, err
			}
			lastSent = e.Seq
		}
		if since > lastSent {
			if _, err := fmt.Fprintf(w, "id: %d\nevent: pos\ndata: {}\n\n", since); err != nil {
				return since, err
			}
		}
		if !more {
			return since, nil
		}
	}
}

// translate turns a log event into a stream event for the device; an
// empty name means nothing to send.
func (h *Handler) translate(ctx context.Context, deviceID int64, e store.Event) (string, []byte, error) {
	switch e.Type {
	case store.EventMessageCreated:
		return h.notify(ctx, deviceID, e)
	case store.EventChannelRead:
		var st store.ReadState
		if json.Unmarshal(e.Payload, &st) != nil {
			return "", nil, nil
		}
		b, err := json.Marshal(map[string]int64{"cid": st.ChannelID, "up_to": st.LastReadID})
		return "dismiss", b, err
	case store.EventMessageDeleted:
		var d struct {
			ID        int64 `json:"id"`
			ChannelID int64 `json:"channel_id"`
		}
		if json.Unmarshal(e.Payload, &d) != nil {
			return "", nil, nil
		}
		b, err := json.Marshal(map[string]int64{"cid": d.ChannelID, "mid": d.ID})
		return "dismiss", b, err
	case store.EventMessageAction:
		// Done (from a notification or elsewhere): its notification goes.
		var d struct {
			ID        int64            `json:"id"`
			ChannelID int64            `json:"channel_id"`
			Action    store.ActionView `json:"action"`
		}
		if json.Unmarshal(e.Payload, &d) != nil || d.Action.DoneAt == nil {
			return "", nil, nil
		}
		b, err := json.Marshal(map[string]int64{"cid": d.ChannelID, "mid": d.ID})
		return "dismiss", b, err
	}
	return "", nil, nil
}

func (h *Handler) notify(ctx context.Context, deviceID int64, e store.Event) (string, []byte, error) {
	var payload struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
		Quiet bool `json:"quiet"`
	}
	if json.Unmarshal(e.Payload, &payload) != nil || payload.Quiet {
		return "", nil, nil
	}
	m, err := h.store.MessageByID(ctx, payload.Message.ID)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil, nil // deleted since
	}
	if err != nil {
		return "", nil, err
	}
	if h.now().Sub(time.UnixMilli(m.CreatedAtMs)) > maxAge {
		return "", nil, nil // caught up after a long cut: no alert
	}
	mode, err := h.store.EffectiveMode(ctx, deviceID, m.ChannelID)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	level := delivery.LevelFor(m.Priority, mode)
	if level == delivery.None {
		return "", nil, nil
	}
	ch, err := h.store.ChannelByID(ctx, m.ChannelID)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	unread, err := h.store.Unread(ctx, ch.ID)
	if err != nil {
		return "", nil, err
	}
	b, err := delivery.BuildPayload(m, ch, level, unread, store.PayloadContent)
	return "notify", b, err
}
