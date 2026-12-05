package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"
)

// Message priorities, as sent by the scripts.
const (
	PrioritySilent = "silent"
	PriorityNormal = "normal"
	PriorityUrgent = "urgent"
)

// Tones of a message (optional), shown as a tint by the client.
const (
	ToneSuccess = "success"
	ToneInfo    = "info"
	ToneWarning = "warning"
	ToneError   = "error"
)

// ValidTone reports whether t is a tone ("" means none).
func ValidTone(t string) bool {
	switch t {
	case "", ToneSuccess, ToneInfo, ToneWarning, ToneError:
		return true
	}
	return false
}

// Content formats.
const (
	FormatMarkdown = "markdown"
	FormatText     = "text"
)

// Event types written to the event log.
const (
	EventMessageCreated  = "message.created"
	EventMessageDeleted  = "message.deleted"
	EventMessageResolved = "message.resolved"
	EventMessageAction   = "message.action"
	EventMessageTodo     = "message.todo"
	EventChannelRead     = "channel.read"
	EventChannelCreated  = "channel.created"
	EventChannelDeleted  = "channel.deleted"
	EventChannelPruned   = "channel.pruned"
	EventCategoryCreated = "category.created"
	EventCategoryDeleted = "category.deleted"
	EventChannelUpdated  = "channel.updated"
	EventCategoryUpdated = "category.updated"
)

// Message is a stored message. Its JSON form is the one sent to clients
// (events, API): dates in Unix milliseconds, empty fields left out.
type Message struct {
	ID            int64           `json:"id"`
	ChannelID     int64           `json:"channel_id"`
	TokenID       *int64          `json:"-"`
	Priority      string          `json:"priority"`
	Tone          string          `json:"tone,omitempty"`
	Title         string          `json:"title,omitempty"`
	Content       string          `json:"content,omitempty"`
	ContentFormat string          `json:"content_format"`
	Embeds        json.RawMessage `json:"embeds"`
	AuthorName    string          `json:"author_name,omitempty"`
	AuthorIcon    string          `json:"author_icon,omitempty"`
	AuthorEmoji   string          `json:"author_emoji,omitempty"`
	ClickURL      string          `json:"click_url,omitempty"`
	DedupeKey     string          `json:"-"`
	ThreadKey     string          `json:"thread_key,omitempty"`
	// SupersededBy is the later message of the same thread, if any.
	SupersededBy *int64 `json:"superseded_by,omitempty"`
	// Replaces are the messages this one superseded when it arrived.
	Replaces []int64 `json:"replaces,omitempty"`
	// OutageMs, on a resolution (tone success) that supersedes alerts, is
	// how long they lasted: from the first of their last run to it.
	OutageMs *int64 `json:"outage_ms,omitempty"`
	// Actions are its buttons (what the clients see of them).
	Actions []ActionView `json:"actions,omitempty"`
	// ResolvedAtMs: marked as resolved by hand, then.
	ResolvedAtMs *int64 `json:"resolved_at,omitempty"`
	// TodoAtMs: put aside to deal with later ("À traiter"), then.
	TodoAtMs    *int64    `json:"todo_at,omitempty"`
	CreatedAt   time.Time `json:"-"`
	CreatedAtMs int64     `json:"created_at"`
}

// NewMessage holds a validated message to store. Validation of the content
// (embeds, lengths, URLs) is the job of the ingest package.
type NewMessage struct {
	ChannelID     int64
	TokenID       int64 // 0: no token (import, tests)
	Priority      string
	Tone          string // empty: none
	Title         string
	Content       string
	ContentFormat string // empty means FormatMarkdown
	Embeds        json.RawMessage
	AuthorName    string
	AuthorIcon    string
	AuthorEmoji   string // avatar as an emoji or short text (when no AuthorIcon)
	ClickURL      string
	DedupeKey     string
	// ThreadKey links the message to the earlier ones of its channel with
	// the same key: it supersedes them (empty: none).
	ThreadKey string
	// ResolveTone (tone=auto, the message announces a recovery): the tone
	// becomes success if the message does supersede earlier ones.
	ResolveTone bool
	// Blobs are the hashes of the images the message points to (already
	// added with AddBlob). They keep the images from being purged.
	Blobs []string
	// Actions are its buttons (validated by the ingest package).
	Actions []Action
	// Quiet: no notification (a follow-up of what the reader just did).
	Quiet bool
}

// Created is the result of CreateMessage.
type Created struct {
	Message Message
	// Seq is the event log position of message.created. It is 0 when the
	// message is a duplicate (Duplicate is then true and Message is the
	// message stored the first time).
	Seq       int64
	Duplicate bool
}

func (nm *NewMessage) validate() error {
	switch nm.Priority {
	case PrioritySilent, PriorityNormal, PriorityUrgent:
	default:
		return fmt.Errorf("%w: priority %q", ErrInvalid, nm.Priority)
	}
	if !ValidTone(nm.Tone) {
		return fmt.Errorf("%w: tone %q", ErrInvalid, nm.Tone)
	}
	if nm.ContentFormat == "" {
		nm.ContentFormat = FormatMarkdown
	}
	if nm.ContentFormat != FormatMarkdown && nm.ContentFormat != FormatText {
		return fmt.Errorf("%w: content format %q", ErrInvalid, nm.ContentFormat)
	}
	if len(nm.Embeds) == 0 {
		nm.Embeds = json.RawMessage("[]")
	}
	if !json.Valid(nm.Embeds) {
		return fmt.Errorf("%w: embeds must be JSON", ErrInvalid)
	}
	return nil
}

// CreateMessage stores a message and its message.created event in one
// transaction, and records that the token was used. With a dedupe key
// already seen for the same token, nothing is written and the first
// message is returned.
func (s *Store) CreateMessage(ctx context.Context, nm NewMessage) (Created, error) {
	if err := nm.validate(); err != nil {
		return Created{}, err
	}
	var tokenID *int64
	if nm.TokenID != 0 {
		tokenID = &nm.TokenID
	}
	var out Created
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		if nm.DedupeKey != "" && tokenID != nil {
			m, err := scanMessage(tx.QueryRowContext(ctx,
				"SELECT "+messageColumns+" FROM messages WHERE token_id = ? AND dedupe_key = ?",
				*tokenID, nm.DedupeKey))
			if err == nil {
				out = Created{Message: m, Duplicate: true}
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}

		if tokenID != nil && nm.ThreadKey != "" {
			key, err := ownThreadKey(ctx, tx, nm.ChannelID, *tokenID, nm.ThreadKey)
			if err != nil {
				return err
			}
			nm.ThreadKey = key
		}

		now := s.now()
		res, err := tx.ExecContext(ctx, `
			INSERT INTO messages (channel_id, token_id, priority, tone, title, content, content_format, embeds,
			                      author_name, author_icon, author_emoji, click_url, dedupe_key, created_at, thread_key, actions)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			nm.ChannelID, tokenID, nm.Priority, nullString(nm.Tone), nullString(nm.Title), nullString(nm.Content), nm.ContentFormat,
			string(nm.Embeds), nullString(nm.AuthorName), nullString(nm.AuthorIcon), nullString(nm.AuthorEmoji), nullString(nm.ClickURL),
			nullString(nm.DedupeKey), now.UnixMilli(), nullString(nm.ThreadKey), actionsJSON(nm.Actions))
		if isForeignKeyViolation(err) {
			return fmt.Errorf("channel %d or token: %w", nm.ChannelID, ErrNotFound)
		}
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := linkBlobs(ctx, tx, id, nm.Blobs); err != nil {
			return err
		}
		replaces, err := supersede(ctx, tx, id, nm.ChannelID, nm.ThreadKey)
		if err != nil {
			return err
		}
		if nm.ResolveTone && len(replaces) > 0 && nm.Tone != ToneSuccess {
			nm.Tone = ToneSuccess
			if _, err := tx.ExecContext(ctx, "UPDATE messages SET tone = ? WHERE id = ?", nm.Tone, id); err != nil {
				return err
			}
		}
		var outage *int64
		if len(replaces) > 0 && nm.Tone == ToneSuccess {
			if outage, err = recordOutage(ctx, tx, id, nm.ChannelID, nm.ThreadKey, now.UnixMilli()); err != nil {
				return err
			}
		}
		m := Message{
			ID: id, ChannelID: nm.ChannelID, TokenID: tokenID, Priority: nm.Priority, Tone: nm.Tone,
			Title: nm.Title, Content: nm.Content, ContentFormat: nm.ContentFormat, Embeds: nm.Embeds,
			AuthorName: nm.AuthorName, AuthorIcon: nm.AuthorIcon, AuthorEmoji: nm.AuthorEmoji, ClickURL: nm.ClickURL,
			DedupeKey: nm.DedupeKey, ThreadKey: nm.ThreadKey, Replaces: replaces, OutageMs: outage,
			CreatedAt: time.UnixMilli(now.UnixMilli()), CreatedAtMs: now.UnixMilli(),
		}
		for _, a := range nm.Actions {
			m.Actions = append(m.Actions, a.View())
		}
		payload := map[string]any{"message": m}
		var recovered []todoChange
		if len(replaces) > 0 && nm.Tone == ToneSuccess {
			// The thread recovered: its earlier problems are dealt with.
			if recovered, err = clearTodos(ctx, tx, `channel_id = ? AND thread_key = ? AND id < ? AND COALESCE(tone, '') <> ?`,
				nm.ChannelID, nm.ThreadKey, id, ToneSuccess); err != nil {
				return err
			}
		}
		if nm.Quiet {
			payload["quiet"] = true // the Android app does not notify it either
		} else if err := planDeliveries(ctx, tx, now.UnixMilli(), m); err != nil {
			return err
		}
		seq, err := appendEvent(ctx, tx, now.UnixMilli(), EventMessageCreated, payload)
		if err != nil {
			return err
		}
		if err := todoEvents(ctx, tx, now.UnixMilli(), recovered); err != nil {
			return err
		}
		if tokenID != nil {
			if _, err := tx.ExecContext(ctx,
				"UPDATE ingest_tokens SET last_used_at = ? WHERE id = ?", now.UnixMilli(), *tokenID); err != nil {
				return err
			}
		}
		out = Created{Message: m, Seq: seq}
		return nil
	})
	return out, err
}

// ownThreadKey is the thread a token's message goes to. A thread belongs
// to the token of its first message: another token naming the same key in
// the channel gets a thread of its own, "key@prefix" (its prefix), so that
// it can neither replace nor resolve the first one's alerts. Messages of
// heraut itself (no token, such as a button's "Done") join any thread.
func ownThreadKey(ctx context.Context, tx *sql.Tx, channelID, tokenID int64, key string) (string, error) {
	var owner int64
	err := tx.QueryRowContext(ctx, `
		SELECT token_id FROM messages
		WHERE channel_id = ? AND thread_key = ? AND token_id IS NOT NULL
		ORDER BY id LIMIT 1`, channelID, key).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && owner == tokenID) {
		return key, nil
	}
	if err != nil {
		return "", err
	}
	var prefix string
	if err := tx.QueryRowContext(ctx, "SELECT prefix FROM ingest_tokens WHERE id = ?", tokenID).Scan(&prefix); err != nil {
		return "", err
	}
	suffix := "@" + prefix
	// Thread keys have 128 bytes at most (thread modes, expectations).
	for len(key)+len(suffix) > maxThreadKeyBytes {
		_, size := utf8.DecodeLastRuneInString(key)
		key = key[:len(key)-size]
	}
	return key + suffix, nil
}

// maxThreadKeyBytes bounds a stored thread key.
const maxThreadKeyBytes = 128

// supersede marks the latest messages of a thread as superseded by id, and
// records them as what id replaces.
func supersede(ctx context.Context, tx *sql.Tx, id, channelID int64, key string) ([]int64, error) {
	if key == "" {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, `
		UPDATE messages SET superseded_by = ?
		WHERE channel_id = ? AND thread_key = ? AND superseded_by IS NULL AND id <> ?
		RETURNING id`, id, channelID, key, id)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var old int64
		if err := rows.Scan(&old); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, old)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(ids) == 0 {
		return nil, err
	}
	slices.Sort(ids)
	b, _ := json.Marshal(ids)
	_, err = tx.ExecContext(ctx, "UPDATE messages SET replaces = ? WHERE id = ?", string(b), id)
	return ids, err
}

// recordOutage measures, for a resolution, the run of alerts it ends: the
// earlier messages of the thread back to the previous resolution.
func recordOutage(ctx context.Context, tx *sql.Tx, id, channelID int64, key string, at int64) (*int64, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT COALESCE(tone, ''), created_at FROM messages
		WHERE channel_id = ? AND thread_key = ? AND id < ?
		ORDER BY id DESC LIMIT 1000`, channelID, key, id)
	if err != nil {
		return nil, err
	}
	var start *int64
	for rows.Next() {
		var tone string
		var created int64
		if err := rows.Scan(&tone, &created); err != nil {
			rows.Close()
			return nil, err
		}
		if tone == ToneSuccess {
			break
		}
		start = &created
	}
	rows.Close()
	if err := rows.Err(); err != nil || start == nil {
		return nil, err
	}
	d := max(at-*start, 0)
	_, err = tx.ExecContext(ctx, "UPDATE messages SET outage_ms = ? WHERE id = ?", d, id)
	return &d, err
}

func appendEvent(ctx context.Context, tx *sql.Tx, at int64, typ string, payload any) (int64, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx,
		"INSERT INTO events (type, payload, created_at) VALUES (?, ?, ?)", typ, string(body), at)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

const messageColumns = `id, channel_id, token_id, priority, COALESCE(tone, ''), COALESCE(title, ''), COALESCE(content, ''),
	content_format, embeds, COALESCE(author_name, ''), COALESCE(author_icon, ''), COALESCE(author_emoji, ''), COALESCE(click_url, ''),
	COALESCE(dedupe_key, ''), created_at, COALESCE(thread_key, ''), superseded_by, replaces, outage_ms, resolved_at, actions, todo_at`

func scanMessage(r rowScanner) (Message, error) {
	var (
		m          Message
		token      sql.NullInt64
		embeds     string
		superseded sql.NullInt64
		replaces   string
		outage     sql.NullInt64
		resolved   sql.NullInt64
		actions    string
		todo       sql.NullInt64
	)
	if err := r.Scan(&m.ID, &m.ChannelID, &token, &m.Priority, &m.Tone, &m.Title, &m.Content, &m.ContentFormat,
		&embeds, &m.AuthorName, &m.AuthorIcon, &m.AuthorEmoji, &m.ClickURL, &m.DedupeKey, &m.CreatedAtMs,
		&m.ThreadKey, &superseded, &replaces, &outage, &resolved, &actions, &todo); err != nil {
		return Message{}, err
	}
	if superseded.Valid {
		m.SupersededBy = &superseded.Int64
	}
	if outage.Valid {
		m.OutageMs = &outage.Int64
	}
	if resolved.Valid {
		m.ResolvedAtMs = &resolved.Int64
	}
	if todo.Valid {
		m.TodoAtMs = &todo.Int64
	}
	views, err := actionViews(actions)
	if err != nil {
		return Message{}, err
	}
	m.Actions = views
	if replaces != "[]" && replaces != "" {
		if err := json.Unmarshal([]byte(replaces), &m.Replaces); err != nil {
			return Message{}, err
		}
	}
	if token.Valid {
		m.TokenID = &token.Int64
	}
	m.Embeds = json.RawMessage(embeds)
	m.CreatedAt = time.UnixMilli(m.CreatedAtMs)
	return m, nil
}

// MessageByID returns one message.
func (s *Store) MessageByID(ctx context.Context, id int64) (Message, error) {
	m, err := scanMessage(s.db.QueryRowContext(ctx, "SELECT "+messageColumns+" FROM messages WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return Message{}, fmt.Errorf("message %d: %w", id, ErrNotFound)
	}
	return m, err
}

// Event is one entry of the event log.
type Event struct {
	Seq       int64
	Type      string
	Payload   json.RawMessage
	CreatedAt time.Time
}

// EventsSince returns up to limit events with a seq greater than since, in
// order.
func (s *Store) EventsSince(ctx context.Context, since int64, limit int) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT seq, type, payload, created_at FROM events WHERE seq > ? ORDER BY seq LIMIT ?", since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var payload string
		var at int64
		if err := rows.Scan(&e.Seq, &e.Type, &payload, &at); err != nil {
			return nil, err
		}
		e.Payload = json.RawMessage(payload)
		e.CreatedAt = time.UnixMilli(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// maxThread caps the messages a thread returns: its latest ones.
const maxThread = 200

// ThreadMessages returns the thread of a message, oldest first: the
// messages of its channel with the same thread key (an alert, its repeats
// and its resolutions), the latest maxThread of them. A message without a
// key is a thread of its own. more tells that older ones were left out.
func (s *Store) ThreadMessages(ctx context.Context, id int64) ([]Message, bool, error) {
	m, err := s.MessageByID(ctx, id)
	if err != nil {
		return nil, false, err
	}
	if m.ThreadKey == "" {
		return []Message{m}, false, nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT "+messageColumns+
		" FROM messages WHERE channel_id = ? AND thread_key = ? ORDER BY id DESC LIMIT ?",
		m.ChannelID, m.ThreadKey, maxThread+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, false, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(out) > maxThread
	if more {
		out = out[:maxThread]
	}
	slices.Reverse(out)
	return out, more, nil
}
