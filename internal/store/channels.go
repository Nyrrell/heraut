package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Notification modes of a channel (and, later, of a device for a channel).
const (
	ModeNormal = "normal"
	ModeSilent = "silent"
	ModeMute   = "mute"
)

// slugPattern is what scripts type: lowercase letters, digits and dashes.
var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

const maxNameLen = 100

// Category groups channels in the sidebar.
type Category struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	Managed  bool   `json:"managed"` // declared in an applied file: read-only
}

// Channel is a thematic stream of messages.
type Channel struct {
	ID             int64     `json:"id"`
	Slug           string    `json:"slug"`
	Name           string    `json:"name"`
	CategoryID     *int64    `json:"category_id"`
	Icon           string    `json:"icon,omitempty"`
	Color          *int      `json:"color"` // 0xRRGGBB
	Position       int       `json:"position"`
	DefaultMode    string    `json:"default_mode"`
	RetentionDays  *int      `json:"retention_days"`
	RetentionCount *int      `json:"retention_count"`
	Managed        bool      `json:"managed"` // declared in an applied file: read-only
	CreatedAt      time.Time `json:"-"`
	// GotifyAppID is the application id the Gotify API shows. It is set
	// for channels imported from Gotify; otherwise the channel id is used.
	GotifyAppID *int64 `json:"-"`
}

// AppID returns the id of the channel as a Gotify application.
func (c Channel) AppID() int64 {
	if c.GotifyAppID != nil {
		return *c.GotifyAppID
	}
	return c.ID
}

// NewChannel holds the fields set when a channel is created.
type NewChannel struct {
	Slug           string
	Name           string
	CategoryID     *int64
	Icon           string
	Color          *int
	Position       int
	DefaultMode    string // empty means ModeNormal
	RetentionDays  *int
	RetentionCount *int
}

func validName(field, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: %s is required", ErrInvalid, field)
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		return fmt.Errorf("%w: %s is longer than %d characters", ErrInvalid, field, maxNameLen)
	}
	return nil
}

// ValidSlug reports whether s can be used as a channel slug.
func ValidSlug(s string) bool {
	return slugPattern.MatchString(s)
}

// ParseColor accepts "#2ecc71", "2ecc71" or "0x2ecc71".
func ParseColor(s string) (int, error) {
	hex := strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(s), "#"), "0x")
	if len(hex) != 6 {
		return 0, fmt.Errorf("%w: color %q must be #RRGGBB", ErrInvalid, s)
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, fmt.Errorf("%w: color %q must be #RRGGBB", ErrInvalid, s)
	}
	return int(v), nil
}

// FormatColor is the inverse of ParseColor.
func FormatColor(c int) string {
	return fmt.Sprintf("#%06x", c)
}

// CreateCategory adds a category. Names are unique.
func (s *Store) CreateCategory(ctx context.Context, name string, position int) (Category, error) {
	name = strings.TrimSpace(name)
	if err := validName("category name", name); err != nil {
		return Category{}, err
	}
	c := Category{Name: name, Position: position}
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		now := s.nowMs()
		res, err := tx.ExecContext(ctx,
			"INSERT INTO categories (name, position, created_at) VALUES (?, ?, ?)", name, position, now)
		if isUniqueViolation(err) {
			return fmt.Errorf("category %q: %w", name, ErrConflict)
		}
		if err != nil {
			return err
		}
		if c.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		if _, err := appendEvent(ctx, tx, now, EventCategoryCreated, map[string]any{"category": c}); err != nil {
			return err
		}
		return audit(ctx, tx, now, "category.created", fmt.Sprintf("id=%d name=%q", c.ID, name))
	})
	return c, err
}

// Categories lists categories in display order.
func (s *Store) Categories(ctx context.Context) ([]Category, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, position, managed FROM categories ORDER BY position, name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Position, &c.Managed); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CategoryByName finds a category by its exact name.
func (s *Store) CategoryByName(ctx context.Context, name string) (Category, error) {
	var c Category
	err := s.db.QueryRowContext(ctx,
		"SELECT id, name, position, managed FROM categories WHERE name = ?", strings.TrimSpace(name)).
		Scan(&c.ID, &c.Name, &c.Position, &c.Managed)
	if errors.Is(err, sql.ErrNoRows) {
		return Category{}, fmt.Errorf("category %q: %w", name, ErrNotFound)
	}
	return c, err
}

// DeleteCategory removes a category. Its channels become uncategorised.
func (s *Store) DeleteCategory(ctx context.Context, id int64) error {
	return s.inEventTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM categories WHERE id = ?", id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("category %d: %w", id, ErrNotFound)
		}
		if _, err := appendEvent(ctx, tx, s.nowMs(), EventCategoryDeleted, map[string]any{"category_id": id}); err != nil {
			return err
		}
		return audit(ctx, tx, s.nowMs(), "category.deleted", fmt.Sprintf("id=%d", id))
	})
}

func (nc *NewChannel) validate() error {
	nc.Name = strings.TrimSpace(nc.Name)
	if !ValidSlug(nc.Slug) {
		return fmt.Errorf("%w: slug %q must be 1-64 lowercase letters, digits or dashes, not starting with a dash", ErrInvalid, nc.Slug)
	}
	if err := validName("channel name", nc.Name); err != nil {
		return err
	}
	if nc.DefaultMode == "" {
		nc.DefaultMode = ModeNormal
	}
	switch nc.DefaultMode {
	case ModeNormal, ModeSilent, ModeMute:
	default:
		return fmt.Errorf("%w: mode %q must be normal, silent or mute", ErrInvalid, nc.DefaultMode)
	}
	if nc.Color != nil && (*nc.Color < 0 || *nc.Color > 0xFFFFFF) {
		return fmt.Errorf("%w: color out of range", ErrInvalid)
	}
	if nc.RetentionDays != nil && *nc.RetentionDays <= 0 {
		return fmt.Errorf("%w: retention days must be positive", ErrInvalid)
	}
	if nc.RetentionCount != nil && *nc.RetentionCount <= 0 {
		return fmt.Errorf("%w: retention count must be positive", ErrInvalid)
	}
	if utf8.RuneCountInString(nc.Icon) > 32 {
		return fmt.Errorf("%w: icon is longer than 32 characters", ErrInvalid)
	}
	return nil
}

// CreateChannel adds a channel. Slugs are unique.
func (s *Store) CreateChannel(ctx context.Context, nc NewChannel) (Channel, error) {
	if err := nc.validate(); err != nil {
		return Channel{}, err
	}
	now := s.now()
	ch := Channel{
		Slug: nc.Slug, Name: nc.Name, CategoryID: nc.CategoryID, Icon: nc.Icon,
		Color: nc.Color, Position: nc.Position, DefaultMode: nc.DefaultMode,
		RetentionDays: nc.RetentionDays, RetentionCount: nc.RetentionCount,
		CreatedAt: time.UnixMilli(now.UnixMilli()),
	}
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO channels (slug, name, category_id, icon, color, position, default_mode,
			                      retention_days, retention_count, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			nc.Slug, nc.Name, nc.CategoryID, nullString(nc.Icon), nc.Color, nc.Position, nc.DefaultMode,
			nc.RetentionDays, nc.RetentionCount, now.UnixMilli())
		switch {
		case isUniqueViolation(err):
			return fmt.Errorf("channel %q: %w", nc.Slug, ErrConflict)
		case isForeignKeyViolation(err):
			return fmt.Errorf("category %d: %w", *nc.CategoryID, ErrNotFound)
		case err != nil:
			return err
		}
		if ch.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		if _, err := appendEvent(ctx, tx, now.UnixMilli(), EventChannelCreated, map[string]any{"channel": ch}); err != nil {
			return err
		}
		return audit(ctx, tx, now.UnixMilli(), "channel.created", fmt.Sprintf("id=%d slug=%s", ch.ID, ch.Slug))
	})
	return ch, err
}

const channelColumns = `id, slug, name, category_id, COALESCE(icon, ''), color, position,
	default_mode, retention_days, retention_count, created_at, gotify_app_id, managed`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanChannel(r rowScanner) (Channel, error) {
	var (
		ch                 Channel
		category           sql.NullInt64
		color, days, count sql.NullInt64
		createdAt          int64
		gotifyApp          sql.NullInt64
	)
	if err := r.Scan(&ch.ID, &ch.Slug, &ch.Name, &category, &ch.Icon, &color, &ch.Position,
		&ch.DefaultMode, &days, &count, &createdAt, &gotifyApp, &ch.Managed); err != nil {
		return Channel{}, err
	}
	if gotifyApp.Valid {
		ch.GotifyAppID = &gotifyApp.Int64
	}
	if category.Valid {
		ch.CategoryID = &category.Int64
	}
	ch.Color = nullInt(color)
	ch.RetentionDays = nullInt(days)
	ch.RetentionCount = nullInt(count)
	ch.CreatedAt = time.UnixMilli(createdAt)
	return ch, nil
}

func nullInt(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	i := int(v.Int64)
	return &i
}

// Channels lists channels in display order.
func (s *Store) Channels(ctx context.Context) ([]Channel, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+channelColumns+" FROM channels ORDER BY position, slug")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Channel
	for rows.Next() {
		ch, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ch)
	}
	return out, rows.Err()
}

// ChannelBySlug finds a channel by slug.
func (s *Store) ChannelBySlug(ctx context.Context, slug string) (Channel, error) {
	ch, err := scanChannel(s.db.QueryRowContext(ctx, "SELECT "+channelColumns+" FROM channels WHERE slug = ?", slug))
	if errors.Is(err, sql.ErrNoRows) {
		return Channel{}, fmt.Errorf("channel %q: %w", slug, ErrNotFound)
	}
	return ch, err
}

// ChannelByAppID finds a channel by its Gotify application id.
func (s *Store) ChannelByAppID(ctx context.Context, appID int64) (Channel, error) {
	ch, err := scanChannel(s.db.QueryRowContext(ctx,
		"SELECT "+channelColumns+" FROM channels WHERE COALESCE(gotify_app_id, id) = ?", appID))
	if errors.Is(err, sql.ErrNoRows) {
		return Channel{}, fmt.Errorf("application %d: %w", appID, ErrNotFound)
	}
	return ch, err
}

// ChannelByID finds a channel by id.
func (s *Store) ChannelByID(ctx context.Context, id int64) (Channel, error) {
	ch, err := scanChannel(s.db.QueryRowContext(ctx, "SELECT "+channelColumns+" FROM channels WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Channel{}, fmt.Errorf("channel %d: %w", id, ErrNotFound)
	}
	return ch, err
}

// DeleteChannel removes a channel. It is refused while an ingest token,
// even a revoked one, still uses it as its default channel: the token must
// be moved or deleted first, so that no script silently loses its target.
func (s *Store) DeleteChannel(ctx context.Context, id int64) error {
	return s.inEventTx(ctx, func(tx *sql.Tx) error {
		var tokens int
		if err := tx.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM ingest_tokens WHERE default_channel_id = ?", id).Scan(&tokens); err != nil {
			return err
		}
		if tokens > 0 {
			return fmt.Errorf("channel %d is the default channel of %d token(s): %w", id, tokens, ErrInUse)
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM channels WHERE id = ?", id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("channel %d: %w", id, ErrNotFound)
		}
		// Drop the channel from the override lists, so that a channel
		// created later with the same rowid is not allowed by accident.
		if _, err := tx.ExecContext(ctx, `
			UPDATE ingest_tokens
			SET allowed_channels = (SELECT json_group_array(value) FROM json_each(allowed_channels) WHERE value IS NOT ?)
			WHERE EXISTS (SELECT 1 FROM json_each(allowed_channels) WHERE value IS ?)`, id, id); err != nil {
			return err
		}
		if _, err := appendEvent(ctx, tx, s.nowMs(), EventChannelDeleted, map[string]any{"channel_id": id}); err != nil {
			return err
		}
		return audit(ctx, tx, s.nowMs(), "channel.deleted", fmt.Sprintf("id=%d", id))
	})
}
