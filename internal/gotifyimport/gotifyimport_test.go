package gotifyimport

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

// gotifySchema is the schema Gotify 2.x creates (gorm, SQLite).
const gotifySchema = `
CREATE TABLE "applications" ("id" integer primary key autoincrement,"token" varchar(180),"user_id" integer,
  "name" text,"description" text,"internal" bool,"image" text,"default_priority" integer,"last_used" datetime);
CREATE UNIQUE INDEX uix_applications_token ON "applications"(token);
CREATE TABLE "messages" ("id" integer primary key autoincrement,"application_id" integer,"message" text,
  "title" text,"priority" integer,"extras" blob,"date" datetime);
CREATE TABLE "users" ("id" integer primary key autoincrement,"name" varchar(180),"pass" blob,"admin" bool);
`

func gotifyDB(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "gotify.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(gotifySchema)
	exec(`INSERT INTO applications (id, token, user_id, name, description, internal) VALUES
		(1, 'AvKq3Fd8sLpW2xZ', 1, 'Sauvegardes NAS', 'restic', 0),
		(2, 'AzTr9pQm4NcV7bH', 1, 'Prométhée', '', 0),
		(3, 'AbPlugin0000001', 1, 'Plugin', '', 1),
		(5, 'AxDup0000000005', 1, 'Sauvegardes NAS', '', 0)`)
	exec(`INSERT INTO messages (id, application_id, message, title, priority, extras, date) VALUES
		(10, 1, 'Terminée en **3 min**', 'Backup', 5,
		 '{"client::display":{"contentType":"text/markdown"},"client::notification":{"click":{"url":"https://nas.lan"}}}',
		 '2025-03-01 03:02:00.123456789+01:00'),
		(11, 1, 'Échec', 'Backup', 8, NULL, '2025-03-02 03:02:00+01:00'),
		(12, 2, 'disk <b>full</b>', '', 0, '{"other":1}', '2025-03-03T10:00:00Z'),
		(13, 3, 'plugin', '', 5, NULL, '2025-03-04 10:00:00+00:00'),
		(14, 1, '', '', 2, 'not json', '2025-03-05 10:00:00+00:00')`)
	return path
}

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "heraut.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestImport(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	// A channel already uses the slug of application 1.
	if _, err := st.CreateChannel(ctx, store.NewChannel{Slug: "sauvegardes-nas", Name: "Existant"}); err != nil {
		t.Fatal(err)
	}
	path := gotifyDB(t)

	// Dry run: nothing written.
	var out bytes.Buffer
	sum, err := Run(ctx, st, Options{DB: path, Messages: true, DryRun: true}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Channels != 3 || sum.Messages != 4 || sum.Skipped != 1 {
		t.Errorf("dry run summary = %+v\n%s", sum, out.String())
	}
	if chs, _ := st.Channels(ctx); len(chs) != 1 {
		t.Fatalf("dry run created channels: %d", len(chs))
	}

	out.Reset()
	sum, err = Run(ctx, st, Options{DB: path, Messages: true}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Channels != 3 || sum.Tokens != 3 || sum.Messages != 4 || sum.Skipped != 1 || sum.AlreadyPresent != 0 {
		t.Errorf("summary = %+v\n%s", sum, out.String())
	}

	// Same token value: an existing Gotify script authenticates.
	tok, err := st.TokenBySecretHash(ctx, tokens.Hash("AvKq3Fd8sLpW2xZ"))
	if err != nil || tok.Kind != tokens.KindGotify || tok.Name != "Sauvegardes NAS" {
		t.Fatalf("token = %+v, %v", tok, err)
	}
	ch, err := st.ChannelByID(ctx, tok.DefaultChannelID)
	if err != nil || ch.Slug != "sauvegardes-nas-2" || ch.Name != "Sauvegardes NAS" {
		t.Fatalf("channel = %+v, %v", ch, err)
	}
	if _, err := st.ChannelBySlug(ctx, "promethee"); err != nil {
		t.Errorf("slug of Prométhée: %v", err)
	}
	if _, err := st.ChannelBySlug(ctx, "sauvegardes-nas-3"); err != nil {
		t.Errorf("second app with the same name: %v", err)
	}
	if _, err := st.TokenBySecretHash(ctx, tokens.Hash("AbPlugin0000001")); err == nil {
		t.Error("internal application imported")
	}

	msgs, _, err := st.ChannelMessages(ctx, ch.ID, store.Page{Limit: 10})
	if err != nil || len(msgs) != 3 {
		t.Fatalf("messages = %d, %v", len(msgs), err)
	}
	m := msgs[0]
	if m.Title != "Backup" || m.Content != "Terminée en **3 min**" || m.ContentFormat != store.FormatMarkdown ||
		m.Priority != store.PriorityNormal || m.ClickURL != "https://nas.lan" || m.DedupeKey != "gotify:10" {
		t.Errorf("message 10 = %+v", m)
	}
	if want := time.Date(2025, 3, 1, 2, 2, 0, 123e6, time.UTC); !m.CreatedAt.Equal(want) {
		t.Errorf("date = %v, want %v", m.CreatedAt.UTC(), want)
	}
	var extras map[string]any
	if json.Unmarshal(m.Extras, &extras) != nil || extras["client::display"] == nil {
		t.Errorf("extras = %s", m.Extras)
	}
	if msgs[1].Priority != store.PriorityUrgent || msgs[1].ContentFormat != store.FormatText {
		t.Errorf("message 11 = %+v", msgs[1])
	}
	if msgs[2].Priority != store.PrioritySilent || msgs[2].Content != "(message vide)" || string(msgs[2].Extras) != "{}" {
		t.Errorf("message 14 = %+v", msgs[2])
	}

	// History is read and notifies nobody.
	states, _ := st.ChannelStates(ctx)
	for _, s := range states {
		if s.Unread != 0 {
			t.Errorf("channel %d: %d unread", s.ID, s.Unread)
		}
	}

	// Run again: nothing new.
	out.Reset()
	sum, err = Run(ctx, st, Options{DB: path, Messages: true}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Channels != 0 || sum.Tokens != 0 || sum.Messages != 0 || sum.AlreadyPresent != 4 {
		t.Errorf("second run = %+v\n%s", sum, out.String())
	}
	if !strings.Contains(out.String(), "already imported") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestImportNoMessages(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	sum, err := Run(ctx, st, Options{DB: gotifyDB(t)}, &bytes.Buffer{})
	if err != nil || sum.Channels != 3 || sum.Messages != 0 {
		t.Fatalf("summary = %+v, %v", sum, err)
	}
	tok, _ := st.TokenBySecretHash(ctx, tokens.Hash("AzTr9pQm4NcV7bH"))
	if msgs, _, _ := st.ChannelMessages(ctx, tok.DefaultChannelID, store.Page{Limit: 10}); len(msgs) != 0 {
		t.Errorf("messages imported: %d", len(msgs))
	}
}

func TestImportRefusals(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	if _, err := Run(ctx, st, Options{DB: filepath.Join(t.TempDir(), "nope.db")}, &bytes.Buffer{}); err == nil {
		t.Error("missing file accepted")
	}
	path := gotifyDB(t)
	if err := os.WriteFile(path+"-wal", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(ctx, st, Options{DB: path}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "-wal") {
		t.Errorf("wal file: %v", err)
	}
	other := filepath.Join(t.TempDir(), "other.db")
	db, _ := sql.Open("sqlite", "file:"+other)
	db.Exec("CREATE TABLE x (id integer)")
	db.Close()
	if _, err := Run(ctx, st, Options{DB: other}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "Gotify") {
		t.Errorf("not a gotify db: %v", err)
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Sauvegardes NAS":       "sauvegardes-nas",
		"  Prométhée / Alertes": "promethee-alertes",
		"Cœur & Âme":            "coeur-ame",
		"🔥🔥":                    "gotify-7",
		"a--b__c":               "a-b-c",
		strings.Repeat("x", 80): strings.Repeat("x", 56),
	} {
		if got := Slugify(in, 7); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseArgs(t *testing.T) {
	o, err := ParseArgs([]string{"--db", "/x.db", "--no-messages", "--no-images", "--dry-run"})
	if err != nil || o.DB != "/x.db" || o.Messages || !o.NoImages || !o.DryRun {
		t.Errorf("ParseArgs = %+v, %v", o, err)
	}
	if _, err := ParseArgs(nil); err == nil {
		t.Error("missing --db accepted")
	}
}

// fakeFetcher "downloads" the URLs it knows; the others fail.
type fakeFetcher struct {
	st    *store.Store
	known map[string]string // URL → sha256
	calls [][]string
}

func (f *fakeFetcher) FetchAll(ctx context.Context, urls []string) map[string]media.Result {
	f.calls = append(f.calls, urls)
	out := map[string]media.Result{}
	for _, u := range urls {
		sha, ok := f.known[u]
		if !ok {
			out[u] = media.Result{Err: errors.New("404")}
			continue
		}
		if err := f.st.AddBlob(ctx, store.Blob{SHA256: sha, MIME: "image/png", Size: 1}); err != nil {
			out[u] = media.Result{Err: err}
			continue
		}
		out[u] = media.Result{SHA: sha}
	}
	return out
}

func TestImportImages(t *testing.T) {
	ctx := context.Background()
	st := newStore(t)
	path := gotifyDB(t)
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	// A Radarr-like message: the poster in the Markdown and as bigImageUrl,
	// plus a second image that no longer exists.
	_, err = db.Exec(`INSERT INTO messages (id, application_id, message, title, priority, extras, date) VALUES
		(20, 2, 'Dune ajouté' || char(10) || char(10) || '![poster](https://img.example/p.jpg)' || char(10) || '![gone](https://img.example/gone.jpg)', 'Radarr', 5,
		 '{"client::display":{"contentType":"text/markdown"},"client::notification":{"bigImageUrl":"https://img.example/p.jpg","click":{"url":"https://radarr.lan"}}}',
		 '2025-03-06 10:00:00+00:00')`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("ab", 32)
	f := &fakeFetcher{st: st, known: map[string]string{"https://img.example/p.jpg": sha}}

	var out bytes.Buffer
	sum, err := Run(ctx, st, Options{DB: path, Messages: true, Images: f}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Images != 1 || sum.ImagesFailed != 1 {
		t.Errorf("summary = %+v\n%s", sum, out.String())
	}
	tok, _ := st.TokenBySecretHash(ctx, tokens.Hash("AzTr9pQm4NcV7bH"))
	msgs, _, err := st.ChannelMessages(ctx, tok.DefaultChannelID, store.Page{Limit: 10})
	if err != nil || len(msgs) != 2 {
		t.Fatalf("messages = %d, %v", len(msgs), err)
	}
	m := msgs[1]
	if m.DedupeKey != "gotify:20" {
		m = msgs[0]
	}
	want := `[{"image":{"url":"` + media.Path(sha) + `"}},{"image":{"url":"","unavailable":true}}]`
	if m.Content != "Dune ajouté" || string(m.Embeds) != want || m.ClickURL != "https://radarr.lan" {
		t.Errorf("message = %q %s %q", m.Content, m.Embeds, m.ClickURL)
	}
	if strings.Contains(string(m.Extras), "bigImageUrl") || !strings.Contains(string(m.Extras), "radarr.lan") {
		t.Errorf("extras = %s", m.Extras)
	}

	// Again: the messages are present, nothing is downloaded.
	f.calls = nil
	if sum, err = Run(ctx, st, Options{DB: path, Messages: true, Images: f}, &out); err != nil || sum.Messages != 0 {
		t.Fatalf("second run: %+v, %v", sum, err)
	}
	if len(f.calls) != 0 {
		t.Errorf("downloads on the second run: %v", f.calls)
	}
}
