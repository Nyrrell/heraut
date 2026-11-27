package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/nyrrell/heraut/internal/rhythm"
)

// Expectation is the rhythm declared for a channel (ThreadKey "") or one
// of its threads (see rhythm.Expect).
type Expectation struct {
	ChannelID int64  `json:"channel_id"`
	ThreadKey string `json:"thread_key"`
	Every     string `json:"every"`
	Grace     string `json:"grace"`
	// Declared in the applied file.
	Managed bool `json:"managed"`
	// The series' latest message, if any.
	LastMs *int64 `json:"last_at,omitempty"`
	// When the interval was declared (ms).
	SinceMs *int64 `json:"-"`
}

// Expectations lists every declaration.
func (s *Store) Expectations(ctx context.Context) ([]Expectation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT e.channel_id, e.thread_key, e.every, e.grace, e.applied IS NOT NULL, e.declared_at,
			CASE WHEN e.thread_key = ''
				THEN (SELECT MAX(created_at) FROM messages m WHERE m.channel_id = e.channel_id)
				ELSE (SELECT MAX(created_at) FROM messages m WHERE m.channel_id = e.channel_id AND m.thread_key = e.thread_key)
			END
		FROM expectations e ORDER BY e.channel_id, e.thread_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Expectation{}
	for rows.Next() {
		var e Expectation
		if err := rows.Scan(&e.ChannelID, &e.ThreadKey, &e.Every, &e.Grace, &e.Managed, &e.SinceMs, &e.LastMs); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SetExpectation changes a declaration from the app ("Ignorer", the
// settings). every "" and grace "": learned again.
func (s *Store) SetExpectation(ctx context.Context, channelID int64, threadKey, every, grace string) error {
	if err := rhythm.Valid(every, grace); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if len(threadKey) > 128 {
		return fmt.Errorf("%w: thread_key too long", ErrInvalid)
	}
	if _, err := s.ChannelByID(ctx, channelID); err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if every == "" && grace == "" {
			// Learned again. A row the file declared stays, blank: it
			// remembers what was applied.
			if _, err := tx.ExecContext(ctx, `
				DELETE FROM expectations WHERE channel_id = ? AND thread_key = ? AND applied IS NULL`,
				channelID, threadKey); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `
				UPDATE expectations SET every = '', grace = '' WHERE channel_id = ? AND thread_key = ?`,
				channelID, threadKey)
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO expectations (channel_id, thread_key, every, grace, declared_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (channel_id, thread_key) DO UPDATE SET every = excluded.every, grace = excluded.grace,
				declared_at = CASE WHEN every = excluded.every THEN declared_at ELSE excluded.declared_at END`,
			channelID, threadKey, every, grace, s.now().UnixMilli())
		return err
	})
}

// ApplyExpectations sets what the applied file declares for a channel
// (thread key "" for the channel itself). A value follows the file only
// when the file changed it since the last apply; a declaration the file
// dropped is dropped (learned again); the app's own ones stay.
// It returns the keys it changed, sorted.
func (s *Store) ApplyExpectations(ctx context.Context, channelID int64, declared map[string]rhythm.Expect) ([]string, error) {
	for key, e := range declared {
		if err := rhythm.Valid(e.Every, e.Grace); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		if len(key) > 128 {
			return nil, fmt.Errorf("%w: thread key too long", ErrInvalid)
		}
	}
	var changed []string
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		changed = nil
		rows, err := tx.QueryContext(ctx,
			"SELECT thread_key, applied FROM expectations WHERE channel_id = ? AND applied IS NOT NULL", channelID)
		if err != nil {
			return err
		}
		applied := map[string]string{}
		for rows.Next() {
			var k, a string
			if err := rows.Scan(&k, &a); err != nil {
				rows.Close()
				return err
			}
			applied[k] = a
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for key := range applied {
			if _, ok := declared[key]; !ok {
				if _, err := tx.ExecContext(ctx,
					"DELETE FROM expectations WHERE channel_id = ? AND thread_key = ?", channelID, key); err != nil {
					return err
				}
				changed = append(changed, key)
			}
		}
		for key, e := range declared {
			raw, _ := json.Marshal(map[string]string{"every": e.Every, "grace": e.Grace})
			if prev, ok := applied[key]; ok && prev == string(raw) {
				continue // unchanged in the file: the app's value holds
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO expectations (channel_id, thread_key, every, grace, applied, declared_at) VALUES (?, ?, ?, ?, ?, ?)
				ON CONFLICT (channel_id, thread_key) DO UPDATE SET
					every = excluded.every, grace = excluded.grace, applied = excluded.applied,
					declared_at = CASE WHEN every = excluded.every THEN declared_at ELSE excluded.declared_at END`,
				channelID, key, e.Every, e.Grace, string(raw), s.now().UnixMilli()); err != nil {
				return err
			}
			changed = append(changed, key)
		}
		return nil
	})
	slices.Sort(changed)
	return changed, err
}

// ReleaseExpectations keeps a channel's rhythms but forgets they came from
// the file (a channel the file no longer declares).
func (s *Store) ReleaseExpectations(ctx context.Context, channelID int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE expectations SET applied = NULL WHERE channel_id = ?", channelID)
	return err
}
