package store

import (
	"context"
	"errors"
	"testing"
)

func TestDeviceTransportCreatedWithSession(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	dev, _, err := s.CreateDeviceSession(ctx, NewSession{DeviceName: "Pixel", DeviceKind: DeviceGotify,
		TokenHash: []byte("g1"), Kind: SessionGotify, Transport: "gotify_ws"})
	if err != nil {
		t.Fatal(err)
	}
	trs, err := s.DeviceTransports(ctx, dev.ID)
	if err != nil || len(trs) != 1 || trs[0].Kind != "gotify_ws" || !trs[0].Enabled {
		t.Fatalf("transports = %+v, %v", trs, err)
	}
	web, _, _ := s.CreateDeviceSession(ctx, newWebSession("w1", nil))
	if trs, _ := s.DeviceTransports(ctx, web.ID); len(trs) != 0 {
		t.Errorf("web device has transports: %+v", trs)
	}
}

func TestDeviceChannelModes(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	dev, _, _ := s.CreateDeviceSession(ctx, newWebSession("w1", nil))
	a, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	b, _ := s.CreateChannel(ctx, NewChannel{Slug: "b", Name: "B", DefaultMode: ModeSilent})

	mode := func(ch int64) string {
		t.Helper()
		m, err := s.EffectiveMode(ctx, dev.ID, ch)
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	if mode(a.ID) != ModeNormal || mode(b.ID) != ModeSilent {
		t.Fatalf("defaults: %s %s", mode(a.ID), mode(b.ID))
	}

	seq, _ := s.CurrentSeq(ctx)
	got, err := s.SetDeviceChannelModes(ctx, dev.ID, map[int64]string{a.ID: ModeMute, b.ID: ModeNormal})
	if err != nil || len(got) != 2 {
		t.Fatalf("set = %v, %v", got, err)
	}
	if mode(a.ID) != ModeMute || mode(b.ID) != ModeNormal {
		t.Errorf("after set: %s %s", mode(a.ID), mode(b.ID))
	}
	if types := eventTypes(t, s, seq); len(types) != 1 || types[0] != EventSettingsUpdated {
		t.Errorf("events = %v", types)
	}

	// Empty mode: back to the channel's default.
	got, err = s.SetDeviceChannelModes(ctx, dev.ID, map[int64]string{b.ID: ""})
	if err != nil || len(got) != 1 || got[a.ID] != ModeMute {
		t.Fatalf("reset = %v, %v", got, err)
	}
	if mode(b.ID) != ModeSilent {
		t.Errorf("reset b = %s", mode(b.ID))
	}
	if modes, _ := s.DeviceChannelModes(ctx, dev.ID); len(modes) != 1 {
		t.Errorf("modes = %v", modes)
	}

	if _, err := s.SetDeviceChannelModes(ctx, dev.ID, map[int64]string{a.ID: "loud"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad mode: %v", err)
	}
	if _, err := s.SetDeviceChannelModes(ctx, dev.ID, map[int64]string{999: ModeMute}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown channel: %v", err)
	}
	if _, err := s.SetDeviceChannelModes(ctx, 999, map[int64]string{a.ID: ModeMute}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown device: %v", err)
	}
	if _, err := s.EffectiveMode(ctx, dev.ID, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown channel mode: %v", err)
	}

	// Deleting the channel removes its settings.
	if err := s.DeleteChannel(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if modes, _ := s.DeviceChannelModes(ctx, dev.ID); len(modes) != 0 {
		t.Errorf("modes after delete = %v", modes)
	}
}

func TestCheckOneTimeCode(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	if _, err := s.CreateOneTimeCode(ctx, CodePairGotify, []byte("c1"), "Gotify", 0); err == nil {
		// a zero TTL code is expired at once; only check it is not valid
		if ok, _ := s.CheckOneTimeCode(ctx, CodePairGotify, []byte("c1")); ok {
			t.Error("expired code valid")
		}
	}
	_, _ = s.CreateOneTimeCode(ctx, CodePairGotify, []byte("c2"), "Gotify", 10*60*1e9)
	for i := range 2 {
		if ok, err := s.CheckOneTimeCode(ctx, CodePairGotify, []byte("c2")); !ok || err != nil {
			t.Fatalf("check %d = %v, %v", i, ok, err)
		}
	}
	if ok, _ := s.CheckOneTimeCode(ctx, CodePairNative, []byte("c2")); ok {
		t.Error("other kind valid")
	}
	if _, err := s.ConsumeOneTimeCode(ctx, CodePairGotify, []byte("c2")); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.CheckOneTimeCode(ctx, CodePairGotify, []byte("c2")); ok {
		t.Error("used code valid")
	}
}

func TestMessagesBeforeAndDeleteAll(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	b, _ := s.CreateChannel(ctx, NewChannel{Slug: "b", Name: "B"})
	ida := addMessages(t, s, a.ID, 3)
	idb := addMessages(t, s, b.ID, 2)

	all, more, err := s.MessagesBefore(ctx, 0, 0, 4)
	if err != nil || !more || len(all) != 4 || all[0].ID != idb[1] {
		t.Fatalf("page 1 = %d msgs, more %v, %v", len(all), more, err)
	}
	rest, more, _ := s.MessagesBefore(ctx, 0, all[3].ID, 4)
	if more || len(rest) != 1 || rest[0].ID != ida[0] {
		t.Fatalf("page 2 = %+v, more %v", rest, more)
	}
	inA, _, _ := s.MessagesBefore(ctx, a.ID, ida[2], 10)
	if len(inA) != 2 || inA[0].ID != ida[1] {
		t.Errorf("channel a before = %+v", inA)
	}

	seq, _ := s.CurrentSeq(ctx)
	n, err := s.DeleteAllMessages(ctx, a.ID)
	if err != nil || n != 3 {
		t.Fatalf("delete a = %d, %v", n, err)
	}
	if left, _, _ := s.MessagesBefore(ctx, 0, 0, 10); len(left) != 2 {
		t.Errorf("left = %d", len(left))
	}
	n, _ = s.DeleteAllMessages(ctx, 0)
	if n != 2 {
		t.Errorf("delete all = %d", n)
	}
	if types := eventTypes(t, s, seq); len(types) != 2 || types[0] != EventChannelPruned {
		t.Errorf("events = %v", types)
	}
	if n, err := s.DeleteAllMessages(ctx, 0); n != 0 || err != nil {
		t.Errorf("delete nothing = %d, %v", n, err)
	}
}

func TestChannelByAppID(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})
	b, _ := s.CreateChannel(ctx, NewChannel{Slug: "b", Name: "B"})
	if _, err := s.db.Exec("UPDATE channels SET gotify_app_id = 42 WHERE id = ?", b.ID); err != nil {
		t.Fatal(err)
	}
	if ch, err := s.ChannelByAppID(ctx, a.ID); err != nil || ch.ID != a.ID || ch.AppID() != a.ID {
		t.Errorf("a = %+v, %v", ch, err)
	}
	if ch, err := s.ChannelByAppID(ctx, 42); err != nil || ch.ID != b.ID || ch.AppID() != 42 {
		t.Errorf("b = %+v, %v", ch, err)
	}
	if _, err := s.ChannelByAppID(ctx, 99); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
}
