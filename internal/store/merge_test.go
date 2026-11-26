package store

import (
	"context"
	"errors"
	"testing"
)

func TestMergeChannel(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	from, _ := s.CreateChannel(ctx, NewChannel{Slug: "old", Name: "Old"})
	into, _ := s.CreateChannel(ctx, NewChannel{Slug: "new", Name: "New"})
	send := func(ch Channel) Message {
		t.Helper()
		c, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, Priority: PriorityNormal, Title: "x"})
		if err != nil {
			t.Fatal(err)
		}
		return c.Message
	}
	a := send(from)
	send(into)
	b := send(from)
	// Everything read in the target, the first source message read.
	if _, err := s.MarkRead(ctx, into.ID, 1<<62, false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MarkRead(ctx, from.ID, a.ID, false); err != nil {
		t.Fatal(err)
	}

	active, _ := s.CreateToken(ctx, newToken("aaaaaaaa", "native", from.ID))
	p, err := s.PlanMerge(ctx, from.ID, into.ID)
	if err != nil || p.Messages != 2 || p.Unread != 1 || len(p.Blocking) != 1 {
		t.Fatalf("plan = %+v, %v", p, err)
	}
	if _, err := s.MergeChannel(ctx, from.ID, into.ID); !errors.Is(err, ErrInUse) {
		t.Fatalf("merge with an active token: %v", err)
	}
	if err := s.RevokeToken(ctx, active.ID); err != nil {
		t.Fatal(err)
	}
	p, err = s.MergeChannel(ctx, from.ID, into.ID)
	if err != nil || len(p.Revoked) != 1 {
		t.Fatalf("merge = %+v, %v", p, err)
	}

	if _, err := s.ChannelByID(ctx, from.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("source still there: %v", err)
	}
	moved, err := s.MessageByID(ctx, b.ID)
	if err != nil || moved.ChannelID != into.ID || moved.CreatedAtMs != b.CreatedAtMs {
		t.Errorf("moved = %+v, %v", moved, err)
	}
	if tok, _ := s.TokenByID(ctx, active.ID); tok.DefaultChannelID != into.ID {
		t.Errorf("revoked token default = %d", tok.DefaultChannelID)
	}
	states, _ := s.ChannelStates(ctx)
	if len(states) != 1 || states[0].Unread != 1 || states[0].LastMessageID != b.ID {
		t.Errorf("states = %+v", states)
	}
	if _, err := s.MergeChannel(ctx, into.ID, into.ID); !errors.Is(err, ErrInvalid) {
		t.Errorf("merge into itself: %v", err)
	}
}
