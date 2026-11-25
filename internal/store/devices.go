package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Device kinds.
const (
	DeviceWeb     = "web"
	DeviceAndroid = "android"
	DeviceGotify  = "gotify_client"
)

// Session kinds.
const (
	SessionCookie = "cookie"
	SessionBearer = "bearer"
	SessionGotify = "gotify"
)

// One-time code kinds.
const (
	CodePairGotify = "pair_gotify"
	CodePairNative = "pair_native"
	CodeLoginLink  = "login_link"
)

// Device is a browser or an app that the owner connected.
type Device struct {
	ID         int64
	Name       string
	Kind       string
	CreatedAt  time.Time
	LastSeenAt *time.Time
	RevokedAt  *time.Time
}

// Session is a credential of a device. The token itself is never stored.
type Session struct {
	ID         int64
	DeviceID   int64
	Kind       string
	CreatedAt  time.Time
	ExpiresAt  *time.Time // nil: no expiry (bearer tokens)
	LastSeenAt *time.Time
}

// NewSession holds what is needed to open a session.
type NewSession struct {
	DeviceName string
	DeviceKind string
	TokenHash  []byte
	Kind       string
	ExpiresAt  *time.Time
	UserAgent  string
	OIDCSub    string // empty for a rescue login or a pairing
	// Transport, when set, is registered for the device in the same
	// transaction (e.g. "gotify_ws" for a paired Gotify app).
	Transport string
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// CreateDeviceSession creates a device and its first session in one
// transaction.
func (s *Store) CreateDeviceSession(ctx context.Context, ns NewSession) (Device, Session, error) {
	name := truncate(ns.DeviceName, maxNameLen)
	if name == "" {
		return Device{}, Session{}, fmt.Errorf("%w: device name is required", ErrInvalid)
	}
	switch ns.DeviceKind {
	case DeviceWeb, DeviceAndroid, DeviceGotify:
	default:
		return Device{}, Session{}, fmt.Errorf("%w: device kind %q", ErrInvalid, ns.DeviceKind)
	}
	switch ns.Kind {
	case SessionCookie, SessionBearer, SessionGotify:
	default:
		return Device{}, Session{}, fmt.Errorf("%w: session kind %q", ErrInvalid, ns.Kind)
	}
	if len(ns.TokenHash) == 0 {
		return Device{}, Session{}, fmt.Errorf("%w: token hash is required", ErrInvalid)
	}

	now := s.now()
	nowMs := now.UnixMilli()
	d := Device{Name: name, Kind: ns.DeviceKind, CreatedAt: time.UnixMilli(nowMs), LastSeenAt: ptrTime(nowMs)}
	sess := Session{Kind: ns.Kind, CreatedAt: d.CreatedAt, ExpiresAt: ns.ExpiresAt, LastSeenAt: ptrTime(nowMs)}
	var expires sql.NullInt64
	if ns.ExpiresAt != nil {
		expires = sql.NullInt64{Int64: ns.ExpiresAt.UnixMilli(), Valid: true}
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			"INSERT INTO devices (name, kind, created_at, last_seen_at) VALUES (?, ?, ?, ?)",
			name, ns.DeviceKind, nowMs, nowMs)
		if err != nil {
			return err
		}
		if d.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		res, err = tx.ExecContext(ctx, `
			INSERT INTO sessions (device_id, token_hash, kind, created_at, expires_at, last_seen_at, user_agent, oidc_sub)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			d.ID, ns.TokenHash, ns.Kind, nowMs, expires, nowMs,
			nullString(truncate(ns.UserAgent, 256)), nullString(ns.OIDCSub))
		if isUniqueViolation(err) {
			return fmt.Errorf("session token: %w", ErrConflict)
		}
		if err != nil {
			return err
		}
		if sess.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		sess.DeviceID = d.ID
		if ns.Transport != "" {
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO device_transports (device_id, kind, created_at) VALUES (?, ?, ?)",
				d.ID, ns.Transport, nowMs); err != nil {
				return err
			}
		}
		detail := fmt.Sprintf("device=%d kind=%s name=%q", d.ID, d.Kind, d.Name)
		if ns.OIDCSub != "" {
			detail += fmt.Sprintf(" sub=%q", ns.OIDCSub)
		}
		return audit(ctx, tx, nowMs, "device.created", detail)
	})
	return d, sess, err
}

// ReplaceCookieSession gives an existing device a new cookie session and
// closes the cookie sessions it had: the Android app shows the web client
// in a WebView, on the device of its pairing, and asks for a fresh session
// whenever the WebView has none.
func (s *Store) ReplaceCookieSession(ctx context.Context, deviceID int64, hash []byte, expires time.Time, userAgent string) (Session, error) {
	if len(hash) == 0 {
		return Session{}, fmt.Errorf("%w: token hash is required", ErrInvalid)
	}
	nowMs := s.nowMs()
	sess := Session{DeviceID: deviceID, Kind: SessionCookie, CreatedAt: time.UnixMilli(nowMs),
		ExpiresAt: ptrTime(expires.UnixMilli()), LastSeenAt: ptrTime(nowMs)}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var revoked sql.NullInt64
		err := tx.QueryRowContext(ctx, "SELECT revoked_at FROM devices WHERE id = ?", deviceID).Scan(&revoked)
		if errors.Is(err, sql.ErrNoRows) || revoked.Valid {
			return fmt.Errorf("device %d: %w", deviceID, ErrNotFound)
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE device_id = ? AND kind = ?", deviceID, SessionCookie); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO sessions (device_id, token_hash, kind, created_at, expires_at, last_seen_at, user_agent)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			deviceID, hash, SessionCookie, nowMs, expires.UnixMilli(), nowMs, nullString(truncate(userAgent, 256)))
		if isUniqueViolation(err) {
			return fmt.Errorf("session token: %w", ErrConflict)
		}
		if err != nil {
			return err
		}
		if sess.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		return audit(ctx, tx, nowMs, "session.opened", fmt.Sprintf("session=%d device=%d kind=%s", sess.ID, deviceID, SessionCookie))
	})
	return sess, err
}

func ptrTime(ms int64) *time.Time {
	t := time.UnixMilli(ms)
	return &t
}

// SessionByTokenHash returns a valid session and its device. A session
// that expired, or whose device was revoked, is reported as ErrNotFound.
func (s *Store) SessionByTokenHash(ctx context.Context, hash []byte) (Session, Device, error) {
	var (
		sess                         Session
		d                            Device
		created, devCreated          int64
		expires, seen, devSeen, revo sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT s.id, s.device_id, s.kind, s.created_at, s.expires_at, s.last_seen_at,
		       d.name, d.kind, d.created_at, d.last_seen_at, d.revoked_at
		FROM sessions s JOIN devices d ON d.id = s.device_id
		WHERE s.token_hash = ?`, hash).
		Scan(&sess.ID, &sess.DeviceID, &sess.Kind, &created, &expires, &seen,
			&d.Name, &d.Kind, &devCreated, &devSeen, &revo)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, Device{}, fmt.Errorf("session: %w", ErrNotFound)
	}
	if err != nil {
		return Session{}, Device{}, err
	}
	now := s.nowMs()
	if revo.Valid || (expires.Valid && expires.Int64 <= now) {
		return Session{}, Device{}, fmt.Errorf("session: %w", ErrNotFound)
	}
	sess.CreatedAt = time.UnixMilli(created)
	sess.ExpiresAt = msToTime(expires)
	sess.LastSeenAt = msToTime(seen)
	d.ID = sess.DeviceID
	d.CreatedAt = time.UnixMilli(devCreated)
	d.LastSeenAt = msToTime(devSeen)
	return sess, d, nil
}

// SessionValid reports whether a session still exists, has not expired,
// and belongs to a device that was not revoked. Long-lived streams check
// it to close as soon as a device is revoked.
func (s *Store) SessionValid(ctx context.Context, id int64) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM sessions s JOIN devices d ON d.id = s.device_id
		               WHERE s.id = ? AND d.revoked_at IS NULL AND (s.expires_at IS NULL OR s.expires_at > ?))`,
		id, s.nowMs()).Scan(&ok)
	return ok, err
}

// TouchSession records activity. When newExpiry is not nil, the session
// expiry slides to it.
func (s *Store) TouchSession(ctx context.Context, sess Session, newExpiry *time.Time) error {
	now := s.nowMs()
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var expires sql.NullInt64
		if newExpiry != nil {
			expires = sql.NullInt64{Int64: newExpiry.UnixMilli(), Valid: true}
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE sessions SET last_seen_at = ?, expires_at = COALESCE(?, expires_at) WHERE id = ?",
			now, expires, sess.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE devices SET last_seen_at = ? WHERE id = ?", now, sess.DeviceID)
		return err
	})
}

// DeleteSession closes one session (logout). The device stays listed.
func (s *Store) DeleteSession(ctx context.Context, id int64) error {
	// inEventTx: wakes the open streams, which then see the session is gone.
	return s.inEventTx(ctx, func(tx *sql.Tx) error {
		var device int64
		err := tx.QueryRowContext(ctx, "DELETE FROM sessions WHERE id = ? RETURNING device_id", id).Scan(&device)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("session %d: %w", id, ErrNotFound)
		}
		if err != nil {
			return err
		}
		// Logged out: the browser must no longer show notifications.
		if _, err := tx.ExecContext(ctx, "DELETE FROM device_transports WHERE device_id = ? AND kind IN "+pushKinds+
			" AND NOT EXISTS (SELECT 1 FROM sessions WHERE device_id = ?)", device, device); err != nil {
			return err
		}
		return audit(ctx, tx, s.nowMs(), "session.closed", fmt.Sprintf("session=%d device=%d", id, device))
	})
}

// Devices lists devices, most recently seen first. Revoked devices are
// included.
func (s *Store) Devices(ctx context.Context) ([]Device, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, kind, created_at, last_seen_at, revoked_at FROM devices
		ORDER BY revoked_at IS NOT NULL, COALESCE(last_seen_at, created_at) DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		var d Device
		var created int64
		var seen, revoked sql.NullInt64
		if err := rows.Scan(&d.ID, &d.Name, &d.Kind, &created, &seen, &revoked); err != nil {
			return nil, err
		}
		d.CreatedAt = time.UnixMilli(created)
		d.LastSeenAt = msToTime(seen)
		d.RevokedAt = msToTime(revoked)
		out = append(out, d)
	}
	return out, rows.Err()
}

// RevokeDevice revokes a device and deletes all its sessions: every
// request it makes afterwards gets a 401.
func (s *Store) RevokeDevice(ctx context.Context, id int64) error {
	// inEventTx: wakes the open streams, which then see the device is revoked.
	return s.inEventTx(ctx, func(tx *sql.Tx) error {
		now := s.nowMs()
		res, err := tx.ExecContext(ctx, "UPDATE devices SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ?", now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("device %d: %w", id, ErrNotFound)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE device_id = ?", id); err != nil {
			return err
		}
		// No more pushes to it (pending deliveries go with the transports).
		if _, err := tx.ExecContext(ctx, "DELETE FROM device_transports WHERE device_id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, now, "device.revoked", fmt.Sprintf("device=%d", id))
	})
}

// CreateOneTimeCode stores the hash of a single-use code.
func (s *Store) CreateOneTimeCode(ctx context.Context, kind string, hash []byte, deviceName string, ttl time.Duration) (time.Time, error) {
	switch kind {
	case CodePairGotify, CodePairNative, CodeLoginLink:
	default:
		return time.Time{}, fmt.Errorf("%w: code kind %q", ErrInvalid, kind)
	}
	now := s.now()
	expires := time.UnixMilli(now.Add(ttl).UnixMilli())
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		// Expired and used codes are of no use: drop them here rather than
		// in a background job.
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM one_time_codes WHERE expires_at <= ? OR used_at IS NOT NULL", now.UnixMilli()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO one_time_codes (kind, code_hash, device_name, created_at, expires_at)
			VALUES (?, ?, ?, ?, ?)`,
			kind, hash, nullString(truncate(deviceName, maxNameLen)), now.UnixMilli(), expires.UnixMilli())
		if isUniqueViolation(err) {
			return fmt.Errorf("code: %w", ErrConflict)
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, now.UnixMilli(), "code.created", "kind="+kind)
	})
	return expires, err
}

// CheckOneTimeCode reports whether a code is valid, without using it. The
// Gotify app checks its credentials (GET /current/user) before it creates
// its client (POST /client): only the second call consumes the code.
func (s *Store) CheckOneTimeCode(ctx context.Context, kind string, hash []byte) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM one_time_codes
		               WHERE code_hash = ? AND kind = ? AND used_at IS NULL AND expires_at > ?)`,
		hash, kind, s.nowMs()).Scan(&ok)
	return ok, err
}

// ConsumeOneTimeCode marks a code as used and returns the device name it
// was created for. An unknown, expired, already used or other-kind code is
// reported as ErrNotFound, without saying which.
func (s *Store) ConsumeOneTimeCode(ctx context.Context, kind string, hash []byte) (string, error) {
	var name sql.NullString
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		now := s.nowMs()
		err := tx.QueryRowContext(ctx, `
			UPDATE one_time_codes SET used_at = ?
			WHERE code_hash = ? AND kind = ? AND used_at IS NULL AND expires_at > ?
			RETURNING device_name`, now, hash, kind, now).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("code: %w", ErrNotFound)
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, now, "code.used", "kind="+kind)
	})
	return name.String, err
}
