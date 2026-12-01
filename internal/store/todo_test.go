package store

import (
	"context"
	"errors"
	"testing"
)

func TestTodo(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	c, _ := s.CreateChannel(ctx, NewChannel{Slug: "infra", Name: "Infra"})
	send := func(nm NewMessage) Message {
		t.Helper()
		nm.ChannelID = c.ID
		nm.Priority = PriorityNormal
		cr, err := s.CreateMessage(ctx, nm)
		if err != nil {
			t.Fatal(err)
		}
		return cr.Message
	}
	mark := func(m Message) {
		t.Helper()
		got, err := s.SetTodo(ctx, m.ID, true)
		if err != nil || got.TodoAtMs == nil {
			t.Fatalf("mark %d: %v %+v", m.ID, err, got)
		}
	}
	todos := func() map[int64]bool {
		t.Helper()
		list, err := s.Todos(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[int64]bool{}
		for _, m := range list {
			out[m.ID] = true
		}
		return out
	}

	// By hand, both ways.
	note := send(NewMessage{Title: "Mise à jour dispo"})
	mark(note)
	if !todos()[note.ID] {
		t.Error("marked, not listed")
	}
	if m, err := s.SetTodo(ctx, note.ID, false); err != nil || m.TodoAtMs != nil || todos()[note.ID] {
		t.Errorf("taken back: %v %+v", err, m)
	}
	if _, err := s.SetTodo(ctx, 999999, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown message: %v", err)
	}

	// The thread recovers: its alerts are dealt with.
	down := send(NewMessage{Title: "Backup KO", Tone: "error", ThreadKey: "backup"})
	mark(down)
	send(NewMessage{Title: "Backup KO", Tone: "error", ThreadKey: "backup"})
	if !todos()[down.ID] {
		t.Error("a repeat of the alert cleared it")
	}
	send(NewMessage{Title: "Backup OK", Tone: "success", ThreadKey: "backup"})
	if todos()[down.ID] {
		t.Error("thread recovered, still to do")
	}

	// A success put aside stays when the next one comes.
	ok := send(NewMessage{Title: "Backup OK", Tone: "success", ThreadKey: "backup"})
	mark(ok)
	send(NewMessage{Title: "Backup OK", Tone: "success", ThreadKey: "backup"})
	if !todos()[ok.ID] {
		t.Error("a success put aside cleared by the next one")
	}

	// Resolved by hand: it, and the earlier alerts of its thread.
	first := send(NewMessage{Title: "Disque", Tone: "warning", ThreadKey: "disk"})
	mark(first)
	last := send(NewMessage{Title: "Disque", Tone: "warning", ThreadKey: "disk"})
	if _, err := s.ResolveMessage(ctx, last.ID, true); err != nil {
		t.Fatal(err)
	}
	if todos()[first.ID] {
		t.Error("resolved by hand, still to do")
	}

	// Its action done (not failed).
	gate := send(NewMessage{Title: "Portail ouvert", Actions: []Action{{Label: "Fermer", Type: "http", URL: "http://ha.lan/hook"}}})
	mark(gate)
	if _, err := s.RecordAction(ctx, gate.ID, 0, "timeout"); err != nil {
		t.Fatal(err)
	}
	if !todos()[gate.ID] {
		t.Error("failed action cleared it")
	}
	if _, err := s.RecordAction(ctx, gate.ID, 0, ""); err != nil {
		t.Fatal(err)
	}
	if todos()[gate.ID] {
		t.Error("action done, still to do")
	}

	// Each change is an event.
	evs, err := s.EventsSince(ctx, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range evs {
		if e.Type == EventMessageTodo {
			n++
		}
	}
	// Marked 5 times, taken back by hand once, cleared 3 times.
	if n != 9 {
		t.Errorf("message.todo events: %d, want 9", n)
	}
}
