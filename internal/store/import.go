package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// ImportedMessage is a message brought from another server (Gotify) with
// its original date.
type ImportedMessage struct {
	Priority      string
	Title         string
	Content       string
	ContentFormat string // empty means FormatMarkdown
	ClickURL      string
	Embeds        json.RawMessage // empty: none
	Extras        json.RawMessage
	// Blobs are the images the embeds point to (already added with
	// AddBlob), as in NewMessage.
	Blobs []string
	// DedupeKey makes the import idempotent ("gotify:<id>"): a message
	// whose key is already stored for the token is skipped.
	DedupeKey string
	CreatedAt time.Time
}

// ImportMessages stores old messages in a channel, in one transaction.
// Unlike CreateMessage, it sends no notification and writes no
// message.created event (clients see the history at their next load),
// and it moves the read marker past the imported messages, so that years
// of history do not show as unread. It returns the number of messages
// inserted.
func (s *Store) ImportMessages(ctx context.Context, channelID, tokenID int64, msgs []ImportedMessage) (int, error) {
	for i := range msgs {
		nm := NewMessage{Priority: msgs[i].Priority, ContentFormat: msgs[i].ContentFormat,
			Embeds: msgs[i].Embeds, Extras: msgs[i].Extras}
		if err := nm.validate(); err != nil {
			return 0, fmt.Errorf("message %q: %w", msgs[i].DedupeKey, err)
		}
		msgs[i].ContentFormat, msgs[i].Embeds, msgs[i].Extras = nm.ContentFormat, nm.Embeds, nm.Extras
	}
	inserted := 0
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT OR IGNORE INTO messages (channel_id, token_id, priority, title, content, content_format,
			                                embeds, click_url, extras, dedupe_key, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		var last int64
		for _, m := range msgs {
			res, err := stmt.ExecContext(ctx, channelID, tokenID, m.Priority, nullString(m.Title),
				nullString(m.Content), m.ContentFormat, string(m.Embeds), nullString(m.ClickURL), string(m.Extras),
				nullString(m.DedupeKey), m.CreatedAt.UnixMilli())
			if isForeignKeyViolation(err) {
				return fmt.Errorf("channel %d or token %d: %w", channelID, tokenID, ErrNotFound)
			}
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 1 {
				inserted++
				if last, err = res.LastInsertId(); err != nil {
					return err
				}
				if err := linkBlobs(ctx, tx, last, m.Blobs); err != nil {
					return err
				}
			}
		}
		if inserted == 0 {
			return nil
		}
		if _, err := markRead(ctx, tx, s.nowMs(), channelID, last, false); err != nil {
			return err
		}
		return audit(ctx, tx, s.nowMs(), "messages.imported",
			fmt.Sprintf("channel=%d token=%d count=%d", channelID, tokenID, inserted))
	})
	return inserted, err
}

// DedupeKeys returns the dedupe keys already used by a token's messages
// (an import skips those messages without downloading their images).
func (s *Store) DedupeKeys(ctx context.Context, tokenID int64) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT dedupe_key FROM messages WHERE token_id = ? AND dedupe_key IS NOT NULL", tokenID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		keys[k] = true
	}
	return keys, rows.Err()
}
