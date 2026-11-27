package store

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestThreadModes(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	clock := time.UnixMilli(1_763_694_120_000)
	s.now = func() time.Time { return clock }
	a, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	phone, _, _ := s.CreateDeviceSession(ctx, newWebSession("p", nil))
	pc, _, _ := s.CreateDeviceSession(ctx, newWebSession("c", nil))
	sub := func(endpoint string) json.RawMessage {
		return json.RawMessage(`{"endpoint":"` + endpoint + `","keys":{"p256dh":"x","auth":"y"},"payload_mode":"content"}`)
	}
	tp, _ := s.AddPushTransport(ctx, phone.ID, TransportWebPush, "https://push.example/p", sub("https://push.example/p"))
	tc, _ := s.AddPushTransport(ctx, pc.ID, TransportWebPush, "https://push.example/c", sub("https://push.example/c"))
	// The PC has channel a silent: a muted thread stays muted there, a
	// silent one silent.
	if _, err := s.SetDeviceChannelModes(ctx, pc.ID, map[int64]string{a.ID: ModeSilent}); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []struct{ key, mode string }{{"", ModeMute}, {"k", ModeNormal}, {"k", "loud"}} {
		if err := s.SetThreadMode(ctx, a.ID, bad.key, bad.mode); !errors.Is(err, ErrInvalid) {
			t.Errorf("SetThreadMode(%q, %q) = %v, want ErrInvalid", bad.key, bad.mode, err)
		}
	}
	if err := s.SetThreadMode(ctx, 999, "k", ModeMute); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown channel: %v", err)
	}
	if err := s.SetThreadMode(ctx, a.ID, "nas", ModeSilent); err != nil {
		t.Fatal(err)
	}
	if err := s.SetThreadMode(ctx, a.ID, "ups", ModeMute); err != nil {
		t.Fatal(err)
	}
	list, err := s.ThreadModes(ctx)
	if err != nil || len(list) != 2 || list[0].ThreadKey != "nas" || list[1].Mode != ModeMute {
		t.Fatalf("ThreadModes = %+v, %v", list, err)
	}

	send := func(key, prio string) Message {
		t.Helper()
		c, err := s.CreateMessage(ctx, NewMessage{ChannelID: a.ID, Priority: prio, Content: "x", ThreadKey: key})
		if err != nil {
			t.Fatal(err)
		}
		return c.Message
	}
	nasNormal := send("nas", PriorityNormal)
	nasUrgent := send("nas", PriorityUrgent)
	upsUrgent := send("ups", PriorityUrgent)
	other := send("other", PriorityNormal)

	due, err := s.DueDeliveries(ctx, clock, 100)
	if err != nil {
		t.Fatal(err)
	}
	type key struct{ msg, tr int64 }
	got := map[key]string{}
	for _, d := range due {
		got[key{d.MessageID, d.TransportID}] = d.Level
	}
	want := map[key]string{
		{nasNormal.ID, tp.ID}: "silent", {nasNormal.ID, tc.ID}: "silent",
		{nasUrgent.ID, tp.ID}: "urgent", {nasUrgent.ID, tc.ID}: "urgent",
		{other.ID, tp.ID}: "normal", {other.ID, tc.ID}: "silent",
	}
	if len(got) != len(want) {
		t.Errorf("deliveries = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("delivery %v = %q, want %q", k, got[k], v)
		}
	}

	// MessageMode (the Android app's stream) agrees.
	for _, c := range []struct {
		dev  int64
		m    Message
		want string
	}{
		{phone.ID, nasNormal, ModeSilent}, {pc.ID, nasNormal, ModeSilent},
		{phone.ID, upsUrgent, ModeMute}, {phone.ID, other, ModeNormal}, {pc.ID, other, ModeSilent},
	} {
		if mode, err := s.MessageMode(ctx, c.dev, c.m); err != nil || mode != c.want {
			t.Errorf("MessageMode(%d, %q) = %q, %v; want %q", c.dev, c.m.ThreadKey, mode, err, c.want)
		}
	}

	// Each change is an event, for the clients.
	seq, _ := s.CurrentSeq(ctx)
	if err := s.SetThreadMode(ctx, a.ID, "ups", ModeSilent); err != nil {
		t.Fatal(err)
	}
	evs, _ := s.EventsSince(ctx, seq, 10)
	if len(evs) != 1 || evs[0].Type != EventThreadMode || string(evs[0].Payload) != `{"channel_id":`+itoa(a.ID)+`,"thread_key":"ups","mode":"silent"}` {
		t.Errorf("events = %+v", evs)
	}

	// Back to the channel's mode.
	if err := s.SetThreadMode(ctx, a.ID, "ups", ""); err != nil {
		t.Fatal(err)
	}
	if mode, _ := s.MessageMode(ctx, phone.ID, upsUrgent); mode != ModeNormal {
		t.Errorf("after reset: %q", mode)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestQuieterMode(t *testing.T) {
	for _, c := range [][3]string{
		{ModeNormal, "", ModeNormal}, {ModeNormal, ModeSilent, ModeSilent}, {ModeSilent, ModeNormal, ModeSilent},
		{ModeMute, ModeSilent, ModeMute}, {ModeSilent, ModeMute, ModeMute}, {"", "", ModeNormal},
	} {
		if got := QuieterMode(c[0], c[1]); got != c[2] {
			t.Errorf("QuieterMode(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}
