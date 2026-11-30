package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// PasswordHash returns the stored login password hash; ok is false when
// no password is set.
func (s *Store) PasswordHash(ctx context.Context) (hash string, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT hash FROM login_password WHERE id = 1").Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return hash, err == nil, err
}

// SetPassword stores a new login password hash. When cut is true, the
// browsers' sessions are closed, all but keep (the session that changed
// it, 0 for none); the Android app, paired apart, stays. It returns how
// many sessions were closed.
func (s *Store) SetPassword(ctx context.Context, hash string, cut bool, keep int64) (int, error) {
	if hash == "" {
		return 0, fmt.Errorf("%w: password hash is required", ErrInvalid)
	}
	var closed int
	// inEventTx: wakes the open streams, which then see their session is gone.
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		now := s.nowMs()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO login_password (id, hash, updated_at) VALUES (1, ?, ?)
			ON CONFLICT (id) DO UPDATE SET hash = excluded.hash, updated_at = excluded.updated_at`,
			hash, now); err != nil {
			return err
		}
		if cut {
			res, err := tx.ExecContext(ctx, `
				DELETE FROM sessions WHERE kind = ? AND id != ?
				AND device_id IN (SELECT id FROM devices WHERE kind = ?)`, SessionCookie, keep, DeviceWeb)
			if err != nil {
				return err
			}
			n, _ := res.RowsAffected()
			closed = int(n)
			// As at logout: a browser without a session shows no notifications.
			if _, err := tx.ExecContext(ctx, "DELETE FROM device_transports WHERE kind IN "+pushKinds+
				" AND device_id IN (SELECT id FROM devices WHERE kind = ?)"+
				" AND NOT EXISTS (SELECT 1 FROM sessions WHERE sessions.device_id = device_transports.device_id)",
				DeviceWeb); err != nil {
				return err
			}
		}
		return audit(ctx, tx, now, "password.set", fmt.Sprintf("sessions_closed=%d", closed))
	})
	return closed, err
}

// ClearPassword removes the login password: only OIDC and rescue links
// open a session afterwards. Open sessions stay.
func (s *Store) ClearPassword(ctx context.Context) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM login_password"); err != nil {
			return err
		}
		return audit(ctx, tx, s.nowMs(), "password.cleared", "")
	})
}
