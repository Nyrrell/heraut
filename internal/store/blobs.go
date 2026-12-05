package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Blob is an image stored by its content hash. The file itself lives in
// the data directory (package media); the table records what is known
// about it and which messages use it.
type Blob struct {
	SHA256    string
	MIME      string
	Size      int64
	CreatedAt time.Time
}

// AddBlob records a blob. Adding a known blob again changes nothing.
func (s *Store) AddBlob(ctx context.Context, b Blob) error {
	_, err := s.db.ExecContext(ctx,
		"INSERT INTO blobs (sha256, mime, size, created_at) VALUES (?, ?, ?, ?) ON CONFLICT (sha256) DO NOTHING",
		b.SHA256, b.MIME, b.Size, s.nowMs())
	return err
}

// BlobByHash finds a blob.
func (s *Store) BlobByHash(ctx context.Context, sha string) (Blob, error) {
	var b Blob
	var created int64
	err := s.db.QueryRowContext(ctx, "SELECT sha256, mime, size, created_at FROM blobs WHERE sha256 = ?", sha).
		Scan(&b.SHA256, &b.MIME, &b.Size, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return Blob{}, fmt.Errorf("blob %s: %w", sha, ErrNotFound)
	}
	b.CreatedAt = time.UnixMilli(created)
	return b, err
}

// BlobsSize is the total size of the stored blobs, in bytes.
func (s *Store) BlobsSize(ctx context.Context) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, "SELECT COALESCE(SUM(size), 0) FROM blobs").Scan(&n)
	return n, err
}

// OrphanBlobs lists blobs that no message uses and that were added
// before the given time.
func (s *Store) OrphanBlobs(ctx context.Context, before time.Time) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT sha256 FROM blobs b
		WHERE created_at < ? AND NOT EXISTS (SELECT 1 FROM message_blobs mb WHERE mb.sha256 = b.sha256)`,
		before.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var sha string
		if err := rows.Scan(&sha); err != nil {
			return nil, err
		}
		out = append(out, sha)
	}
	return out, rows.Err()
}

// DeleteOrphanBlob removes a blob's row if it is still unused, and
// reports whether it did: only then may its file be deleted.
func (s *Store) DeleteOrphanBlob(ctx context.Context, sha string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM blobs WHERE sha256 = ? AND NOT EXISTS (SELECT 1 FROM message_blobs WHERE sha256 = ?)`, sha, sha)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func linkBlobs(ctx context.Context, tx *sql.Tx, messageID int64, hashes []string) error {
	for _, sha := range hashes {
		_, err := tx.ExecContext(ctx,
			"INSERT INTO message_blobs (message_id, sha256) VALUES (?, ?) ON CONFLICT DO NOTHING", messageID, sha)
		if isForeignKeyViolation(err) {
			return fmt.Errorf("blob %s: %w", sha, ErrNotFound)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
