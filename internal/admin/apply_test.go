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
	// Adopted: its position is its own (the file does not write it).
	for _, want := range []string{"~ channel maison: now managed by the file", "~ token gatus: secret, settings", "+ token maison", "- channel backups: no longer in the file"} {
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

// TestApplyKeepsAppChanges: a declared channel changed in the app keeps
// the change until the file changes that field.
func TestApplyKeepsAppChanges(t *testing.T) {
	ctx := context.Background()
	c := newCLI(t)
	file := `
categories:
  - name: Infra
  - name: Maison
channels:
  - slug: alertes
    name: Alertes
    category: Infra
    icon: "🚨"
`
	c.apply(file)
	st := c.store()
	ch, _ := st.ChannelBySlug(ctx, "alertes")
	maison, _ := st.CategoryByName(ctx, "Maison")
	nc := store.NewChannel{Slug: ch.Slug, Name: "Alertes infra", CategoryID: &maison.ID, Icon: "🔥", Position: 4, DefaultMode: store.ModeSilent}
	if _, err := st.UpdateChannel(ctx, ch.ID, nc); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// The file did not change: the app's changes stay.
	out := c.apply(file)
	if !strings.Contains(out, "= channel alertes: kept as changed in the app: name, category, icon, mode") {
		t.Errorf("apply:\n%s", out)
	}
	st = c.store()
	if ch, _ = st.ChannelBySlug(ctx, "alertes"); ch.Name != "Alertes infra" || ch.Icon != "🔥" || *ch.CategoryID != maison.ID ||
		ch.Position != 4 || ch.DefaultMode != store.ModeSilent {
		t.Errorf("after apply = %+v", ch)
	}
	st.Close()

	// The file changes the icon and writes a position: those follow it.
	file2 := strings.Replace(file, `icon: "🚨"`, "icon: \"🛑\"\n    position: 1", 1)
	out = c.apply(file2)
	if !strings.Contains(out, "~ channel alertes: icon, position") {
		t.Errorf("apply 2:\n%s", out)
	}
	st = c.store()
	if ch, _ = st.ChannelBySlug(ctx, "alertes"); ch.Icon != "🛑" || ch.Position != 1 || ch.Name != "Alertes infra" {
		t.Errorf("after apply 2 = %+v", ch)
	}
	st.Close()

	// Released, then declared again: the file's values come back.
	c.apply("channels: []\n")
	out = c.apply(file2)
	st = c.store()
	defer st.Close()
	if ch, _ = st.ChannelBySlug(ctx, "alertes"); ch.Name != "Alertes" || ch.DefaultMode != store.ModeNormal || *ch.CategoryID == maison.ID {
		t.Errorf("adopted again = %+v\n%s", ch, out)
	}
}

// TestApplyKeepsCategoryOrder: declared categories moved in the app stay
// where they were put, until the file writes and changes their position.
func TestApplyKeepsCategoryOrder(t *testing.T) {
	ctx := context.Background()
	c := newCLI(t)
	file := "categories:\n  - name: Infra\n  - name: Maison\n  - name: Perso\n"
	c.apply(file)
	order := func() string {
		st := c.store()
		defer st.Close()
		cats, _ := st.Categories(ctx)
		var names []string
		for _, x := range cats {
			names = append(names, x.Name)
		}
		return strings.Join(names, ",")
	}
	if o := order(); o != "Infra,Maison,Perso" {
		t.Fatalf("created = %s", o)
	}
	st := c.store()
	cats, _ := st.Categories(ctx)
	if err := st.Arrange(ctx, []store.Placement{{Category: cats[2].ID}, {Category: cats[0].ID}, {Category: cats[1].ID}}); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// Without positions in the file, the app's order stays.
	if out := c.apply(file); !strings.Contains(out, "0 updated") {
		t.Errorf("apply:\n%s", out)
	}
	if o := order(); o != "Perso,Infra,Maison" {
		t.Errorf("after apply = %s", o)
	}

	// The file writes a position: it follows the file, once.
	file2 := strings.Replace(file, "- name: Perso", "- name: Perso\n    position: 5", 1)
	if out := c.apply(file2); !strings.Contains(out, "~ category Perso: position") {
		t.Errorf("apply 2:\n%s", out)
	}
	if o := order(); o != "Infra,Maison,Perso" {
		t.Errorf("after apply 2 = %s", o)
	}
	st = c.store()
	perso, _ := st.CategoryByName(ctx, "Perso")
	infra, _ := st.CategoryByName(ctx, "Infra")
	maison, _ := st.CategoryByName(ctx, "Maison")
	if err := st.Arrange(ctx, []store.Placement{{Category: perso.ID}, {Category: infra.ID}, {Category: maison.ID}}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if out := c.apply(file2); !strings.Contains(out, "= category Perso: kept as changed in the app: position") {
		t.Errorf("apply 3:\n%s", out)
	}
	if o := order(); o != "Perso,Infra,Maison" {
		t.Errorf("after apply 3 = %s", o)
	}
}

// TestApplyCategoryIcon: a declared category's icon follows the file,
// unless changed in the app since; its name stays locked.
func TestApplyCategoryIcon(t *testing.T) {
	ctx := context.Background()
	c := newCLI(t)
	file := "categories:\n  - name: Infra\n    icon: \"🖥️\"\n"
	c.apply(file)
	icon := func() string {
		st := c.store()
		defer st.Close()
		cat, _ := st.CategoryByName(ctx, "Infra")
		return cat.Icon
	}
	if i := icon(); i != "🖥️" {
		t.Fatalf("created with icon %q", i)
	}
	st := c.store()
	cat, _ := st.CategoryByName(ctx, "Infra")
	if _, err := st.UpdateCategory(ctx, cat.ID, store.CategoryFields{Name: "Infra", Icon: "🛠️", Position: cat.Position}); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if out := c.apply(file); !strings.Contains(out, "= category Infra: kept as changed in the app: icon") {
		t.Errorf("apply:\n%s", out)
	}
	if i := icon(); i != "🛠️" {
		t.Errorf("after apply = %q", i)
	}
	if out := c.apply(strings.Replace(file, "🖥️", "📦", 1)); !strings.Contains(out, "~ category Infra: icon") {
		t.Errorf("apply 2:\n%s", out)
	}
	if i := icon(); i != "📦" {
		t.Errorf("after apply 2 = %q", i)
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
		{"channels:\n  - slug: a\n    name: A\n    expect_every: 1y\n", "expect_every"},
		{"channels:\n  - slug: a\n    name: A\n    threads:\n      t: {grace: 1d}\n", "every is required"},
		{"channels:\n  - slug: a\n    name: A\n    expect_every: none\n    grace: 1d\n", "grace"},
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

// TestDeclaredLocked: the commands that delete or revoke refuse an item
// declared in a file, unless --force.
func TestDeclaredLocked(t *testing.T) {
	ctx := context.Background()
	c := newCLI(t)
	c.apply(fmt.Sprintf(`
categories:
  - name: Infra
channels:
  - slug: alertes
    name: Alertes
    category: Infra
tokens:
  - name: gatus
    channel: alertes
    secret_sha256: %x
`, tokens.Hash("g")))
	st := c.store()
	tok, err := st.TokenBySecretHash(ctx, tokens.Hash("g"))
	st.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range [][]string{
		{"category", "delete", "Infra"},
		{"channel", "delete", "alertes"},
	} {
		c.fails(1, "declared in a file", line...)
	}
	c.ok("token", "revoke", tok.Prefix)
	c.fails(1, "declared in a file", "token", "delete", tok.Prefix)
	c.ok("token", "delete", tok.Prefix, "--force")
	c.ok("channel", "delete", "alertes", "--force")
	c.ok("category", "delete", "Infra", "--force")

	// The next apply brings back what is still declared.
	out := c.apply(fmt.Sprintf("categories:\n  - name: Infra\nchannels:\n  - slug: alertes\n    name: Alertes\n    category: Infra\ntokens:\n  - name: gatus\n    channel: alertes\n    secret_sha256: %x\n", tokens.Hash("g")))
	if !strings.Contains(out, "3 created") {
		t.Errorf("apply after forced deletes:\n%s", out)
	}
}

// TestApplyRevokedToken: a declared token revoked by hand stays revoked
// while the file keeps its secret; a new secret brings it back.
func TestApplyRevokedToken(t *testing.T) {
	ctx := context.Background()
	c := newCLI(t)
	file := func(secret string) string {
		return fmt.Sprintf("channels:\n  - slug: alertes\n    name: Alertes\ntokens:\n  - name: gatus\n    channel: alertes\n    secret_sha256: %x\n", tokens.Hash(secret))
	}
	c.apply(file("old"))
	st := c.store()
	tok, err := st.TokenBySecretHash(ctx, tokens.Hash("old"))
	st.Close()
	if err != nil {
		t.Fatal(err)
	}
	c.ok("token", "revoke", tok.Prefix)

	out := c.apply(file("old"))
	if !strings.Contains(out, "! token gatus: revoked") || !strings.Contains(out, "0 updated") {
		t.Errorf("apply, same secret:\n%s", out)
	}
	st = c.store()
	if got, _ := st.TokenBySecretHash(ctx, tokens.Hash("old")); !got.Revoked() {
		t.Error("the old secret is active again")
	}
	st.Close()

	out = c.apply(file("new"))
	if !strings.Contains(out, "~ token gatus: new secret, active again") {
		t.Errorf("apply, new secret:\n%s", out)
	}
	st = c.store()
	defer st.Close()
	got, err := st.TokenBySecretHash(ctx, tokens.Hash("new"))
	if err != nil || got.ID != tok.ID || got.Revoked() || !got.Managed {
		t.Errorf("after a new secret: %+v, %v", got, err)
	}
	if _, err := st.TokenBySecretHash(ctx, tokens.Hash("old")); err == nil {
		t.Error("the old secret is still known")
	}
}

func TestApplyRhythms(t *testing.T) {
	ctx := context.Background()
	c := newCLI(t)
	file := "channels:\n  - slug: rapports\n    name: Rapports\n    expect_every: 1d\n    threads:\n" +
		"      restic-check: 1mo\n      sauvegardes: {every: 1d, grace: 6h}\n"
	out := c.apply(file)
	for _, want := range []string{"~ rhythm rapports: every 1d", "~ rhythm rapports › restic-check: every 1mo",
		"~ rhythm rapports › sauvegardes: every 1d, grace 6h"} {
		if !strings.Contains(out, want) {
			t.Errorf("apply: no %q in\n%s", want, out)
		}
	}
	list := func() string {
		st := c.store()
		defer st.Close()
		es, err := st.Expectations(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var b strings.Builder
		for _, e := range es {
			fmt.Fprintf(&b, "[%s %s %s %v]", e.ThreadKey, e.Every, e.Grace, e.Managed)
		}
		return b.String()
	}
	if got, want := list(), "[ 1d  true][restic-check 1mo  true][sauvegardes 1d 6h true]"; got != want {
		t.Fatalf("expectations %s; want %s", got, want)
	}
	// "Ignorer" in the app holds while the file does not change it.
	st := c.store()
	ch, _ := st.ChannelBySlug(ctx, "rapports")
	if err := st.SetExpectation(ctx, ch.ID, "restic-check", "none", ""); err != nil {
		t.Fatal(err)
	}
	st.Close()
	if out := c.apply(file); strings.Contains(out, "rhythm") {
		t.Errorf("unchanged file changed rhythms:\n%s", out)
	}
	if got := list(); !strings.Contains(got, "[restic-check none  true]") {
		t.Errorf("app's choice lost: %s", got)
	}
	// The file changes it: it follows the file; a thread dropped is learned again.
	out = c.apply("channels:\n  - slug: rapports\n    name: Rapports\n    expect_every: 1d\n    threads:\n      restic-check: 2mo\n")
	if !strings.Contains(out, "~ rhythm rapports › sauvegardes: learned again") {
		t.Errorf("apply 3:\n%s", out)
	}
	if got, want := list(), "[ 1d  true][restic-check 2mo  true]"; got != want {
		t.Errorf("after apply 3 %s; want %s", got, want)
	}
}
