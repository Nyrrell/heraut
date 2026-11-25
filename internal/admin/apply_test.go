package admin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

func (c *cli) apply(yaml string, flags ...string) string {
	c.t.Helper()
	c.env.Stdin = strings.NewReader(yaml)
	return c.ok(append([]string{"apply", "-"}, flags...)...)
}

func TestApply(t *testing.T) {
	ctx := context.Background()
	c := newCLI(t)
	gatus := tokens.Hash("secret-gatus")
	file := fmt.Sprintf(`
categories:
  - name: Infra
channels:
  - slug: alertes
    name: Alertes
    category: Infra
    icon: "🚨"
    color: "#e74c3c"
    retention_days: 30
  - slug: backups
    name: Sauvegardes
tokens:
  - name: gatus
    kind: discord
    secret_sha256: %x
    webhook_id: "1234567890123456789"
    channel: alertes
    allow: [backups]
    defaults: {sender: Gatus, avatar: "🩺", tone: info}
`, gatus)

	// A dry run changes nothing.
	out := c.apply(file, "--dry-run")
	if !strings.Contains(out, "+ channel alertes") || !strings.Contains(out, "Dry run, nothing changed: 4 created") {
		t.Errorf("dry run:\n%s", out)
	}
	st := c.store()
	if chans, _ := st.Channels(ctx); len(chans) != 0 {
		t.Fatalf("dry run created %d channels", len(chans))
	}
	st.Close()

	out = c.apply(file)
	if !strings.Contains(out, "Applied: 4 created, 0 updated") {
		t.Errorf("apply:\n%s", out)
	}
	st = c.store()
	ch, err := st.ChannelBySlug(ctx, "alertes")
	if err != nil || !ch.Managed || ch.Icon != "🚨" || *ch.Color != 0xe74c3c || *ch.RetentionDays != 30 || ch.CategoryID == nil {
		t.Errorf("alertes = %+v, %v", ch, err)
	}
	tok, err := st.TokenBySecretHash(ctx, gatus)
	if err != nil || !tok.Managed || tok.Kind != "discord" || tok.Defaults.Sender != "Gatus" || len(tok.Allowed.IDs) != 1 {
		t.Errorf("gatus = %+v, %v", tok, err)
	}
	st.Close()

	// Applying again changes nothing.
	if out = c.apply(file); !strings.Contains(out, "Applied: 0 created, 0 updated, 0 released, 0 deleted, 4 unchanged") {
		t.Errorf("second apply:\n%s", out)
	}

	// A channel made by hand with the same slug is adopted; another stays alone.
	st = c.store()
	hand, _ := st.CreateChannel(ctx, store.NewChannel{Slug: "maison", Name: "Maison"})
	other, _ := st.CreateChannel(ctx, store.NewChannel{Slug: "perso", Name: "Perso"})
	st.Close()
	rotated := tokens.Hash("secret-gatus-2")
	file2 := strings.Replace(file, fmt.Sprintf("%x", gatus), fmt.Sprintf("%x", rotated), 1) + `
  - name: maison
    channel: maison
    secret_sha256: ` + fmt.Sprintf("%x", tokens.Hash("m")) + "\n"
	file2 = strings.Replace(file2, "  - slug: backups\n    name: Sauvegardes\n", "  - slug: maison\n    name: Maison\n", 1)
	file2 = strings.Replace(file2, "allow: [backups]", "allow: [\"*\"]", 1)
	out = c.apply(file2)
	for _, want := range []string{"~ channel maison: position", "~ token gatus: secret, settings", "+ token maison", "- channel backups: no longer in the file"} {
		if !strings.Contains(out, want) {
			t.Errorf("apply 2: missing %q in\n%s", want, out)
		}
	}
	st = c.store()
	if m, _ := st.IsManaged(ctx, store.ManagedChannel, hand.ID); !m {
		t.Error("maison not adopted")
	}
	if m, _ := st.IsManaged(ctx, store.ManagedChannel, other.ID); m {
		t.Error("perso managed")
	}
	if b, _ := st.ChannelBySlug(ctx, "backups"); b.Managed {
		t.Error("backups still managed")
	}
	if tok, err := st.TokenBySecretHash(ctx, rotated); err != nil || !tok.Allowed.All {
		t.Errorf("rotated gatus = %+v, %v", tok, err)
	}
	if _, err := st.TokenBySecretHash(ctx, gatus); err == nil {
		t.Error("old gatus secret still accepted")
	}
	st.Close()

	// --prune deletes what left the file, and only managed items.
	file3 := "categories: []\nchannels:\n  - slug: maison\n    name: Maison\ntokens:\n  - name: maison\n    channel: maison\n    secret_sha256: " + fmt.Sprintf("%x", tokens.Hash("m")) + "\n"
	out = c.apply(file3, "--prune")
	for _, want := range []string{"- token gatus: deleted", "- channel alertes: deleted", "- category Infra: deleted"} {
		if !strings.Contains(out, want) {
			t.Errorf("prune: missing %q in\n%s", want, out)
		}
	}
	st = c.store()
	defer st.Close()
	chans, _ := st.Channels(ctx)
	var slugs []string
	for _, ch := range chans {
		slugs = append(slugs, ch.Slug)
	}
	slices.Sort(slugs)
	if strings.Join(slugs, ",") != "backups,maison,perso" {
		t.Errorf("channels after prune: %v", slugs)
	}
}

func TestApplyRejects(t *testing.T) {
	c := newCLI(t)
	for _, tc := range []struct{ yaml, err string }{
		{"channels:\n  - name: x\n", "has no slug"},
		{"chanels: []\n", "field chanels not found"},
		{"tokens:\n  - name: t\n    channel: a\n    secret_sha256: abc\n", "64 hexadecimal"},
		{"channels:\n  - slug: a\n    name: A\n    category: nope\n", `category "nope" not found`},
		{"channels:\n  - slug: a\n    name: A\n  - slug: a\n    name: B\n", "declared twice"},
		{"channels:\n  - slug: Bad Slug\n    name: A\n", "slug"},
	} {
		c.env.Stdin = strings.NewReader(tc.yaml)
		c.fails(1, tc.err, "apply", "-")
	}
	// The failed applies left nothing behind, even the valid parts.
	st := c.store()
	defer st.Close()
	if chans, _ := st.Channels(context.Background()); len(chans) != 0 {
		t.Errorf("%d channels after failed applies", len(chans))
	}
}

func TestSecret(t *testing.T) {
	c := newCLI(t)
	out := c.ok("secret", "--kind", "discord")
	if !strings.Contains(out, "secret_sha256: ") || !strings.Contains(out, "webhook_id: ") || !strings.Contains(out, "url: https://heraut.example.org/api/webhooks/") {
		t.Errorf("secret:\n%s", out)
	}
}
