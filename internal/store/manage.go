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

// UpdateCategory renames a category, changes its icon, or moves it.
func (s *Store) UpdateCategory(ctx context.Context, id int64, f CategoryFields) (Category, error) {
	if err := f.validate(); err != nil {
		return Category{}, err
	}
	name := f.Name
	c := Category{ID: id, Name: name, Icon: f.Icon, Position: f.Position}
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "UPDATE categories SET name = ?, icon = ?, position = ? WHERE id = ?",
			name, nullString(f.Icon), f.Position, id)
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

// Placement is one row of the sidebar's top level: a category (with its
// channels) or a channel without a category. Exactly one is set.
type Placement struct {
	Category int64 `json:"category,omitempty"`
	Channel  int64 `json:"channel,omitempty"`
}

// Arrange puts the top level of the sidebar in this order: categories and
// channels without a category share one sequence, their positions become
// 0, 1, 2… The list must hold every category and every channel without a
// category, once; a channel listed from a category leaves it (moved out in
// the sidebar). Items declared in a file can be arranged too.
func (s *Store) Arrange(ctx context.Context, items []Placement) error {
	seenCat, seenCh := map[int64]bool{}, map[int64]bool{}
	for _, it := range items {
		switch {
		case (it.Category == 0) == (it.Channel == 0):
			return fmt.Errorf("%w: each item is a category or a channel", ErrInvalid)
		case it.Category != 0 && seenCat[it.Category]:
			return fmt.Errorf("%w: category %d listed twice", ErrInvalid, it.Category)
		case it.Channel != 0 && seenCh[it.Channel]:
			return fmt.Errorf("%w: channel %d listed twice", ErrInvalid, it.Channel)
		}
		seenCat[it.Category] = it.Category != 0
		seenCh[it.Channel] = it.Channel != 0
	}
	return s.inEventTx(ctx, func(tx *sql.Tx) error {
		now := s.nowMs()
		for pos, it := range items {
			if it.Category != 0 {
				c, err := scanCategory(tx.QueryRowContext(ctx, "SELECT "+categoryColumns+" FROM categories WHERE id = ?", it.Category))
				if errors.Is(err, sql.ErrNoRows) {
					return fmt.Errorf("category %d: %w", it.Category, ErrNotFound)
				}
				if err != nil {
					return err
				}
				if c.Position == pos {
					continue
				}
				if _, err := tx.ExecContext(ctx, "UPDATE categories SET position = ? WHERE id = ?", pos, c.ID); err != nil {
					return err
				}
				c.Position = pos
				if _, err := appendEvent(ctx, tx, now, EventCategoryUpdated, map[string]any{"category": c}); err != nil {
					return err
				}
				continue
			}
			ch, err := scanChannel(tx.QueryRowContext(ctx, "SELECT "+channelColumns+" FROM channels WHERE id = ?", it.Channel))
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("channel %d: %w", it.Channel, ErrNotFound)
			}
			if err != nil {
				return err
			}
			if ch.CategoryID == nil && ch.Position == pos {
				continue
			}
			if _, err := tx.ExecContext(ctx, "UPDATE channels SET category_id = NULL, position = ? WHERE id = ?", pos, ch.ID); err != nil {
				return err
			}
			ch.CategoryID, ch.Position = nil, pos
			if _, err := appendEvent(ctx, tx, now, EventChannelUpdated, map[string]any{"channel": ch}); err != nil {
				return err
			}
		}
		// Everything at the top level is listed (checked after the moves:
		// a channel taken out of a category counts).
		var cats, loose int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM categories").Scan(&cats); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM channels WHERE category_id IS NULL").Scan(&loose); err != nil {
			return err
		}
		if cats+loose != len(items) {
			return fmt.Errorf("%w: %d items listed, %d categories and %d channels without one exist",
				ErrInvalid, len(items), cats, loose)
		}
		return audit(ctx, tx, now, "sidebar.arranged", fmt.Sprintf("items=%v", items))
	})
}

// ArrangeChannels puts channels in a category, in this order: their
// positions become 0, 1, 2… Moving a channel in the sidebar sends the
// whole list of its new category (out of any category, it is Arrange).
// Channels declared in a file can be arranged too.
func (s *Store) ArrangeChannels(ctx context.Context, categoryID *int64, ids []int64) error {
	if categoryID == nil {
		return fmt.Errorf("%w: channels without a category are arranged with the categories", ErrInvalid)
	}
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
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM categories WHERE id = ?", *categoryID).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("category %d: %w", *categoryID, ErrNotFound)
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
		return audit(ctx, tx, now, "channels.arranged", fmt.Sprintf("category=%d channels=%v", *categoryID, ids))
	})
}
