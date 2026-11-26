package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// AllowList is the set of channels a token may post to in addition to its
// default channel. It is stored as JSON: '[1,4]', or '["*"]' for all.
type AllowList struct {
	All bool
	IDs []int64
}

// Allows reports whether a message for channelID is accepted (the default
// channel is always accepted and is not checked here).
func (a AllowList) Allows(channelID int64) bool {
	return a.All || slices.Contains(a.IDs, channelID)
}

func (a AllowList) encode() string {
	if a.All {
		return `["*"]`
	}
	ids := a.IDs
	if ids == nil {
		ids = []int64{}
	}
	b, _ := json.Marshal(ids)
	return string(b)
}

func decodeAllowList(raw string) (AllowList, error) {
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(raw), &items); err != nil {
		return AllowList{}, fmt.Errorf("allowed_channels %q: %w", raw, err)
	}
	var a AllowList
	for _, item := range items {
		if string(item) == `"*"` {
			a.All = true
			continue
		}
		var id int64
		if err := json.Unmarshal(item, &id); err != nil {
			return AllowList{}, fmt.Errorf("allowed_channels %q: %w", raw, err)
		}
		a.IDs = append(a.IDs, id)
	}
	return a, nil
}

// IngestToken is a credential used by a script to send messages. The
// secret itself is never stored, only its hash.
type IngestToken struct {
	ID               int64
	Name             string
	Kind             string
	Prefix           string
	WebhookID        string
	DefaultChannelID int64
	Allowed          AllowList
	RatePerMin       int
	Defaults         TokenDefaults
	Managed          bool // declared in an applied file: read-only
	CreatedAt        time.Time
	LastUsedAt       *time.Time
	RevokedAt        *time.Time
}

// TokenDefaults apply to the messages of a token that do not set them
// (empty: none). Avatar is checked by the caller (ingest.CheckAvatar).
type TokenDefaults struct {
	Sender   string
	Avatar   string
	Priority string
	Tone     string
}

const maxDefaultSender = 80

func (d *TokenDefaults) validate() error {
	d.Sender = strings.TrimSpace(d.Sender)
	d.Avatar = strings.TrimSpace(d.Avatar)
	if len([]rune(d.Sender)) > maxDefaultSender {
		return fmt.Errorf("%w: default sender is longer than %d characters", ErrInvalid, maxDefaultSender)
	}
	if len(d.Avatar) > 2048 {
		return fmt.Errorf("%w: default avatar is too long", ErrInvalid)
	}
	switch d.Priority {
	case "", PrioritySilent, PriorityNormal, PriorityUrgent:
	default:
		return fmt.Errorf("%w: default priority must be silent, normal or urgent", ErrInvalid)
	}
	if !ValidTone(d.Tone) {
		return fmt.Errorf("%w: default tone must be success, info, warning or error", ErrInvalid)
	}
	return nil
}

// Revoked reports whether the token was revoked.
func (t IngestToken) Revoked() bool {
	return t.RevokedAt != nil
}

// NewToken holds the fields set when a token is created.
type NewToken struct {
	Name             string
	Kind             string
	Prefix           string
	SecretHash       []byte
	WebhookID        string // required for discord, forbidden otherwise
	DefaultChannelID int64
	Allowed          AllowList
	RatePerMin       int // 0 means the default (60)
	Defaults         TokenDefaults
}

const defaultRatePerMin = 60

func (nt *NewToken) validate() error {
	nt.Name = strings.TrimSpace(nt.Name)
	if err := validName("token name", nt.Name); err != nil {
		return err
	}
	switch nt.Kind {
	case "gotify":
		// Older tokens may still be of this kind; none is made any more.
		return fmt.Errorf("%w: gotify tokens are no longer supported (use native)", ErrInvalid)
	case "native":
		if nt.WebhookID != "" {
			return fmt.Errorf("%w: only discord tokens have a webhook id", ErrInvalid)
		}
	case "discord":
		if nt.WebhookID == "" {
			return fmt.Errorf("%w: discord tokens need a webhook id", ErrInvalid)
		}
	default:
		return fmt.Errorf("%w: token kind %q", ErrInvalid, nt.Kind)
	}
	if nt.Prefix == "" || len(nt.SecretHash) == 0 {
		return fmt.Errorf("%w: token prefix and hash are required", ErrInvalid)
	}
	if nt.RatePerMin == 0 {
		nt.RatePerMin = defaultRatePerMin
	}
	if nt.RatePerMin < 0 {
		return fmt.Errorf("%w: rate must be positive", ErrInvalid)
	}
	return nt.Defaults.validate()
}

// CreateToken stores a new ingest token. Every channel it references must
// exist.
func (s *Store) CreateToken(ctx context.Context, nt NewToken) (IngestToken, error) {
	if err := nt.validate(); err != nil {
		return IngestToken{}, err
	}
	now := s.now()
	t := IngestToken{
		Name: nt.Name, Kind: nt.Kind, Prefix: nt.Prefix, WebhookID: nt.WebhookID,
		DefaultChannelID: nt.DefaultChannelID, Allowed: nt.Allowed, RatePerMin: nt.RatePerMin,
		Defaults: nt.Defaults, CreatedAt: time.UnixMilli(now.UnixMilli()),
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := channelsExist(ctx, tx, append([]int64{nt.DefaultChannelID}, nt.Allowed.IDs...)); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO ingest_tokens (name, kind, prefix, secret_hash, webhook_id, default_channel_id,
			                           allowed_channels, rate_per_min, created_at,
			                           default_sender, default_avatar, default_priority, default_tone)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			nt.Name, nt.Kind, nt.Prefix, nt.SecretHash, nullString(nt.WebhookID), nt.DefaultChannelID,
			nt.Allowed.encode(), nt.RatePerMin, now.UnixMilli(),
			nullString(nt.Defaults.Sender), nullString(nt.Defaults.Avatar),
			nullString(nt.Defaults.Priority), nullString(nt.Defaults.Tone))
		if isUniqueViolation(err) {
			return fmt.Errorf("token prefix, secret or webhook id: %w", ErrConflict)
		}
		if err != nil {
			return err
		}
		if t.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		return audit(ctx, tx, now.UnixMilli(), "token.created",
			fmt.Sprintf("id=%d prefix=%s kind=%s name=%q", t.ID, t.Prefix, t.Kind, t.Name))
	})
	return t, err
}

const tokenColumns = `id, name, kind, prefix, COALESCE(webhook_id, ''), default_channel_id,
	allowed_channels, rate_per_min, created_at, last_used_at, revoked_at,
	COALESCE(default_sender, ''), COALESCE(default_avatar, ''), COALESCE(default_priority, ''), COALESCE(default_tone, ''), managed`

func scanToken(r rowScanner) (IngestToken, error) {
	var (
		t                IngestToken
		allowed          string
		createdAt        int64
		lastUsed, revoke sql.NullInt64
	)
	if err := r.Scan(&t.ID, &t.Name, &t.Kind, &t.Prefix, &t.WebhookID, &t.DefaultChannelID,
		&allowed, &t.RatePerMin, &createdAt, &lastUsed, &revoke,
		&t.Defaults.Sender, &t.Defaults.Avatar, &t.Defaults.Priority, &t.Defaults.Tone, &t.Managed); err != nil {
		return IngestToken{}, err
	}
	var err error
	if t.Allowed, err = decodeAllowList(allowed); err != nil {
		return IngestToken{}, err
	}
	t.CreatedAt = time.UnixMilli(createdAt)
	t.LastUsedAt = msToTime(lastUsed)
	t.RevokedAt = msToTime(revoke)
	return t, nil
}

// Tokens lists every token, revoked ones included.
func (s *Store) Tokens(ctx context.Context) ([]IngestToken, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+tokenColumns+" FROM ingest_tokens ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IngestToken
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) tokenWhere(ctx context.Context, what, where string, arg any) (IngestToken, error) {
	t, err := scanToken(s.db.QueryRowContext(ctx, "SELECT "+tokenColumns+" FROM ingest_tokens WHERE "+where, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return IngestToken{}, fmt.Errorf("token %s: %w", what, ErrNotFound)
	}
	return t, err
}

// TokenByPrefix finds a token by its public prefix.
func (s *Store) TokenByPrefix(ctx context.Context, prefix string) (IngestToken, error) {
	return s.tokenWhere(ctx, fmt.Sprintf("%q", prefix), "prefix = ?", prefix)
}

// TokenBySecretHash finds the token a client presented. A revoked token is
// returned too (with RevokedAt set): the caller rejects it.
func (s *Store) TokenBySecretHash(ctx context.Context, hash []byte) (IngestToken, error) {
	return s.tokenWhere(ctx, "(secret)", "secret_hash = ?", hash)
}

// TokenByWebhook finds the discord token whose webhook id and secret hash
// both match. Like TokenBySecretHash, it returns revoked tokens too.
func (s *Store) TokenByWebhook(ctx context.Context, webhookID string, hash []byte) (IngestToken, error) {
	t, err := s.TokenBySecretHash(ctx, hash)
	if err != nil || t.WebhookID != webhookID {
		return IngestToken{}, fmt.Errorf("webhook %q: %w", webhookID, ErrNotFound)
	}
	return t, nil
}

// RevokeToken revokes a token. Revoking it again keeps the first date.
func (s *Store) RevokeToken(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		now := s.nowMs()
		res, err := tx.ExecContext(ctx,
			"UPDATE ingest_tokens SET revoked_at = COALESCE(revoked_at, ?) WHERE id = ?", now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return fmt.Errorf("token %d: %w", id, ErrNotFound)
		}
		return audit(ctx, tx, now, "token.revoked", fmt.Sprintf("id=%d", id))
	})
}

// NewSecret is the new credential of a regenerated token.
type NewSecret struct {
	Kind       string // the token's kind, or "native" to convert it
	Prefix     string
	SecretHash []byte
	WebhookID  string // discord only
}

// RegenerateToken gives a token a new secret, and optionally the native
// kind (a discord token, or an old gotify one, becomes a heraut one). The old secret is
// refused from the next request on. Its name, channels, rate and messages
// stay. A revoked token cannot be regenerated.
func (s *Store) RegenerateToken(ctx context.Context, id int64, ns NewSecret) (IngestToken, error) {
	if ns.Prefix == "" || len(ns.SecretHash) == 0 {
		return IngestToken{}, fmt.Errorf("%w: token prefix and hash are required", ErrInvalid)
	}
	if (ns.Kind == "discord") != (ns.WebhookID != "") {
		return IngestToken{}, fmt.Errorf("%w: only discord tokens have a webhook id", ErrInvalid)
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var kind string
		var revoked sql.NullInt64
		err := tx.QueryRowContext(ctx, "SELECT kind, revoked_at FROM ingest_tokens WHERE id = ?", id).Scan(&kind, &revoked)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("token %d: %w", id, ErrNotFound)
		}
		if err != nil {
			return err
		}
		if revoked.Valid {
			return fmt.Errorf("%w: token %d is revoked", ErrInvalid, id)
		}
		if ns.Kind != kind && ns.Kind != "native" {
			return fmt.Errorf("%w: a token can only be converted to native", ErrInvalid)
		}
		_, err = tx.ExecContext(ctx,
			"UPDATE ingest_tokens SET kind = ?, prefix = ?, secret_hash = ?, webhook_id = ? WHERE id = ?",
			ns.Kind, ns.Prefix, ns.SecretHash, nullString(ns.WebhookID), id)
		if isUniqueViolation(err) {
			return fmt.Errorf("token prefix, secret or webhook id: %w", ErrConflict)
		}
		if err != nil {
			return err
		}
		return audit(ctx, tx, s.nowMs(), "token.regenerated",
			fmt.Sprintf("id=%d prefix=%s kind=%s from=%s", id, ns.Prefix, ns.Kind, kind))
	})
	if err != nil {
		return IngestToken{}, err
	}
	return s.TokenByID(ctx, id)
}

// DeleteToken removes a token. Only revoked tokens can be deleted, so that
// deleting is never the first, accidental, step.
func (s *Store) DeleteToken(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var revoked sql.NullInt64
		err := tx.QueryRowContext(ctx, "SELECT revoked_at FROM ingest_tokens WHERE id = ?", id).Scan(&revoked)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("token %d: %w", id, ErrNotFound)
		}
		if err != nil {
			return err
		}
		if !revoked.Valid {
			return fmt.Errorf("%w: token %d must be revoked before it is deleted", ErrInUse, id)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM ingest_tokens WHERE id = ?", id); err != nil {
			return err
		}
		return audit(ctx, tx, s.nowMs(), "token.deleted", fmt.Sprintf("id=%d", id))
	})
}

// TouchToken records that a token was just used.
func (s *Store) TouchToken(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE ingest_tokens SET last_used_at = ? WHERE id = ?", s.nowMs(), id)
	return err
}
