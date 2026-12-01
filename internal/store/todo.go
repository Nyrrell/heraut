package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Messages put aside to deal with later ("À traiter"): marked by hand,
// cleared by hand or when their trouble ends (the thread recovers, the
// message is resolved by hand, its action is done).

// todoChange is a message whose mark changed, for message.todo.
type todoChange struct {
	id, channel int64
}

// SetTodo puts a message aside (todo) or takes it back, and emits
// message.todo.
func (s *Store) SetTodo(ctx context.Context, id int64, todo bool) (Message, error) {
	var m Message
	err := s.inEventTx(ctx, func(tx *sql.Tx) error {
		var at any
		if todo {
			at = s.nowMs()
		}
		var err error
		m, err = scanMessage(tx.QueryRowContext(ctx, "UPDATE messages SET todo_at = ? WHERE id = ? RETURNING "+messageColumns, at, id))
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("message %d: %w", id, ErrNotFound)
		}
		if err != nil {
			return err
		}
		_, err = appendEvent(ctx, tx, s.nowMs(), EventMessageTodo,
			map[string]any{"id": id, "channel_id": m.ChannelID, "todo_at": m.TodoAtMs})
		return err
	})
	return m, err
}

// clearTodos takes back the marked messages matching where.
func clearTodos(ctx context.Context, tx *sql.Tx, where string, args ...any) ([]todoChange, error) {
	rows, err := tx.QueryContext(ctx,
		"UPDATE messages SET todo_at = NULL WHERE todo_at IS NOT NULL AND "+where+" RETURNING id, channel_id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []todoChange
	for rows.Next() {
		var c todoChange
		if err := rows.Scan(&c.id, &c.channel); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// todoEvents emits message.todo for the messages clearTodos took back.
func todoEvents(ctx context.Context, tx *sql.Tx, at int64, changes []todoChange) error {
	for _, c := range changes {
		if _, err := appendEvent(ctx, tx, at, EventMessageTodo,
			map[string]any{"id": c.id, "channel_id": c.channel, "todo_at": nil}); err != nil {
			return err
		}
	}
	return nil
}

const maxTodos = 100

// Todos lists the messages put aside, the latest marked first.
func (s *Store) Todos(ctx context.Context) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+messageColumns+` FROM messages
		WHERE todo_at IS NOT NULL ORDER BY todo_at DESC, id DESC LIMIT ?`, maxTodos)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
