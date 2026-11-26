package store

import (
	"context"
	"errors"
	"testing"
)

func TestDeviceTransportCreatedWithSession(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	dev, _, err := s.CreateDeviceSession(ctx, NewSession{DeviceName: "Pixel", DeviceKind: DeviceAndroid,
		TokenHash: []byte("g1"), Kind: SessionBearer, Transport: "native"})
	if err != nil {
		t.Fatal(err)
	}
	trs, err := s.DeviceTransports(ctx, dev.ID)
	if err != nil || len(trs) != 1 || trs[0].Kind != "native" || !trs[0].Enabled {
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
