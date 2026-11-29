package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Icon kinds.
const (
	IconPath  = "path"  // the "d" of a 24x24 monochrome SVG path
	IconImage = "image" // a PNG file
)

// Icon is a downloaded icon of a public set (package icons).
type Icon struct {
	Ref       string
	Kind      string
	Data      []byte
	FetchedAt time.Time
}

// PutIcon records an icon, replacing a previous download of the same ref.
func (s *Store) PutIcon(ctx context.Context, ic Icon) error {
	if ic.Kind != IconPath && ic.Kind != IconImage {
		return fmt.Errorf("%w: icon kind %q", ErrInvalid, ic.Kind)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO icons (ref, kind, data, fetched_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (ref) DO UPDATE SET kind = excluded.kind, data = excluded.data, fetched_at = excluded.fetched_at`,
		ic.Ref, ic.Kind, ic.Data, s.nowMs())
	return err
}

// IconByRef finds a downloaded icon.
func (s *Store) IconByRef(ctx context.Context, ref string) (Icon, error) {
	var ic Icon
	var fetched int64
	err := s.db.QueryRowContext(ctx, "SELECT ref, kind, data, fetched_at FROM icons WHERE ref = ?", ref).
		Scan(&ic.Ref, &ic.Kind, &ic.Data, &fetched)
	if errors.Is(err, sql.ErrNoRows) {
		return Icon{}, fmt.Errorf("icon %s: %w", ref, ErrNotFound)
	}
	ic.FetchedAt = time.UnixMilli(fetched)
	return ic, err
}
