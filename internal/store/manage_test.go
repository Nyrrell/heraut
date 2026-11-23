package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

func TestUpdateCategory(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	infra, _ := s.CreateCategory(ctx, "Infra", 0)
	_, _ = s.CreateCategory(ctx, "Maison", 1)

	c, err := s.UpdateCategory(ctx, infra.ID, "  Serveurs ", 5)
	if err != nil || c.Name != "Serveurs" || c.Position != 5 {
		t.Fatalf("UpdateCategory = %+v, %v", c, err)
	}
	cats, _ := s.Categories(ctx)
	if cats[0].Name != "Maison" || cats[1].Name != "Serveurs" {
		t.Errorf("categories = %+v", cats)
	}
	if _, err := s.UpdateCategory(ctx, infra.ID, "Maison", 0); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate name: %v", err)
	}
	if _, err := s.UpdateCategory(ctx, infra.ID, " ", 0); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty name: %v", err)
	}
	if _, err := s.UpdateCategory(ctx, 999, "X", 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: %v", err)
	}
	got := eventTypes(t, s, 0)
	if want := []string{EventCategoryCreated, EventCategoryCreated, EventCategoryUpdated}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("events = %v, want %v (failed updates emit nothing)", got, want)
	}
}

func TestUpdateChannel(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	cat, _ := s.CreateCategory(ctx, "Infra", 0)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "nas", Name: "NAS", Color: ptr(0xff0000), RetentionDays: ptr(7)})
	_, _ = s.CreateChannel(ctx, NewChannel{Slug: "taken", Name: "Pris"})
	seq, _ := s.CurrentSeq(ctx)

	up, err := s.UpdateChannel(ctx, ch.ID, NewChannel{
		Slug: "stockage", Name: " Stockage ", CategoryID: &cat.ID, Icon: "💾",
		Position: 3, DefaultMode: ModeSilent, RetentionCount: ptr(100),
	})
	if err != nil {
		t.Fatal(err)
	}
	if up.Slug != "stockage" || up.Name != "Stockage" || *up.CategoryID != cat.ID || up.Color != nil ||
		up.RetentionDays != nil || *up.RetentionCount != 100 || up.DefaultMode != ModeSilent || up.Icon != "💾" {
		t.Errorf("updated = %+v", up)
	}
	if got, _ := s.ChannelByID(ctx, ch.ID); got.Slug != "stockage" || got.Position != 3 {
		t.Errorf("stored = %+v", got)
	}

	events, _ := s.EventsSince(ctx, seq, 10)
	if len(events) != 1 || events[0].Type != EventChannelUpdated {
		t.Fatalf("events = %+v", events)
	}
	var p struct {
		Channel map[string]any `json:"channel"`
	}
	_ = json.Unmarshal(events[0].Payload, &p)
	if p.Channel["slug"] != "stockage" || p.Channel["default_mode"] != "silent" {
		t.Errorf("payload = %s", events[0].Payload)
	}

	cases := []struct {
		name string
		nc   NewChannel
		want error
	}{
		{"slug taken", NewChannel{Slug: "taken", Name: "x"}, ErrConflict},
		{"bad slug", NewChannel{Slug: "Bad Slug", Name: "x"}, ErrInvalid},
		{"bad mode", NewChannel{Slug: "ok", Name: "x", DefaultMode: "loud"}, ErrInvalid},
		{"unknown category", NewChannel{Slug: "ok", Name: "x", CategoryID: ptr(int64(99))}, ErrNotFound},
	}
	for _, c := range cases {
		if _, err := s.UpdateChannel(ctx, ch.ID, c.nc); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
	if _, err := s.UpdateChannel(ctx, 999, NewChannel{Slug: "ok", Name: "x"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown channel: %v", err)
	}
}

func TestUpdateToken(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	backups, _ := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"})
	alerts, _ := s.CreateChannel(ctx, NewChannel{Slug: "alerts", Name: "Alertes"})
	tok, _ := s.CreateToken(ctx, newToken("aaaaaaaa", "native", backups.ID))

	up, err := s.UpdateToken(ctx, tok.ID, TokenUpdate{
		Name: "nas", DefaultChannelID: alerts.ID, Allowed: AllowList{IDs: []int64{backups.ID}}, RatePerMin: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if up.Name != "nas" || up.DefaultChannelID != alerts.ID || !up.Allowed.Allows(backups.ID) || up.RatePerMin != 5 ||
		up.Prefix != "aaaaaaaa" || up.Kind != "native" {
		t.Errorf("updated = %+v", up)
	}
	// The secret did not change.
	if got, err := s.TokenBySecretHash(ctx, []byte("hash-aaaaaaaa")); err != nil || got.ID != tok.ID {
		t.Errorf("lookup after update = %+v, %v", got, err)
	}

	bad := []struct {
		name string
		u    TokenUpdate
		want error
	}{
		{"no name", TokenUpdate{DefaultChannelID: alerts.ID, RatePerMin: 1}, ErrInvalid},
		{"zero rate", TokenUpdate{Name: "x", DefaultChannelID: alerts.ID}, ErrInvalid},
		{"unknown default", TokenUpdate{Name: "x", DefaultChannelID: 99, RatePerMin: 1}, ErrNotFound},
		{"unknown allowed", TokenUpdate{Name: "x", DefaultChannelID: alerts.ID, Allowed: AllowList{IDs: []int64{99}}, RatePerMin: 1}, ErrNotFound},
	}
	for _, c := range bad {
		if _, err := s.UpdateToken(ctx, tok.ID, c.u); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
	if _, err := s.UpdateToken(ctx, 999, TokenUpdate{Name: "x", DefaultChannelID: alerts.ID, RatePerMin: 1}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown token: %v", err)
	}

	// Moving the token frees its old default channel.
	if err := s.DeleteChannel(ctx, backups.ID); err != nil {
		t.Errorf("delete freed channel: %v", err)
	}
	if got, _ := s.TokenByID(ctx, tok.ID); len(got.Allowed.IDs) != 0 {
		t.Errorf("allow list after channel deletion = %+v", got.Allowed)
	}
}

func TestRenameDevice(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	d, _, err := s.CreateDeviceSession(ctx, NewSession{DeviceName: "PC", DeviceKind: DeviceWeb, TokenHash: []byte("h"), Kind: SessionCookie})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RenameDevice(ctx, d.ID, " PC bureau "); err != nil {
		t.Fatal(err)
	}
	if devs, _ := s.Devices(ctx); devs[0].Name != "PC bureau" {
		t.Errorf("devices = %+v", devs)
	}
	if err := s.RenameDevice(ctx, d.ID, ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty name: %v", err)
	}
	if err := s.RenameDevice(ctx, 999, "x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown device: %v", err)
	}
}
