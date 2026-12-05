package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Action types.
const (
	ActionTypeHTTP = "http" // heraut calls the URL
	ActionTypeView = "view" // the client opens the URL
)

// MaxActions is the most buttons a message has.
const MaxActions = 3

// Action is a button of a message as stored: what it calls, and its last
// result. Only its ActionView reaches the clients: the URL of an http
// action (a Home Assistant webhook id is a secret), its headers and body
// stay on the server.
type Action struct {
	Label   string            `json:"label"`
	Type    string            `json:"type"`
	URL     string            `json:"url"`
	Method  string            `json:"method,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
	Confirm bool              `json:"confirm,omitempty"`
	// Done: it succeeded then (the button is greyed). Error: the last try
	// failed, then.
	DoneAt  *int64 `json:"done_at,omitempty"`
	Error   string `json:"error,omitempty"`
	ErrorAt *int64 `json:"error_at,omitempty"`
}

// ActionView is a button as the clients see it.
type ActionView struct {
	Label string `json:"label"`
	Type  string `json:"type"`
	URL   string `json:"url,omitempty"` // a view action's link only
	// Target is what an http action calls, "METHOD host[:port]", shown
	// before it runs; never its path, query or headers (they may carry
	// credentials).
	Target  string `json:"target,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
	DoneAt  *int64 `json:"done_at,omitempty"`
	Error   string `json:"error,omitempty"`
	ErrorAt *int64 `json:"error_at,omitempty"`
}

// View is what the clients see of a.
func (a Action) View() ActionView {
	v := ActionView{Label: a.Label, Type: a.Type, Confirm: a.Confirm, DoneAt: a.DoneAt, Error: a.Error, ErrorAt: a.ErrorAt}
	switch a.Type {
	case ActionTypeView:
		v.URL = a.URL
	default:
		if u, err := url.Parse(a.URL); err == nil && u.Host != "" {
			method := a.Method
			if method == "" {
				method = http.MethodPost
			}
			v.Target = method + " " + u.Host
		}
	}
	return v
}

func actionViews(raw string) ([]ActionView, error) {
	if raw == "" || raw == "[]" {
		return nil, nil
	}
	var as []Action
	if err := json.Unmarshal([]byte(raw), &as); err != nil {
		return nil, err
	}
	out := make([]ActionView, len(as))
	for i, a := range as {
		out[i] = a.View()
	}
	return out, nil
}

// MessageAction returns a message and its button i, as stored.
func (s *Store) MessageAction(ctx context.Context, id int64, i int) (Message, Action, error) {
	m, err := s.MessageByID(ctx, id)
	if err != nil {
		return Message{}, Action{}, err
	}
	var raw string
	if err := s.db.QueryRowContext(ctx, "SELECT actions FROM messages WHERE id = ?", id).Scan(&raw); err != nil {
		return Message{}, Action{}, err
	}
	var as []Action
	if err := json.Unmarshal([]byte(raw), &as); err != nil {
		return Message{}, Action{}, err
	}
	if i < 0 || i >= len(as) {
		return Message{}, Action{}, fmt.Errorf("message %d action %d: %w", id, i, ErrNotFound)
	}
	return m, as[i], nil
}

// RecordAction keeps the result of button i of a message (errText "":
// it succeeded) and emits message.action.
func (s *Store) RecordAction(ctx context.Context, id int64, i int, errText string) (ActionView, error) {
	var view ActionView
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		var raw string
		var channel int64
		err := tx.QueryRowContext(ctx, "SELECT actions, channel_id FROM messages WHERE id = ?", id).Scan(&raw, &channel)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("message %d: %w", id, ErrNotFound)
		}
		if err != nil {
			return err
		}
		var as []Action
		if err := json.Unmarshal([]byte(raw), &as); err != nil {
			return err
		}
		if i < 0 || i >= len(as) {
			return fmt.Errorf("message %d action %d: %w", id, i, ErrNotFound)
		}
		now := s.nowMs()
		if errText == "" {
			as[i].DoneAt, as[i].Error, as[i].ErrorAt = &now, "", nil
		} else {
			as[i].Error, as[i].ErrorAt = errText, &now
		}
		b, _ := json.Marshal(as)
		if _, err := tx.ExecContext(ctx, "UPDATE messages SET actions = ? WHERE id = ?", string(b), id); err != nil {
			return err
		}
		view = as[i].View()
		if _, err = appendEvent(ctx, tx, now, EventMessageAction,
			map[string]any{"id": id, "channel_id": channel, "index": i, "action": view}); err != nil {
			return err
		}
		if errText != "" {
			return nil
		}
		// Its action done: the message is dealt with.
		if err := planDismissals(ctx, tx, now, "id = ?", id); err != nil {
			return err
		}
		cleared, err := clearTodos(ctx, tx, "id = ?", id)
		if err != nil {
			return err
		}
		return todoEvents(ctx, tx, now, cleared)
	})
	return view, err
}

// ThreadKeyFor returns a message's thread key, giving it one first if it
// has none ("action-<id>"), for the messages that follow it up.
func (s *Store) ThreadKeyFor(ctx context.Context, id int64) (string, error) {
	var key string
	err := s.db.QueryRowContext(ctx, `
		UPDATE messages SET thread_key = COALESCE(thread_key, 'action-' || id) WHERE id = ?
		RETURNING thread_key`, id).Scan(&key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("message %d: %w", id, ErrNotFound)
	}
	return key, err
}

func actionsJSON(as []Action) string {
	if len(as) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(as)
	return string(b)
}
