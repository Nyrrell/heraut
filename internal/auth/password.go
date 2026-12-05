package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/nyrrell/heraut/internal/password"
)

// checkWait is how long a password check waits for a free slot (see
// password.MaxConcurrent) before the attempt is refused as too many.
const checkWait = 3 * time.Second

// errSuspended: the password login was suspended while the check waited.
var errSuspended = errors.New("password login suspended")

// verify checks pw against hash, with at most password.MaxConcurrent
// checks at once (password.ErrBusy when no slot frees in time). gate, if
// given, is checked again once the slot is held: attempts queued behind
// the slots must not outlive a suspension.
func verify(r *http.Request, pw, hash string, gate func() bool) (bool, error) {
	ctx, cancel := context.WithTimeout(r.Context(), checkWait)
	defer cancel()
	release, err := password.Slot(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	if gate != nil && !gate() {
		return false, errSuspended
	}
	return password.Verify(pw, hash), nil
}

func suspended(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
	writeError(w, http.StatusTooManyRequests, "password_suspended",
		"password login suspended after too many failures, try again later")
}

func tooManyAttempts(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many attempts, try again in a minute")
}

// handlePasswordLogin opens a session with the owner's password:
// POST /api/v1/auth/password-login {"password": "…"}. Same-origin only,
// rate limited per IP like the other secrets sent without a session, and
// suspended for everyone after too many failures (failureGate).
func (s *Service) handlePasswordLogin(w http.ResponseWriter, r *http.Request) {
	if !s.AllowAttempt(r) {
		tooManyAttempts(w)
		return
	}
	if wait := s.pwGate.blocked(s.now()); wait > 0 {
		suspended(w, wait)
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
	match, err := verify(r, body.Password, hash, func() bool { return s.pwGate.blocked(s.now()) == 0 })
	switch {
	case errors.Is(err, password.ErrBusy):
		tooManyAttempts(w)
		return
	case errors.Is(err, errSuspended):
		suspended(w, s.pwGate.blocked(s.now()))
		return
	}
	if !match {
		s.log.Warn("password login refused", "ip", ClientIP(r, s.trusted).String())
		if s.pwGate.fail(s.now()) {
			s.log.Warn("password login suspended after repeated failures",
				"failures", maxPasswordFailures, "window", failureWindow.String(), "for", suspension.String())
		}
		writeError(w, http.StatusUnauthorized, "wrong_password", "wrong password")
		return
	}
	s.pwGate.succeed()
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
		tooManyAttempts(w)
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
	match, err := verify(r, body.Current, hash, nil)
	if errors.Is(err, password.ErrBusy) {
		tooManyAttempts(w)
		return
	}
	if !match {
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
