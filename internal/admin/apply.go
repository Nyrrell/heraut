package admin

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/nyrrell/heraut/internal/ingest"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

// "heraut admin apply FILE" declares categories, channels and tokens in a
// file (YAML or JSON), for tools such as Ansible:
//
//	categories:
//	  - name: Infra
//	channels:
//	  - slug: alertes
//	    name: Alertes
//	    category: Infra
//	    icon: "🚨"
//	    color: "#e74c3c"
//	    mode: normal            # normal, silent or mute
//	    retention_days: 30
//	tokens:
//	  - name: gatus
//	    kind: discord           # native (default), gotify or discord
//	    secret_sha256: 9f86d0…  # from "heraut admin secret"
//	    webhook_id: "1234567890123456789"
//	    channel: alertes
//	    allow: [infra]          # or ["*"]
//	    defaults: {sender: Gatus, avatar: "🩺"}
//
// The file is authoritative for what it declares: every field left out
// takes its default, and the declared items become read-only in the web
// client. Items are matched by category name, channel slug and token name;
// existing ones are adopted. A managed item missing from the file is
// released (manageable by hand again), or deleted with --prune. The other
// items are left alone.

type applyFile struct {
	Categories []applyCategory `yaml:"categories"`
	Channels   []applyChannel  `yaml:"channels"`
	Tokens     []applyToken    `yaml:"tokens"`
}

type applyCategory struct {
	Name     string `yaml:"name"`
	Position *int   `yaml:"position"`
}

type applyChannel struct {
	Slug           string `yaml:"slug"`
	Name           string `yaml:"name"`
	Category       string `yaml:"category"`
	Icon           string `yaml:"icon"`
	Color          string `yaml:"color"`
	Position       *int   `yaml:"position"`
	Mode           string `yaml:"mode"`
	RetentionDays  *int   `yaml:"retention_days"`
	RetentionCount *int   `yaml:"retention_count"`
}

type applyToken struct {
	Name         string   `yaml:"name"`
	Kind         string   `yaml:"kind"`
	SecretSHA256 string   `yaml:"secret_sha256"`
	Prefix       string   `yaml:"prefix"`
	WebhookID    string   `yaml:"webhook_id"`
	Channel      string   `yaml:"channel"`
	Allow        []string `yaml:"allow"`
	Rate         int      `yaml:"rate"`
	Defaults     struct {
		Sender   string `yaml:"sender"`
		Avatar   string `yaml:"avatar"`
		Priority string `yaml:"priority"`
		Tone     string `yaml:"tone"`
	} `yaml:"defaults"`
}

func parseApplyFile(r io.Reader) (applyFile, error) {
	var f applyFile
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return applyFile{}, fmt.Errorf("file: %w", err)
	}
	seen := map[string]bool{}
	dup := func(kind, key string) error {
		if seen[kind+"\x00"+key] {
			return fmt.Errorf("file: %s %q declared twice", kind, key)
		}
		seen[kind+"\x00"+key] = true
		return nil
	}
	for _, c := range f.Categories {
		if strings.TrimSpace(c.Name) == "" {
			return applyFile{}, errors.New("file: a category has no name")
		}
		if err := dup("category", strings.TrimSpace(c.Name)); err != nil {
			return applyFile{}, err
		}
	}
	for _, c := range f.Channels {
		if c.Slug == "" {
			return applyFile{}, errors.New("file: a channel has no slug")
		}
		if err := dup("channel", c.Slug); err != nil {
			return applyFile{}, err
		}
	}
	for i := range f.Tokens {
		t := &f.Tokens[i]
		if strings.TrimSpace(t.Name) == "" {
			return applyFile{}, errors.New("file: a token has no name")
		}
		if err := dup("token", strings.TrimSpace(t.Name)); err != nil {
			return applyFile{}, err
		}
		if t.Kind == "" {
			t.Kind = tokens.KindNative
		}
		if h, err := hex.DecodeString(t.SecretSHA256); err != nil || len(h) != 32 {
			return applyFile{}, fmt.Errorf("file: token %q: secret_sha256 must be 64 hexadecimal characters (heraut admin secret)", t.Name)
		}
		if t.Channel == "" {
			return applyFile{}, fmt.Errorf("file: token %q: channel is required", t.Name)
		}
		if err := ingest.CheckAvatar(t.Defaults.Avatar); err != nil {
			return applyFile{}, fmt.Errorf("file: token %q: defaults.%v", t.Name, err)
		}
	}
	return f, nil
}

// applyStats counts what an apply did.
type applyStats struct{ created, updated, released, deleted, unchanged int }

type applier struct {
	st    *store.Store
	out   io.Writer
	prune bool
	stats applyStats
}

func (a *applier) report(sign, kind, key, detail string) {
	if detail != "" {
		detail = ": " + detail
	}
	fmt.Fprintf(a.out, "%s %s %s%s\n", sign, kind, key, detail)
}

func applyCmd(ctx context.Context, st *store.Store, args []string, env Env, out io.Writer) error {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "")
	prune := fs.Bool("prune", false, "")
	path, err := parse(fs, args, "file")
	if err != nil {
		return err
	}
	var data []byte
	if path == "-" {
		in := env.Stdin
		if in == nil {
			in = os.Stdin
		}
		data, err = io.ReadAll(in)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return err
	}
	f, err := parseApplyFile(bytes.NewReader(data))
	if err != nil {
		return err
	}

	// Try it on a copy first: a mistake in the file then changes nothing.
	dir, err := os.MkdirTemp("", "heraut-apply-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	copyPath := filepath.Join(dir, store.FileName)
	if err := st.Snapshot(ctx, copyPath); err != nil {
		return fmt.Errorf("copy of the database: %w", err)
	}
	trial, err := store.Open(ctx, copyPath)
	if err != nil {
		return err
	}
	var plan bytes.Buffer
	trialRun := &applier{st: trial, out: &plan, prune: *prune}
	err = trialRun.run(ctx, f)
	trial.Close()
	if err != nil {
		return err
	}
	if *dry {
		out.Write(plan.Bytes())
		fmt.Fprintf(out, "Dry run, nothing changed: %s.\n", trialRun.stats)
		return nil
	}
	real := &applier{st: st, out: out, prune: *prune}
	if err := real.run(ctx, f); err != nil {
		return err
	}
	fmt.Fprintf(out, "Applied: %s.\n", real.stats)
	return nil
}

func (s applyStats) String() string {
	return fmt.Sprintf("%d created, %d updated, %d released, %d deleted, %d unchanged",
		s.created, s.updated, s.released, s.deleted, s.unchanged)
}

func (a *applier) run(ctx context.Context, f applyFile) error {
	cats, err := a.categories(ctx, f.Categories)
	if err != nil {
		return err
	}
	chans, err := a.channels(ctx, f.Channels, cats)
	if err != nil {
		return err
	}
	if err := a.tokens(ctx, f.Tokens, chans); err != nil {
		return err
	}
	// Then what left the file: tokens first, they hold on to channels.
	if err := a.leftTokens(ctx, f.Tokens); err != nil {
		return err
	}
	if err := a.leftChannels(ctx, f.Channels); err != nil {
		return err
	}
	return a.leftCategories(ctx, f.Categories)
}

// manage marks an item as declared, and counts an unchanged one.
func (a *applier) manage(ctx context.Context, kind string, id int64, was bool, changed bool) error {
	if !was {
		if err := a.st.SetManaged(ctx, kind, id, true); err != nil {
			return err
		}
	}
	if !changed && was {
		a.stats.unchanged++
	}
	return nil
}

func (a *applier) categories(ctx context.Context, want []applyCategory) (map[string]int64, error) {
	have, err := a.st.Categories(ctx)
	if err != nil {
		return nil, err
	}
	ids := map[string]int64{}
	for _, c := range have {
		ids[c.Name] = c.ID
	}
	for i, w := range want {
		name := strings.TrimSpace(w.Name)
		pos := i
		if w.Position != nil {
			pos = *w.Position
		}
		j := slices.IndexFunc(have, func(c store.Category) bool { return c.Name == name })
		if j < 0 {
			c, err := a.st.CreateCategory(ctx, name, pos)
			if err != nil {
				return nil, fmt.Errorf("category %q: %w", name, err)
			}
			ids[name] = c.ID
			a.stats.created++
			a.report("+", "category", name, "")
			if err := a.manage(ctx, store.ManagedCategory, c.ID, false, true); err != nil {
				return nil, err
			}
			continue
		}
		c := have[j]
		changed := c.Position != pos
		if changed {
			if _, err := a.st.UpdateCategory(ctx, c.ID, name, pos); err != nil {
				return nil, fmt.Errorf("category %q: %w", name, err)
			}
			a.stats.updated++
			a.report("~", "category", name, "position")
		} else if !c.Managed {
			a.stats.updated++
			a.report("~", "category", name, "now managed by the file")
		}
		if err := a.manage(ctx, store.ManagedCategory, c.ID, c.Managed, changed); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

func (a *applier) channels(ctx context.Context, want []applyChannel, cats map[string]int64) (map[string]int64, error) {
	have, err := a.st.Channels(ctx)
	if err != nil {
		return nil, err
	}
	ids := map[string]int64{}
	for _, ch := range have {
		ids[ch.Slug] = ch.ID
	}
	for i, w := range want {
		nc := store.NewChannel{
			Slug: w.Slug, Name: w.Name, Icon: w.Icon, Position: i, DefaultMode: w.Mode,
			RetentionDays: w.RetentionDays, RetentionCount: w.RetentionCount,
		}
		if nc.DefaultMode == "" {
			nc.DefaultMode = store.ModeNormal
		}
		if w.Position != nil {
			nc.Position = *w.Position
		}
		if w.Category != "" {
			id, ok := cats[strings.TrimSpace(w.Category)]
			if !ok {
				return nil, fmt.Errorf("channel %q: category %q not found", w.Slug, w.Category)
			}
			nc.CategoryID = &id
		}
		if w.Color != "" {
			c, err := store.ParseColor(w.Color)
			if err != nil {
				return nil, fmt.Errorf("channel %q: %w", w.Slug, err)
			}
			nc.Color = &c
		}
		j := slices.IndexFunc(have, func(c store.Channel) bool { return c.Slug == w.Slug })
		if j < 0 {
			ch, err := a.st.CreateChannel(ctx, nc)
			if err != nil {
				return nil, fmt.Errorf("channel %q: %w", w.Slug, err)
			}
			ids[ch.Slug] = ch.ID
			a.stats.created++
			a.report("+", "channel", w.Slug, "")
			if err := a.manage(ctx, store.ManagedChannel, ch.ID, false, true); err != nil {
				return nil, err
			}
			continue
		}
		ch := have[j]
		diff := channelDiff(ch, nc)
		if len(diff) > 0 {
			if _, err := a.st.UpdateChannel(ctx, ch.ID, nc); err != nil {
				return nil, fmt.Errorf("channel %q: %w", w.Slug, err)
			}
		}
		switch {
		case len(diff) > 0:
			a.stats.updated++
			a.report("~", "channel", w.Slug, strings.Join(diff, ", "))
		case !ch.Managed:
			a.stats.updated++
			a.report("~", "channel", w.Slug, "now managed by the file")
		}
		if err := a.manage(ctx, store.ManagedChannel, ch.ID, ch.Managed, len(diff) > 0); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

func channelDiff(ch store.Channel, nc store.NewChannel) []string {
	var d []string
	add := func(changed bool, field string) {
		if changed {
			d = append(d, field)
		}
	}
	add(ch.Name != strings.TrimSpace(nc.Name), "name")
	add(!eqPtr(ch.CategoryID, nc.CategoryID), "category")
	add(ch.Icon != nc.Icon, "icon")
	add(!eqPtr(ch.Color, nc.Color), "color")
	add(ch.Position != nc.Position, "position")
	add(ch.DefaultMode != nc.DefaultMode, "mode")
	add(!eqPtr(ch.RetentionDays, nc.RetentionDays), "retention_days")
	add(!eqPtr(ch.RetentionCount, nc.RetentionCount), "retention_count")
	return d
}

func eqPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (a *applier) tokens(ctx context.Context, want []applyToken, chans map[string]int64) error {
	have, err := a.st.Tokens(ctx)
	if err != nil {
		return err
	}
	for _, w := range want {
		name := strings.TrimSpace(w.Name)
		hash, _ := hex.DecodeString(w.SecretSHA256)
		def, ok := chans[w.Channel]
		if !ok {
			return fmt.Errorf("token %q: channel %q not found", name, w.Channel)
		}
		var allowed store.AllowList
		for _, slug := range w.Allow {
			if slug == "*" {
				allowed = store.AllowList{All: true}
				break
			}
			id, ok := chans[slug]
			if !ok {
				return fmt.Errorf("token %q: allowed channel %q not found", name, slug)
			}
			allowed.IDs = append(allowed.IDs, id)
		}
		defaults := store.TokenDefaults{
			Sender: w.Defaults.Sender, Avatar: w.Defaults.Avatar,
			Priority: w.Defaults.Priority, Tone: w.Defaults.Tone,
		}

		t, found, err := a.findToken(ctx, have, name, hash)
		if err != nil {
			return err
		}
		if !found {
			prefix := cmpOr(w.Prefix, tokens.PrefixOf(hash))
			t, err := a.st.CreateToken(ctx, store.NewToken{
				Name: name, Kind: w.Kind, Prefix: prefix, SecretHash: hash, WebhookID: w.WebhookID,
				DefaultChannelID: def, Allowed: allowed, RatePerMin: w.Rate, Defaults: defaults,
			})
			if err != nil {
				return fmt.Errorf("token %q: %w", name, err)
			}
			a.stats.created++
			a.report("+", "token", name, t.Kind+", prefix "+t.Prefix)
			if err := a.manage(ctx, store.ManagedToken, t.ID, false, true); err != nil {
				return err
			}
			continue
		}
		if t.Revoked() {
			return fmt.Errorf("token %q (prefix %s) is revoked: delete it, or give the new token another name", name, t.Prefix)
		}

		var diff []string
		stored, err := a.st.TokenSecretHash(ctx, t.ID)
		if err != nil {
			return err
		}
		prefix := cmpOr(w.Prefix, t.Prefix)
		if !bytes.Equal(stored, hash) || t.Kind != w.Kind || t.WebhookID != w.WebhookID || t.Prefix != prefix {
			if _, err := a.st.SetTokenSecret(ctx, t.ID, store.NewSecret{
				Kind: w.Kind, Prefix: prefix, SecretHash: hash, WebhookID: w.WebhookID,
			}); err != nil {
				return fmt.Errorf("token %q: %w", name, err)
			}
			diff = append(diff, "secret")
		}
		rate := cmpOr(w.Rate, 60)
		if t.Name != name || t.DefaultChannelID != def || !eqAllow(t.Allowed, allowed) || t.RatePerMin != rate || t.Defaults != defaults {
			if _, err := a.st.UpdateToken(ctx, t.ID, store.TokenUpdate{
				Name: name, DefaultChannelID: def, Allowed: allowed, RatePerMin: rate, Defaults: defaults,
			}); err != nil {
				return fmt.Errorf("token %q: %w", name, err)
			}
			diff = append(diff, "settings")
		}
		switch {
		case len(diff) > 0:
			a.stats.updated++
			a.report("~", "token", name, strings.Join(diff, ", "))
		case !t.Managed:
			a.stats.updated++
			a.report("~", "token", name, "now managed by the file")
		}
		if err := a.manage(ctx, store.ManagedToken, t.ID, t.Managed, len(diff) > 0); err != nil {
			return err
		}
	}
	return nil
}

// findToken matches a declared token: a managed one of that name, else the
// one with that secret (a token created by hand or imported), else the
// only active one of that name.
func (a *applier) findToken(ctx context.Context, have []store.IngestToken, name string, hash []byte) (store.IngestToken, bool, error) {
	pick := func(match func(store.IngestToken) bool) (store.IngestToken, int) {
		var got store.IngestToken
		n := 0
		for _, t := range have {
			if match(t) {
				got, n = t, n+1
			}
		}
		return got, n
	}
	if t, n := pick(func(t store.IngestToken) bool { return t.Managed && t.Name == name }); n > 0 {
		return t, true, nil
	}
	if t, err := a.st.TokenBySecretHash(ctx, hash); err == nil {
		return t, true, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return store.IngestToken{}, false, err
	}
	t, n := pick(func(t store.IngestToken) bool { return !t.Managed && !t.Revoked() && t.Name == name })
	if n > 1 {
		return store.IngestToken{}, false, fmt.Errorf("token %q: %d active tokens have this name, rename them first", name, n)
	}
	return t, n == 1, nil
}

func eqAllow(a, b store.AllowList) bool {
	return a.All == b.All && slices.Equal(a.IDs, b.IDs)
}

func cmpOr[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

func (a *applier) leftTokens(ctx context.Context, want []applyToken) error {
	have, err := a.st.Tokens(ctx)
	if err != nil {
		return err
	}
	for _, t := range have {
		if !t.Managed || slices.ContainsFunc(want, func(w applyToken) bool { return strings.TrimSpace(w.Name) == t.Name }) {
			continue
		}
		if a.prune {
			if !t.Revoked() {
				if err := a.st.RevokeToken(ctx, t.ID); err != nil {
					return err
				}
			}
			if err := a.st.DeleteToken(ctx, t.ID); err != nil {
				return fmt.Errorf("token %q: %w", t.Name, err)
			}
			a.stats.deleted++
			a.report("-", "token", t.Name, "deleted")
			continue
		}
		if err := a.st.SetManaged(ctx, store.ManagedToken, t.ID, false); err != nil {
			return err
		}
		a.stats.released++
		a.report("-", "token", t.Name, "no longer in the file, manageable by hand (--prune deletes it)")
	}
	return nil
}

func (a *applier) leftChannels(ctx context.Context, want []applyChannel) error {
	have, err := a.st.Channels(ctx)
	if err != nil {
		return err
	}
	for _, ch := range have {
		if !ch.Managed || slices.ContainsFunc(want, func(w applyChannel) bool { return w.Slug == ch.Slug }) {
			continue
		}
		if a.prune {
			if err := a.st.DeleteChannel(ctx, ch.ID); err != nil {
				return fmt.Errorf("channel %q: %w", ch.Slug, err)
			}
			a.stats.deleted++
			a.report("-", "channel", ch.Slug, "deleted, with its messages")
			continue
		}
		if err := a.st.SetManaged(ctx, store.ManagedChannel, ch.ID, false); err != nil {
			return err
		}
		a.stats.released++
		a.report("-", "channel", ch.Slug, "no longer in the file, manageable by hand (--prune deletes it)")
	}
	return nil
}

func (a *applier) leftCategories(ctx context.Context, want []applyCategory) error {
	have, err := a.st.Categories(ctx)
	if err != nil {
		return err
	}
	for _, c := range have {
		if !c.Managed || slices.ContainsFunc(want, func(w applyCategory) bool { return strings.TrimSpace(w.Name) == c.Name }) {
			continue
		}
		if a.prune {
			if err := a.st.DeleteCategory(ctx, c.ID); err != nil {
				return fmt.Errorf("category %q: %w", c.Name, err)
			}
			a.stats.deleted++
			a.report("-", "category", c.Name, "deleted, its channels are uncategorised")
			continue
		}
		if err := a.st.SetManaged(ctx, store.ManagedCategory, c.ID, false); err != nil {
			return err
		}
		a.stats.released++
		a.report("-", "category", c.Name, "no longer in the file, manageable by hand (--prune deletes it)")
	}
	return nil
}

// secretCmd prints a new token secret and its hash, for a file applied
// later: the hash goes in the file, the secret to the tool that sends.
// It does not touch the database.
func secretCmd(args []string, env Env, out io.Writer) error {
	fs := flag.NewFlagSet("secret", flag.ContinueOnError)
	kind := fs.String("kind", tokens.KindNative, "")
	if _, err := parse(fs, args, ""); err != nil {
		return err
	}
	g, err := tokens.Generate(*kind)
	if err != nil {
		return fmt.Errorf("%w: %v", errUsage, err)
	}
	fmt.Fprintf(out, "secret: %s\n", g.Plain)
	fmt.Fprintf(out, "secret_sha256: %x\n", g.Hash)
	if g.Kind != tokens.KindDiscord {
		fmt.Fprintf(out, "prefix: %s\n", g.Prefix)
	} else {
		fmt.Fprintf(out, "webhook_id: \"%s\"\n", g.WebhookID)
		if env.PublicURL != "" {
			fmt.Fprintf(out, "url: %s/api/webhooks/%s/%s\n", strings.TrimSuffix(env.PublicURL, "/"), g.WebhookID, g.Plain)
		}
	}
	return nil
}
