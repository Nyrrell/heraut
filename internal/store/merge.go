package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// MergePlan is what merging a channel into another moves or blocks.
type MergePlan struct {
	From, Into Channel
	Messages   int // messages moved, their date kept
	// Unread is how many of them will be unread in the target.
	Unread int
	// Revoked tokens whose default channel moves to the target.
	Revoked []string
	// Blocking lists the active tokens that still send to the source (by
	// default or as an allowed channel): the merge is refused until they
	// are moved or revoked.
	Blocking []string
}

// PlanMerge tells what MergeChannel would do.
func (s *Store) PlanMerge(ctx context.Context, fromID, intoID int64) (MergePlan, error) {
	var p MergePlan
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		p, _, err = planMerge(ctx, tx, fromID, intoID)
		return err
	})
	return p, err
}

// MergeChannel moves every message of a channel into another, keeping
// their date, then deletes it. It is refused while an active token sends
// to the source, and for a source declared in an applied file.
func (s *Store) MergeChannel(ctx context.Context, fromID, intoID int64) (MergePlan, error) {
	var p MergePlan
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		var marker int64
		var err error
		if p, marker, err = planMerge(ctx, tx, fromID, intoID); err != nil {
			return err
		}
		if len(p.Blocking) > 0 {
			return fmt.Errorf("channel %q still receives from active token(s) %s: move or revoke them first: %w",
				p.From.Slug, strings.Join(p.Blocking, ", "), ErrInUse)
		}
		if p.From.Managed {
			return fmt.Errorf("channel %q is declared in an applied file: remove it from the file first: %w", p.From.Slug, ErrInUse)
		}
		for _, q := range []string{
			"UPDATE messages SET channel_id = ? WHERE channel_id = ?",
			"UPDATE ingest_tokens SET default_channel_id = ? WHERE default_channel_id = ? AND revoked_at IS NOT NULL",
		} {
			if _, err := tx.ExecContext(ctx, q, intoID, fromID); err != nil {
				return err
			}
		}
		// Revoked tokens may still list the source among their allowed channels.
		if _, err := tx.ExecContext(ctx, `
			UPDATE ingest_tokens
			SET allowed_channels = (SELECT json_group_array(value) FROM json_each(allowed_channels) WHERE value IS NOT ?)
			WHERE EXISTS (SELECT 1 FROM json_each(allowed_channels) WHERE value IS ?)`, fromID, fromID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE channels SET last_read_msg_id = ? WHERE id = ?", marker, intoID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM channels WHERE id = ?", fromID); err != nil {
			return err
		}
		now := s.nowMs()
		// merged_into: clients reload the target; older ones just drop the source.
		if _, err := appendEvent(ctx, tx, now, EventChannelDeleted,
			map[string]any{"channel_id": fromID, "merged_into": intoID}); err != nil {
			return err
		}
		return audit(ctx, tx, now, "channel.merged",
			fmt.Sprintf("from=%d slug=%s into=%d slug=%s messages=%d", fromID, p.From.Slug, intoID, p.Into.Slug, p.Messages))
	})
	return p, err
}

// planMerge also returns the target's read marker after the merge: kept
// if the target has unread messages, else raised to the source's, so that
// what was read in either stays read.
func planMerge(ctx context.Context, tx *sql.Tx, fromID, intoID int64) (MergePlan, int64, error) {
	var p MergePlan
	if fromID == intoID {
		return p, 0, fmt.Errorf("%w: a channel cannot be merged into itself", ErrInvalid)
	}
	var err error
	if p.From, err = channelTx(ctx, tx, fromID); err != nil {
		return p, 0, err
	}
	if p.Into, err = channelTx(ctx, tx, intoID); err != nil {
		return p, 0, err
	}
	var fromRead, intoRead, intoUnread int64
	if err := tx.QueryRowContext(ctx, `
		SELECT (SELECT last_read_msg_id FROM channels WHERE id = ?),
		       (SELECT last_read_msg_id FROM channels WHERE id = ?),
		       (SELECT COUNT(*) FROM messages WHERE channel_id = ? AND id > (SELECT last_read_msg_id FROM channels WHERE id = ?)),
		       (SELECT COUNT(*) FROM messages WHERE channel_id = ?)`,
		fromID, intoID, intoID, intoID, fromID).Scan(&fromRead, &intoRead, &intoUnread, &p.Messages); err != nil {
		return p, 0, err
	}
	marker := intoRead
	if intoUnread == 0 {
		marker = max(intoRead, fromRead)
	}
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM messages WHERE channel_id = ? AND id > ?",
		fromID, marker).Scan(&p.Unread); err != nil {
		return p, 0, err
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT name, prefix, revoked_at IS NOT NULL, default_channel_id = ? FROM ingest_tokens
		WHERE default_channel_id = ? OR EXISTS (SELECT 1 FROM json_each(allowed_channels) WHERE value IS ?)
		ORDER BY id`, fromID, fromID, fromID)
	if err != nil {
		return p, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, prefix string
		var revoked, isDefault bool
		if err := rows.Scan(&name, &prefix, &revoked, &isDefault); err != nil {
			return p, 0, err
		}
		label := fmt.Sprintf("%q (%s)", name, prefix)
		switch {
		case !revoked:
			p.Blocking = append(p.Blocking, label)
		case isDefault:
			p.Revoked = append(p.Revoked, label)
		}
	}
	return p, marker, rows.Err()
}

func channelTx(ctx context.Context, tx *sql.Tx, id int64) (Channel, error) {
	ch, err := scanChannel(tx.QueryRowContext(ctx, "SELECT "+channelColumns+" FROM channels WHERE id = ?", id))
	if err == sql.ErrNoRows {
		return Channel{}, fmt.Errorf("channel %d: %w", id, ErrNotFound)
	}
	return ch, err
}
