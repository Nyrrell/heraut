package admin

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

type cli struct {
	t   *testing.T
	env Env
}

func newCLI(t *testing.T) *cli {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	return &cli{t: t, env: Env{DataDir: dir, PublicURL: "https://heraut.example.org"}}
}

// run executes a command line and returns its exit code and output.
func (c *cli) run(line ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Run(context.Background(), line, c.env, &out, &errOut)
	return code, out.String(), errOut.String()
}

// ok runs a command that must succeed.
func (c *cli) ok(line ...string) string {
	c.t.Helper()
	code, out, errOut := c.run(line...)
	if code != 0 {
		c.t.Fatalf("%v: exit %d\n%s", line, code, errOut)
	}
	return out
}

func (c *cli) fails(wantCode int, wantErr string, line ...string) {
	c.t.Helper()
	code, _, errOut := c.run(line...)
	if code != wantCode || !strings.Contains(errOut, wantErr) {
		c.t.Errorf("%v: exit %d, stderr %q; want exit %d containing %q", line, code, errOut, wantCode, wantErr)
	}
}

func (c *cli) store() *store.Store {
	c.t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(c.env.DataDir, store.FileName))
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { st.Close() })
	return st
}

func TestChannelLifecycle(t *testing.T) {
	c := newCLI(t)
	c.ok("category", "create", "Infra")
	c.ok("channel", "create", "backups", "--name", "Sauvegardes", "--category", "Infra",
		"--icon", "💾", "--color", "#2ecc71", "--mode", "silent", "--retention-days", "30")
	c.ok("channel", "create", "alerts", "--name", "Alertes")

	out := c.ok("channel", "list")
	for _, want := range []string{"backups", "Sauvegardes", "Infra", "💾", "#2ecc71", "silent", "30d/-msg", "alerts"} {
		if !strings.Contains(out, want) {
			t.Errorf("channel list lacks %q:\n%s", want, out)
		}
	}

	c.ok("channel", "delete", "alerts")
	if out := c.ok("channel", "list"); strings.Contains(out, "alerts") {
		t.Errorf("alerts still listed after delete:\n%s", out)
	}

	c.ok("category", "delete", "Infra")
	ch, err := c.store().ChannelBySlug(context.Background(), "backups")
	if err != nil || ch.CategoryID != nil {
		t.Errorf("after category delete: %+v, %v", ch, err)
	}
}

func TestChannelCreateErrors(t *testing.T) {
	c := newCLI(t)
	c.fails(2, "--name is required", "channel", "create", "backups")
	c.fails(2, "missing <slug>", "channel", "create", "--name", "x")
	c.fails(1, "category create", "channel", "create", "x", "--name", "x", "--category", "Nope")
	c.fails(1, "#RRGGBB", "channel", "create", "x", "--name", "x", "--color", "green")
	c.fails(2, "not an integer", "channel", "create", "x", "--name", "x", "--retention-days", "3d")
	c.fails(1, "invalid value", "channel", "create", "Bad Slug", "--name", "x")
	c.ok("channel", "create", "x", "--name", "x")
	c.fails(1, "already exists", "channel", "create", "x", "--name", "x")
}

var (
	nativeToken  = regexp.MustCompile(`(?m)^  (nt_([a-z2-7]{8})_\S{43})$`)
	webhookToken = regexp.MustCompile(`(?m)^  https://heraut\.example\.org/api/webhooks/(\d{19})/(\S{68})$`)
)

func TestTokenLifecycle(t *testing.T) {
	ctx := context.Background()
	c := newCLI(t)
	c.ok("channel", "create", "backups", "--name", "Sauvegardes")
	c.ok("channel", "create", "alerts", "--name", "Alertes")

	out := c.ok("token", "create", "backup-nas", "--channel", "backups", "--allow", "alerts", "--rate", "10")
	m := nativeToken.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no native token in output:\n%s", out)
	}
	plain, prefix := m[1], m[2]

	// The printed secret is the one the store recognises.
	tok, err := c.store().TokenBySecretHash(ctx, tokens.Hash(plain))
	if err != nil {
		t.Fatal(err)
	}
	if tok.Prefix != prefix || tok.Name != "backup-nas" || tok.RatePerMin != 10 || len(tok.Allowed.IDs) != 1 {
		t.Errorf("stored token = %+v", tok)
	}

	list := c.ok("token", "list")
	if !strings.Contains(list, prefix) || !strings.Contains(list, "alerts") {
		t.Errorf("token list:\n%s", list)
	}
	if strings.Contains(list, plain[12:]) {
		t.Errorf("token list shows the secret:\n%s", list)
	}

	c.fails(1, "must be revoked", "token", "delete", prefix)
	c.fails(1, "default channel", "channel", "delete", "backups")
	c.ok("token", "revoke", prefix)
	tok, _ = c.store().TokenByPrefix(ctx, prefix)
	if !tok.Revoked() {
		t.Error("token not revoked")
	}
	c.ok("token", "delete", prefix)
	c.ok("channel", "delete", "backups")
	c.fails(1, "not found", "token", "revoke", prefix)
}

func TestTokenKinds(t *testing.T) {
	ctx := context.Background()
	c := newCLI(t)
	c.ok("channel", "create", "backups", "--name", "Sauvegardes")

	out := c.ok("token", "create", "hook", "--channel", "backups", "--kind", "discord", "--allow", "*")
	m := webhookToken.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no webhook URL in output:\n%s", out)
	}
	tok, err := c.store().TokenByWebhook(ctx, m[1], tokens.Hash(m[2]))
	if err != nil {
		t.Fatal(err)
	}
	if tok.Kind != "discord" || !tok.Allowed.All {
		t.Errorf("discord token = %+v", tok)
	}

	out = c.ok("token", "create", "legacy", "--channel", "backups", "--kind", "gotify")
	if !regexp.MustCompile(`(?m)^  gt_[a-z2-7]{8}_\S{43}$`).MatchString(out) {
		t.Errorf("no gotify token in output:\n%s", out)
	}

	c.fails(1, "unknown token kind", "token", "create", "x", "--channel", "backups", "--kind", "slack")
	c.fails(1, "not found", "token", "create", "x", "--channel", "nope")
	c.fails(1, "not found", "token", "create", "x", "--channel", "backups", "--allow", "nope")
	c.fails(2, "--channel is required", "token", "create", "x")
}

func TestUsageErrors(t *testing.T) {
	c := newCLI(t)
	if code, out, _ := c.run(); code != 0 || !strings.Contains(out, "usage:") {
		t.Errorf("no args: exit %d, %q", code, out)
	}
	c.fails(2, "unknown command", "channel", "rename")
	c.fails(2, "missing subcommand", "token")
	c.fails(2, "unexpected argument", "channel", "list", "extra")
	c.fails(2, "flag provided but not defined", "channel", "create", "x", "--name", "x", "--bogus", "1")
}

func TestRefusesMissingDatabase(t *testing.T) {
	c := &cli{t: t, env: Env{DataDir: filepath.Join(t.TempDir(), "nope")}}
	c.fails(1, "no database at", "channel", "list")
}

func TestLoginLinkAndDevices(t *testing.T) {
	ctx := context.Background()
	c := newCLI(t)
	out := c.ok("login-link", "--device-name", "Secours")
	m := regexp.MustCompile(`(?m)^  https://heraut\.example\.org/api/v1/auth/login-link\?code=(ll_\S{43})$`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no link in output:\n%s", out)
	}
	name, err := c.store().ConsumeOneTimeCode(ctx, store.CodeLoginLink, tokens.Hash(m[1]))
	if err != nil || name != "Secours" {
		t.Errorf("printed code: %q, %v", name, err)
	}

	noURL := &cli{t: t, env: Env{DataDir: c.env.DataDir}}
	noURL.fails(1, "HERAUT_PUBLIC_URL", "login-link")

	dev, _, err := c.store().CreateDeviceSession(ctx, store.NewSession{DeviceName: "Pixel 8", DeviceKind: store.DeviceWeb,
		TokenHash: []byte("h"), Kind: store.SessionCookie})
	if err != nil {
		t.Fatal(err)
	}
	if out := c.ok("device", "list"); !strings.Contains(out, "Pixel 8") {
		t.Errorf("device list:\n%s", out)
	}
	c.ok("device", "revoke", fmt.Sprint(dev.ID))
	if _, _, err := c.store().SessionByTokenHash(ctx, []byte("h")); err == nil {
		t.Error("session survived the revocation")
	}
	c.fails(2, "must be a number", "device", "revoke", "pixel")
	c.fails(1, "not found", "device", "revoke", "999")
}

func TestChannelMerge(t *testing.T) {
	c := newCLI(t)
	c.ok("channel", "create", "old", "--name", "Old")
	c.ok("channel", "create", "new", "--name", "New", "--retention-days", "30")
	st := c.store()
	old, _ := st.ChannelBySlug(context.Background(), "old")
	if _, err := st.CreateMessage(context.Background(), store.NewMessage{ChannelID: old.ID, Priority: store.PriorityNormal, Title: "x"}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	out := c.ok("token", "create", "t", "--channel", "old")
	prefix := regexp.MustCompile(`prefix (\w+)`).FindStringSubmatch(out)[1]

	out = c.ok("channel", "merge", "old", "new", "--dry-run")
	for _, want := range []string{"would merge \"old\" into \"new\": 1 message(s)", "Refused for now: active token(s)", "retention of \"new\""} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run: missing %q in\n%s", want, out)
		}
	}
	c.fails(1, "move or revoke them first", "channel", "merge", "old", "new")
	c.ok("token", "revoke", prefix)
	out = c.ok("channel", "merge", "old", "new")
	if !strings.Contains(out, "Merged \"old\" into \"new\": 1 message(s)") || !strings.Contains(out, "Channel \"old\" deleted") {
		t.Errorf("merge:\n%s", out)
	}
	c.fails(2, "missing <source> <target>", "channel", "merge", "new")
}
