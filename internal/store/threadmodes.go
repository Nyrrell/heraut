package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// EventThreadMode is emitted when a thread's mode changes (mode "": back
// to its channel's), so that every client shows it at once.
const EventThreadMode = "thread_mode.updated"

// ThreadMode is the notification mode of a thread, for every device.
type ThreadMode struct {
	ChannelID int64  `json:"channel_id"`
	ThreadKey string `json:"thread_key"`
	Mode      string `json:"mode"` // silent | mute ("" in an event: reset)
}

// QuieterMode is the quieter of two modes (mute, then silent, then
// normal): a thread's mode only quiets its channel's. "" counts as normal.
func QuieterMode(a, b string) string {
	switch {
	case a == ModeMute || b == ModeMute:
		return ModeMute
	case a == ModeSilent || b == ModeSilent:
		return ModeSilent
	}
	return ModeNormal
}

// ThreadModes lists the threads with a mode of their own.
func (s *Store) ThreadModes(ctx context.Context) ([]ThreadMode, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT channel_id, thread_key, mode FROM thread_modes ORDER BY channel_id, thread_key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ThreadMode{}
	for rows.Next() {
		var t ThreadMode
		if err := rows.Scan(&t.ChannelID, &t.ThreadKey, &t.Mode); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetThreadMode sets the mode of a thread: silent, mute, or "" (back to
// its channel's).
func (s *Store) SetThreadMode(ctx context.Context, channelID int64, threadKey, mode string) error {
	switch mode {
	case "", ModeSilent, ModeMute:
	default:
		return fmt.Errorf("%w: mode %q must be silent, mute or empty", ErrInvalid, mode)
	}
	if threadKey == "" || len(threadKey) > 128 {
		return fmt.Errorf("%w: thread_key must have 1 to 128 bytes", ErrInvalid)
	}
	if _, err := s.ChannelByID(ctx, channelID); err != nil {
		return err
	}
	return s.inEventTx(ctx, func(tx *sql.Tx) error {
		var err error
		if mode == "" {
			_, err = tx.ExecContext(ctx, "DELETE FROM thread_modes WHERE channel_id = ? AND thread_key = ?", channelID, threadKey)
		} else {
			_, err = tx.ExecContext(ctx, `
				INSERT INTO thread_modes (channel_id, thread_key, mode) VALUES (?, ?, ?)
				ON CONFLICT (channel_id, thread_key) DO UPDATE SET mode = excluded.mode`, channelID, threadKey, mode)
		}
		if err != nil {
			return err
		}
		_, err = appendEvent(ctx, tx, s.nowMs(), EventThreadMode,
			ThreadMode{ChannelID: channelID, ThreadKey: threadKey, Mode: mode})
		return err
	})
}

// threadMode is the mode of a thread, "" when it has none.
func threadMode(ctx context.Context, q querier, channelID int64, threadKey string) (string, error) {
	if threadKey == "" {
		return "", nil
	}
	var mode string
	err := q.QueryRowContext(ctx, "SELECT mode FROM thread_modes WHERE channel_id = ? AND thread_key = ?",
		channelID, threadKey).Scan(&mode)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return mode, err
}

// MessageMode is the mode that applies to a device for a message: the
// quieter of its channel's (EffectiveMode) and its thread's.
func (s *Store) MessageMode(ctx context.Context, deviceID int64, m Message) (string, error) {
	mode, err := s.EffectiveMode(ctx, deviceID, m.ChannelID)
	if err != nil {
		return "", err
	}
	tm, err := threadMode(ctx, s.db, m.ChannelID, m.ThreadKey)
	if err != nil {
		return "", err
	}
	return QuieterMode(mode, tm), nil
}
