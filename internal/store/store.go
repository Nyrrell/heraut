// Package store keeps heraut's state in a single SQLite database.
//
// SQL is written by hand, without an ORM. The schema is built by numbered
// migrations embedded in the binary (migrations/NNNN_name.sql) and applied
// when the database is opened. The applied version is kept in
// PRAGMA user_version.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver (pure Go, no CGO)
)

// FileName is the name of the database file inside the data directory.
const FileName = "heraut.db"

// Errors returned by the store. Callers test them with errors.Is.
var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("already exists")
	ErrInvalid  = errors.New("invalid value")
	ErrInUse    = errors.New("still in use")
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Store is safe for concurrent use. The CLI and the server can open the
// same database at the same time (WAL mode, busy timeout).
type Store struct {
	db  *sql.DB
	now func() time.Time
	// notify is called after a transaction that may have appended to the
	// event log has committed (see SetNotifier).
	notify atomic.Pointer[func()]
}

// SetNotifier registers the function called after every committed write
// to the event log. The real-time hub uses it to wake its streams, which
// then read the new events from the database.
func (s *Store) SetNotifier(fn func()) {
	s.notify.Store(&fn)
}

// inEventTx is inTx for writes that append events.
func (s *Store) inEventTx(ctx context.Context, fn func(*sql.Tx) error) error {
	if err := s.inTx(ctx, fn); err != nil {
		return err
	}
	if fn := s.notify.Load(); fn != nil {
		(*fn)()
	}
	return nil
}

// Open opens (or creates) the database at path and applies pending
// migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	q := url.Values{}
	for _, p := range []string{
		"journal_mode(WAL)",
		"foreign_keys(1)",
		"busy_timeout(5000)",
		"synchronous(NORMAL)",
		"temp_store(MEMORY)",
	} {
		q.Add("_pragma", p)
	}
	// BEGIN IMMEDIATE takes the write lock at the start of every
	// transaction, so two writers wait on busy_timeout instead of failing
	// with SQLITE_BUSY when a read lock is upgraded.
	q.Set("_txlock", "immediate")

	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, now: time.Now}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Ping checks that the database answers.
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	var ms []migration
	for _, e := range entries {
		num, _, ok := strings.Cut(e.Name(), "_")
		version, err := strconv.Atoi(num)
		if !ok || err != nil || version <= 0 {
			return nil, fmt.Errorf("migration %s: name must be NNNN_name.sql", e.Name())
		}
		body, err := migrationFiles.ReadFile(path.Join("migrations", e.Name()))
		if err != nil {
			return nil, err
		}
		ms = append(ms, migration{version: version, name: e.Name(), sql: string(body)})
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].version < ms[j].version })
	for i, m := range ms {
		if m.version != i+1 {
			return nil, fmt.Errorf("migration %s: expected version %d", m.name, i+1)
		}
	}
	return ms, nil
}

// migrate applies every migration above the current user_version, each in
// its own transaction. A database written by a newer heraut is refused
// rather than used with a schema this binary does not know.
func (s *Store) migrate(ctx context.Context) error {
	ms, err := loadMigrations()
	if err != nil {
		return err
	}
	var current int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if current > len(ms) {
		return fmt.Errorf("database schema version %d is newer than this binary (%d): upgrade heraut", current, len(ms))
	}
	for _, m := range ms[current:] {
		if err := s.inTx(ctx, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, m.sql); err != nil {
				return err
			}
			// PRAGMA does not take bound parameters; version is an int.
			_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.version))
			return err
		}); err != nil {
			return fmt.Errorf("migration %s: %w", m.name, err)
		}
	}
	return nil
}

// SchemaVersion returns the applied migration version.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, err
}

func (s *Store) inTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *Store) nowMs() int64 {
	return s.now().UnixMilli()
}

// audit records an administrative event in the same transaction as the
// change it describes. detail must never contain a secret.
func audit(ctx context.Context, tx *sql.Tx, at int64, event, detail string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO audit_log (at, event, detail) VALUES (?, ?, ?)", at, event, detail)
	return err
}

// AuditEntry is one line of the audit log.
type AuditEntry struct {
	ID     int64
	At     time.Time
	Event  string
	Detail string
}

// AuditLog returns the most recent entries first.
func (s *Store) AuditLog(ctx context.Context, limit int) ([]AuditEntry, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, at, event, COALESCE(detail, '') FROM audit_log ORDER BY id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		var at int64
		if err := rows.Scan(&e.ID, &at, &e.Event, &e.Detail); err != nil {
			return nil, err
		}
		e.At = time.UnixMilli(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// isUniqueViolation reports a UNIQUE or PRIMARY KEY constraint failure.
// modernc's error text is stable ("constraint failed: UNIQUE ..."), and
// matching it avoids depending on the driver's internal error codes.
func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func isForeignKeyViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "FOREIGN KEY constraint failed")
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func msToTime(ms sql.NullInt64) *time.Time {
	if !ms.Valid {
		return nil
	}
	t := time.UnixMilli(ms.Int64)
	return &t
}
