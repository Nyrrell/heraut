package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/lang"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

func msOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UnixMilli()
}

func deviceJSON(d store.Device, current int64) map[string]any {
	return map[string]any{
		"id": d.ID, "name": d.Name, "kind": d.Kind, "created_at": d.CreatedAt.UnixMilli(),
		"last_seen_at": msOrNil(d.LastSeenAt), "revoked_at": msOrNil(d.RevokedAt), "current": d.ID == current,
	}
}

// handleLogout closes the current session. The provider's session is not
// touched.
func (s *Service) handleLogout(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	if err := s.store.DeleteSession(r.Context(), p.Session.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.log.Error("logout", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	s.clearCookie(w, sessionCookie)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) handleSession(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"device":     deviceJSON(p.Device, p.Device.ID),
		"expires_at": msOrNil(p.Session.ExpiresAt),
	})
}

// handlePairingCode makes a one-time code for an app without a browser.
// The code is shown once and never stored in clear.
func (s *Service) handlePairingCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind       string `json:"kind"`
		DeviceName string `json:"device_name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "body must be {\"kind\", \"device_name\"}")
		return
	}
	kinds := map[string]struct{ code, defaultName string }{
		"native": {store.CodePairNative, "App Android"},
	}
	k, ok := kinds[req.Kind]
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_request", "kind must be native")
		return
	}
	name := strings.TrimSpace(req.DeviceName)
	if name == "" {
		name = k.defaultName
	}
	code, expires, err := CreatePairingCode(r.Context(), s.store, k.code, name)
	if err != nil {
		s.log.Error("pairing code", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "expires_at": expires.UnixMilli()})
}

// CreatePairingCode makes a pairing code of a kind (store.CodePair*),
// valid 10 minutes. It is exported for the admin command.
func CreatePairingCode(ctx context.Context, st *store.Store, kind, deviceName string) (string, time.Time, error) {
	code := tokens.NewPairingCode()
	expires, err := st.CreateOneTimeCode(ctx, kind, tokens.Hash(code), deviceName, pairingTTL)
	return code, expires, err
}

// ConsumePairingCode checks a code typed into an app and returns the
// device name it was made for.
func (s *Service) ConsumePairingCode(ctx context.Context, kind, typed string) (string, error) {
	return s.store.ConsumeOneTimeCode(ctx, kind, tokens.Hash(tokens.NormalizePairingCode(typed)))
}

// handleLoginLinkPage shows a confirmation button and does not consume the
// code: link previews (chat apps, mail scanners) fetch URLs with GET, and
// would otherwise burn the code, or open a session for themselves.
func (s *Service) handleLoginLinkPage(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if code == "" {
		s.loginFailed(w, r, http.StatusBadRequest)
		return
	}
	l := lang.FromRequest(r)
	writePage(w, r, http.StatusOK, page{Title: l.Pick("Rescue link", "Lien de secours"),
		Message: l.Pick("This link opens a session without going through "+s.providerName(l, false)+". It works only once.",
			"Ce lien ouvre une session sans passer par "+s.providerName(l, false)+". Il ne marche qu'une fois."),
		Action: "/api/v1/auth/login-link", Name: "code", Value: code, Button: l.Pick("Open a session", "Ouvrir une session")})
}

// handleLoginLink consumes a rescue code made by "heraut admin login-link".
func (s *Service) handleLoginLink(w http.ResponseWriter, r *http.Request) {
	if !s.allowAttempt(w, r) {
		return
	}
	if !s.sameOrigin(r) {
		l := lang.FromRequest(r)
		writePage(w, r, http.StatusForbidden, page{Title: l.Pick("Request refused", "Requête refusée"),
			Message: l.Pick("Unexpected origin.", "Origine inattendue.")})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	code := r.PostFormValue("code")
	name, err := s.store.ConsumeOneTimeCode(r.Context(), store.CodeLoginLink, tokens.Hash(code))
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Error("login link", "error", err)
		}
		s.log.Warn("rescue login refused", "ip", ClientIP(r, s.trusted).String())
		l := lang.FromRequest(r)
		writePage(w, r, http.StatusUnauthorized, page{Title: l.Pick("Invalid link", "Lien invalide"),
			Message: l.Pick("This link was already used, has expired or does not exist. Make another one.",
				"Ce lien a déjà servi, a expiré ou n'existe pas. Génère-en un autre.")})
		return
	}
	if name == "" {
		name = defaultDeviceName(r.UserAgent(), s.language)
	}
	dev, err := s.openWebSession(w, r, name, "")
	if err != nil {
		s.log.Error("open session", "error", err)
		s.loginFailed(w, r, http.StatusInternalServerError)
		return
	}
	s.log.Info("login", "method", "rescue_link", "device", dev.ID, "device_name", dev.Name, "ip", ClientIP(r, s.trusted).String())
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// CreateLoginLink stores a rescue code and returns it (admin command).
func CreateLoginLink(ctx context.Context, st *store.Store, deviceName string) (string, time.Time, error) {
	code := tokens.NewSecret("ll")
	expires, err := st.CreateOneTimeCode(ctx, store.CodeLoginLink, tokens.Hash(code), deviceName, LoginLinkTTL)
	return code, expires, err
}

func (s *Service) handleDevices(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	devices, err := s.store.Devices(r.Context())
	if err != nil {
		s.log.Error("devices", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	out := make([]map[string]any, len(devices))
	for i, d := range devices {
		out[i] = deviceJSON(d, p.Device.ID)
		transports, err := s.store.DeviceTransports(r.Context(), d.ID)
		if err != nil {
			s.log.Error("device transports", "error", err)
			writeError(w, http.StatusInternalServerError, "internal", "internal error")
			return
		}
		if transports == nil {
			transports = []store.DeviceTransport{}
		}
		out[i]["transports"] = transports
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

// handleRevokeDevice revokes a device: its sessions are deleted, so its
// next request fails with 401.
func (s *Service) handleRevokeDevice(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "no such device")
		return
	}
	err = s.store.RevokeDevice(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "no such device")
		return
	}
	if err != nil {
		s.log.Error("revoke device", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	s.log.Info("device revoked", "device", id)
	w.WriteHeader(http.StatusNoContent)
}

// handleRenameDevice changes a device's name: {"name": "..."}.
func (s *Service) handleRenameDevice(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "no such device")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", `body must be {"name": "..."}`)
		return
	}
	err = s.store.RenameDevice(r.Context(), id, req.Name)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "no such device")
	case errors.Is(err, store.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case err != nil:
		s.log.Error("rename device", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
