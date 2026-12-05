package store

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCreateMessage(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"})
	tok, _ := s.CreateToken(ctx, newToken("aaaaaaaa", "native", ch.ID))

	c, err := s.CreateMessage(ctx, NewMessage{
		ChannelID: ch.ID, TokenID: tok.ID, Priority: PriorityUrgent,
		Title: "Disque plein", Content: "/srv à **97 %**",
		Embeds: json.RawMessage(`[{"title":"x"}]`), ClickURL: "https://nas.lan",
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Duplicate || c.Seq == 0 || c.Message.ID == 0 {
		t.Fatalf("created = %+v", c)
	}

	got, err := s.MessageByID(ctx, c.Message.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Disque plein" || got.Content != "/srv à **97 %**" || got.ContentFormat != FormatMarkdown ||
		got.Priority != PriorityUrgent || string(got.Embeds) != `[{"title":"x"}]` ||
		got.ClickURL != "https://nas.lan" || *got.TokenID != tok.ID || !got.CreatedAt.Equal(s.now()) {
		t.Errorf("message = %+v", got)
	}

	// The event carries the message in its client JSON form.
	events, err := s.EventsSince(ctx, c.Seq-1, 10)
	if err != nil || len(events) != 1 {
		t.Fatalf("events = %v, %v", events, err)
	}
	e := events[0]
	if e.Seq != c.Seq || e.Type != EventMessageCreated {
		t.Errorf("event = %+v", e)
	}
	var payload struct {
		Message map[string]any `json:"message"`
	}
	if err := json.Unmarshal(e.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Message["id"] != float64(c.Message.ID) || payload.Message["created_at"] != float64(s.now().UnixMilli()) ||
		payload.Message["content_format"] != "markdown" {
		t.Errorf("payload = %s", e.Payload)
	}
	for _, hidden := range []string{"extras", "token_id", "dedupe_key"} {
		if _, ok := payload.Message[hidden]; ok {
			t.Errorf("payload exposes %s: %s", hidden, e.Payload)
		}
	}

	tok, _ = s.TokenByPrefix(ctx, "aaaaaaaa")
	if tok.LastUsedAt == nil {
		t.Error("token last_used_at not updated")
	}
}

func TestCreateMessageDedupe(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"})
	a, _ := s.CreateToken(ctx, newToken("aaaaaaaa", "native", ch.ID))
	b, _ := s.CreateToken(ctx, newToken("bbbbbbbb", "native", ch.ID))

	first, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, TokenID: a.ID, Priority: PriorityNormal, Content: "1", DedupeKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, TokenID: a.ID, Priority: PriorityNormal, Content: "2", DedupeKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if !again.Duplicate || again.Message.ID != first.Message.ID || again.Message.Content != "1" || again.Seq != 0 {
		t.Errorf("duplicate = %+v", again)
	}

	// The key is scoped to the token.
	other, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, TokenID: b.ID, Priority: PriorityNormal, Content: "3", DedupeKey: "k"})
	if err != nil || other.Duplicate {
		t.Errorf("same key, other token: %+v, %v", other, err)
	}

	events, _ := s.EventsSince(ctx, first.Seq-1, 10)
	if len(events) != 2 {
		t.Errorf("events = %d, want 2 (no event for a duplicate)", len(events))
	}
	if events[0].Seq >= events[1].Seq {
		t.Errorf("seq not increasing: %d, %d", events[0].Seq, events[1].Seq)
	}
}

func TestCreateMessageRejects(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"})

	tests := []struct {
		name string
		nm   NewMessage
		want error
	}{
		{"bad priority", NewMessage{ChannelID: ch.ID, Priority: "loud"}, ErrInvalid},
		{"bad format", NewMessage{ChannelID: ch.ID, Priority: PriorityNormal, ContentFormat: "html"}, ErrInvalid},
		{"bad embeds", NewMessage{ChannelID: ch.ID, Priority: PriorityNormal, Embeds: json.RawMessage("[")}, ErrInvalid},
		{"unknown channel", NewMessage{ChannelID: 999, Priority: PriorityNormal}, ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.CreateMessage(ctx, tt.nm); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestDeleteChannelDeletesMessages(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "tmp", Name: "Tmp"})
	c, _ := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, Priority: PriorityNormal, Content: "x"})
	if err := s.DeleteChannel(ctx, ch.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MessageByID(ctx, c.Message.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("message survived its channel: %v", err)
	}
}

// TestThreads: a message supersedes the latest ones of its thread in its
// channel only, and the link goes away with the newer message.
func TestThreads(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	b, _ := s.CreateChannel(ctx, NewChannel{Slug: "b", Name: "B"})
	send := func(ch Channel, key string) Message {
		t.Helper()
		c, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, Priority: PriorityNormal, Title: "x", ThreadKey: key})
		if err != nil {
			t.Fatal(err)
		}
		return c.Message
	}
	get := func(id int64) Message {
		t.Helper()
		m, err := s.MessageByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}

	down := send(a, "nas")
	other := send(b, "nas") // another channel: its own thread
	unrelated := send(a, "")
	up := send(a, "nas")
	if !slices.Equal(up.Replaces, []int64{down.ID}) {
		t.Errorf("up replaces %v, want [%d]", up.Replaces, down.ID)
	}
	if m := get(down.ID); m.SupersededBy == nil || *m.SupersededBy != up.ID {
		t.Errorf("down superseded by %v, want %d", m.SupersededBy, up.ID)
	}
	if get(other.ID).SupersededBy != nil || get(unrelated.ID).SupersededBy != nil {
		t.Error("a message outside the thread was superseded")
	}
	if m := get(up.ID); m.ThreadKey != "nas" || !slices.Equal(m.Replaces, []int64{down.ID}) || m.SupersededBy != nil {
		t.Errorf("up = %+v", m)
	}

	// Only the latest is superseded again.
	again := send(a, "nas")
	if !slices.Equal(again.Replaces, []int64{up.ID}) {
		t.Errorf("again replaces %v, want [%d]", again.Replaces, up.ID)
	}
	// Deleting the newest brings the previous one back as the latest.
	if err := s.DeleteMessage(ctx, again.ID); err != nil {
		t.Fatal(err)
	}
	if get(up.ID).SupersededBy != nil {
		t.Error("up still superseded after the newer message was deleted")
	}

	// The thread of any of its messages: the same channel and key, oldest first.
	ids := func(id int64) []int64 {
		t.Helper()
		ms, more, err := s.ThreadMessages(ctx, id)
		if err != nil || more {
			t.Fatalf("thread of %d: more %v, err %v", id, more, err)
		}
		var out []int64
		for _, m := range ms {
			out = append(out, m.ID)
		}
		return out
	}
	for _, id := range []int64{down.ID, up.ID} {
		if got := ids(id); !slices.Equal(got, []int64{down.ID, up.ID}) {
			t.Errorf("thread of %d = %v, want [%d %d]", id, got, down.ID, up.ID)
		}
	}
	if got := ids(unrelated.ID); !slices.Equal(got, []int64{unrelated.ID}) {
		t.Errorf("thread of a message without key = %v", got)
	}
	if got := ids(other.ID); !slices.Equal(got, []int64{other.ID}) {
		t.Errorf("thread in another channel = %v", got)
	}
	if _, _, err := s.ThreadMessages(ctx, 9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing message: err %v", err)
	}
}

// TestOutage: a resolution records how long its last run of alerts lasted.
func TestOutage(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	clock := s.now()
	s.now = func() time.Time { return clock }
	send := func(after time.Duration, tone string) Message {
		t.Helper()
		clock = clock.Add(after)
		c, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, Priority: PriorityNormal, Title: "nas", Tone: tone, ThreadKey: "nas"})
		if err != nil {
			t.Fatal(err)
		}
		return c.Message
	}
	send(0, ToneError)
	if up := send(5*time.Minute, ToneSuccess); up.OutageMs == nil || *up.OutageMs != 5*60_000 {
		t.Errorf("first outage = %v", up.OutageMs)
	}
	send(time.Hour, ToneError)
	send(10*time.Minute, ToneWarning)
	up := send(2*time.Minute, ToneSuccess)
	if up.OutageMs == nil || *up.OutageMs != 12*60_000 {
		t.Errorf("second outage = %v, want 12 min", up.OutageMs)
	}
	if got, _ := s.MessageByID(ctx, up.ID); got.OutageMs == nil || *got.OutageMs != 12*60_000 {
		t.Errorf("stored outage = %v", got.OutageMs)
	}
	// A resolution after a resolution has nothing to measure.
	if again := send(time.Minute, ToneSuccess); again.OutageMs != nil {
		t.Errorf("outage after a resolution = %v", *again.OutageMs)
	}
}

// TestThreadsPerToken: a token cannot replace nor resolve the thread of
// another token; heraut's own messages (no token) still join it.
func TestThreadsPerToken(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	ta, err := s.CreateToken(ctx, newToken("aaaaaaaa", "native", ch.ID))
	if err != nil {
		t.Fatal(err)
	}
	tb, err := s.CreateToken(ctx, newToken("bbbbbbbb", "native", ch.ID))
	if err != nil {
		t.Fatal(err)
	}
	send := func(token int64, key, tone string) Message {
		t.Helper()
		c, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, TokenID: token, Priority: PriorityNormal,
			Title: "x", ThreadKey: key, Tone: tone, ResolveTone: true})
		if err != nil {
			t.Fatal(err)
		}
		return c.Message
	}

	alert := send(ta.ID, "backup-nas", ToneError)
	other := send(tb.ID, "backup-nas", ToneSuccess)
	if other.ThreadKey != "backup-nas@bbbbbbbb" || len(other.Replaces) != 0 {
		t.Errorf("other token: key %q, replaces %v", other.ThreadKey, other.Replaces)
	}
	if m, _ := s.MessageByID(ctx, alert.ID); m.SupersededBy != nil {
		t.Errorf("alert superseded by another token's message %d", *m.SupersededBy)
	}
	// The other token keeps its own thread; the first one keeps the key.
	if again := send(tb.ID, "backup-nas", ""); again.ThreadKey != "backup-nas@bbbbbbbb" || !slices.Equal(again.Replaces, []int64{other.ID}) {
		t.Errorf("other token again: %q, replaces %v", again.ThreadKey, again.Replaces)
	}
	if up := send(ta.ID, "backup-nas", ToneSuccess); up.ThreadKey != "backup-nas" || !slices.Equal(up.Replaces, []int64{alert.ID}) {
		t.Errorf("first token: %q, replaces %v", up.ThreadKey, up.Replaces)
	}
	// heraut's own message joins the thread as named.
	if own := send(0, "backup-nas", ""); own.ThreadKey != "backup-nas" {
		t.Errorf("message without token: %q", own.ThreadKey)
	}
	// A long key stays within 128 bytes with its suffix.
	long := strings.Repeat("é", 64)
	send(ta.ID, long, "")
	if m := send(tb.ID, long, ""); len(m.ThreadKey) > 128 || !strings.HasSuffix(m.ThreadKey, "@bbbbbbbb") {
		t.Errorf("long key: %d bytes, %q", len(m.ThreadKey), m.ThreadKey)
	}
}
