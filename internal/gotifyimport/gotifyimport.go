// Package gotifyimport brings a Gotify server into heraut: each
// application becomes a channel and a gotify ingest token with the same
// token value (scripts keep working once their URL points to heraut), and
// its messages become channel history.
//
// It reads a copy of gotify.db, read-only. The import is idempotent: run
// again, it finds the applications already imported by their token and
// skips the messages already present (dedupe key "gotify:<id>").
package gotifyimport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nyrrell/heraut/internal/ingest"
	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

const usage = `usage: heraut import-gotify --db PATH [--no-messages] [--no-images] [--dry-run]

  --db PATH       copy of Gotify's database (data/gotify.db), made while
                  Gotify is stopped or taken from a backup; opened read-only
  --no-messages   import applications and tokens only, not the history
  --no-images     do not download the images of the messages (Markdown
                  images and bigImageUrl); they stay as written in Gotify
  --dry-run       show what would be imported, change nothing

Environment: HERAUT_DATA_DIR (heraut's database location).`

// Options of an import.
type Options struct {
	DB       string // path of gotify.db
	Messages bool   // import the history too
	NoImages bool   // keep the images as written, do not download them
	DryRun   bool
	// Images downloads the images of the messages; set by the caller
	// unless NoImages or DryRun.
	Images Fetcher
}

// Fetcher downloads images (media.Fetcher).
type Fetcher interface {
	FetchAll(ctx context.Context, urls []string) map[string]media.Result
}

// ParseArgs reads the command line of "heraut import-gotify".
func ParseArgs(args []string) (Options, error) {
	fs := flag.NewFlagSet("import-gotify", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	db := fs.String("db", "", "")
	noMessages := fs.Bool("no-messages", false, "")
	noImages := fs.Bool("no-images", false, "")
	dryRun := fs.Bool("dry-run", false, "")
	if err := fs.Parse(args); err != nil {
		return Options{}, err
	}
	if fs.NArg() > 0 {
		return Options{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if *db == "" {
		return Options{}, errors.New("--db is required")
	}
	return Options{DB: *db, Messages: !*noMessages, NoImages: *noImages, DryRun: *dryRun}, nil
}

// Usage is the help text of the command.
func Usage() string { return usage }

// app is a row of Gotify's applications table.
type app struct {
	ID       int64
	Token    string
	Name     string
	Internal bool
}

// Summary counts what an import did (or would do, in a dry run).
type Summary struct {
	Channels       int // channels created
	Tokens         int // tokens created
	Messages       int // messages inserted
	AlreadyPresent int // messages skipped: imported before
	Skipped        int // applications not imported
	Images         int // images downloaded
	ImagesFailed   int // images that could not be downloaded
}

// Run imports the Gotify database described by opts into st, and reports
// each application on out.
func Run(ctx context.Context, st *store.Store, opts Options, out io.Writer) (Summary, error) {
	var sum Summary
	src, err := openSource(ctx, opts.DB)
	if err != nil {
		return sum, err
	}
	defer src.Close()

	apps, err := readApps(ctx, src)
	if err != nil {
		return sum, err
	}
	if len(apps) == 0 {
		fmt.Fprintln(out, "No application in this Gotify database.")
		return sum, nil
	}
	for _, a := range apps {
		if err := importApp(ctx, st, src, a, opts, out, &sum); err != nil {
			return sum, fmt.Errorf("application %d %q: %w", a.ID, a.Name, err)
		}
	}
	verb := "Imported"
	if opts.DryRun {
		verb = "Dry run, nothing changed. Would import"
	}
	fmt.Fprintf(out, "%s: %d channels, %d tokens, %d messages (%d already present), %d applications skipped.\n",
		verb, sum.Channels, sum.Tokens, sum.Messages, sum.AlreadyPresent, sum.Skipped)
	if sum.Images+sum.ImagesFailed > 0 {
		fmt.Fprintf(out, "Images: %d downloaded, %d unavailable (shown as such).\n", sum.Images, sum.ImagesFailed)
	}
	return sum, nil
}

// openSource opens gotify.db read-only. immutable=1: SQLite neither
// writes nor creates anything next to the file (it may be on a read-only
// mount), so the copy must be complete (no -wal file beside it).
func openSource(ctx context.Context, path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("gotify database: %w", err)
	}
	if _, err := os.Stat(path + "-wal"); err == nil {
		return nil, fmt.Errorf("%s-wal exists: copy the database while Gotify is stopped, or use a backup", path)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1")
	if err != nil {
		return nil, err
	}
	var n int
	err = db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name IN ('applications', 'messages')").Scan(&n)
	if err == nil && n != 2 {
		err = errors.New("no applications and messages tables: is it a Gotify database?")
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("gotify database %s: %w", path, err)
	}
	return db, nil
}

func readApps(ctx context.Context, src *sql.DB) ([]app, error) {
	rows, err := src.QueryContext(ctx,
		"SELECT id, COALESCE(token, ''), COALESCE(name, ''), COALESCE(internal, 0) FROM applications ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var apps []app
	for rows.Next() {
		var a app
		if err := rows.Scan(&a.ID, &a.Token, &a.Name, &a.Internal); err != nil {
			return nil, err
		}
		apps = append(apps, a)
	}
	return apps, rows.Err()
}

func importApp(ctx context.Context, st *store.Store, src *sql.DB, a app, opts Options, out io.Writer, sum *Summary) error {
	label := fmt.Sprintf("Application %d %q", a.ID, a.Name)
	switch {
	case a.Internal:
		// Created by Gotify plugins, which heraut does not have.
		fmt.Fprintf(out, "%s: skipped (internal application of a Gotify plugin).\n", label)
		sum.Skipped++
		return nil
	case strings.TrimSpace(a.Token) == "":
		fmt.Fprintf(out, "%s: skipped (no token).\n", label)
		sum.Skipped++
		return nil
	}

	ch, tokenID, created, err := channelFor(ctx, st, a, opts.DryRun)
	if err != nil {
		return err
	}
	status := "already imported"
	if created {
		status = "new channel and token"
		sum.Channels++
		sum.Tokens++
	}
	line := fmt.Sprintf("%s → channel %q (%s)", label, ch.Slug, status)
	if !opts.Messages {
		fmt.Fprintln(out, line+".")
		return nil
	}

	all, err := readMessages(ctx, src, a.ID)
	if err != nil {
		return err
	}
	if opts.DryRun {
		// Which ones are already present is known only by writing.
		if created {
			sum.Messages += len(all)
		}
		withImages := 0
		for _, gm := range all {
			if _, urls := gm.images(); len(urls) > 0 {
				withImages++
			}
		}
		fmt.Fprintf(out, "%s, %d messages in Gotify (%d with images).\n", line, len(all), withImages)
		return nil
	}

	// Messages imported before are skipped before downloading anything.
	present, err := st.DedupeKeys(ctx, tokenID)
	if err != nil {
		return err
	}
	var news []gotifyMessage
	for _, gm := range all {
		if !present[gm.DedupeKey] {
			news = append(news, gm)
		}
	}
	msgs := withImages(ctx, news, opts, sum)
	inserted, err := st.ImportMessages(ctx, ch.ID, tokenID, msgs)
	if err != nil {
		return err
	}
	sum.Messages += inserted
	sum.AlreadyPresent += len(all) - inserted
	fmt.Fprintf(out, "%s, %d messages imported", line, inserted)
	if len(all) > inserted {
		fmt.Fprintf(out, " (%d already present)", len(all)-inserted)
	}
	fmt.Fprintln(out, ".")
	return nil
}

// channelFor returns the channel and token of an application: the ones
// imported before (found by the token), or new ones. In a dry run nothing
// is created and the channel has only its future slug.
func channelFor(ctx context.Context, st *store.Store, a app, dryRun bool) (store.Channel, int64, bool, error) {
	hash := tokens.Hash(a.Token)
	tok, err := st.TokenBySecretHash(ctx, hash)
	switch {
	case err == nil:
		if tok.Kind != tokens.KindGotify {
			return store.Channel{}, 0, false, fmt.Errorf("its token is already used by %s token %q", tok.Kind, tok.Prefix)
		}
		ch, err := st.ChannelByID(ctx, tok.DefaultChannelID)
		return ch, tok.ID, false, err
	case !errors.Is(err, store.ErrNotFound):
		return store.Channel{}, 0, false, err
	}

	name := channelName(a)
	slug, err := freeSlug(ctx, st, Slugify(a.Name, a.ID))
	if err != nil {
		return store.Channel{}, 0, false, err
	}
	if dryRun {
		return store.Channel{Slug: slug, Name: name}, 0, true, nil
	}
	ch, err := st.CreateChannel(ctx, store.NewChannel{Slug: slug, Name: name})
	if err != nil {
		return store.Channel{}, 0, false, err
	}
	t, err := st.CreateToken(ctx, store.NewToken{
		Name: name, Kind: tokens.KindGotify, Prefix: tokens.NewPrefix(), SecretHash: hash,
		DefaultChannelID: ch.ID,
	})
	if err != nil {
		// Do not leave a channel without its token: a new run would
		// create a second one.
		_ = st.DeleteChannel(ctx, ch.ID)
		return store.Channel{}, 0, false, err
	}
	return ch, t.ID, true, nil
}

// channelName is the application name, cut to the channel name limit.
func channelName(a app) string {
	name := strings.TrimSpace(a.Name)
	if name == "" {
		return fmt.Sprintf("Gotify %d", a.ID)
	}
	if utf8.RuneCountInString(name) > 100 {
		name = string([]rune(name)[:100])
	}
	return name
}

// freeSlug returns slug, or slug-2, slug-3… when it is taken.
func freeSlug(ctx context.Context, st *store.Store, slug string) (string, error) {
	for i := 1; ; i++ {
		candidate := slug
		if i > 1 {
			candidate = fmt.Sprintf("%s-%d", slug, i)
		}
		_, err := st.ChannelBySlug(ctx, candidate)
		if errors.Is(err, store.ErrNotFound) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
}

// folds maps the accented letters of French (and nearby languages) to
// ASCII, for slugs.
var folds = map[rune]string{
	'à': "a", 'â': "a", 'ä': "a", 'á': "a", 'ã': "a", 'å': "a",
	'é': "e", 'è': "e", 'ê': "e", 'ë': "e",
	'î': "i", 'ï': "i", 'í': "i", 'ì': "i",
	'ô': "o", 'ö': "o", 'ó': "o", 'ò': "o", 'õ': "o", 'ø': "o",
	'ù': "u", 'û': "u", 'ü': "u", 'ú': "u",
	'ç': "c", 'ñ': "n", 'ÿ': "y", 'œ': "oe", 'æ': "ae", 'ß': "ss",
}

// Slugify turns an application name into a channel slug: "Sauvegardes
// NAS" → "sauvegardes-nas". A name with no usable letter gives
// "gotify-<id>".
func Slugify(name string, id int64) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if f, ok := folds[r]; ok {
			b.WriteString(f)
			dash = false
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 56 { // room for a "-NN" suffix within the 64 allowed
		s = strings.TrimRight(s[:56], "-")
	}
	if s == "" {
		return "gotify-" + strconv.FormatInt(id, 10)
	}
	return s
}

// gotifyMessage is a message read from Gotify, before its images are
// handled.
type gotifyMessage struct {
	store.ImportedMessage
	bigImage string // client::notification.bigImageUrl
}

// images returns the content without its Markdown images, and the images
// (as POST /message does).
func (gm gotifyMessage) images() (string, []string) {
	return ingest.GotifyImages(gm.Content, gm.ContentFormat == store.FormatMarkdown, gm.bigImage)
}

// withImages downloads the images of the messages (all at once, a few at
// a time) and turns them into image embeds. Without a fetcher the
// messages are kept as written.
func withImages(ctx context.Context, gms []gotifyMessage, opts Options, sum *Summary) []store.ImportedMessage {
	out := make([]store.ImportedMessage, len(gms))
	var urls []string
	for i, gm := range gms {
		out[i] = gm.ImportedMessage
		if _, u := gm.images(); opts.Images != nil {
			urls = append(urls, u...)
		}
	}
	if len(urls) == 0 {
		return out
	}
	results := opts.Images.FetchAll(ctx, urls)
	for i, gm := range gms {
		content, imgs := gm.images()
		if len(imgs) == 0 {
			continue
		}
		m := &out[i]
		m.Content = content
		var embeds []ingest.Embed
		seen := map[string]bool{}
		for _, u := range imgs {
			r := results[u]
			if r.Err != nil {
				sum.ImagesFailed++
				embeds = append(embeds, ingest.Embed{Image: &ingest.EmbedMedia{Unavailable: true}})
				continue
			}
			sum.Images++
			embeds = append(embeds, ingest.Embed{Image: &ingest.EmbedMedia{URL: media.Path(r.SHA)}})
			if !seen[r.SHA] {
				seen[r.SHA] = true
				m.Blobs = append(m.Blobs, r.SHA)
			}
		}
		m.Embeds, _ = json.Marshal(embeds)
		if gm.bigImage != "" {
			// Downloaded by heraut: the original URL must not reach clients
			// through the extras echoed by the Gotify API.
			m.Extras = withoutBigImage(m.Extras)
		}
	}
	return out
}

// withoutBigImage removes bigImageUrl from client::notification.
func withoutBigImage(raw json.RawMessage) json.RawMessage {
	var extras map[string]json.RawMessage
	if json.Unmarshal(raw, &extras) != nil {
		return raw
	}
	var notif map[string]json.RawMessage
	if json.Unmarshal(extras["client::notification"], &notif) != nil {
		return raw
	}
	delete(notif, "bigImageUrl")
	if len(notif) == 0 {
		delete(extras, "client::notification")
	} else {
		extras["client::notification"], _ = json.Marshal(notif)
	}
	b, err := json.Marshal(extras)
	if err != nil {
		return raw
	}
	return b
}

// readMessages reads an application's messages, oldest first, translated
// like a message sent to POST /message.
func readMessages(ctx context.Context, src *sql.DB, appID int64) ([]gotifyMessage, error) {
	rows, err := src.QueryContext(ctx, `
		SELECT id, COALESCE(title, ''), COALESCE(message, ''), COALESCE(priority, 0), extras, date
		FROM messages WHERE application_id = ? ORDER BY id`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []gotifyMessage
	for rows.Next() {
		var (
			id       int64
			title    string
			message  string
			priority int
			extras   []byte
			date     any
		)
		if err := rows.Scan(&id, &title, &message, &priority, &extras, &date); err != nil {
			return nil, err
		}
		at, err := parseDate(date)
		if err != nil {
			return nil, fmt.Errorf("message %d: %w", id, err)
		}
		m := store.ImportedMessage{
			Priority: ingest.GotifyPriority(priority), Title: title, Content: message,
			ContentFormat: store.FormatText, DedupeKey: "gotify:" + strconv.FormatInt(id, 10), CreatedAt: at,
		}
		big := applyExtras(&m, extras)
		if m.Title == "" && m.Content == "" && big == "" {
			m.Content = "(message vide)"
		}
		out = append(out, gotifyMessage{ImportedMessage: m, bigImage: big})
	}
	return out, rows.Err()
}

// applyExtras keeps the original extras and reads those that change the
// display: Markdown content and the click URL. It returns bigImageUrl.
func applyExtras(m *store.ImportedMessage, raw []byte) string {
	var extras map[string]json.RawMessage
	if len(raw) == 0 || json.Unmarshal(raw, &extras) != nil || extras == nil {
		return "" // no extras, or not an object: dropped
	}
	m.Extras = json.RawMessage(raw)
	var display struct {
		ContentType string `json:"contentType"`
	}
	if json.Unmarshal(extras["client::display"], &display) == nil && display.ContentType == "text/markdown" {
		m.ContentFormat = store.FormatMarkdown
	}
	var notif struct {
		Click struct {
			URL string `json:"url"`
		} `json:"click"`
		BigImageURL string `json:"bigImageUrl"`
	}
	if json.Unmarshal(extras["client::notification"], &notif) != nil {
		return ""
	}
	if httpURL(notif.Click.URL) {
		m.ClickURL = notif.Click.URL
	}
	return notif.BigImageURL
}

func httpURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// Layouts of Gotify's date column: Go's time.Time written by the
// mattn/go-sqlite3 driver, and plainer forms.
var dateLayouts = []string{
	"2006-01-02 15:04:05.999999999-07:00",
	"2006-01-02T15:04:05.999999999-07:00",
	"2006-01-02 15:04:05.999999999Z07:00",
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05",
}

// parseDate reads the date column, whatever the driver returns for it.
func parseDate(v any) (time.Time, error) {
	switch d := v.(type) {
	case time.Time:
		return d, nil
	case int64:
		return time.Unix(d, 0), nil
	case []byte:
		return parseDate(string(d))
	case string:
		// mattn appends the monotonic clock reading ("m=+0.1") to some dates.
		s, _, _ := strings.Cut(strings.TrimSpace(d), " m=")
		for _, layout := range dateLayouts {
			if t, err := time.Parse(layout, s); err == nil {
				return t, nil
			}
		}
		return time.Time{}, fmt.Errorf("unreadable date %q", d)
	case nil:
		return time.Time{}, errors.New("no date")
	}
	return time.Time{}, fmt.Errorf("unreadable date of type %T", v)
}
