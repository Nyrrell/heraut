package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nyrrell/heraut/internal/store"
)

func openStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "h.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

// The SQL that queues deliveries applies the same table as LevelFor.
func TestLevelForSQLMatches(t *testing.T) {
	st := openStore(t)
	for _, mode := range []string{store.ModeNormal, store.ModeSilent, store.ModeMute} {
		for _, prio := range []string{store.PrioritySilent, store.PriorityNormal, store.PriorityUrgent} {
			got, err := st.LevelForSQL(context.Background(), prio, mode)
			if err != nil {
				t.Fatal(err)
			}
			if want := LevelFor(prio, mode); got != string(want) {
				t.Errorf("mode %s, priority %s: SQL %q, Go %q", mode, prio, got, want)
			}
		}
	}
}

type fakeTransport struct {
	mu   sync.Mutex
	errs []error // returned in order, then nil
	got  []Notification
}

func (f *fakeTransport) Kind() string { return store.TransportWebPush }

func (f *fakeTransport) Deliver(_ context.Context, _ store.DeviceTransport, n Notification) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.got = append(f.got, n)
	if len(f.errs) == 0 {
		return nil
	}
	err := f.errs[0]
	f.errs = f.errs[1:]
	return err
}

func TestWorker(t *testing.T) {
	ctx := context.Background()
	st := openStore(t)
	ch, _ := st.CreateChannel(ctx, store.NewChannel{Slug: "backups", Name: "Sauvegardes"})
	dev, _, _ := st.CreateDeviceSession(ctx, store.NewSession{DeviceName: "Pixel", DeviceKind: store.DeviceWeb,
		TokenHash: []byte("s"), Kind: store.SessionCookie})
	cfg := json.RawMessage(`{"endpoint":"https://push.example/x","keys":{},"payload_mode":"content"}`)
	tr, err := st.AddPushTransport(ctx, dev.ID, store.TransportWebPush, "https://push.example/x", cfg)
	if err != nil {
		t.Fatal(err)
	}

	fake := &fakeTransport{}
	presence := NewPresence()
	w := NewWorker(st, slog.New(slog.NewTextHandler(io.Discard, nil)), presence, fake)
	// Ahead of the store's clock, which dates the deliveries.
	clock := time.Now().Add(time.Minute)
	w.now = func() time.Time { return clock }

	send := func(content string) int64 {
		t.Helper()
		c, err := st.CreateMessage(ctx, store.NewMessage{ChannelID: ch.ID, Priority: store.PriorityUrgent,
			Title: "Sauvegarde NAS", Content: content})
		if err != nil {
			t.Fatal(err)
		}
		return c.Message.ID
	}

	// Sent, with the content payload.
	id := send("Terminée\n\n  en   3 min " + strings.Repeat("é", 300))
	w.RunOnce(ctx)
	if len(fake.got) != 1 {
		t.Fatalf("sent %d", len(fake.got))
	}
	var p Payload
	_ = json.Unmarshal(fake.got[0].Payload, &p)
	if p.V != 1 || p.Message != id || p.Channel != ch.ID || p.Level != Urgent || p.Name != "Sauvegardes" ||
		p.Title != "Sauvegarde NAS" || !strings.HasPrefix(p.Body, "Terminée\nen 3 min é") || len([]rune(p.Body)) != BodyMax ||
		p.URL != "/c/backups/m/"+itoa(id) || p.Unread != 1 {
		t.Errorf("payload = %+v", p)
	}
	if tr2, _ := st.TransportByID(ctx, tr.ID); tr2.LastOKAt == nil {
		t.Error("last_ok_at not set")
	}

	// On screen: skipped.
	presence.Set(dev.ID, true)
	send("b")
	w.RunOnce(ctx)
	if len(fake.got) != 1 {
		t.Errorf("sent while on screen")
	}
	presence.Set(dev.ID, false)

	// Temporary errors are retried with backoff, even if the app opens.
	fake.errs = []error{&Retry{Err: errors.New("503")}, &Retry{After: 10 * time.Minute, Err: errors.New("429")}}
	send("c")
	w.RunOnce(ctx) // fails, retry in 30 s
	if n, _, _ := st.NextDeliveryAt(ctx); !n.Equal(time.UnixMilli(clock.Add(30 * time.Second).UnixMilli())) {
		t.Errorf("first retry at %v", n)
	}
	presence.Set(dev.ID, true)
	clock = clock.Add(30 * time.Second)
	w.RunOnce(ctx) // fails, Retry-After 10 min > 1 min
	if n, _, _ := st.NextDeliveryAt(ctx); !n.Equal(time.UnixMilli(clock.Add(10 * time.Minute).UnixMilli())) {
		t.Errorf("second retry at %v", n)
	}
	clock = clock.Add(10 * time.Minute)
	w.RunOnce(ctx)
	if len(fake.got) != 4 {
		t.Errorf("attempts = %d, want 4", len(fake.got))
	}
	if _, ok, _ := st.NextDeliveryAt(ctx); ok {
		t.Error("still pending")
	}
	presence.Set(dev.ID, false)

	// Signal mode: no content in the push.
	signal := store.PayloadSignal
	_, _ = st.UpdateTransport(ctx, dev.ID, tr.ID, store.TransportPatch{PayloadMode: &signal})
	send("secret")
	w.RunOnce(ctx)
	last := string(fake.got[len(fake.got)-1].Payload)
	if strings.Contains(last, "secret") || strings.Contains(last, "Sauvegardes") || !strings.Contains(last, `"mid"`) {
		t.Errorf("signal payload = %s", last)
	}

	// Gone: the transport is disabled, nothing more is queued.
	fake.errs = []error{ErrGone}
	send("d")
	w.RunOnce(ctx)
	if tr2, _ := st.TransportByID(ctx, tr.ID); tr2.Enabled {
		t.Error("transport still enabled after gone")
	}
	before := len(fake.got)
	send("e")
	w.RunOnce(ctx)
	if len(fake.got) != before {
		t.Error("sent to a disabled transport")
	}

	// Expired deliveries are dropped.
	on := true
	_, _ = st.UpdateTransport(ctx, dev.ID, tr.ID, store.TransportPatch{Enabled: &on})
	send("old")
	clock = clock.Add(MessageTTL + time.Hour)
	w.RunOnce(ctx)
	if len(fake.got) != before {
		t.Error("expired message sent")
	}

	// The worker wakes up on the hub's signal.
	wake := make(chan struct{}, 1)
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	w.now = time.Now
	go func() { w.Run(runCtx, wake); close(done) }()
	send("live")
	wake <- struct{}{}
	deadline := time.Now().Add(5 * time.Second)
	for {
		fake.mu.Lock()
		n := len(fake.got)
		fake.mu.Unlock()
		if n == before+1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker did not send the live message")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestBackoff(t *testing.T) {
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute}
	for i, w := range want {
		if got := Backoff(i); got != w {
			t.Errorf("Backoff(%d) = %v", i, got)
		}
	}
	if Backoff(20) != time.Hour {
		t.Error("no cap")
	}
}

func TestPresence(t *testing.T) {
	p := NewPresence()
	now := time.Now()
	p.now = func() time.Time { return now }
	p.Set(1, true)
	if !p.Visible(1) || p.Visible(2) {
		t.Error("visible")
	}
	now = now.Add(PresenceTTL + time.Second)
	if p.Visible(1) {
		t.Error("presence does not expire")
	}
	p.Set(1, true)
	p.Set(1, false)
	if p.Visible(1) {
		t.Error("hidden still visible")
	}
}
