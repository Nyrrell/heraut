package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// Changes made from the web client (step 7). Creation and deletion live
// next to their types; these are the updates.

// UpdateCategory renames or moves a category.
func (s *Store) UpdateCategory(ctx context.Context, id int64, name string, position int) (Category, error) {
	name = strings.TrimSpace(name)
	if err := validName("category name", name); err != nil {
		return Category{}, err
	}
	c := Category{ID: id, Name: name, Position: position}
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "UPDATE categories SET name = ?, position = ? WHERE id = ?", name, position, id)
		if isUniqueViolation(err) {
			return fmt.Errorf("category %q: %w", name, ErrConflict)
		}
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("category %d: %w", id, ErrNotFound)
		}
		if err := tx.QueryRowContext(ctx, "SELECT managed FROM categories WHERE id = ?", id).Scan(&c.Managed); err != nil {
			return err
		}
		now := s.nowMs()
		if _, err := appendEvent(ctx, tx, now, EventCategoryUpdated, map[string]any{"category": c}); err != nil {
			return err
		}
		return audit(ctx, tx, now, "category.updated", fmt.Sprintf("id=%d name=%q", id, name))
	})
	return c, err
}

// UpdateChannel replaces every editable field of a channel. Changing the
// slug breaks the scripts that name it: the client warns before.
func (s *Store) UpdateChannel(ctx context.Context, id int64, nc NewChannel) (Channel, error) {
	if err := nc.validate(); err != nil {
		return Channel{}, err
	}
	var ch Channel
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE channels SET slug = ?, name = ?, category_id = ?, icon = ?, color = ?, position = ?,
			                    default_mode = ?, retention_days = ?, retention_count = ?
			WHERE id = ?`,
			nc.Slug, nc.Name, nc.CategoryID, nullString(nc.Icon), nc.Color, nc.Position, nc.DefaultMode,
			nc.RetentionDays, nc.RetentionCount, id)
		switch {
		case isUniqueViolation(err):
			return fmt.Errorf("channel %q: %w", nc.Slug, ErrConflict)
		case isForeignKeyViolation(err):
			return fmt.Errorf("category %d: %w", *nc.CategoryID, ErrNotFound)
		case err != nil:
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("channel %d: %w", id, ErrNotFound)
		}
		if ch, err = scanChannel(tx.QueryRowContext(ctx, "SELECT "+channelColumns+" FROM channels WHERE id = ?", id)); err != nil {
			return err
		}
		now := s.nowMs()
		if _, err := appendEvent(ctx, tx, now, EventChannelUpdated, map[string]any{"channel": ch}); err != nil {
			return err
		}
		return audit(ctx, tx, now, "channel.updated", fmt.Sprintf("id=%d slug=%s", id, ch.Slug))
	})
	return ch, err
}

// TokenUpdate holds what can change on a token. The kind and the secret
// never change: a new secret is a new token.
type TokenUpdate struct {
	Name             string
	DefaultChannelID int64
	Allowed          AllowList
	RatePerMin       int
	Defaults         TokenDefaults
}

// UpdateToken changes a token's name, channels or rate. Revoked tokens
// can be changed too (to free a channel before deleting it).
func (s *Store) UpdateToken(ctx context.Context, id int64, u TokenUpdate) (IngestToken, error) {
	u.Name = strings.TrimSpace(u.Name)
	if err := validName("token name", u.Name); err != nil {
		return IngestToken{}, err
	}
	if u.RatePerMin <= 0 {
		return IngestToken{}, fmt.Errorf("%w: rate must be positive", ErrInvalid)
	}
	if err := u.Defaults.validate(); err != nil {
		return IngestToken{}, err
	}
	var t IngestToken
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := channelsExist(ctx, tx, append([]int64{u.DefaultChannelID}, u.Allowed.IDs...)); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
			UPDATE ingest_tokens SET name = ?, default_channel_id = ?, allowed_channels = ?, rate_per_min = ?,
			       default_sender = ?, default_avatar = ?, default_priority = ?, default_tone = ?
			WHERE id = ?`, u.Name, u.DefaultChannelID, u.Allowed.encode(), u.RatePerMin,
			nullString(u.Defaults.Sender), nullString(u.Defaults.Avatar),
			nullString(u.Defaults.Priority), nullString(u.Defaults.Tone), id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("token %d: %w", id, ErrNotFound)
		}
		if t, err = scanToken(tx.QueryRowContext(ctx, "SELECT "+tokenColumns+" FROM ingest_tokens WHERE id = ?", id)); err != nil {
			return err
		}
		return audit(ctx, tx, s.nowMs(), "token.updated", fmt.Sprintf("id=%d name=%q", id, u.Name))
	})
	return t, err
}

func channelsExist(ctx context.Context, tx *sql.Tx, ids []int64) error {
	for _, id := range ids {
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM channels WHERE id = ?)", id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("channel %d: %w", id, ErrNotFound)
		}
	}
	return nil
}

// TokenByID finds a token by id.
func (s *Store) TokenByID(ctx context.Context, id int64) (IngestToken, error) {
	return s.tokenWhere(ctx, fmt.Sprint(id), "id = ?", id)
}

// RenameDevice changes the name shown for a device.
func (s *Store) RenameDevice(ctx context.Context, id int64, name string) error {
	name = strings.TrimSpace(name)
	if err := validName("device name", name); err != nil {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "UPDATE devices SET name = ? WHERE id = ?", name, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("device %d: %w", id, ErrNotFound)
		}
		return audit(ctx, tx, s.nowMs(), "device.renamed", fmt.Sprintf("device=%d name=%q", id, name))
	})
}

// ArrangeCategories puts the categories in this order: their positions
// become 0, 1, 2… The list must hold every category, once. Categories
// declared in a file can be arranged too.
func (s *Store) ArrangeCategories(ctx context.Context, ids []int64) error {
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			return fmt.Errorf("%w: category %d listed twice", ErrInvalid, id)
		}
		seen[id] = true
	}
	return s.inEventTx(ctx, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM categories").Scan(&n); err != nil {
			return err
		}
		now := s.nowMs()
		for pos, id := range ids {
			var c Category
			err := tx.QueryRowContext(ctx, "SELECT id, name, position, managed FROM categories WHERE id = ?", id).
				Scan(&c.ID, &c.Name, &c.Position, &c.Managed)
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("category %d: %w", id, ErrNotFound)
			}
			if err != nil {
				return err
			}
			if c.Position == pos {
				continue
			}
			if _, err := tx.ExecContext(ctx, "UPDATE categories SET position = ? WHERE id = ?", pos, id); err != nil {
				return err
			}
			c.Position = pos
			if _, err := appendEvent(ctx, tx, now, EventCategoryUpdated, map[string]any{"category": c}); err != nil {
				return err
			}
		}
		if len(ids) != n {
			return fmt.Errorf("%w: %d categories listed, %d exist", ErrInvalid, len(ids), n)
		}
		return audit(ctx, tx, now, "categories.arranged", fmt.Sprintf("categories=%v", ids))
	})
}

// ArrangeChannels puts channels in a category (nil: none), in this order:
// their positions become 0, 1, 2… Moving a channel in the sidebar sends
// the whole list of its new category. Channels declared in a file can be
// arranged too.
func (s *Store) ArrangeChannels(ctx context.Context, categoryID *int64, ids []int64) error {
	if len(ids) == 0 {
		return fmt.Errorf("%w: no channels", ErrInvalid)
	}
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			return fmt.Errorf("%w: channel %d listed twice", ErrInvalid, id)
		}
		seen[id] = true
	}
	return s.inEventTx(ctx, func(tx *sql.Tx) error {
		if categoryID != nil {
			var n int
			if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM categories WHERE id = ?", *categoryID).Scan(&n); err != nil {
				return err
			}
			if n == 0 {
				return fmt.Errorf("category %d: %w", *categoryID, ErrNotFound)
			}
		}
		now := s.nowMs()
		for pos, id := range ids {
			res, err := tx.ExecContext(ctx, `
				UPDATE channels SET category_id = ?, position = ?
				WHERE id = ? AND (category_id IS NOT ? OR position <> ?)`,
				categoryID, pos, id, categoryID, pos)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				var exists int
				if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM channels WHERE id = ?", id).Scan(&exists); err != nil {
					return err
				}
				if exists == 0 {
					return fmt.Errorf("channel %d: %w", id, ErrNotFound)
				}
				continue // already there
			}
			ch, err := scanChannel(tx.QueryRowContext(ctx, "SELECT "+channelColumns+" FROM channels WHERE id = ?", id))
			if err != nil {
				return err
			}
			if _, err := appendEvent(ctx, tx, now, EventChannelUpdated, map[string]any{"channel": ch}); err != nil {
				return err
			}
		}
		cat := "none"
		if categoryID != nil {
			cat = fmt.Sprint(*categoryID)
		}
		return audit(ctx, tx, now, "channels.arranged", fmt.Sprintf("category=%s channels=%v", cat, ids))
	})
}
