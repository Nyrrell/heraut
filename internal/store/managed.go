package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Items declared in a file ("heraut admin apply") are managed: the web
// client and the API refuse to change them, the file is their source of
// truth. Channels are the exception: only their slug is locked, and apply
// keeps what was changed in the app (ChannelApplied). Categories can still
// be reordered (ArrangeCategories), and apply keeps that order the same
// way (CategoryApplied). These functions serve the apply command.

// Kinds of managed items.
const (
	ManagedCategory = "category"
	ManagedChannel  = "channel"
	ManagedToken    = "token"
)

func managedTable(kind string) (string, error) {
	switch kind {
	case ManagedCategory:
		return "categories", nil
	case ManagedChannel:
		return "channels", nil
	case ManagedToken:
		return "ingest_tokens", nil
	}
	return "", fmt.Errorf("%w: managed kind %q", ErrInvalid, kind)
}

// IsManaged tells whether an item is declared in an applied file.
func (s *Store) IsManaged(ctx context.Context, kind string, id int64) (bool, error) {
	table, err := managedTable(kind)
	if err != nil {
		return false, err
	}
	var m bool
	err = s.db.QueryRowContext(ctx, "SELECT managed FROM "+table+" WHERE id = ?", id).Scan(&m)
	if errors.Is(err, sql.ErrNoRows) {
		return false, fmt.Errorf("%s %d: %w", kind, id, ErrNotFound)
	}
	return m, err
}

// SetManaged marks an item as managed by a file, or releases it. Clients
// learn it through the usual update event.
func (s *Store) SetManaged(ctx context.Context, kind string, id int64, managed bool) error {
	table, err := managedTable(kind)
	if err != nil {
		return err
	}
	return s.inEventTx(ctx, func(tx *sql.Tx) error {
		// Released, a channel forgets what the file gave it: adopted again,
		// it takes the file's values.
		if kind == ManagedChannel && !managed {
			if _, err := tx.ExecContext(ctx, "UPDATE channels SET applied = NULL WHERE id = ?", id); err != nil {
				return err
			}
		}
		if kind == ManagedCategory && !managed {
			if _, err := tx.ExecContext(ctx, "UPDATE categories SET applied_position = NULL WHERE id = ?", id); err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, "UPDATE "+table+" SET managed = ? WHERE id = ? AND managed <> ?", managed, id, managed)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil // already so (or gone: the caller just changed it)
		}
		now := s.nowMs()
		switch kind {
		case ManagedCategory:
			var c Category
			if err := tx.QueryRowContext(ctx, "SELECT id, name, position, managed FROM categories WHERE id = ?", id).
				Scan(&c.ID, &c.Name, &c.Position, &c.Managed); err != nil {
				return err
			}
			if _, err := appendEvent(ctx, tx, now, EventCategoryUpdated, map[string]any{"category": c}); err != nil {
				return err
			}
		case ManagedChannel:
			ch, err := scanChannel(tx.QueryRowContext(ctx, "SELECT "+channelColumns+" FROM channels WHERE id = ?", id))
			if err != nil {
				return err
			}
			if _, err := appendEvent(ctx, tx, now, EventChannelUpdated, map[string]any{"channel": ch}); err != nil {
				return err
			}
		}
		return audit(ctx, tx, now, kind+".managed", fmt.Sprintf("id=%d managed=%t", id, managed))
	})
}

// SetTokenSecret replaces the secret of a token with one given by its hash
// (rotated in the file), and its kind and webhook id with it.
func (s *Store) SetTokenSecret(ctx context.Context, id int64, ns NewSecret) (IngestToken, error) {
	nt := NewToken{Name: "x", Kind: ns.Kind, Prefix: ns.Prefix, SecretHash: ns.SecretHash, WebhookID: ns.WebhookID}
	if err := nt.validate(); err != nil {
		return IngestToken{}, err
	}
	var t IngestToken
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			"UPDATE ingest_tokens SET kind = ?, prefix = ?, secret_hash = ?, webhook_id = ? WHERE id = ?",
			ns.Kind, ns.Prefix, ns.SecretHash, nullString(ns.WebhookID), id)
		if isUniqueViolation(err) {
			return fmt.Errorf("token prefix, secret or webhook id: %w", ErrConflict)
		}
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("token %d: %w", id, ErrNotFound)
		}
		if t, err = scanToken(tx.QueryRowContext(ctx, "SELECT "+tokenColumns+" FROM ingest_tokens WHERE id = ?", id)); err != nil {
			return err
		}
		return audit(ctx, tx, s.nowMs(), "token.secret_set", fmt.Sprintf("id=%d prefix=%s kind=%s", id, t.Prefix, t.Kind))
	})
	return t, err
}

// TokenSecretHash returns the stored hash of a token's secret, to compare
// it with the one of a file.
func (s *Store) TokenSecretHash(ctx context.Context, id int64) ([]byte, error) {
	var h []byte
	err := s.db.QueryRowContext(ctx, "SELECT secret_hash FROM ingest_tokens WHERE id = ?", id).Scan(&h)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("token %d: %w", id, ErrNotFound)
	}
	return h, err
}

// Snapshot writes a consistent copy of the database to path (which must
// not exist), to try changes on it first.
func (s *Store) Snapshot(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

// ChannelApplied returns the values the last apply gave a channel, as
// the apply command stored them; "" if none.
func (s *Store) ChannelApplied(ctx context.Context, id int64) (string, error) {
	var v sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT applied FROM channels WHERE id = ?", id).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("channel %d: %w", id, ErrNotFound)
	}
	return v.String, err
}

// SetChannelApplied records the values an apply gave a channel. Clients
// never see them: no event.
func (s *Store) SetChannelApplied(ctx context.Context, id int64, applied string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE channels SET applied = ? WHERE id = ?", nullString(applied), id)
	return err
}

// CategoryApplied returns the position the last apply wrote for a
// category; nil if none.
func (s *Store) CategoryApplied(ctx context.Context, id int64) (*int, error) {
	var v sql.NullInt64
	err := s.db.QueryRowContext(ctx, "SELECT applied_position FROM categories WHERE id = ?", id).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("category %d: %w", id, ErrNotFound)
	}
	if err != nil || !v.Valid {
		return nil, err
	}
	p := int(v.Int64)
	return &p, nil
}

// SetCategoryApplied records the position an apply wrote for a category
// (nil: none). Clients never see it: no event.
func (s *Store) SetCategoryApplied(ctx context.Context, id int64, position *int) error {
	_, err := s.db.ExecContext(ctx, "UPDATE categories SET applied_position = ? WHERE id = ?", position, id)
	return err
}
