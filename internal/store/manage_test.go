package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestUpdateCategory(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	infra, _ := s.CreateCategory(ctx, CategoryFields{Name: "Infra", Position: 0})
	_, _ = s.CreateCategory(ctx, CategoryFields{Name: "Maison", Position: 1})

	c, err := s.UpdateCategory(ctx, infra.ID, CategoryFields{Name: "  Serveurs ", Position: 5})
	if err != nil || c.Name != "Serveurs" || c.Position != 5 {
		t.Fatalf("UpdateCategory = %+v, %v", c, err)
	}
	cats, _ := s.Categories(ctx)
	if cats[0].Name != "Maison" || cats[1].Name != "Serveurs" {
		t.Errorf("categories = %+v", cats)
	}
	if _, err := s.UpdateCategory(ctx, infra.ID, CategoryFields{Name: "Maison", Position: 0}); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate name: %v", err)
	}
	if _, err := s.UpdateCategory(ctx, infra.ID, CategoryFields{Name: " ", Position: 0}); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty name: %v", err)
	}
	if _, err := s.UpdateCategory(ctx, 999, CategoryFields{Name: "X", Position: 0}); !errors.Is(err, ErrNotFound) {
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
	cat, _ := s.CreateCategory(ctx, CategoryFields{Name: "Infra", Position: 0})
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

func TestArrangeChannels(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	infra, _ := s.CreateCategory(ctx, CategoryFields{Name: "Infra", Position: 0})
	a, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A", DefaultMode: ModeNormal})
	b, _ := s.CreateChannel(ctx, NewChannel{Slug: "b", Name: "B", DefaultMode: ModeNormal, CategoryID: &infra.ID})
	c, _ := s.CreateChannel(ctx, NewChannel{Slug: "c", Name: "C", DefaultMode: ModeNormal, CategoryID: &infra.ID, Position: 1})
	if err := s.SetManaged(ctx, ManagedChannel, a.ID, true); err != nil {
		t.Fatal(err)
	}
	seq, _ := s.CurrentSeq(ctx)

	// a moves into Infra, between b and c; b stays where it was.
	if err := s.ArrangeChannels(ctx, &infra.ID, []int64{b.ID, a.ID, c.ID}); err != nil {
		t.Fatal(err)
	}
	for _, w := range []struct {
		id  int64
		pos int
	}{{b.ID, 0}, {a.ID, 1}, {c.ID, 2}} {
		ch, _ := s.ChannelByID(ctx, w.id)
		if ch.CategoryID == nil || *ch.CategoryID != infra.ID || ch.Position != w.pos {
			t.Errorf("channel %s: category %v position %d, want %d at %d", ch.Slug, ch.CategoryID, ch.Position, infra.ID, w.pos)
		}
	}
	if evs, _ := s.EventsSince(ctx, seq, 10); len(evs) != 2 {
		t.Errorf("%d events, want 2 (a and c changed)", len(evs))
	}
	missing := int64(999)
	for name, err := range map[string]error{
		"no category":      s.ArrangeChannels(ctx, nil, []int64{c.ID}),
		"empty":            s.ArrangeChannels(ctx, &infra.ID, nil),
		"twice":            s.ArrangeChannels(ctx, &infra.ID, []int64{a.ID, a.ID}),
		"missing channel":  s.ArrangeChannels(ctx, &infra.ID, []int64{999}),
		"missing category": s.ArrangeChannels(ctx, &missing, []int64{a.ID}),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestArrange(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	a, _ := s.CreateCategory(ctx, CategoryFields{Name: "A", Position: 0})
	b, _ := s.CreateCategory(ctx, CategoryFields{Name: "B", Position: 1})
	c, _ := s.CreateCategory(ctx, CategoryFields{Name: "C", Position: 2})
	if err := s.SetManaged(ctx, ManagedCategory, c.ID, true); err != nil {
		t.Fatal(err)
	}
	loose, _ := s.CreateChannel(ctx, NewChannel{Slug: "loose", Name: "Loose", DefaultMode: ModeNormal, Position: 3})
	in, _ := s.CreateChannel(ctx, NewChannel{Slug: "in", Name: "In", DefaultMode: ModeNormal, CategoryID: &a.ID})
	seq, _ := s.CurrentSeq(ctx)

	// c (declared) goes first, loose between b and a, and in leaves a for
	// the end; b stays at 1.
	err := s.Arrange(ctx, []Placement{{Category: c.ID}, {Category: b.ID}, {Channel: loose.ID}, {Category: a.ID}, {Channel: in.ID}})
	if err != nil {
		t.Fatal(err)
	}
	cats, _ := s.Categories(ctx)
	var names []string
	for _, x := range cats {
		names = append(names, fmt.Sprintf("%s@%d", x.Name, x.Position))
	}
	if strings.Join(names, ",") != "C@0,B@1,A@3" {
		t.Errorf("categories = %v", names)
	}
	if ch, _ := s.ChannelByID(ctx, loose.ID); ch.CategoryID != nil || ch.Position != 2 {
		t.Errorf("loose = %+v", ch)
	}
	if ch, _ := s.ChannelByID(ctx, in.ID); ch.CategoryID != nil || ch.Position != 4 {
		t.Errorf("in = %+v", ch)
	}
	if evs, _ := s.EventsSince(ctx, seq, 10); len(evs) != 4 {
		t.Errorf("%d events, want 4 (c, loose, a, in moved; b stayed at 1)", len(evs))
	}
	for name, err := range map[string]error{
		"twice":   s.Arrange(ctx, []Placement{{Category: a.ID}, {Category: a.ID}, {Category: b.ID}, {Category: c.ID}, {Channel: loose.ID}, {Channel: in.ID}}),
		"both":    s.Arrange(ctx, []Placement{{Category: a.ID, Channel: loose.ID}}),
		"missing": s.Arrange(ctx, []Placement{{Category: a.ID}, {Category: b.ID}, {Category: 999}, {Channel: loose.ID}, {Channel: in.ID}}),
		"partial": s.Arrange(ctx, []Placement{{Category: a.ID}, {Category: b.ID}, {Category: c.ID}, {Channel: loose.ID}}),
		"no chan": s.Arrange(ctx, []Placement{{Category: a.ID}, {Category: b.ID}, {Category: c.ID}, {Channel: loose.ID}, {Channel: 999}}),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if cats, _ := s.Categories(ctx); cats[0].ID != c.ID {
		t.Error("a refused arrangement changed the order")
	}
}

// TestSharedOrderMigration: the channels without a category keep coming
// first, then the categories, each in their former order (ties by id).
func TestSharedOrderMigration(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	b, _ := s.CreateCategory(ctx, CategoryFields{Name: "B", Position: 0})
	a, _ := s.CreateCategory(ctx, CategoryFields{Name: "A", Position: 0})
	z, _ := s.CreateCategory(ctx, CategoryFields{Name: "Z", Position: -1})
	l1, _ := s.CreateChannel(ctx, NewChannel{Slug: "l1", Name: "L1", DefaultMode: ModeNormal, Position: 4})
	l2, _ := s.CreateChannel(ctx, NewChannel{Slug: "l2", Name: "L2", DefaultMode: ModeNormal, Position: 4})
	in, _ := s.CreateChannel(ctx, NewChannel{Slug: "in", Name: "In", DefaultMode: ModeNormal, CategoryID: &a.ID, Position: 7})
	sql, err := migrationFiles.ReadFile("migrations/0022_shared_order.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, string(sql)); err != nil {
		t.Fatal(err)
	}
	for _, w := range []struct {
		id   int64
		pos  int
		cat  bool
		name string
	}{{l1.ID, 0, false, "l1"}, {l2.ID, 1, false, "l2"}, {in.ID, 7, false, "in"}, {z.ID, 2, true, "Z"}, {b.ID, 3, true, "B"}, {a.ID, 4, true, "A"}} {
		var pos int
		table := "channels"
		if w.cat {
			table = "categories"
		}
		if err := s.db.QueryRowContext(ctx, "SELECT position FROM "+table+" WHERE id = ?", w.id).Scan(&pos); err != nil {
			t.Fatal(err)
		}
		if pos != w.pos {
			t.Errorf("%s at %d, want %d", w.name, pos, w.pos)
		}
	}
}
