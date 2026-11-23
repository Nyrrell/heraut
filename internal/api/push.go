package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/delivery"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/transport/webpush"
)

// Push is what the push routes need.
type Push struct {
	Sender   *webpush.Sender
	Worker   *delivery.Worker
	Presence *delivery.Presence
}

// SetPush enables Web Push. Without it, the push routes answer 404 (and
// presence reports are accepted and ignored).
func (h *Handler) SetPush(p *Push) { h.push = p }

func (h *Handler) registerPush(route func(string, http.HandlerFunc)) {
	route("GET /api/v1/push/vapid", h.handleVAPID)
	route("POST /api/v1/presence", h.handlePresence)
	route("GET /api/v1/devices/current/transports", h.handleTransports)
	route("POST /api/v1/devices/current/transports", h.handleAddTransport)
	route("PATCH /api/v1/devices/current/transports/{id}", h.handleUpdateTransport)
	route("DELETE /api/v1/devices/current/transports/{id}", h.handleDeleteTransport)
	route("POST /api/v1/devices/current/transports/{id}/test", h.handleTestTransport)
}

func currentDevice(r *http.Request) int64 {
	p, _ := auth.FromContext(r.Context())
	return p.Device.ID
}

func (h *Handler) pushEnabled(w http.ResponseWriter) bool {
	if h.push == nil {
		writeError(w, http.StatusNotFound, "not_found", "push is not enabled")
		return false
	}
	return true
}

func (h *Handler) handleVAPID(w http.ResponseWriter, _ *http.Request) {
	if !h.pushEnabled(w) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"public_key": h.push.Sender.VAPID().PublicKey()})
}

// handlePresence: {"visible": true} while the app is on screen (repeated
// within delivery.PresenceTTL), false when it is hidden.
func (h *Handler) handlePresence(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Visible bool `json:"visible"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if h.push != nil {
		h.push.Presence.Set(currentDevice(r), req.Visible)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleTransports(w http.ResponseWriter, r *http.Request) {
	trs, err := h.store.DeviceTransports(r.Context(), currentDevice(r))
	if err != nil {
		h.fail(w, "transports", err)
		return
	}
	if trs == nil {
		trs = []store.DeviceTransport{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"transports": trs})
}

// pushConfig is the config of a push transport: PushSubscription.toJSON()
// plus the payload mode.
type pushConfig struct {
	Endpoint       string `json:"endpoint"`
	ExpirationTime *int64 `json:"expirationTime,omitempty"` // sent by browsers, ignored
	Keys           struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	PayloadMode string `json:"payload_mode,omitempty"`
}

// handleAddTransport registers this browser's push subscription. The same
// endpoint registered before (by any device) is replaced.
func (h *Handler) handleAddTransport(w http.ResponseWriter, r *http.Request) {
	if !h.pushEnabled(w) {
		return
	}
	var req struct {
		Kind   string     `json:"kind"`
		Config pushConfig `json:"config"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	if req.Kind != store.TransportWebPush {
		writeError(w, http.StatusBadRequest, "invalid_request", "kind must be webpush")
		return
	}
	c := req.Config
	if c.PayloadMode == "" {
		c.PayloadMode = store.PayloadContent
	}
	if c.PayloadMode != store.PayloadContent && c.PayloadMode != store.PayloadSignal {
		writeError(w, http.StatusBadRequest, "invalid_request", "payload_mode must be content or signal")
		return
	}
	var sub webpush.Subscription
	sub.Endpoint, sub.Keys.P256dh, sub.Keys.Auth = c.Endpoint, c.Keys.P256dh, c.Keys.Auth
	if _, err := sub.Decode(h.push.Sender.Guard()); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	c.ExpirationTime = nil
	config, _ := json.Marshal(c) // only the checked fields are stored
	t, err := h.store.AddPushTransport(r.Context(), currentDevice(r), req.Kind, c.Endpoint, config)
	if err != nil {
		h.change(w, "transport", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"transport": t})
}

func (h *Handler) handleUpdateTransport(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		notFound(w, "transport")
		return
	}
	var req struct {
		Enabled     *bool   `json:"enabled"`
		Rank        *int    `json:"rank"`
		PayloadMode *string `json:"payload_mode"`
	}
	if !decodeBody(w, r, &req) {
		return
	}
	t, err := h.store.UpdateTransport(r.Context(), currentDevice(r), id,
		store.TransportPatch{Enabled: req.Enabled, Rank: req.Rank, PayloadMode: req.PayloadMode})
	if err != nil {
		h.change(w, "transport", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transport": t})
}

func (h *Handler) handleDeleteTransport(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		notFound(w, "transport")
		return
	}
	if err := h.store.DeleteTransport(r.Context(), currentDevice(r), id); err != nil {
		h.change(w, "transport", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleTestTransport sends a test notification now and reports how the
// push service answered.
func (h *Handler) handleTestTransport(w http.ResponseWriter, r *http.Request) {
	if !h.pushEnabled(w) {
		return
	}
	id, ok := pathID(r)
	if !ok {
		notFound(w, "transport")
		return
	}
	t, err := h.store.TransportByID(r.Context(), id)
	if err == nil && t.DeviceID != currentDevice(r) {
		err = store.ErrNotFound
	}
	if err != nil {
		h.fail(w, "transport", err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	err = h.push.Worker.SendTest(ctx, t)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]any{"sent": true})
	case errors.Is(err, delivery.ErrGone):
		writeError(w, http.StatusConflict, "gone", "the push subscription no longer exists: subscribe again")
	default:
		writeError(w, http.StatusBadGateway, "push_failed", err.Error())
	}
}
