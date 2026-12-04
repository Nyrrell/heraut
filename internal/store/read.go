package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// --- event log positions ---

// CurrentSeq returns the seq of the last event ever written, even if it
// was purged since (AUTOINCREMENT keeps it in sqlite_sequence). 0 when the
// log is empty.
func (s *Store) CurrentSeq(ctx context.Context) (int64, error) {
	return currentSeq(ctx, s.db)
}

type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func currentSeq(ctx context.Context, q querier) (int64, error) {
	var seq sql.NullInt64
	err := q.QueryRowContext(ctx, "SELECT seq FROM sqlite_sequence WHERE name = 'events'").Scan(&seq)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return seq.Int64, err
}

// ErrResync means a client must reload everything: the events it missed
// were purged, or its position is ahead of the server (the database was
// restored from a backup).
var ErrResync = errors.New("resync required")

// EventsAfter returns up to limit events after since, and whether more
// follow. It returns ErrResync when the events right after since no longer
// exist, or since is ahead of the log.
func (s *Store) EventsAfter(ctx context.Context, since int64, limit int) ([]Event, bool, error) {
	cur, err := s.CurrentSeq(ctx)
	if err != nil {
		return nil, false, err
	}
	if since > cur || since < 0 {
		return nil, false, ErrResync
	}
	if since < cur {
		// seq has no gaps (a rolled-back transaction gives its number
		// back), so the next event must be since+1 unless it was purged.
		var oldest sql.NullInt64
		if err := s.db.QueryRowContext(ctx, "SELECT MIN(seq) FROM events").Scan(&oldest); err != nil {
			return nil, false, err
		}
		if !oldest.Valid || oldest.Int64 > since+1 {
			return nil, false, ErrResync
		}
	}
	events, err := s.EventsSince(ctx, since, limit+1)
	if err != nil {
		return nil, false, err
	}
	more := len(events) > limit
	if more {
		events = events[:limit]
	}
	return events, more, nil
}

// --- channels with read state ---

// ChannelState is a channel with what the sidebar needs.
type ChannelState struct {
	Channel
	LastReadID    int64 `json:"last_read_id"`
	LastMessageID int64 `json:"last_message_id"`
	Unread        int   `json:"unread"`
	// UnreadLevel is the gravest open problem among the unread messages:
	// "danger", "warn", or empty.
	UnreadLevel string `json:"unread_level,omitempty"`
}

// unreadLevelSQL rates the unread open problems of channel c, as the home
// page tells them (Problems): an urgent, error or warning message, not
// resolved by hand, the latest problem of its thread, whose thread has not
// ended on a success since. 2: urgent or error; 1: warning; 0: none.
const unreadLevelSQL = `COALESCE((SELECT MAX(CASE WHEN m.priority = 'urgent' OR m.tone = 'error' THEN 2 ELSE 1 END)
	FROM messages m
	WHERE m.channel_id = c.id AND m.id > c.last_read_msg_id AND m.resolved_at IS NULL
	  AND (m.priority = 'urgent' OR m.tone IN ('error', 'warning'))
	  AND (COALESCE(m.thread_key, '') = '' OR (
	    NOT EXISTS (SELECT 1 FROM messages n WHERE n.channel_id = m.channel_id
	      AND n.thread_key = m.thread_key AND n.id > m.id
	      AND (n.priority = 'urgent' OR n.tone IN ('error', 'warning')))
	    AND COALESCE((SELECT n.tone FROM messages n WHERE n.channel_id = m.channel_id
	      AND n.thread_key = m.thread_key AND n.id > m.id ORDER BY n.id DESC LIMIT 1), '') <> 'success'))), 0)`

// levelName names an unreadLevelSQL value.
func levelName(n int) string {
	switch n {
	case 2:
		return "danger"
	case 1:
		return "warn"
	}
	return ""
}

// LastReadID returns the read marker of a channel.
func (s *Store) LastReadID(ctx context.Context, channelID int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, "SELECT last_read_msg_id FROM channels WHERE id = ?", channelID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("channel %d: %w", channelID, ErrNotFound)
	}
	return id, err
}

// ChannelStates lists channels with their unread counts, in display order.
func (s *Store) ChannelStates(ctx context.Context) ([]ChannelState, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+channelColumns+`, c.last_read_msg_id,
		       COALESCE((SELECT MAX(id) FROM messages m WHERE m.channel_id = c.id), 0),
		       (SELECT COUNT(*) FROM messages m WHERE m.channel_id = c.id AND m.id > c.last_read_msg_id),
		       `+unreadLevelSQL+`
		FROM channels c ORDER BY position, slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ChannelState
	for rows.Next() {
		var st ChannelState
		var lastRead, lastMsg int64
		var unread, level int
		ch, err := scanChannel(extraScanner{rows, []any{&lastRead, &lastMsg, &unread, &level}})
		if err != nil {
			return nil, err
		}
		st.Channel, st.LastReadID, st.LastMessageID, st.Unread = ch, lastRead, lastMsg, unread
		st.UnreadLevel = levelName(level)
		out = append(out, st)
	}
	return out, rows.Err()
}

// extraScanner lets scanChannel read a row that has more columns.
type extraScanner struct {
	rows  *sql.Rows
	extra []any
}

func (e extraScanner) Scan(dest ...any) error {
	return e.rows.Scan(append(dest, e.extra...)...)
}

// --- messages ---

// Page selects messages of a channel by id. Results are always in
// ascending id order.
type Page struct {
	Before int64 // only ids below (older messages)
	After  int64 // only ids above (newer messages)
	Limit  int
}

// ChannelMessages returns a page of messages and whether there are more in
// the direction of the page (older without After, newer with After).
func (s *Store) ChannelMessages(ctx context.Context, channelID int64, p Page) ([]Message, bool, error) {
	if _, err := s.ChannelByID(ctx, channelID); err != nil {
		return nil, false, err
	}
	query := "SELECT " + messageColumns + " FROM messages WHERE channel_id = ?"
	args := []any{channelID}
	if p.Before > 0 {
		query += " AND id < ?"
		args = append(args, p.Before)
	}
	if p.After > 0 {
		query += " AND id > ? ORDER BY id ASC LIMIT ?"
	} else {
		query += " ORDER BY id DESC LIMIT ?"
	}
	if p.After > 0 {
		args = append(args, p.After)
	}
	args = append(args, p.Limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, false, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(out) > p.Limit
	if more {
		out = out[:p.Limit]
	}
	if p.After == 0 {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, more, nil
}

// DeleteMessage deletes one message and emits message.deleted.
func (s *Store) DeleteMessage(ctx context.Context, id int64) error {
	return s.inEventTx(ctx, func(tx *sql.Tx) error {
		var channel int64
		err := tx.QueryRowContext(ctx, "DELETE FROM messages WHERE id = ? RETURNING channel_id", id).Scan(&channel)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("message %d: %w", id, ErrNotFound)
		}
		if err != nil {
			return err
		}
		_, err = appendEvent(ctx, tx, s.nowMs(), EventMessageDeleted, map[string]any{"id": id, "channel_id": channel})
		return err
	})
}

// ResolveMessage marks a message as resolved by hand (or not any more)
// and emits message.resolved.
func (s *Store) ResolveMessage(ctx context.Context, id int64, resolved bool) (Message, error) {
	var m Message
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		var at any
		if resolved {
			at = s.nowMs()
		}
		var err error
		m, err = scanMessage(tx.QueryRowContext(ctx, "UPDATE messages SET resolved_at = ? WHERE id = ? RETURNING "+messageColumns, at, id))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("message %d: %w", id, ErrNotFound)
		}
		if err != nil {
			return err
		}
		if _, err = appendEvent(ctx, tx, s.nowMs(), EventMessageResolved,
			map[string]any{"id": id, "channel_id": m.ChannelID, "resolved_at": m.ResolvedAtMs}); err != nil {
			return err
		}
		if !resolved {
			return nil
		}
		// Resolved: it, and the earlier messages of its thread, are dealt with.
		var cleared []todoChange
		if m.ThreadKey == "" {
			cleared, err = clearTodos(ctx, tx, "id = ?", id)
		} else {
			cleared, err = clearTodos(ctx, tx, "channel_id = ? AND thread_key = ? AND id <= ?", m.ChannelID, m.ThreadKey, id)
		}
		if err != nil {
			return err
		}
		m.TodoAtMs = nil
		return todoEvents(ctx, tx, s.nowMs(), cleared)
	})
	return m, err
}

// --- read markers ---

// ReadState is the result of moving a read marker.
type ReadState struct {
	ChannelID   int64  `json:"channel_id"`
	LastReadID  int64  `json:"last_read_id"`
	Unread      int    `json:"unread"`
	UnreadLevel string `json:"unread_level,omitempty"` // as ChannelState
	Changed     bool   `json:"-"`
}

// MarkRead moves the read marker of a channel to lastReadID, capped at the
// channel's last message. The marker only moves forward unless force is
// set ("mark as unread"). A change emits channel.read.
func (s *Store) MarkRead(ctx context.Context, channelID, lastReadID int64, force bool) (ReadState, error) {
	var st ReadState
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		var err error
		st, err = markRead(ctx, tx, s.nowMs(), channelID, lastReadID, force)
		return err
	})
	return st, err
}

func markRead(ctx context.Context, tx *sql.Tx, now, channelID, lastReadID int64, force bool) (ReadState, error) {
	var current, last int64
	err := tx.QueryRowContext(ctx, `
		SELECT last_read_msg_id, COALESCE((SELECT MAX(id) FROM messages WHERE channel_id = c.id), 0)
		FROM channels c WHERE id = ?`, channelID).Scan(&current, &last)
	if errors.Is(err, sql.ErrNoRows) {
		return ReadState{}, fmt.Errorf("channel %d: %w", channelID, ErrNotFound)
	}
	if err != nil {
		return ReadState{}, err
	}
	target := min(max(lastReadID, 0), last)
	if !force {
		target = max(target, current)
	}
	st := ReadState{ChannelID: channelID, LastReadID: target, Changed: target != current}
	if st.Changed {
		if _, err := tx.ExecContext(ctx, "UPDATE channels SET last_read_msg_id = ? WHERE id = ?", target, channelID); err != nil {
			return ReadState{}, err
		}
	}
	if target > current {
		if err := planDismissals(ctx, tx, now, "channel_id = ? AND id > ? AND id <= ?", channelID, current, target); err != nil {
			return ReadState{}, err
		}
	}
	var level int
	if err := tx.QueryRowContext(ctx, `
		SELECT (SELECT COUNT(*) FROM messages WHERE channel_id = c.id AND id > c.last_read_msg_id), `+unreadLevelSQL+`
		FROM channels c WHERE c.id = ?`, channelID).Scan(&st.Unread, &level); err != nil {
		return ReadState{}, err
	}
	st.UnreadLevel = levelName(level)
	if st.Changed {
		if _, err := appendEvent(ctx, tx, now, EventChannelRead, st); err != nil {
			return ReadState{}, err
		}
	}
	return st, nil
}

// MarkAllRead moves every channel's marker to its last message, with one
// channel.read event per channel that changed.
func (s *Store) MarkAllRead(ctx context.Context) ([]ReadState, error) {
	var out []ReadState
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `
			SELECT id, COALESCE((SELECT MAX(id) FROM messages WHERE channel_id = c.id), 0) AS last
			FROM channels c WHERE last_read_msg_id < last`)
		if err != nil {
			return err
		}
		type target struct{ channel, last int64 }
		var targets []target
		for rows.Next() {
			var t target
			if err := rows.Scan(&t.channel, &t.last); err != nil {
				rows.Close()
				return err
			}
			targets = append(targets, t)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		now := s.nowMs()
		for _, t := range targets {
			st, err := markRead(ctx, tx, now, t.channel, t.last, false)
			if err != nil {
				return err
			}
			out = append(out, st)
		}
		return nil
	})
	return out, err
}

// --- retention ---

// EventRetention is how long the event log is kept. A client offline for
// longer reloads everything (resync_required).
const EventRetention = 30 * 24 * time.Hour

// PruneResult reports what Prune deleted.
type PruneResult struct {
	Messages int
	Events   int
}

// Prune applies the retention of each channel (days and count), with one
// channel.pruned event per channel, and purges old events. Retention always
// removes the oldest messages, so a prune is "every id up to up_to_id".
func (s *Store) Prune(ctx context.Context) (PruneResult, error) {
	var res PruneResult
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		now := s.now()
		rows, err := tx.QueryContext(ctx,
			"SELECT id, retention_days, retention_count FROM channels WHERE retention_days IS NOT NULL OR retention_count IS NOT NULL")
		if err != nil {
			return err
		}
		type rule struct {
			channel     int64
			days, count sql.NullInt64
		}
		var rules []rule
		for rows.Next() {
			var r rule
			if err := rows.Scan(&r.channel, &r.days, &r.count); err != nil {
				rows.Close()
				return err
			}
			rules = append(rules, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		for _, r := range rules {
			var upTo int64
			if r.days.Valid {
				cutoff := now.Add(-time.Duration(r.days.Int64) * 24 * time.Hour).UnixMilli()
				var id sql.NullInt64
				if err := tx.QueryRowContext(ctx,
					"SELECT MAX(id) FROM messages WHERE channel_id = ? AND created_at < ?", r.channel, cutoff).Scan(&id); err != nil {
					return err
				}
				upTo = max(upTo, id.Int64)
			}
			if r.count.Valid {
				var id sql.NullInt64
				err := tx.QueryRowContext(ctx,
					"SELECT id FROM messages WHERE channel_id = ? ORDER BY id DESC LIMIT 1 OFFSET ?", r.channel, r.count.Int64).Scan(&id)
				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					return err
				}
				upTo = max(upTo, id.Int64)
			}
			if upTo == 0 {
				continue
			}
			del, err := tx.ExecContext(ctx, "DELETE FROM messages WHERE channel_id = ? AND id <= ?", r.channel, upTo)
			if err != nil {
				return err
			}
			n, _ := del.RowsAffected()
			if n == 0 {
				continue
			}
			res.Messages += int(n)
			if _, err := appendEvent(ctx, tx, now.UnixMilli(), EventChannelPruned,
				map[string]any{"channel_id": r.channel, "up_to_id": upTo}); err != nil {
				return err
			}
		}

		if err := pruneDeliveries(ctx, tx, now); err != nil {
			return err
		}
		del, err := tx.ExecContext(ctx, "DELETE FROM events WHERE created_at < ?", now.Add(-EventRetention).UnixMilli())
		if err != nil {
			return err
		}
		n, _ := del.RowsAffected()
		res.Events = int(n)
		return nil
	})
	return res, err
}

// TimelineDay is one day of a channel's history: its date (in the
// client's time zone), how many messages it has and its first one.
type TimelineDay struct {
	Date    string `json:"date"`
	Count   int    `json:"count"`
	FirstID int64  `json:"first_id"`
}

// Timeline counts a channel's messages per day, oldest first, for the
// date scroller of the client. offsetMinutes is the client's UTC offset
// (+60 in Paris in winter): days are its days.
func (s *Store) Timeline(ctx context.Context, channelID int64, offsetMinutes int) ([]TimelineDay, error) {
	if _, err := s.ChannelByID(ctx, channelID); err != nil {
		return nil, err
	}
	const dayMs = 24 * 60 * 60 * 1000
	offset := int64(offsetMinutes) * 60 * 1000
	rows, err := s.db.QueryContext(ctx, `
		SELECT (created_at + ?) / ? AS d, COUNT(*), MIN(id)
		FROM messages WHERE channel_id = ? GROUP BY d ORDER BY d`, offset, dayMs, channelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TimelineDay{}
	for rows.Next() {
		var d int64
		var day TimelineDay
		if err := rows.Scan(&d, &day.Count, &day.FirstID); err != nil {
			return nil, err
		}
		day.Date = time.UnixMilli(d * dayMs).UTC().Format(time.DateOnly)
		out = append(out, day)
	}
	return out, rows.Err()
}
