// Package native serves the Android app of heraut (V2): pairing with a
// one-time code, then a Server-Sent Events stream that the app keeps open
// in a foreground service. The stream carries, for this device only, the
// notifications to show (level already computed, as for Web Push) and the
// ones to remove (message read or deleted elsewhere).
//
// No third party is involved (no Google, no UnifiedPush distributor): the
// connection is the transport, like the Gotify app's WebSocket.
package native

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/hub"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

// Kind is the transport kind stored in device_transports.
const Kind = "native_stream"

const (
	// maxAge: after a long cut, older messages are caught up without a
	// notification (a phone off for a day should not ring 50 times).
	maxAge = 12 * time.Hour
	// pingEvery keeps the connection alive through NATs and proxies, and is
	// how often a revoked device is noticed at worst.
	pingEvery = 30 * time.Second
)

// Handler serves /api/v1/native/*.
type Handler struct {
	store *store.Store
	auth  *auth.Service
	hub   *hub.Hub
	log   *slog.Logger
	ping  time.Duration
	now   func() time.Time
	// appDir holds the APK on offer (see app.go); empty: none.
	appDir string
}

// New returns the handler; dataDir is heraut's data directory, whose
// android/ subdirectory holds the app's APK.
func New(st *store.Store, a *auth.Service, h *hub.Hub, logger *slog.Logger, dataDir string) *Handler {
	hd := &Handler{store: st, auth: a, hub: h, log: logger, ping: pingEvery, now: time.Now}
	if dataDir != "" {
		hd.appDir = filepath.Join(dataDir, "android")
	}
	return hd
}

// SetPingInterval changes the heartbeat period (tests).
func (h *Handler) SetPingInterval(d time.Duration) { h.ping = d }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/native/pair", h.handlePair)
	mux.Handle("GET /api/v1/native/stream", h.auth.Require(http.HandlerFunc(h.handleStream)))
	mux.Handle("POST /api/v1/native/unpair", h.auth.Require(http.HandlerFunc(h.handleUnpair)))
	mux.Handle("POST /api/v1/native/web-session", h.auth.Require(http.HandlerFunc(h.handleWebSession)))
	mux.Handle("GET /api/v1/native/app", h.auth.Require(http.HandlerFunc(h.handleApp)))
	mux.Handle("GET /api/v1/native/app.apk", h.auth.Require(http.HandlerFunc(h.handleAPK)))
}

// handleUnpair revokes the app's own device (the app's "Déconnecter"
// button), so that it does not stay listed as an active device.
func (h *Handler) handleUnpair(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	if p.Device.Kind != store.DeviceAndroid || p.Session.Kind != store.SessionBearer {
		writeError(w, http.StatusForbidden, "not_native", "only the paired Android app can unpair itself")
		return
	}
	if err := h.store.RevokeDevice(r.Context(), p.Device.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		h.internal(w, "unpair", err)
		return
	}
	h.log.Info("android app unpaired", "device", p.Device.ID)
	w.WriteHeader(http.StatusNoContent)
}

// handleWebSession gives the app a session cookie for its WebView, which
// shows the web client: no login through the identity provider in the app,
// the pairing is the login. {name, value, max_age} (seconds).
func (h *Handler) handleWebSession(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.FromContext(r.Context())
	if p.Device.Kind != store.DeviceAndroid || p.Session.Kind != store.SessionBearer {
		writeError(w, http.StatusForbidden, "not_native", "only the paired Android app can open its web session")
		return
	}
	c, err := h.auth.OpenAppWebSession(r.Context(), p.Device.ID, r.UserAgent())
	if err != nil {
		h.internal(w, "web session", err)
		return
	}
	h.log.Info("android app web session", "device", p.Device.ID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"name": c.Name, "value": c.Value, "max_age": int64(c.MaxAge / time.Second),
	})
}

// handlePair consumes a pairing code made in the web client (Réglages →
// Appareils) and creates the device, its Bearer session and its
// native_stream transport. {code, model} → {device_id, device_name, token}.
func (h *Handler) handlePair(w http.ResponseWriter, r *http.Request) {
	if !h.auth.AllowAttempt(r) {
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many attempts, wait a minute")
		return
	}
	var req struct {
		Code  string `json:"code"`
		Model string `json:"model"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || req.Code == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", `body must be {"code", "model"}`)
		return
	}
	name, err := h.auth.ConsumePairingCode(r.Context(), store.CodePairNative, req.Code)
	if errors.Is(err, store.ErrNotFound) {
		h.log.Warn("android pairing refused: invalid code", "ip", auth.ClientIP(r, h.auth.TrustedProxies()).String())
		writeError(w, http.StatusUnauthorized, "invalid_code", "unknown, used or expired pairing code")
		return
	}
	if err != nil {
		h.internal(w, "pairing", err)
		return
	}
	if model := strings.TrimSpace(req.Model); model != "" && len(model) <= 80 {
		name = fmt.Sprintf("%s (%s)", name, model)
	}
	token := tokens.NewSecret("na")
	dev, _, err := h.store.CreateDeviceSession(r.Context(), store.NewSession{
		DeviceName: name, DeviceKind: store.DeviceAndroid, TokenHash: tokens.Hash(token),
		Kind: store.SessionBearer, UserAgent: r.UserAgent(), Transport: Kind,
	})
	if err != nil {
		h.internal(w, "create device", err)
		return
	}
	h.log.Info("android app paired", "device", dev.ID, "device_name", dev.Name)
	writeJSON(w, http.StatusCreated, map[string]any{"device_id": dev.ID, "device_name": dev.Name, "token": token})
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

func (h *Handler) internal(w http.ResponseWriter, what string, err error) {
	h.log.Error(what, "error", err)
	writeError(w, http.StatusInternalServerError, "internal", "internal error")
}
