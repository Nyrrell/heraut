package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestDeliveries(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	clock := time.UnixMilli(1_763_694_120_000)
	s.now = func() time.Time { return clock }
	a, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	quiet, _ := s.CreateChannel(ctx, NewChannel{Slug: "q", Name: "Q", DefaultMode: ModeSilent})

	phone, _, _ := s.CreateDeviceSession(ctx, newWebSession("p", nil))
	pc, _, _ := s.CreateDeviceSession(ctx, newWebSession("c", nil))
	none, _, _ := s.CreateDeviceSession(ctx, newWebSession("n", nil)) // no push
	_ = none
	sub := func(endpoint string) json.RawMessage {
		return json.RawMessage(`{"endpoint":"` + endpoint + `","keys":{"p256dh":"x","auth":"y"},"payload_mode":"content"}`)
	}
	tp, err := s.AddPushTransport(ctx, phone.ID, TransportWebPush, "https://push.example/p", sub("https://push.example/p"))
	if err != nil || tp.PayloadMode != PayloadContent || !tp.Enabled {
		t.Fatalf("add: %+v %v", tp, err)
	}
	tc, _ := s.AddPushTransport(ctx, pc.ID, TransportWebPush, "https://push.example/c", sub("https://push.example/c"))
	if _, err := s.AddPushTransport(ctx, phone.ID, "carrier-pigeon", "x", sub("x")); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown kind: %v", err)
	}
	// The PC mutes channel a.
	if _, err := s.SetDeviceChannelModes(ctx, pc.ID, map[int64]string{a.ID: ModeMute}); err != nil {
		t.Fatal(err)
	}

	send := func(ch int64, prio string) int64 {
		t.Helper()
		c, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch, Priority: prio, Content: "x"})
		if err != nil {
			t.Fatal(err)
		}
		return c.Message.ID
	}
	m1 := send(a.ID, PriorityNormal)
	m2 := send(quiet.ID, PriorityNormal)
	m3 := send(quiet.ID, PriorityUrgent)

	due, err := s.DueDeliveries(ctx, clock, 100)
	if err != nil {
		t.Fatal(err)
	}
	type key struct {
		msg, tr int64
	}
	got := map[key]string{}
	for _, d := range due {
		got[key{d.MessageID, d.TransportID}] = d.Level
	}
	want := map[key]string{
		{m1, tp.ID}: "normal",
		{m2, tp.ID}: "silent", {m2, tc.ID}: "silent",
		{m3, tp.ID}: "urgent", {m3, tc.ID}: "urgent",
	}
	if len(got) != len(want) {
		t.Errorf("deliveries = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("delivery %v = %q, want %q", k, got[k], v)
		}
	}

	// Retry, finish.
	d := due[0]
	if err := s.RetryDelivery(ctx, d.ID, clock.Add(time.Minute), "status 503"); err != nil {
		t.Fatal(err)
	}
	if next, ok, err := s.NextDeliveryAt(ctx); err != nil || !ok || !next.Equal(clock) {
		t.Errorf("next = %v %v %v", next, ok, err)
	}
	for _, d := range due[1:] {
		_ = s.FinishDelivery(ctx, d.ID, DeliverySent, "")
	}
	if next, ok, _ := s.NextDeliveryAt(ctx); !ok || !next.Equal(clock.Add(time.Minute)) {
		t.Errorf("next after retry = %v", next)
	}
	if left, _ := s.DueDeliveries(ctx, clock, 100); len(left) != 0 {
		t.Errorf("not due yet: %v", left)
	}

	// The same browser subscribes again after a new login: one transport.
	tp2, _ := s.AddPushTransport(ctx, pc.ID, TransportWebPush, "https://push.example/p", sub("https://push.example/p"))
	if _, err := s.TransportByID(ctx, tp.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("old transport kept: %v", err)
	}
	if left, _ := s.DueDeliveries(ctx, clock.Add(time.Hour), 100); len(left) != 0 {
		t.Errorf("deliveries of the replaced transport kept: %v", left)
	}

	// A disabled transport gets nothing; the device falls back to nothing.
	off := false
	if _, err := s.UpdateTransport(ctx, pc.ID, tp2.ID, TransportPatch{Enabled: &off}); err != nil {
		t.Fatal(err)
	}
	signal := PayloadSignal
	if tr, err := s.UpdateTransport(ctx, pc.ID, tc.ID, TransportPatch{PayloadMode: &signal}); err != nil || tr.PayloadMode != PayloadSignal {
		t.Errorf("payload mode: %+v %v", tr, err)
	}
	if _, err := s.UpdateTransport(ctx, phone.ID, tc.ID, TransportPatch{Enabled: &off}); !errors.Is(err, ErrNotFound) {
		t.Errorf("another device's transport: %v", err)
	}
	m4 := send(quiet.ID, PriorityNormal)
	due, _ = s.DueDeliveries(ctx, clock.Add(time.Hour), 100)
	if len(due) != 1 || due[0].MessageID != m4 || due[0].TransportID != tc.ID {
		t.Errorf("with tp2 disabled: %+v", due)
	}

	// Failures: gone disables at once, others after MaxTransportFailures.
	if err := s.TransportResult(ctx, tc.ID, false, true); err != nil {
		t.Fatal(err)
	}
	if tr, _ := s.TransportByID(ctx, tc.ID); tr.Enabled || tr.DisabledReason != "gone" {
		t.Errorf("gone: %+v", tr)
	}
	on := true
	_, _ = s.UpdateTransport(ctx, pc.ID, tc.ID, TransportPatch{Enabled: &on})
	for range MaxTransportFailures - 1 {
		_ = s.TransportResult(ctx, tc.ID, false, false)
	}
	if tr, _ := s.TransportByID(ctx, tc.ID); !tr.Enabled || tr.Failures != MaxTransportFailures-1 {
		t.Errorf("before the limit: %+v", tr)
	}
	_ = s.TransportResult(ctx, tc.ID, false, false)
	if tr, _ := s.TransportByID(ctx, tc.ID); tr.Enabled || tr.DisabledReason != "too_many_failures" {
		t.Errorf("at the limit: %+v", tr)
	}
	_, _ = s.UpdateTransport(ctx, pc.ID, tc.ID, TransportPatch{Enabled: &on})
	_ = s.TransportResult(ctx, tc.ID, true, false)
	if tr, _ := s.TransportByID(ctx, tc.ID); tr.Failures != 0 || tr.LastOKAt == nil {
		t.Errorf("after success: %+v", tr)
	}

	// Revoking the device removes its transports.
	if err := s.RevokeDevice(ctx, pc.ID); err != nil {
		t.Fatal(err)
	}
	if trs, _ := s.DeviceTransports(ctx, pc.ID); len(trs) != 0 {
		t.Errorf("revoked device keeps %d transports", len(trs))
	}
	if n, err := s.Unread(ctx, quiet.ID); err != nil || n != 3 {
		t.Errorf("unread = %d, %v", n, err)
	}
}
