package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

func addMessages(t *testing.T, s *Store, channel int64, n int) []int64 {
	t.Helper()
	var ids []int64
	for i := range n {
		c, err := s.CreateMessage(context.Background(), NewMessage{ChannelID: channel, Priority: PriorityNormal, Content: fmt.Sprint(i)})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.Message.ID)
	}
	return ids
}

func eventTypes(t *testing.T, s *Store, since int64) []string {
	t.Helper()
	events, err := s.EventsSince(context.Background(), since, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range events {
		out = append(out, e.Type)
	}
	return out
}

func TestNotifierCalledAfterCommit(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	var calls atomic.Int32
	var seqAtCall int64
	s.SetNotifier(func() {
		calls.Add(1)
		seqAtCall, _ = s.CurrentSeq(ctx) // the event must already be visible
	})
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	addMessages(t, s, ch.ID, 1)
	if calls.Load() != 2 || seqAtCall != 2 {
		t.Errorf("calls = %d, seq seen = %d; want 2, 2", calls.Load(), seqAtCall)
	}
	if _, err := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"}); err == nil || calls.Load() != 2 {
		t.Errorf("failed write notified: calls = %d", calls.Load())
	}
}

func TestChannelAndCategoryEvents(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	cat, _ := s.CreateCategory(ctx, CategoryFields{Name: "Infra", Position: 0})
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "nas", Name: "NAS", CategoryID: &cat.ID, Color: ptr(0xff0000)})
	_ = s.DeleteChannel(ctx, ch.ID)
	_ = s.DeleteCategory(ctx, cat.ID)

	want := []string{EventCategoryCreated, EventChannelCreated, EventChannelDeleted, EventCategoryDeleted}
	if got := eventTypes(t, s, 0); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("events = %v, want %v", got, want)
	}
	events, _ := s.EventsSince(ctx, 1, 1)
	var p struct {
		Channel map[string]any `json:"channel"`
	}
	_ = json.Unmarshal(events[0].Payload, &p)
	if p.Channel["slug"] != "nas" || p.Channel["color"] != float64(0xff0000) || p.Channel["category_id"] != float64(cat.ID) {
		t.Errorf("channel.created payload = %s", events[0].Payload)
	}
}

func TestEventsAfter(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"}) // seq 1
	addMessages(t, s, ch.ID, 4)                                     // seq 2..5

	events, more, err := s.EventsAfter(ctx, 1, 2)
	if err != nil || len(events) != 2 || !more || events[0].Seq != 2 || events[1].Seq != 3 {
		t.Fatalf("page 1 = %v, more %v, %v", events, more, err)
	}
	events, more, err = s.EventsAfter(ctx, 3, 10)
	if err != nil || len(events) != 2 || more {
		t.Fatalf("page 2 = %v, more %v, %v", events, more, err)
	}
	if events, more, err := s.EventsAfter(ctx, 5, 10); err != nil || len(events) != 0 || more {
		t.Errorf("up to date: %v, %v, %v", events, more, err)
	}
	if _, _, err := s.EventsAfter(ctx, 6, 10); !errors.Is(err, ErrResync) {
		t.Errorf("ahead of the log (restored backup): %v", err)
	}

	// Purge the first events: a client that missed them must resync.
	if _, err := s.db.Exec("DELETE FROM events WHERE seq <= 3"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.EventsAfter(ctx, 1, 10); !errors.Is(err, ErrResync) {
		t.Errorf("missed purged events: %v", err)
	}
	if events, _, err := s.EventsAfter(ctx, 3, 10); err != nil || len(events) != 2 {
		t.Errorf("just after the purge: %v, %v", events, err)
	}
	// Everything purged: the position survives in sqlite_sequence.
	_, _ = s.db.Exec("DELETE FROM events")
	if cur, _ := s.CurrentSeq(ctx); cur != 5 {
		t.Errorf("current seq after purge = %d, want 5", cur)
	}
	if _, _, err := s.EventsAfter(ctx, 5, 10); err != nil {
		t.Errorf("up to date after a full purge: %v", err)
	}
	if _, _, err := s.EventsAfter(ctx, 4, 10); !errors.Is(err, ErrResync) {
		t.Errorf("behind after a full purge: %v", err)
	}
}

func TestChannelStatesAndReadMarkers(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	b, _ := s.CreateChannel(ctx, NewChannel{Slug: "b", Name: "B", Position: 1})
	ids := addMessages(t, s, a.ID, 3)
	addMessages(t, s, b.ID, 2)

	states, err := s.ChannelStates(ctx)
	if err != nil || len(states) != 2 {
		t.Fatalf("states = %v, %v", states, err)
	}
	if states[0].Slug != "a" || states[0].Unread != 3 || states[0].LastMessageID != ids[2] || states[0].LastReadID != 0 {
		t.Errorf("a = %+v", states[0])
	}

	seq, _ := s.CurrentSeq(ctx)
	st, err := s.MarkRead(ctx, a.ID, ids[1], false)
	if err != nil || st.LastReadID != ids[1] || st.Unread != 1 || !st.Changed {
		t.Errorf("mark read = %+v, %v", st, err)
	}
	// Backwards is ignored without force, and emits nothing.
	st, _ = s.MarkRead(ctx, a.ID, ids[0], false)
	if st.LastReadID != ids[1] || st.Changed {
		t.Errorf("backwards = %+v", st)
	}
	st, _ = s.MarkRead(ctx, a.ID, ids[0], true)
	if st.LastReadID != ids[0] || st.Unread != 2 {
		t.Errorf("forced = %+v", st)
	}
	// Beyond the last message is capped.
	st, _ = s.MarkRead(ctx, a.ID, 1_000_000, false)
	if st.LastReadID != ids[2] || st.Unread != 0 {
		t.Errorf("capped = %+v", st)
	}
	if got := eventTypes(t, s, seq); len(got) != 3 {
		t.Errorf("channel.read events = %v, want 3", got)
	}
	if _, err := s.MarkRead(ctx, 999, 1, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown channel: %v", err)
	}

	all, err := s.MarkAllRead(ctx)
	if err != nil || len(all) != 1 || all[0].ChannelID != b.ID || all[0].Unread != 0 {
		t.Errorf("mark all read = %+v, %v", all, err)
	}
	states, _ = s.ChannelStates(ctx)
	for _, st := range states {
		if st.Unread != 0 {
			t.Errorf("%s still unread: %+v", st.Slug, st)
		}
	}
}

func TestChannelMessagesPagination(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	other, _ := s.CreateChannel(ctx, NewChannel{Slug: "b", Name: "B"})
	ids := addMessages(t, s, ch.ID, 5)
	addMessages(t, s, other.ID, 2)

	idsOf := func(ms []Message) []int64 {
		var out []int64
		for _, m := range ms {
			out = append(out, m.ID)
		}
		return out
	}
	tests := []struct {
		name     string
		page     Page
		want     []int64
		wantMore bool
	}{
		{"latest", Page{Limit: 2}, ids[3:5], true},
		{"all", Page{Limit: 10}, ids, false},
		{"older", Page{Before: ids[3], Limit: 2}, ids[1:3], true},
		{"oldest", Page{Before: ids[1], Limit: 2}, ids[0:1], false},
		{"newer", Page{After: ids[1], Limit: 2}, ids[2:4], true},
		{"newest", Page{After: ids[3], Limit: 2}, ids[4:5], false},
		{"between", Page{After: ids[0], Before: ids[4], Limit: 10}, ids[1:4], false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ms, more, err := s.ChannelMessages(ctx, ch.ID, tt.page)
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(idsOf(ms)) != fmt.Sprint(tt.want) || more != tt.wantMore {
				t.Errorf("ids = %v more = %v; want %v more = %v", idsOf(ms), more, tt.want, tt.wantMore)
			}
		})
	}
	if _, _, err := s.ChannelMessages(ctx, 999, Page{Limit: 1}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown channel: %v", err)
	}
}

func TestDeleteMessage(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	ids := addMessages(t, s, ch.ID, 1)
	if err := s.DeleteMessage(ctx, ids[0]); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteMessage(ctx, ids[0]); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
	events, _ := s.EventsSince(ctx, 2, 10)
	if len(events) != 1 || events[0].Type != EventMessageDeleted ||
		string(events[0].Payload) != fmt.Sprintf(`{"channel_id":%d,"id":%d}`, ch.ID, ids[0]) {
		t.Errorf("events = %+v", events)
	}
}

func TestPrune(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	start := s.now()
	byDays, _ := s.CreateChannel(ctx, NewChannel{Slug: "days", Name: "D", RetentionDays: ptr(7)})
	byCount, _ := s.CreateChannel(ctx, NewChannel{Slug: "count", Name: "C", RetentionCount: ptr(2)})
	forever, _ := s.CreateChannel(ctx, NewChannel{Slug: "forever", Name: "F"})

	oldDays := addMessages(t, s, byDays.ID, 2)
	addMessages(t, s, forever.ID, 2)
	s.now = func() time.Time { return start.Add(8 * 24 * time.Hour) }
	recentDays := addMessages(t, s, byDays.ID, 1)
	countIDs := addMessages(t, s, byCount.ID, 5)
	seq, _ := s.CurrentSeq(ctx)

	res, err := s.Prune(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Messages != 5 {
		t.Errorf("pruned %d messages, want 5 (2 by age, 3 by count)", res.Messages)
	}
	count := func(ch int64) int {
		ms, _, _ := s.ChannelMessages(ctx, ch, Page{Limit: 100})
		return len(ms)
	}
	if count(byDays.ID) != 1 || count(byCount.ID) != 2 || count(forever.ID) != 2 {
		t.Errorf("left: days %d, count %d, forever %d", count(byDays.ID), count(byCount.ID), count(forever.ID))
	}
	if _, err := s.MessageByID(ctx, recentDays[0]); err != nil {
		t.Error("recent message pruned")
	}

	events, _ := s.EventsSince(ctx, seq, 10)
	want := map[int64]int64{byDays.ID: oldDays[1], byCount.ID: countIDs[2]}
	if len(events) != 2 {
		t.Fatalf("events = %v, want one channel.pruned per channel", events)
	}
	for _, e := range events {
		var p struct{ ChannelID, UpToID int64 }
		_ = json.Unmarshal(e.Payload, &struct {
			ChannelID *int64 `json:"channel_id"`
			UpToID    *int64 `json:"up_to_id"`
		}{&p.ChannelID, &p.UpToID})
		if e.Type != EventChannelPruned || want[p.ChannelID] != p.UpToID {
			t.Errorf("event %s %s, want up_to_id %d", e.Type, e.Payload, want[p.ChannelID])
		}
	}

	// A second run has nothing to do.
	if res, _ := s.Prune(ctx); res.Messages != 0 {
		t.Errorf("second prune removed %d messages", res.Messages)
	}

	// Events older than the retention are purged.
	s.now = func() time.Time { return start.Add(8*24*time.Hour + EventRetention + time.Hour) }
	res, _ = s.Prune(ctx)
	if res.Events == 0 {
		t.Error("old events not purged")
	}
	// Only the event of this last prune is left (the recent message of
	// "days" is now too old as well).
	if left := eventTypes(t, s, 0); fmt.Sprint(left) != "["+EventChannelPruned+"]" {
		t.Errorf("events left = %v", left)
	}
}

func TestTimeline(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	ids := addMessages(t, s, ch.ID, 4)
	// 25 Nov 23:30 UTC, 26 Nov 00:30 UTC, twice 26 Nov 10:00 UTC.
	at := []string{"2026-11-25T23:30:00Z", "2026-11-26T00:30:00Z", "2026-11-26T10:00:00Z", "2026-11-26T10:00:00Z"}
	for i, id := range ids {
		ts, _ := time.Parse(time.RFC3339, at[i])
		if _, err := s.db.Exec("UPDATE messages SET created_at = ? WHERE id = ?", ts.UnixMilli(), id); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		tz   int
		want string
	}{
		{0, fmt.Sprintf("[{2026-11-25 1 %d} {2026-11-26 3 %d}]", ids[0], ids[1])},
		// Paris in winter: 23:30 UTC is already the 26th.
		{60, fmt.Sprintf("[{2026-11-26 4 %d}]", ids[0])},
		// New York: 00:30 UTC is still the 25th.
		{-300, fmt.Sprintf("[{2026-11-25 2 %d} {2026-11-26 2 %d}]", ids[0], ids[2])},
	}
	for _, tt := range tests {
		days, err := s.Timeline(ctx, ch.ID, tt.tz)
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(days); got != tt.want {
			t.Errorf("tz %d: %s; want %s", tt.tz, got, tt.want)
		}
	}
	if _, err := s.Timeline(ctx, 999, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown channel: %v", err)
	}
}

func TestUnreadLevel(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	post := func(tone, prio, thread string) int64 {
		t.Helper()
		c, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, Priority: prio, Tone: tone, ThreadKey: thread, Content: "x"})
		if err != nil {
			t.Fatal(err)
		}
		return c.Message.ID
	}
	level := func() string {
		t.Helper()
		states, err := s.ChannelStates(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return states[0].UnreadLevel
	}
	check := func(step, want string) {
		t.Helper()
		if got := level(); got != want {
			t.Errorf("%s: level %q, want %q", step, got, want)
		}
	}

	post("info", PriorityNormal, "")
	check("plain", "")
	post("warning", PriorityNormal, "disk")
	check("warning", "warn")
	post("success", PriorityNormal, "disk")
	check("thread recovered", "")
	down := post("error", PriorityNormal, "web")
	check("error", "danger")
	if _, err := s.ResolveMessage(ctx, down, true); err != nil {
		t.Fatal(err)
	}
	check("resolved by hand", "")
	last := post("", PriorityUrgent, "")
	check("urgent", "danger")
	st, err := s.MarkRead(ctx, ch.ID, last-1, false)
	if err != nil || st.UnreadLevel != "danger" {
		t.Errorf("read before the urgent one: %+v, %v", st, err)
	}
	st, err = s.MarkRead(ctx, ch.ID, last, false)
	if err != nil || st.UnreadLevel != "" {
		t.Errorf("all read: %+v, %v", st, err)
	}
	check("all read", "")
}
