package admin

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/ingest"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

func newTable(out io.Writer) *tabwriter.Writer {
	return tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func intOrDash(v *int) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprint(*v)
}

func dateOrDash(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.UTC().Format("2006-01-02 15:04Z")
}

// --- categories ---

func categoryCreate(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	fs := flag.NewFlagSet("category create", flag.ContinueOnError)
	position := fs.Int("position", 0, "")
	name, err := parse(fs, args, "name")
	if err != nil {
		return err
	}
	c, err := st.CreateCategory(ctx, name, *position)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Category %q created (id %d).\n", c.Name, c.ID)
	return nil
}

func categoryList(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	if _, err := parse(flag.NewFlagSet("category list", flag.ContinueOnError), args, ""); err != nil {
		return err
	}
	cats, err := st.Categories(ctx)
	if err != nil {
		return err
	}
	w := newTable(out)
	fmt.Fprintln(w, "ID\tNAME\tPOSITION")
	for _, c := range cats {
		fmt.Fprintf(w, "%d\t%s\t%d\n", c.ID, c.Name, c.Position)
	}
	return w.Flush()
}

// declared refuses to change an item declared in a file applied with
// "heraut admin apply", as the web client does, unless --force: the next
// apply would undo it, or stop on it.
func declared(managed, force bool, kind, key string) error {
	if !managed || force {
		return nil
	}
	return fmt.Errorf("%s %s is declared in a file applied with \"heraut admin apply\": "+
		"remove it from the file (apply --prune deletes it), or pass --force", kind, key)
}

func categoryDelete(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	fs := flag.NewFlagSet("category delete", flag.ContinueOnError)
	force := fs.Bool("force", false, "")
	name, err := parse(fs, args, "name")
	if err != nil {
		return err
	}
	c, err := st.CategoryByName(ctx, name)
	if err != nil {
		return err
	}
	if err := declared(c.Managed, *force, "category", strconv.Quote(c.Name)); err != nil {
		return err
	}
	if err := st.DeleteCategory(ctx, c.ID); err != nil {
		return err
	}
	fmt.Fprintf(out, "Category %q deleted; its channels are now uncategorised.\n", c.Name)
	return nil
}

// --- channels ---

func channelCreate(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	fs := flag.NewFlagSet("channel create", flag.ContinueOnError)
	name := fs.String("name", "", "")
	category := fs.String("category", "", "")
	icon := fs.String("icon", "", "")
	color := fs.String("color", "", "")
	mode := fs.String("mode", store.ModeNormal, "")
	position := fs.Int("position", 0, "")
	var days, count optionalInt
	fs.Var(&days, "retention-days", "")
	fs.Var(&count, "retention-count", "")
	slug, err := parse(fs, args, "slug")
	if err != nil {
		return err
	}
	if *name == "" {
		return fmt.Errorf("%w: --name is required", errUsage)
	}

	nc := store.NewChannel{
		Slug: slug, Name: *name, Icon: *icon, DefaultMode: *mode, Position: *position,
		RetentionDays: days.v, RetentionCount: count.v,
	}
	if *category != "" {
		c, err := st.CategoryByName(ctx, *category)
		if err != nil {
			return fmt.Errorf("%w (create it first with \"admin category create\")", err)
		}
		nc.CategoryID = &c.ID
	}
	if *color != "" {
		c, err := store.ParseColor(*color)
		if err != nil {
			return err
		}
		nc.Color = &c
	}
	ch, err := st.CreateChannel(ctx, nc)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Channel %q created (id %d).\n", ch.Slug, ch.ID)
	return nil
}

func channelList(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	if _, err := parse(flag.NewFlagSet("channel list", flag.ContinueOnError), args, ""); err != nil {
		return err
	}
	chans, err := st.Channels(ctx)
	if err != nil {
		return err
	}
	cats, err := st.Categories(ctx)
	if err != nil {
		return err
	}
	catNames := make(map[int64]string, len(cats))
	for _, c := range cats {
		catNames[c.ID] = c.Name
	}

	w := newTable(out)
	fmt.Fprintln(w, "ID\tSLUG\tNAME\tCATEGORY\tICON\tCOLOR\tMODE\tRETENTION")
	for _, ch := range chans {
		category, color, retention := "-", "-", "-"
		if ch.CategoryID != nil {
			category = catNames[*ch.CategoryID]
		}
		if ch.Color != nil {
			color = store.FormatColor(*ch.Color)
		}
		if ch.RetentionDays != nil || ch.RetentionCount != nil {
			retention = intOrDash(ch.RetentionDays) + "d/" + intOrDash(ch.RetentionCount) + "msg"
		}
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			ch.ID, ch.Slug, ch.Name, category, orDash(ch.Icon), color, ch.DefaultMode, retention)
	}
	return w.Flush()
}

func channelDelete(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	fs := flag.NewFlagSet("channel delete", flag.ContinueOnError)
	force := fs.Bool("force", false, "")
	slug, err := parse(fs, args, "slug")
	if err != nil {
		return err
	}
	ch, err := st.ChannelBySlug(ctx, slug)
	if err != nil {
		return err
	}
	if err := declared(ch.Managed, *force, "channel", strconv.Quote(ch.Slug)); err != nil {
		return err
	}
	if err := st.DeleteChannel(ctx, ch.ID); err != nil {
		return err
	}
	fmt.Fprintf(out, "Channel %q deleted.\n", ch.Slug)
	return nil
}

// channelMerge moves the messages of a channel into another and deletes
// it: "channel merge <source> <target> [--dry-run]".
func channelMerge(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	if len(args) < 2 || strings.HasPrefix(args[0], "-") || strings.HasPrefix(args[1], "-") {
		return fmt.Errorf("%w: missing <source> <target>", errUsage)
	}
	fs := flag.NewFlagSet("channel merge", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "")
	if _, err := parse(fs, args[2:], ""); err != nil {
		return err
	}
	from, err := st.ChannelBySlug(ctx, args[0])
	if err != nil {
		return err
	}
	into, err := st.ChannelBySlug(ctx, args[1])
	if err != nil {
		return err
	}
	var p store.MergePlan
	if *dry {
		p, err = st.PlanMerge(ctx, from.ID, into.ID)
	} else {
		p, err = st.MergeChannel(ctx, from.ID, into.ID)
	}
	if err != nil {
		return err
	}
	verb := "Merged"
	if *dry {
		verb = "Dry run, nothing changed: would merge"
	}
	fmt.Fprintf(out, "%s %q into %q: %d message(s) moved, %d of them unread.\n", verb, from.Slug, into.Slug, p.Messages, p.Unread)
	if len(p.Revoked) > 0 {
		fmt.Fprintf(out, "Revoked token(s) moved to %q: %s.\n", into.Slug, strings.Join(p.Revoked, ", "))
	}
	if *dry {
		if len(p.Blocking) > 0 {
			fmt.Fprintf(out, "Refused for now: active token(s) still send to %q: %s. Move or revoke them first.\n",
				from.Slug, strings.Join(p.Blocking, ", "))
		}
		if from.Managed {
			fmt.Fprintf(out, "Refused for now: %q is declared in an applied file.\n", from.Slug)
		}
	} else {
		fmt.Fprintf(out, "Channel %q deleted.\n", from.Slug)
	}
	if into.RetentionDays != nil || into.RetentionCount != nil {
		fmt.Fprintf(out, "Note: the retention of %q applies to the moved messages too.\n", into.Slug)
	}
	return nil
}

// --- tokens ---

func tokenCreate(ctx context.Context, st *store.Store, args []string, env Env, out io.Writer) error {
	fs := flag.NewFlagSet("token create", flag.ContinueOnError)
	channel := fs.String("channel", "", "")
	kind := fs.String("kind", tokens.KindNative, "")
	allow := fs.String("allow", "", "")
	rate := fs.Int("rate", 0, "")
	var d store.TokenDefaults
	fs.StringVar(&d.Sender, "sender", "", "")
	fs.StringVar(&d.Avatar, "avatar", "", "")
	fs.StringVar(&d.Priority, "priority", "", "")
	fs.StringVar(&d.Tone, "tone", "", "")
	name, err := parse(fs, args, "name")
	if err != nil {
		return err
	}
	if *channel == "" {
		return fmt.Errorf("%w: --channel is required", errUsage)
	}
	def, err := st.ChannelBySlug(ctx, *channel)
	if err != nil {
		return err
	}
	allowed, err := parseAllow(ctx, st, *allow)
	if err != nil {
		return err
	}
	if err := ingest.CheckAvatar(d.Avatar); err != nil {
		return fmt.Errorf("%w: --%v", errUsage, err)
	}
	gen, err := tokens.Generate(*kind)
	if err != nil {
		return err
	}
	tok, err := st.CreateToken(ctx, store.NewToken{
		Name: name, Kind: gen.Kind, Prefix: gen.Prefix, SecretHash: gen.Hash, WebhookID: gen.WebhookID,
		DefaultChannelID: def.ID, Allowed: allowed, RatePerMin: *rate, Defaults: d,
	})
	if err != nil {
		return err
	}

	fmt.Fprintf(out, "Token %q created (%s, prefix %s), default channel %q.\n", tok.Name, tok.Kind, tok.Prefix, def.Slug)
	fmt.Fprintln(out, "Copy it now: it is not stored and cannot be shown again.")
	fmt.Fprintln(out)
	switch tok.Kind {
	case tokens.KindDiscord:
		fmt.Fprintf(out, "  %s/api/webhooks/%s/%s\n", strings.TrimSuffix(env.PublicURL, "/"), tok.WebhookID, gen.Plain)
	default:
		fmt.Fprintf(out, "  %s\n", gen.Plain)
	}
	return nil
}

// parseAllow turns "--allow alerts,backups" or "--allow '*'" into an
// allow list of channel ids.
func parseAllow(ctx context.Context, st *store.Store, raw string) (store.AllowList, error) {
	var a store.AllowList
	for slug := range strings.SplitSeq(raw, ",") {
		slug = strings.TrimSpace(slug)
		switch slug {
		case "":
			continue
		case "*":
			a.All = true
			continue
		}
		ch, err := st.ChannelBySlug(ctx, slug)
		if err != nil {
			return store.AllowList{}, err
		}
		a.IDs = append(a.IDs, ch.ID)
	}
	if a.All {
		a.IDs = nil
	}
	return a, nil
}

func tokenList(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	if _, err := parse(flag.NewFlagSet("token list", flag.ContinueOnError), args, ""); err != nil {
		return err
	}
	toks, err := st.Tokens(ctx)
	if err != nil {
		return err
	}
	chans, err := st.Channels(ctx)
	if err != nil {
		return err
	}
	slugs := make(map[int64]string, len(chans))
	for _, ch := range chans {
		slugs[ch.ID] = ch.Slug
	}

	w := newTable(out)
	fmt.Fprintln(w, "PREFIX\tNAME\tKIND\tCHANNEL\tALLOWED\tRATE/MIN\tLAST USED\tREVOKED")
	for _, t := range toks {
		allowed := "-"
		if t.Allowed.All {
			allowed = "*"
		} else if len(t.Allowed.IDs) > 0 {
			names := make([]string, len(t.Allowed.IDs))
			for i, id := range t.Allowed.IDs {
				names[i] = slugs[id]
			}
			allowed = strings.Join(names, ",")
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\n",
			t.Prefix, t.Name, t.Kind, slugs[t.DefaultChannelID], allowed, t.RatePerMin,
			dateOrDash(t.LastUsedAt), dateOrDash(t.RevokedAt))
	}
	return w.Flush()
}

func tokenRevoke(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	fs := flag.NewFlagSet("token revoke", flag.ContinueOnError)
	force := fs.Bool("force", false, "")
	prefix, err := parse(fs, args, "prefix")
	if err != nil {
		return err
	}
	t, err := st.TokenByPrefix(ctx, prefix)
	if err != nil {
		return err
	}
	if err := declared(t.Managed, *force, "token", fmt.Sprintf("%q (%s)", t.Name, t.Prefix)); err != nil {
		return err
	}
	if err := st.RevokeToken(ctx, t.ID); err != nil {
		return err
	}
	fmt.Fprintf(out, "Token %s (%q) revoked.\n", t.Prefix, t.Name)
	return nil
}

func tokenDelete(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	fs := flag.NewFlagSet("token delete", flag.ContinueOnError)
	force := fs.Bool("force", false, "")
	prefix, err := parse(fs, args, "prefix")
	if err != nil {
		return err
	}
	t, err := st.TokenByPrefix(ctx, prefix)
	if err != nil {
		return err
	}
	if err := declared(t.Managed, *force, "token", fmt.Sprintf("%q (%s)", t.Name, t.Prefix)); err != nil {
		return err
	}
	if err := st.DeleteToken(ctx, t.ID); err != nil {
		return err
	}
	fmt.Fprintf(out, "Token %s (%q) deleted.\n", t.Prefix, t.Name)
	return nil
}

// --- devices and rescue login ---

func loginLink(ctx context.Context, st *store.Store, args []string, env Env, out io.Writer) error {
	fs := flag.NewFlagSet("login-link", flag.ContinueOnError)
	name := fs.String("device-name", "", "")
	if _, err := parse(fs, args, ""); err != nil {
		return err
	}
	if env.PublicURL == "" {
		return errors.New("HERAUT_PUBLIC_URL is not set: cannot build the link")
	}
	code, expires, err := auth.CreateLoginLink(ctx, st, *name)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Rescue login link, single use, valid until %s:\n\n  %s/api/v1/auth/login-link?code=%s\n",
		expires.UTC().Format("15:04:05Z"), strings.TrimSuffix(env.PublicURL, "/"), code)
	return nil
}

func devicePairGotify(ctx context.Context, st *store.Store, args []string, env Env, out io.Writer) error {
	fs := flag.NewFlagSet("device pair-gotify", flag.ContinueOnError)
	name := fs.String("device-name", "App Gotify", "")
	if _, err := parse(fs, args, ""); err != nil {
		return err
	}
	code, expires, err := auth.CreatePairingCode(ctx, st, store.CodePairGotify, *name)
	if err != nil {
		return err
	}
	server := "the heraut URL"
	if env.PublicURL != "" {
		server = strings.TrimSuffix(env.PublicURL, "/")
	}
	fmt.Fprintf(out, "Pairing code, single use, valid until %s:\n\n  %s\n\n"+
		"In the Gotify app: server %s, any user name, this code as the password.\n"+
		"(Requires HERAUT_GOTIFY_CLIENT_COMPAT=true.)\n",
		expires.UTC().Format("15:04:05Z"), code, server)
	return nil
}

func deviceList(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	if _, err := parse(flag.NewFlagSet("device list", flag.ContinueOnError), args, ""); err != nil {
		return err
	}
	devices, err := st.Devices(ctx)
	if err != nil {
		return err
	}
	w := newTable(out)
	fmt.Fprintln(w, "ID\tNAME\tKIND\tCREATED\tLAST SEEN\tREVOKED")
	for _, d := range devices {
		created := d.CreatedAt
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\n", d.ID, d.Name, d.Kind,
			dateOrDash(&created), dateOrDash(d.LastSeenAt), dateOrDash(d.RevokedAt))
	}
	return w.Flush()
}

func deviceRevoke(ctx context.Context, st *store.Store, args []string, _ Env, out io.Writer) error {
	raw, err := parse(flag.NewFlagSet("device revoke", flag.ContinueOnError), args, "id")
	if err != nil {
		return err
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: device id must be a number", errUsage)
	}
	if err := st.RevokeDevice(ctx, id); err != nil {
		return err
	}
	fmt.Fprintf(out, "Device %d revoked; its sessions are closed.\n", id)
	return nil
}
