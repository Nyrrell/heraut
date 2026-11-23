// Package gotifyws is the Gotify client compatibility: the gotify_ws
// transport and the REST endpoints the Gotify Android app calls, so that
// the app keeps working while the web client is being built. It is
// transitional and self-contained: deleting this package (and its route
// registration) removes the compatibility.
//
// What the app calls was read in its source code (gotify/android, master,
// 2026-11-22); see docs/04. The app logs in with a pairing code typed as
// its password: GET /current/user checks it, POST /client consumes it.
package gotifyws

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/delivery"
	"github.com/nyrrell/heraut/internal/hub"
	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

// Kind is the transport kind stored in device_transports.
const Kind = "gotify_ws"

const (
	defaultLimit = 100
	maxLimit     = 200
	touchEvery   = time.Hour
)

// Handler serves the Gotify client API.
type Handler struct {
	store     *store.Store
	auth      *auth.Service
	hub       *hub.Hub
	log       *slog.Logger
	version   string
	publicURL string
	signer    *media.Signer // nil: blob paths are left relative
	// checkEvery is how often a stream re-checks its session (tests
	// shorten it); revocation also wakes the stream at once.
	checkEvery time.Duration
}

// New returns the Gotify compatibility handler.
// signer signs the image URLs, which the app loads without its token.
func New(st *store.Store, a *auth.Service, h *hub.Hub, logger *slog.Logger, publicURL, version string, signer *media.Signer) *Handler {
	return &Handler{store: st, auth: a, hub: h, log: logger, publicURL: strings.TrimSuffix(publicURL, "/"),
		version: version, signer: signer, checkEvery: 30 * time.Second}
}

// imageURL turns a local image path into an absolute signed URL the app
// can load. Other URLs (messages from before step 8) are kept.
func (h *Handler) imageURL(u string) string {
	if sha, ok := media.HashFromPath(u); ok && h.signer != nil {
		return h.signer.SignedURL(h.publicURL, sha)
	}
	return u
}

// Register adds the Gotify routes, at the root like Gotify.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /version", h.handleVersion)
	mux.HandleFunc("GET /current/user", h.handleCurrentUser)
	mux.HandleFunc("POST /client", h.handleCreateClient)
	mux.HandleFunc("GET /gotify/icon/{file}", h.handleIcon)
	token := func(pattern string, fn func(http.ResponseWriter, *http.Request, store.Device)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			dev, ok := h.authenticate(r)
			if !ok {
				writeError(w, http.StatusUnauthorized, "you need to provide a valid access token or user credentials to access this api")
				return
			}
			fn(w, r, dev)
		})
	}
	token("POST /auth/logout", h.handleLogout)
	token("GET /application", h.handleApplications)
	token("GET /message", h.handleMessages)
	token("GET /application/{id}/message", h.handleMessages)
	token("DELETE /message/{id}", h.handleDeleteMessage)
	token("DELETE /message", h.handleDeleteAll)
	token("DELETE /application/{id}/message", h.handleDeleteAll)
	token("GET /stream", h.handleStream)
}

// --- responses ---

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// writeError uses Gotify's error model.
func writeError(w http.ResponseWriter, status int, description string) {
	writeJSON(w, status, map[string]any{
		"error": http.StatusText(status), "errorCode": status, "errorDescription": description,
	})
}

func (h *Handler) internal(w http.ResponseWriter, what string, err error) {
	h.log.Error("gotify "+what, "error", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

// --- authentication ---

// clientToken looks where Gotify accepts a client token. The app uses
// X-Gotify-Key for REST and ?token= for the WebSocket.
func clientToken(r *http.Request) string {
	if t := r.Header.Get("X-Gotify-Key"); t != "" {
		return strings.TrimSpace(t)
	}
	if t := r.URL.Query().Get("token"); t != "" {
		return t
	}
	scheme, value, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if ok && strings.EqualFold(scheme, "Bearer") {
		return strings.TrimSpace(value)
	}
	return ""
}

// authenticate checks a Gotify client token: a "gotify" session of a
// device that was not revoked.
func (h *Handler) authenticate(r *http.Request) (store.Device, bool) {
	return h.authenticateSession(r, nil)
}

func (h *Handler) authenticateSession(r *http.Request, sessOut *store.Session) (store.Device, bool) {
	token := clientToken(r)
	if token == "" {
		return store.Device{}, false
	}
	sess, dev, err := h.store.SessionByTokenHash(r.Context(), tokens.Hash(token))
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			h.log.Error("gotify session lookup", "error", err)
		}
		return store.Device{}, false
	}
	if sess.Kind != store.SessionGotify {
		return store.Device{}, false
	}
	if sess.LastSeenAt == nil || time.Since(*sess.LastSeenAt) >= touchEvery {
		if err := h.store.TouchSession(r.Context(), sess, nil); err != nil {
			h.log.Error("gotify touch session", "error", err)
		}
	}
	if sessOut != nil {
		*sessOut = sess
	}
	return dev, true
}

// pairingCode returns the password of a Basic header: the app sends the
// pairing code there (the user name is ignored).
func pairingCode(r *http.Request) (string, bool) {
	_, password, ok := r.BasicAuth()
	return password, ok && password != ""
}

func (h *Handler) handleVersion(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"version": h.version + "-heraut", "commit": "heraut", "buildDate": "",
	})
}

var owner = map[string]any{"id": 1, "name": "owner", "admin": true}

// handleCurrentUser answers the app's credential check (Basic auth with a
// pairing code, which is NOT consumed here) and, later, its user query
// (client token).
func (h *Handler) handleCurrentUser(w http.ResponseWriter, r *http.Request) {
	if code, ok := pairingCode(r); ok {
		if !h.auth.AllowAttempt(r) {
			writeError(w, http.StatusTooManyRequests, "too many attempts, wait a minute")
			return
		}
		valid, err := h.auth.CheckPairingCode(r.Context(), store.CodePairGotify, code)
		if err != nil {
			h.internal(w, "pairing check", err)
			return
		}
		if !valid {
			h.log.Warn("gotify login refused: invalid pairing code", "ip", auth.ClientIP(r, h.auth.TrustedProxies()).String())
			writeError(w, http.StatusUnauthorized, "the password must be a valid pairing code made in heraut")
			return
		}
		writeJSON(w, http.StatusOK, owner)
		return
	}
	if _, ok := h.authenticate(r); !ok {
		writeError(w, http.StatusUnauthorized, "you need to provide a valid access token or user credentials to access this api")
		return
	}
	writeJSON(w, http.StatusOK, owner)
}

// handleCreateClient consumes the pairing code and creates the device, its
// session and its gotify_ws transport. The token returned is shown to
// nobody: the app stores it.
func (h *Handler) handleCreateClient(w http.ResponseWriter, r *http.Request) {
	code, ok := pairingCode(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "log in with a pairing code as the password")
		return
	}
	if !h.auth.AllowAttempt(r) {
		writeError(w, http.StatusTooManyRequests, "too many attempts, wait a minute")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) // the name is optional

	name, err := h.auth.ConsumePairingCode(r.Context(), store.CodePairGotify, code)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "the password must be a valid pairing code made in heraut")
		return
	}
	if err != nil {
		h.internal(w, "pairing", err)
		return
	}
	if model := strings.TrimSpace(req.Name); model != "" {
		name = fmt.Sprintf("%s (%s)", name, model)
	}
	token := tokens.NewSecret("gc")
	dev, _, err := h.store.CreateDeviceSession(r.Context(), store.NewSession{
		DeviceName: name, DeviceKind: store.DeviceGotify, TokenHash: tokens.Hash(token),
		Kind: store.SessionGotify, UserAgent: r.UserAgent(), Transport: Kind,
	})
	if err != nil {
		h.internal(w, "create client", err)
		return
	}
	h.log.Info("gotify app paired", "device", dev.ID, "device_name", dev.Name)
	writeJSON(w, http.StatusOK, map[string]any{"id": dev.ID, "token": token, "name": dev.Name, "lastUsed": nil})
}

// handleLogout revokes the app's device. Answering 200 keeps the app off
// its fallback (listing clients to find its own token).
func (h *Handler) handleLogout(w http.ResponseWriter, r *http.Request, dev store.Device) {
	if err := h.store.RevokeDevice(r.Context(), dev.ID); err != nil {
		h.internal(w, "logout", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (h *Handler) handleApplications(w http.ResponseWriter, r *http.Request, _ store.Device) {
	chans, err := h.store.Channels(r.Context())
	if err != nil {
		h.internal(w, "applications", err)
		return
	}
	apps := make([]map[string]any, len(chans))
	for i, ch := range chans {
		apps[i] = map[string]any{
			"id": ch.AppID(), "token": "", "name": ch.Name, "description": "#" + ch.Slug,
			"internal": false, "image": fmt.Sprintf("gotify/icon/%d.png", ch.AppID()),
			"defaultPriority": 5, "lastUsed": nil, "sortKey": fmt.Sprintf("%08d", ch.Position),
			"createdAt": ch.CreatedAt.UTC().Format(time.RFC3339Nano),
		}
	}
	writeJSON(w, http.StatusOK, apps)
}

// channelOf resolves {id} of /application/{id}/...; 0 when the route has
// no application (all messages).
func (h *Handler) channelOf(w http.ResponseWriter, r *http.Request) (store.Channel, bool) {
	raw := r.PathValue("id")
	if raw == "" {
		return store.Channel{}, true
	}
	appID, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid application id")
		return store.Channel{}, false
	}
	ch, err := h.store.ChannelByAppID(r.Context(), appID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "application does not exist")
		return store.Channel{}, false
	}
	if err != nil {
		h.internal(w, "application", err)
		return store.Channel{}, false
	}
	return ch, true
}

// handleMessages serves Gotify's paging: newest first, ?since=<id> returns
// older messages, paging.next is left out on the last page (the app only
// checks that it is not null).
func (h *Handler) handleMessages(w http.ResponseWriter, r *http.Request, _ store.Device) {
	ch, ok := h.channelOf(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	limit, since := int64(defaultLimit), int64(0)
	var err error
	if raw := q.Get("limit"); raw != "" {
		if limit, err = strconv.ParseInt(raw, 10, 64); err != nil || limit < 1 || limit > maxLimit {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 200")
			return
		}
	}
	if raw := q.Get("since"); raw != "" {
		if since, err = strconv.ParseInt(raw, 10, 64); err != nil || since < 0 {
			writeError(w, http.StatusBadRequest, "since must be a positive id")
			return
		}
	}
	msgs, more, err := h.store.MessagesBefore(r.Context(), ch.ID, since, int(limit))
	if err != nil {
		h.internal(w, "messages", err)
		return
	}
	apps, err := h.appIDs(r)
	if err != nil {
		h.internal(w, "messages", err)
		return
	}
	out := make([]gotifyMessage, len(msgs))
	for i, m := range msgs {
		out[i] = toGotify(m, apps[m.ChannelID], delivery.Level(m.Priority), h.imageURL)
	}
	paging := map[string]any{"size": len(out), "limit": limit, "since": 0}
	if len(msgs) > 0 {
		last := msgs[len(msgs)-1].ID
		paging["since"] = last
		if more {
			paging["next"] = fmt.Sprintf("%s%s?limit=%d&since=%d", h.publicURL, r.URL.Path, limit, last)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"paging": paging, "messages": out})
}

// appIDs maps channel ids to Gotify application ids.
func (h *Handler) appIDs(r *http.Request) (map[int64]int64, error) {
	chans, err := h.store.Channels(r.Context())
	if err != nil {
		return nil, err
	}
	out := make(map[int64]int64, len(chans))
	for _, ch := range chans {
		out[ch.ID] = ch.AppID()
	}
	return out, nil
}

func (h *Handler) handleDeleteMessage(w http.ResponseWriter, r *http.Request, _ store.Device) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid message id")
		return
	}
	err = h.store.DeleteMessage(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "message does not exist")
		return
	}
	if err != nil {
		h.internal(w, "delete message", err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// handleDeleteAll deletes every message, or those of one application.
func (h *Handler) handleDeleteAll(w http.ResponseWriter, r *http.Request, _ store.Device) {
	ch, ok := h.channelOf(w, r)
	if !ok {
		return
	}
	if _, err := h.store.DeleteAllMessages(r.Context(), ch.ID); err != nil {
		h.internal(w, "delete messages", err)
		return
	}
	w.WriteHeader(http.StatusOK)
}
