package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// EventSettingsUpdated is emitted when a device's channel settings change.
const EventSettingsUpdated = "settings.updated"

// DeviceTransport is one way of reaching a device.
type DeviceTransport struct {
	ID       int64  `json:"id"`
	DeviceID int64  `json:"device_id"`
	Kind     string `json:"kind"`
	Rank     int    `json:"rank"`
	Enabled  bool   `json:"enabled"`
	// Config depends on the kind (a push subscription for webpush). It is
	// never sent to clients: it holds the subscription's secrets.
	Config         json.RawMessage `json:"-"`
	PayloadMode    string          `json:"payload_mode,omitempty"` // push kinds: content | signal
	LastOKAt       *time.Time      `json:"-"`
	Failures       int             `json:"failures"`
	DisabledReason string          `json:"disabled_reason,omitempty"`
	CreatedAt      time.Time       `json:"-"`
}

// MarshalJSON gives the times in milliseconds, like the rest of the API.
func (t DeviceTransport) MarshalJSON() ([]byte, error) {
	type plain DeviceTransport
	var lastOK *int64
	if t.LastOKAt != nil {
		ms := t.LastOKAt.UnixMilli()
		lastOK = &ms
	}
	return json.Marshal(struct {
		plain
		LastOKAt  *int64 `json:"last_ok_at"`
		CreatedAt int64  `json:"created_at"`
	}{plain(t), lastOK, t.CreatedAt.UnixMilli()})
}

const transportColumns = `id, device_id, kind, rank, config, COALESCE(json_extract(config, '$.payload_mode'), ''),
	enabled, created_at, last_ok_at, failures, COALESCE(disabled_reason, '')`

func scanTransport(r rowScanner) (DeviceTransport, error) {
	var t DeviceTransport
	var config string
	var created int64
	var lastOK sql.NullInt64
	err := r.Scan(&t.ID, &t.DeviceID, &t.Kind, &t.Rank, &config, &t.PayloadMode, &t.Enabled, &created, &lastOK,
		&t.Failures, &t.DisabledReason)
	t.Config = json.RawMessage(config)
	t.CreatedAt = time.UnixMilli(created)
	t.LastOKAt = msToTime(lastOK)
	return t, err
}

// DeviceTransports lists the transports of a device in preference order.
func (s *Store) DeviceTransports(ctx context.Context, deviceID int64) ([]DeviceTransport, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT "+transportColumns+" FROM device_transports WHERE device_id = ? ORDER BY rank, id", deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeviceTransport
	for rows.Next() {
		t, err := scanTransport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// DeviceChannelModes returns the modes the device overrides, by channel
// id. Channels absent from the map use their default_mode.
func (s *Store) DeviceChannelModes(ctx context.Context, deviceID int64) (map[int64]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT channel_id, mode FROM device_channel_settings WHERE device_id = ?", deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var ch int64
		var mode string
		if err := rows.Scan(&ch, &mode); err != nil {
			return nil, err
		}
		out[ch] = mode
	}
	return out, rows.Err()
}

// EffectiveMode returns the mode that applies to a device for a channel:
// its own setting, else the channel's default.
func (s *Store) EffectiveMode(ctx context.Context, deviceID, channelID int64) (string, error) {
	var mode string
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE((SELECT mode FROM device_channel_settings WHERE device_id = ? AND channel_id = c.id), c.default_mode)
		FROM channels c WHERE c.id = ?`, deviceID, channelID).Scan(&mode)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("channel %d: %w", channelID, ErrNotFound)
	}
	return mode, err
}

// SetDeviceChannelModes applies several settings at once. An empty mode
// removes the override (back to the channel's default). It emits one
// settings.updated event with the device's resulting settings.
func (s *Store) SetDeviceChannelModes(ctx context.Context, deviceID int64, modes map[int64]string) (map[int64]string, error) {
	for ch, mode := range modes {
		switch mode {
		case "", ModeNormal, ModeSilent, ModeMute:
		default:
			return nil, fmt.Errorf("%w: mode %q for channel %d must be normal, silent, mute or empty", ErrInvalid, mode, ch)
		}
	}
	var result map[int64]string
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM devices WHERE id = ? AND revoked_at IS NULL)", deviceID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("device %d: %w", deviceID, ErrNotFound)
		}
		for ch, mode := range modes {
			var err error
			if mode == "" {
				_, err = tx.ExecContext(ctx, "DELETE FROM device_channel_settings WHERE device_id = ? AND channel_id = ?", deviceID, ch)
			} else {
				_, err = tx.ExecContext(ctx, `
					INSERT INTO device_channel_settings (device_id, channel_id, mode) VALUES (?, ?, ?)
					ON CONFLICT (device_id, channel_id) DO UPDATE SET mode = excluded.mode`, deviceID, ch, mode)
			}
			if isForeignKeyViolation(err) {
				return fmt.Errorf("channel %d: %w", ch, ErrNotFound)
			}
			if err != nil {
				return err
			}
		}
		rows, err := tx.QueryContext(ctx, "SELECT channel_id, mode FROM device_channel_settings WHERE device_id = ?", deviceID)
		if err != nil {
			return err
		}
		defer rows.Close()
		result = map[int64]string{}
		for rows.Next() {
			var ch int64
			var mode string
			if err := rows.Scan(&ch, &mode); err != nil {
				return err
			}
			result[ch] = mode
		}
		if err := rows.Err(); err != nil {
			return err
		}
		_, err = appendEvent(ctx, tx, s.nowMs(), EventSettingsUpdated,
			map[string]any{"device_id": deviceID, "channel_modes": result})
		return err
	})
	return result, err
}
