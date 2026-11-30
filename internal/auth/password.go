package auth

import (
	"encoding/json"
	"net/http"

	"github.com/nyrrell/heraut/internal/password"
)

// handlePasswordLogin opens a session with the owner's password:
// POST /api/v1/auth/password-login {"password": "…"}. Same-origin only,
// and rate limited per IP like the other secrets sent without a session.
func (s *Service) handlePasswordLogin(w http.ResponseWriter, r *http.Request) {
	if !s.AllowAttempt(r) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many attempts, try again in a minute")
		return
	}
	if !s.sameOrigin(r) {
		writeError(w, http.StatusForbidden, "forbidden", "unexpected origin")
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid JSON body")
		return
	}
	hash, ok, err := s.store.PasswordHash(r.Context())
	if err != nil {
		s.log.Error("password", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	if !ok {
		writeError(w, http.StatusForbidden, "password_disabled", "no password is set (heraut admin password)")
		return
	}
	if !password.Verify(body.Password, hash) {
		s.log.Warn("password login refused", "ip", ClientIP(r, s.trusted).String())
		writeError(w, http.StatusUnauthorized, "wrong_password", "wrong password")
		return
	}
	dev, err := s.openWebSession(w, r, defaultDeviceName(r.UserAgent(), s.language), "")
	if err != nil {
		s.log.Error("open session", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	s.log.Info("login", "method", "password", "device", dev.ID, "device_name", dev.Name, "ip", ClientIP(r, s.trusted).String())
	w.WriteHeader(http.StatusNoContent)
}

// handleChangePassword replaces the password, given the current one:
// PUT /api/v1/auth/password {"current": "…", "new": "…"}. The other
// browsers are logged out; this session and the Android app stay.
func (s *Service) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	p, _ := FromContext(r.Context())
	if !s.AllowAttempt(r) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many attempts, try again in a minute")
		return
	}
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid JSON body")
		return
	}
	hash, ok, err := s.store.PasswordHash(r.Context())
	if err != nil {
		s.log.Error("password", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	if !ok {
		writeError(w, http.StatusConflict, "password_disabled", "no password is set (heraut admin password)")
		return
	}
	// 403, not 401: a 401 means "no session" to the client, which logs out.
	if !password.Verify(body.Current, hash) {
		s.log.Warn("password change refused", "device", p.Device.ID, "ip", ClientIP(r, s.trusted).String())
		writeError(w, http.StatusForbidden, "wrong_password", "wrong current password")
		return
	}
	newHash, err := password.Hash(body.New)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": map[string]string{
			"code": "invalid_request", "message": "new: " + err.Error(), "field": "new"}})
		return
	}
	closed, err := s.store.SetPassword(r.Context(), newHash, true, p.Session.ID)
	if err != nil {
		s.log.Error("set password", "error", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	s.log.Info("password changed", "device", p.Device.ID, "sessions_closed", closed)
	writeJSON(w, http.StatusOK, map[string]any{"sessions_closed": closed})
}
