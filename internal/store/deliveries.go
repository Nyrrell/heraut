package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Transport kinds known to the store. Push kinds get deliveries; live
// kinds (native_stream) read the event log.
const (
	TransportWebPush     = "webpush"
	TransportUnifiedPush = "unifiedpush"
)

// Payload modes of push transports.
const (
	PayloadContent = "content" // the notification text is in the push
	PayloadSignal  = "signal"  // the push only says which message to fetch
)

// Delivery statuses.
const (
	DeliveryPending = "pending"
	DeliverySent    = "sent"
	DeliveryFailed  = "failed"
	DeliverySkipped = "skipped" // the app was on screen, or read elsewhere first
)

// Delivery kinds.
const (
	DeliveryNotify  = "notify"  // show a message
	DeliveryDismiss = "dismiss" // close the notification of a message dealt with elsewhere
)

// pushKinds is the SQL list of push transport kinds.
const pushKinds = "('" + TransportWebPush + "', '" + TransportUnifiedPush + "')"

// planDeliveries queues a message for every device that has an enabled
// push transport (its first one, by rank), at the level its channel
// setting gives. It is the SQL form of delivery.LevelFor (decision D2);
// a test in package delivery checks that both agree. The thread's mode
// quiets the channel's (QuieterMode).
func planDeliveries(ctx context.Context, tx *sql.Tx, now int64, m Message) error {
	tm, err := threadMode(ctx, tx, m.ChannelID, m.ThreadKey)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO deliveries (message_id, transport_id, level, status, next_attempt_at, created_at)
		SELECT ?, id, level, 'pending', ?, ? FROM (
			SELECT id,
			       CASE CASE WHEN ? = 'mute' OR mode = 'mute' THEN 'mute'
			                 WHEN ? = 'silent' OR mode = 'silent' THEN 'silent'
			                 ELSE mode END
			         WHEN 'mute' THEN NULL
			         WHEN 'silent' THEN CASE ? WHEN 'urgent' THEN 'urgent' ELSE 'silent' END
			         ELSE ?
			       END AS level
			FROM (
				SELECT t.id,
				       COALESCE((SELECT mode FROM device_channel_settings s WHERE s.device_id = t.device_id AND s.channel_id = ?),
				                (SELECT default_mode FROM channels WHERE id = ?)) AS mode
				FROM device_transports t JOIN devices d ON d.id = t.device_id
				WHERE d.revoked_at IS NULL AND t.enabled = 1 AND t.kind IN `+pushKinds+`
				  AND t.id = (SELECT t2.id FROM device_transports t2
				              WHERE t2.device_id = t.device_id AND t2.enabled = 1 AND t2.kind IN `+pushKinds+`
				              ORDER BY t2.rank, t2.id LIMIT 1)
			)
		) WHERE level IS NOT NULL`,
		m.ID, now, now, tm, tm, m.Priority, m.Priority, m.ChannelID, m.ChannelID)
	return err
}

// planDismissals runs when the messages matching where (a condition on
// messages, with args) are read or dealt with. Their pending notifications
// are dropped, and each Web Push transport that was sent one of them gets
// a dismiss delivery for the newest: the browser closes the channel's
// notification if it shows that message or an older one. The Android app
// gets the same from its stream (transport/native).
func planDismissals(ctx context.Context, tx *sql.Tx, now int64, where string, args ...any) error {
	ids := "SELECT id FROM messages WHERE " + where
	if _, err := tx.ExecContext(ctx, `
		UPDATE deliveries SET status = 'skipped', last_error = 'read elsewhere'
		WHERE status = 'pending' AND kind = 'notify' AND message_id IN (`+ids+`)`, args...); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO deliveries (message_id, transport_id, level, status, next_attempt_at, created_at, kind)
		SELECT MAX(d.message_id), d.transport_id, 'silent', 'pending', ?, ?, 'dismiss'
		FROM deliveries d JOIN device_transports t ON t.id = d.transport_id
		WHERE d.kind = 'notify' AND d.status = 'sent' AND t.enabled = 1 AND t.kind = '`+TransportWebPush+`'
		  AND d.message_id IN (`+ids+`)
		GROUP BY d.transport_id`, append([]any{now, now}, args...)...)
	return err
}

// LevelForSQL computes a level with the SQL of planDeliveries, for the
// consistency test with delivery.LevelFor. It needs no data.
func (s *Store) LevelForSQL(ctx context.Context, priority, mode string) (string, error) {
	var level sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT CASE ? WHEN 'mute' THEN NULL
		         WHEN 'silent' THEN CASE ? WHEN 'urgent' THEN 'urgent' ELSE 'silent' END
		         ELSE ? END`, mode, priority, priority).Scan(&level)
	return level.String, err
}

// AddPushTransport registers a push subscription for a device. A
// transport with the same endpoint, on any device (an older login of the
// same browser), is replaced: the browser has one subscription.
func (s *Store) AddPushTransport(ctx context.Context, deviceID int64, kind, endpoint string, config json.RawMessage) (DeviceTransport, error) {
	if kind != TransportWebPush && kind != TransportUnifiedPush {
		return DeviceTransport{}, fmt.Errorf("%w: transport kind %q", ErrInvalid, kind)
	}
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM device_transports WHERE kind IN "+pushKinds+" AND json_extract(config, '$.endpoint') = ?",
			endpoint); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			"INSERT INTO device_transports (device_id, kind, rank, config, created_at) VALUES (?, ?, 0, ?, ?)",
			deviceID, kind, string(config), s.nowMs())
		if isForeignKeyViolation(err) {
			return fmt.Errorf("device %d: %w", deviceID, ErrNotFound)
		}
		if err != nil {
			return err
		}
		id, err = res.LastInsertId()
		return err
	})
	if err != nil {
		return DeviceTransport{}, err
	}
	return s.TransportByID(ctx, id)
}

// TransportByID finds a transport.
func (s *Store) TransportByID(ctx context.Context, id int64) (DeviceTransport, error) {
	t, err := scanTransport(s.db.QueryRowContext(ctx, "SELECT "+transportColumns+" FROM device_transports WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, fmt.Errorf("transport %d: %w", id, ErrNotFound)
	}
	return t, err
}

// TransportPatch changes a transport; nil fields are kept.
type TransportPatch struct {
	Enabled     *bool
	Rank        *int
	PayloadMode *string
}

// UpdateTransport changes a transport of a device. Enabling it again
// clears its failures.
func (s *Store) UpdateTransport(ctx context.Context, deviceID, id int64, p TransportPatch) (DeviceTransport, error) {
	if p.PayloadMode != nil && *p.PayloadMode != PayloadContent && *p.PayloadMode != PayloadSignal {
		return DeviceTransport{}, fmt.Errorf("%w: payload_mode must be content or signal", ErrInvalid)
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM device_transports WHERE id = ? AND device_id = ?)",
			id, deviceID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("transport %d: %w", id, ErrNotFound)
		}
		if p.Enabled != nil {
			q := "UPDATE device_transports SET enabled = 0, disabled_reason = 'user' WHERE id = ?"
			if *p.Enabled {
				q = "UPDATE device_transports SET enabled = 1, disabled_reason = NULL, failures = 0 WHERE id = ?"
			}
			if _, err := tx.ExecContext(ctx, q, id); err != nil {
				return err
			}
		}
		if p.Rank != nil {
			if _, err := tx.ExecContext(ctx, "UPDATE device_transports SET rank = ? WHERE id = ?", *p.Rank, id); err != nil {
				return err
			}
		}
		if p.PayloadMode != nil {
			if _, err := tx.ExecContext(ctx, "UPDATE device_transports SET config = json_set(config, '$.payload_mode', ?) WHERE id = ?",
				*p.PayloadMode, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return DeviceTransport{}, err
	}
	return s.TransportByID(ctx, id)
}

// DeleteTransport removes a transport of a device.
func (s *Store) DeleteTransport(ctx context.Context, deviceID, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM device_transports WHERE id = ? AND device_id = ?", id, deviceID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("transport %d: %w", id, ErrNotFound)
	}
	return nil
}

// MaxTransportFailures disables a transport that keeps failing.
const MaxTransportFailures = 20

// TransportResult records the outcome of a send. gone disables the
// transport (subscription expired or unsubscribed).
func (s *Store) TransportResult(ctx context.Context, id int64, ok, gone bool) error {
	var err error
	switch {
	case ok:
		_, err = s.db.ExecContext(ctx, "UPDATE device_transports SET last_ok_at = ?, failures = 0 WHERE id = ?", s.nowMs(), id)
	case gone:
		_, err = s.db.ExecContext(ctx,
			"UPDATE device_transports SET enabled = 0, disabled_reason = 'gone', failures = failures + 1 WHERE id = ?", id)
	default:
		_, err = s.db.ExecContext(ctx, `UPDATE device_transports SET failures = failures + 1,
			enabled = CASE WHEN failures + 1 >= ? THEN 0 ELSE enabled END,
			disabled_reason = CASE WHEN failures + 1 >= ? THEN 'too_many_failures' ELSE disabled_reason END
			WHERE id = ?`, MaxTransportFailures, MaxTransportFailures, id)
	}
	return err
}

// Delivery is a queued notification.
type Delivery struct {
	ID          int64
	MessageID   int64
	TransportID int64
	Level       string
	Kind        string // DeliveryNotify or DeliveryDismiss
	Attempts    int
	CreatedAt   time.Time
}

// DueDeliveries returns pending deliveries whose time has come, oldest
// first.
func (s *Store) DueDeliveries(ctx context.Context, now time.Time, limit int) ([]Delivery, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, message_id, transport_id, level, kind, attempts, created_at FROM deliveries
		WHERE status = 'pending' AND next_attempt_at <= ? ORDER BY next_attempt_at, id LIMIT ?`,
		now.UnixMilli(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Delivery
	for rows.Next() {
		var d Delivery
		var created int64
		if err := rows.Scan(&d.ID, &d.MessageID, &d.TransportID, &d.Level, &d.Kind, &d.Attempts, &created); err != nil {
			return nil, err
		}
		d.CreatedAt = time.UnixMilli(created)
		out = append(out, d)
	}
	return out, rows.Err()
}

// NextDeliveryAt is when the next pending delivery is due; ok is false
// when there is none.
func (s *Store) NextDeliveryAt(ctx context.Context) (t time.Time, ok bool, err error) {
	var ms sql.NullInt64
	err = s.db.QueryRowContext(ctx, "SELECT MIN(next_attempt_at) FROM deliveries WHERE status = 'pending'").Scan(&ms)
	return time.UnixMilli(ms.Int64), ms.Valid, err
}

// FinishDelivery closes a delivery (sent, failed or skipped).
func (s *Store) FinishDelivery(ctx context.Context, id int64, status, lastErr string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE deliveries SET status = ?, attempts = attempts + 1, last_error = ? WHERE id = ?",
		status, nullString(lastErr), id)
	return err
}

// RetryDelivery schedules another attempt.
func (s *Store) RetryDelivery(ctx context.Context, id int64, at time.Time, lastErr string) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE deliveries SET attempts = attempts + 1, next_attempt_at = ?, last_error = ? WHERE id = ?",
		at.UnixMilli(), nullString(lastErr), id)
	return err
}

// Unread counts the unread messages of a channel.
func (s *Store) Unread(ctx context.Context, channelID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM messages m JOIN channels c ON c.id = m.channel_id
		WHERE c.id = ? AND m.id > c.last_read_msg_id`, channelID).Scan(&n)
	return n, err
}

// DeliveryRetention is how long finished deliveries are kept (debugging).
const DeliveryRetention = 7 * 24 * time.Hour

func pruneDeliveries(ctx context.Context, tx *sql.Tx, now time.Time) error {
	_, err := tx.ExecContext(ctx, "DELETE FROM deliveries WHERE status <> 'pending' AND created_at < ?",
		now.Add(-DeliveryRetention).UnixMilli())
	return err
}
