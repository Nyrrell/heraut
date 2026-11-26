package store

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	clock := time.UnixMilli(1_763_694_120_000)
	s.now = func() time.Time { return clock }
	return s
}

func ptr[T any](v T) *T { return &v }

func TestMigrationsApplyOnceAndPersist(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), FileName)

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"}); err != nil {
		t.Fatal(err)
	}
	want, _ := loadMigrations()
	if v, _ := s.SchemaVersion(ctx); v != len(want) {
		t.Errorf("schema version = %d, want %d", v, len(want))
	}
	s.Close()

	// Reopening must not re-run migrations (CREATE TABLE would fail) and
	// must keep the data.
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s.Close()
	if _, err := s.ChannelBySlug(ctx, "backups"); err != nil {
		t.Errorf("channel lost after reopen: %v", err)
	}
}

func TestOpenRefusesNewerSchema(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), FileName)
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	s.Close()

	if s, err := Open(ctx, path); err == nil {
		s.Close()
		t.Fatal("want an error for a schema newer than the binary")
	}
}

func TestPragmas(t *testing.T) {
	s := openTest(t)
	var mode string
	var fk int
	if err := s.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil {
		t.Fatal(err)
	}
	if mode != "wal" || fk != 1 {
		t.Errorf("journal_mode = %s, foreign_keys = %d; want wal, 1", mode, fk)
	}
}

func TestCategories(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)

	infra, err := s.CreateCategory(ctx, CategoryFields{Name: "Infra", Position: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCategory(ctx, CategoryFields{Name: "Perso", Position: 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCategory(ctx, CategoryFields{Name: " Infra ", Position: 2}); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate name: err = %v, want ErrConflict", err)
	}
	if _, err := s.CreateCategory(ctx, CategoryFields{Name: "  ", Position: 0}); !errors.Is(err, ErrInvalid) {
		t.Errorf("blank name: err = %v, want ErrInvalid", err)
	}

	cats, err := s.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 2 || cats[0].Name != "Perso" || cats[1].Name != "Infra" {
		t.Errorf("categories = %+v, want Perso then Infra", cats)
	}

	// Deleting a category keeps its channels, uncategorised.
	ch, err := s.CreateChannel(ctx, NewChannel{Slug: "nas", Name: "NAS", CategoryID: &infra.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteCategory(ctx, infra.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.ChannelByID(ctx, ch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.CategoryID != nil {
		t.Errorf("category id = %d, want nil after deleting the category", *got.CategoryID)
	}
	if err := s.DeleteCategory(ctx, infra.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
}

func TestCreateChannel(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	cat, _ := s.CreateCategory(ctx, CategoryFields{Name: "Infra", Position: 0})

	want := NewChannel{
		Slug: "backups", Name: "Sauvegardes", CategoryID: &cat.ID, Icon: "💾",
		Color: ptr(0x2ecc71), Position: 3, DefaultMode: ModeSilent,
		RetentionDays: ptr(30), RetentionCount: ptr(1000),
	}
	created, err := s.CreateChannel(ctx, want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.ChannelBySlug(ctx, "backups")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != created.ID || got.Name != want.Name || *got.CategoryID != cat.ID || got.Icon != "💾" ||
		*got.Color != 0x2ecc71 || got.Position != 3 || got.DefaultMode != ModeSilent ||
		*got.RetentionDays != 30 || *got.RetentionCount != 1000 || !got.CreatedAt.Equal(s.now()) {
		t.Errorf("channel = %+v", got)
	}

	minimal, err := s.CreateChannel(ctx, NewChannel{Slug: "alerts", Name: "Alertes"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ = s.ChannelByID(ctx, minimal.ID)
	if got.DefaultMode != ModeNormal || got.CategoryID != nil || got.Color != nil || got.Icon != "" || got.RetentionDays != nil {
		t.Errorf("defaults = %+v", got)
	}
}

func TestCreateChannelRejects(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	if _, err := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		nc   NewChannel
		want error
	}{
		{"duplicate slug", NewChannel{Slug: "backups", Name: "Autre"}, ErrConflict},
		{"uppercase slug", NewChannel{Slug: "Backups", Name: "x"}, ErrInvalid},
		{"leading dash", NewChannel{Slug: "-x", Name: "x"}, ErrInvalid},
		{"empty slug", NewChannel{Slug: "", Name: "x"}, ErrInvalid},
		{"slug with space", NewChannel{Slug: "a b", Name: "x"}, ErrInvalid},
		{"empty name", NewChannel{Slug: "x", Name: " "}, ErrInvalid},
		{"bad mode", NewChannel{Slug: "x", Name: "x", DefaultMode: "loud"}, ErrInvalid},
		{"color too big", NewChannel{Slug: "x", Name: "x", Color: ptr(0x1000000)}, ErrInvalid},
		{"zero retention", NewChannel{Slug: "x", Name: "x", RetentionDays: ptr(0)}, ErrInvalid},
		{"unknown category", NewChannel{Slug: "x", Name: "x", CategoryID: ptr(int64(42))}, ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.CreateChannel(ctx, tt.nc); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestParseColor(t *testing.T) {
	for _, in := range []string{"#2ecc71", "2ECC71", "0x2ecc71"} {
		c, err := ParseColor(in)
		if err != nil || c != 0x2ecc71 {
			t.Errorf("ParseColor(%q) = %x, %v", in, c, err)
		}
	}
	for _, in := range []string{"", "#fff", "#2ecc7g", "green"} {
		if _, err := ParseColor(in); err == nil {
			t.Errorf("ParseColor(%q): want an error", in)
		}
	}
	if FormatColor(0x00ff00) != "#00ff00" {
		t.Errorf("FormatColor = %s", FormatColor(0x00ff00))
	}
}

func newToken(prefix, kind string, channel int64) NewToken {
	nt := NewToken{
		Name: "script-" + prefix, Kind: kind, Prefix: prefix,
		SecretHash: []byte("hash-" + prefix), DefaultChannelID: channel,
	}
	if kind == "discord" {
		nt.WebhookID = "1" + prefix
	}
	return nt
}

func TestTokens(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	backups, _ := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"})
	alerts, _ := s.CreateChannel(ctx, NewChannel{Slug: "alerts", Name: "Alertes"})

	nt := newToken("aaaaaaaa", "native", backups.ID)
	nt.Allowed = AllowList{IDs: []int64{alerts.ID}}
	nt.RatePerMin = 10
	created, err := s.CreateToken(ctx, nt)
	if err != nil {
		t.Fatal(err)
	}

	got, err := s.TokenBySecretHash(ctx, []byte("hash-aaaaaaaa"))
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != created.ID || got.Prefix != "aaaaaaaa" || got.DefaultChannelID != backups.ID ||
		got.RatePerMin != 10 || got.Revoked() || got.LastUsedAt != nil {
		t.Errorf("token = %+v", got)
	}
	if !got.Allowed.Allows(alerts.ID) || got.Allowed.Allows(backups.ID+100) {
		t.Errorf("allow list = %+v", got.Allowed)
	}

	all := newToken("bbbbbbbb", "native", backups.ID)
	all.Allowed = AllowList{All: true}
	if _, err := s.CreateToken(ctx, all); err != nil {
		t.Fatal(err)
	}
	got, _ = s.TokenByPrefix(ctx, "bbbbbbbb")
	if !got.Allowed.All || !got.Allowed.Allows(9999) || got.RatePerMin != 60 {
		t.Errorf("wildcard token = %+v", got)
	}

	if _, err := s.TokenBySecretHash(ctx, []byte("nope")); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown hash: err = %v, want ErrNotFound", err)
	}

	list, err := s.Tokens(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("Tokens = %d, %v; want 2", len(list), err)
	}

	if err := s.TouchToken(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = s.TokenByPrefix(ctx, "aaaaaaaa")
	if got.LastUsedAt == nil || !got.LastUsedAt.Equal(s.now()) {
		t.Errorf("last used = %v", got.LastUsedAt)
	}
}

func TestCreateTokenRejects(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"})
	if _, err := s.CreateToken(ctx, newToken("aaaaaaaa", "native", ch.ID)); err != nil {
		t.Fatal(err)
	}

	sameHash := newToken("cccccccc", "native", ch.ID)
	sameHash.SecretHash = []byte("hash-aaaaaaaa")
	nativeWithWebhook := newToken("dddddddd", "native", ch.ID)
	nativeWithWebhook.WebhookID = "123"
	discordNoWebhook := newToken("eeeeeeee", "discord", ch.ID)
	discordNoWebhook.WebhookID = ""
	badAllowed := newToken("ffffffff", "native", ch.ID)
	badAllowed.Allowed = AllowList{IDs: []int64{ch.ID, 999}}

	tests := []struct {
		name string
		nt   NewToken
		want error
	}{
		{"duplicate prefix", newToken("aaaaaaaa", "native", ch.ID), ErrConflict},
		{"duplicate secret", sameHash, ErrConflict},
		{"unknown default channel", newToken("bbbbbbbb", "native", 999), ErrNotFound},
		{"unknown allowed channel", badAllowed, ErrNotFound},
		{"unknown kind", newToken("gggggggg", "slack", ch.ID), ErrInvalid},
		{"native with webhook", nativeWithWebhook, ErrInvalid},
		{"discord without webhook", discordNoWebhook, ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.CreateToken(ctx, tt.nt); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestTokenByWebhook(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"})
	if _, err := s.CreateToken(ctx, newToken("aaaaaaaa", "discord", ch.ID)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateToken(ctx, newToken("bbbbbbbb", "discord", ch.ID)); err != nil {
		t.Fatal(err)
	}

	if _, err := s.TokenByWebhook(ctx, "1aaaaaaaa", []byte("hash-aaaaaaaa")); err != nil {
		t.Errorf("matching id and secret: %v", err)
	}
	// The secret of one webhook must not open another one.
	if _, err := s.TokenByWebhook(ctx, "1aaaaaaaa", []byte("hash-bbbbbbbb")); !errors.Is(err, ErrNotFound) {
		t.Errorf("secret of another webhook: err = %v, want ErrNotFound", err)
	}
}

func TestRevokeAndDeleteToken(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"})
	tok, _ := s.CreateToken(ctx, newToken("aaaaaaaa", "native", ch.ID))

	if err := s.DeleteToken(ctx, tok.ID); !errors.Is(err, ErrInUse) {
		t.Errorf("delete before revoke: err = %v, want ErrInUse", err)
	}
	if err := s.RevokeToken(ctx, tok.ID); err != nil {
		t.Fatal(err)
	}
	first := s.now()
	s.now = func() time.Time { return first.Add(time.Hour) }
	if err := s.RevokeToken(ctx, tok.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.TokenBySecretHash(ctx, []byte("hash-aaaaaaaa"))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Revoked() || !got.RevokedAt.Equal(first) {
		t.Errorf("revoked at = %v, want %v (first revocation kept)", got.RevokedAt, first)
	}

	if err := s.DeleteToken(ctx, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TokenByPrefix(ctx, "aaaaaaaa"); !errors.Is(err, ErrNotFound) {
		t.Errorf("after delete: err = %v, want ErrNotFound", err)
	}
	if err := s.RevokeToken(ctx, tok.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoke deleted token: err = %v, want ErrNotFound", err)
	}
}

func TestDeleteChannel(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	backups, _ := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"})
	alerts, _ := s.CreateChannel(ctx, NewChannel{Slug: "alerts", Name: "Alertes"})
	misc, _ := s.CreateChannel(ctx, NewChannel{Slug: "misc", Name: "Divers"})

	nt := newToken("aaaaaaaa", "native", backups.ID)
	nt.Allowed = AllowList{IDs: []int64{alerts.ID, misc.ID}}
	tok, _ := s.CreateToken(ctx, nt)
	wild := newToken("bbbbbbbb", "native", backups.ID)
	wild.Allowed = AllowList{All: true}
	if _, err := s.CreateToken(ctx, wild); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteChannel(ctx, backups.ID); !errors.Is(err, ErrInUse) {
		t.Errorf("delete default channel: err = %v, want ErrInUse", err)
	}

	if err := s.DeleteChannel(ctx, alerts.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.TokenByPrefix(ctx, tok.Prefix)
	if got.Allowed.Allows(alerts.ID) || !got.Allowed.Allows(misc.ID) {
		t.Errorf("allow list after delete = %+v, want only %d", got.Allowed, misc.ID)
	}
	got, _ = s.TokenByPrefix(ctx, "bbbbbbbb")
	if !got.Allowed.All {
		t.Errorf("wildcard lost: %+v", got.Allowed)
	}

	if err := s.DeleteChannel(ctx, alerts.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
}

func TestAuditLogHasNoSecrets(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Sauvegardes"})
	nt := newToken("aaaaaaaa", "native", ch.ID)
	nt.SecretHash = []byte("SECRET-HASH")
	tok, _ := s.CreateToken(ctx, nt)
	_ = s.RevokeToken(ctx, tok.ID)

	entries, err := s.AuditLog(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	for _, e := range entries {
		events = append(events, e.Event)
		if bytes.Contains([]byte(e.Detail), []byte("SECRET")) {
			t.Errorf("audit detail leaks the hash: %q", e.Detail)
		}
	}
	want := []string{"token.revoked", "token.created", "channel.created"}
	if len(events) != len(want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Errorf("events = %v, want %v", events, want)
		}
	}
}

// TestConcurrentWriters checks that two connections (the server and the
// admin CLI) can write at the same time without SQLITE_BUSY.
func TestConcurrentWriters(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), FileName)
	a, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()

	errs := make(chan error, 40)
	for i := range 20 {
		for j, s := range []*Store{a, b} {
			go func() {
				slug := "c" + string(rune('a'+j)) + string(rune('a'+i))
				_, err := s.CreateChannel(ctx, NewChannel{Slug: slug, Name: slug})
				errs <- err
			}()
		}
	}
	for range 40 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	chans, _ := a.Channels(ctx)
	if len(chans) != 40 {
		t.Errorf("channels = %d, want 40", len(chans))
	}
}
