package ingest_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/logging"
	"github.com/nyrrell/heraut/internal/server"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

// env is a full server (routes and logging middleware) on a temporary
// database with three channels and one token of each kind.
type env struct {
	t       *testing.T
	h       http.Handler
	st      *store.Store
	logs    *bytes.Buffer
	secrets []string // every token secret, checked against the logs

	backups, alerts, private store.Channel
	native, discord          tokens.Generated
	gotify                   string // an old gotify token: refused
	revoked                  tokens.Generated
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), store.FileName)
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	logs := &bytes.Buffer{}
	e := &env{t: t, st: st, logs: logs, h: server.New(config.Config{ActionHosts: []string{"ha.lan:8123"}}, logging.New(logs, slog.LevelDebug), st)}
	t.Cleanup(e.checkLogs)

	e.backups = e.channel("backups")
	e.alerts = e.channel("alerts")
	e.private = e.channel("private")
	allow := store.AllowList{IDs: []int64{e.alerts.ID}}
	e.native = e.token("native", allow, 0)
	e.gotify = legacyGotifyToken(t, dbPath, e.backups.ID)
	e.secrets = append(e.secrets, e.gotify)
	e.discord = e.token("discord", allow, 0)
	e.revoked = e.token("native", allow, 0)
	tok, _ := st.TokenBySecretHash(ctx, e.revoked.Hash)
	if err := st.RevokeToken(ctx, tok.ID); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *env) channel(slug string) store.Channel {
	e.t.Helper()
	ch, err := e.st.CreateChannel(context.Background(), store.NewChannel{Slug: slug, Name: slug})
	if err != nil {
		e.t.Fatal(err)
	}
	return ch
}

func (e *env) token(kind string, allow store.AllowList, rate int) tokens.Generated {
	e.t.Helper()
	g, err := tokens.Generate(kind)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.st.CreateToken(context.Background(), store.NewToken{
		Name: kind, Kind: kind, Prefix: g.Prefix, SecretHash: g.Hash, WebhookID: g.WebhookID,
		DefaultChannelID: e.backups.ID, Allowed: allow, RatePerMin: rate,
	}); err != nil {
		e.t.Fatal(err)
	}
	e.secrets = append(e.secrets, g.Plain)
	return g
}

// checkLogs is the acceptance test of the step: no token ever reaches the
// logs, whatever the endpoint and outcome.
func (e *env) checkLogs() {
	for _, s := range e.secrets {
		if strings.Contains(e.logs.String(), s) {
			e.t.Errorf("logs contain a token secret:\n%s", e.logs.String())
			return
		}
	}
}

type req struct {
	method, target, body string
	header               map[string]string
}

func (e *env) do(r req) *httptest.ResponseRecorder {
	e.t.Helper()
	if r.method == "" {
		r.method = http.MethodPost
	}
	hr := httptest.NewRequest(r.method, r.target, strings.NewReader(r.body))
	for k, v := range r.header {
		hr.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, hr)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("response is not JSON (%d): %q", rec.Code, rec.Body.String())
	}
	return m
}

// lastMessage returns the most recent message in the database.
func (e *env) lastMessage() store.Message {
	e.t.Helper()
	events, err := e.st.EventsSince(context.Background(), 0, 1000)
	if err != nil || len(events) == 0 {
		e.t.Fatalf("no event: %v", err)
	}
	var p struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(events[len(events)-1].Payload, &p)
	m, err := e.st.MessageByID(context.Background(), p.Message.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return m
}

func bearer(tok string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + tok, "Content-Type": "application/json"}
}

func embeds(n int, e string) string {
	parts := make([]string, n)
	for i := range parts {
		parts[i] = e
	}
	return `{"embeds":[` + strings.Join(parts, ",") + `]}`
}

func TestNative(t *testing.T) {
	e := newEnv(t)
	long := func(n int) string { return strings.Repeat("é", n) }
	fields := func(n int) string {
		f := make([]string, n)
		for i := range f {
			f[i] = `{"name":"n","value":"v"}`
		}
		return `{"embeds":[{"fields":[` + strings.Join(f, ",") + `]}]}`
	}

	tests := []struct {
		name   string
		token  string
		body   string
		status int
		code   string // error code, or "" on success
		field  string
	}{
		{"minimal", e.native.Plain, `{"content":"hello"}`, 201, "", ""},
		{"title only", e.native.Plain, `{"title":"Sauvegarde OK"}`, 201, "", ""},
		{"tone", e.native.Plain, `{"title":"OK","tone":"success"}`, 201, "", ""},
		{"no tone", e.native.Plain, `{"title":"OK","tone":"none"}`, 201, "", ""},
		{"sender and emoji avatar", e.native.Plain, `{"title":"OK","sender":"restic","avatar":"💾"}`, 201, "", ""},
		{"zwj emoji avatar", e.native.Plain, `{"title":"OK","avatar":"🧑‍💻"}`, 201, "", ""},
		{"letters avatar", e.native.Plain, `{"title":"OK","avatar":"DB"}`, 201, "", ""},
		{"image avatar", e.native.Plain, `{"title":"OK","avatar":"https://x.org/a.png"}`, 201, "", ""},
		{"icon avatar", e.native.Plain, `{"title":"OK","avatar":"mdi-backup-restore"}`, 201, "", ""},
		{"logo avatar", e.native.Plain, `{"title":"OK","avatar":"sh-gatus.png"}`, 201, "", ""},
		{"allowed override", e.native.Plain, `{"channel":"alerts","content":"x"}`, 201, "", ""},
		{"default channel by name", e.native.Plain, `{"channel":"backups","content":"x"}`, 201, "", ""},
		{"full embed", e.native.Plain, `{"priority":"urgent","embeds":[{"title":"t","url":"https://x.org","description":"**d**",
			"color":"#2ecc71","timestamp":"2026-11-21T04:02:00+01:00","author":{"name":"a","icon_url":"https://x.org/a.png"},
			"footer":{"text":"f"},"image":{"url":"https://x.org/i.png"},"thumbnail":{"url":"http://x.org/t.png"},
			"fields":[{"name":"Taille","value":"12 Go","inline":true}]}]}`, 201, "", ""},
		{"unknown fields ignored", e.native.Plain, `{"content":"x","tts":true,"embeds":[{"title":"t","video":{"url":"x"}}]}`, 201, "", ""},
		{"10 embeds", e.native.Plain, embeds(10, `{"title":"t"}`), 201, "", ""},
		{"25 fields", e.native.Plain, fields(25), 201, "", ""},
		{"title 256", e.native.Plain, `{"embeds":[{"title":"` + long(256) + `"}]}`, 201, "", ""},

		{"view action", e.native.Plain, `{"title":"x","actions":[{"label":"Voir","type":"view","url":"https://cam.org/"}]}`, 201, "", ""},
		{"http action", e.native.Plain, `{"title":"x","actions":[{"label":"Fermer","url":"http://ha.lan:8123/api/webhook/p","confirm":true}]}`, 201, "", ""},
		{"http action off-list", e.native.Plain, `{"title":"x","actions":[{"label":"Go","url":"http://evil.lan/x"}]}`, 400, "invalid_request", "actions[0].url"},
		{"4 actions", e.native.Plain, `{"title":"x","actions":[` + strings.Repeat(`{"label":"v","type":"view","url":"https://a.org/"},`, 3) + `{"label":"v","type":"view","url":"https://a.org/"}]}`, 400, "invalid_request", "actions"},
		{"action without label", e.native.Plain, `{"title":"x","actions":[{"type":"view","url":"https://a.org/"}]}`, 400, "invalid_request", "actions[0].label"},
		{"view action with body", e.native.Plain, `{"title":"x","actions":[{"label":"v","type":"view","url":"https://a.org/","body":"x"}]}`, 400, "invalid_request", "actions[0].type"},
		{"action bad method", e.native.Plain, `{"title":"x","actions":[{"label":"v","url":"http://ha.lan:8123/x","method":"TRACE"}]}`, 400, "invalid_request", "actions[0].method"},
		{"no token", "", `{"content":"x"}`, 401, "missing_token", ""},
		{"unknown token", "nt_aaaaaaaa_nope", `{"content":"x"}`, 401, "invalid_token", ""},
		{"revoked token", e.revoked.Plain, `{"content":"x"}`, 401, "token_revoked", ""},
		{"gotify token", e.gotify, `{"content":"x"}`, 401, "wrong_token_kind", ""},
		{"forbidden channel", e.native.Plain, `{"channel":"private","content":"x"}`, 403, "channel_forbidden", "channel"},
		{"unknown channel", e.native.Plain, `{"channel":"nope","content":"x"}`, 404, "unknown_channel", "channel"},
		{"empty", e.native.Plain, `{}`, 400, "invalid_request", ""},
		{"blank", e.native.Plain, `{"content":"  ","title":" "}`, 400, "invalid_request", ""},
		{"bad priority", e.native.Plain, `{"content":"x","priority":"loud"}`, 400, "invalid_request", "priority"},
		{"bad tone", e.native.Plain, `{"content":"x","tone":"pink"}`, 400, "invalid_request", "tone"},
		{"word avatar", e.native.Plain, `{"content":"x","avatar":"Backup"}`, 400, "invalid_request", "avatar"},
		{"spaced avatar", e.native.Plain, `{"content":"x","avatar":"💾 db"}`, 400, "invalid_request", "avatar"},
		{"sender 81", e.native.Plain, `{"content":"x","sender":"` + strings.Repeat("s", 81) + `"}`, 400, "invalid_request", "sender"},
		{"bad json", e.native.Plain, `{"content":`, 400, "invalid_json", ""},
		{"wrong type", e.native.Plain, `{"content":5}`, 400, "invalid_request", "content"},
		{"javascript click", e.native.Plain, `{"content":"x","click_url":"javascript:alert(1)"}`, 400, "invalid_request", "click_url"},
		{"relative url", e.native.Plain, `{"embeds":[{"title":"t","url":"/x"}]}`, 400, "invalid_request", "embeds[0].url"},
		{"data image", e.native.Plain, `{"embeds":[{"image":{"url":"data:image/png;base64,AA"}}]}`, 400, "invalid_request", "embeds[0].image.url"},
		{"title 257", e.native.Plain, `{"embeds":[{"title":"` + long(257) + `"}]}`, 400, "invalid_request", "embeds[0].title"},
		{"description 4097", e.native.Plain, `{"embeds":[{"description":"` + long(4097) + `"}]}`, 400, "invalid_request", "embeds[0].description"},
		{"11 embeds", e.native.Plain, embeds(11, `{"title":"t"}`), 400, "invalid_request", "embeds"},
		{"26 fields", e.native.Plain, fields(26), 400, "invalid_request", "embeds[0].fields"},
		{"empty field value", e.native.Plain, `{"embeds":[{"fields":[{"name":"n","value":" "}]}]}`, 400, "invalid_request", "embeds[0].fields[0].value"},
		{"field value 1025", e.native.Plain, `{"embeds":[{"fields":[{"name":"n","value":"` + long(1025) + `"}]}]}`, 400, "invalid_request", "embeds[0].fields[0].value"},
		{"footer 2049", e.native.Plain, `{"embeds":[{"footer":{"text":"` + long(2049) + `"}}]}`, 400, "invalid_request", "embeds[0].footer.text"},
		{"author without name", e.native.Plain, `{"embeds":[{"author":{"url":"https://x.org"}}]}`, 400, "invalid_request", "embeds[0].author.name"},
		{"empty embed", e.native.Plain, `{"embeds":[{"color":5}]}`, 400, "invalid_request", "embeds[0]"},
		{"total over 6000", e.native.Plain, embeds(2, `{"description":"`+long(3001)+`"}`), 400, "invalid_request", "embeds"},
		{"bad color", e.native.Plain, `{"embeds":[{"title":"t","color":"green"}]}`, 400, "invalid_request", ""},
		{"color too big", e.native.Plain, `{"embeds":[{"title":"t","color":16777216}]}`, 400, "invalid_request", ""},
		{"bad timestamp", e.native.Plain, `{"embeds":[{"title":"t","timestamp":"yesterday"}]}`, 400, "invalid_request", "embeds[0].timestamp"},
		{"content 20001", e.native.Plain, `{"content":"` + long(20001) + `"}`, 400, "invalid_request", "content"},
		{"dedupe key 129", e.native.Plain, `{"content":"x","dedupe_key":"` + strings.Repeat("k", 129) + `"}`, 400, "invalid_request", "dedupe_key"},
		{"body over 256 KiB", e.native.Plain, `{"content":"` + strings.Repeat("x", 300<<10) + `"}`, 413, "body_too_large", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := tt.token
			if token == e.native.Plain {
				// A fresh token per case: the table is longer than the
				// burst of the rate limiter.
				token = e.token("native", store.AllowList{IDs: []int64{e.alerts.ID}}, 0).Plain
			}
			rec := e.do(req{target: "/api/v1/messages", body: tt.body, header: bearer(token)})
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.status, rec.Body)
			}
			body := decode(t, rec)
			if tt.code == "" {
				if body["id"] == nil || body["seq"] == nil || body["channel"] == nil {
					t.Errorf("body = %v", body)
				}
				return
			}
			errBody, _ := body["error"].(map[string]any)
			if errBody["code"] != tt.code {
				t.Errorf("code = %v, want %s (%v)", errBody["code"], tt.code, body)
			}
			if tt.field != "" && errBody["field"] != tt.field {
				t.Errorf("field = %v, want %s (%v)", errBody["field"], tt.field, body)
			}
		})
	}
}

func TestNativeStoresNormalizedEmbed(t *testing.T) {
	e := newEnv(t)
	rec := e.do(req{target: "/api/v1/messages", header: bearer(e.native.Plain), body: `{"channel":"alerts",
		"priority":"silent","content":"c","click_url":"https://nas.lan",
		"embeds":[{"title":"  T  ","color":"#2ecc71","timestamp":"2026-11-21T04:02:00+01:00","video":{"url":"x"}}]}`})
	if rec.Code != 201 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	m := e.lastMessage()
	if m.ChannelID != e.alerts.ID || m.Priority != "silent" || m.Content != "c" || m.ClickURL != "https://nas.lan" ||
		m.ContentFormat != "markdown" {
		t.Errorf("message = %+v", m)
	}
	want := `[{"title":"T","color":3066993,"timestamp":"2026-11-21T03:02:00Z"}]`
	if string(m.Embeds) != want {
		t.Errorf("embeds = %s, want %s", m.Embeds, want)
	}
}

func TestNativeDedupe(t *testing.T) {
	e := newEnv(t)
	body := `{"content":"x","dedupe_key":"backup-2026-11-21"}`
	first := e.do(req{target: "/api/v1/messages", body: body, header: bearer(e.native.Plain)})
	again := e.do(req{target: "/api/v1/messages", body: body, header: bearer(e.native.Plain)})
	if first.Code != 201 || again.Code != 200 {
		t.Fatalf("status = %d then %d, want 201 then 200", first.Code, again.Code)
	}
	a, b := decode(t, first), decode(t, again)
	if a["id"] != b["id"] || b["duplicate"] != true {
		t.Errorf("first = %v, again = %v", a, b)
	}
}

func TestRateLimit(t *testing.T) {
	e := newEnv(t)
	slow := e.token("native", store.AllowList{}, 1) // 1 per minute, burst 1
	ok := e.do(req{target: "/api/v1/messages", body: `{"content":"1"}`, header: bearer(slow.Plain)})
	limited := e.do(req{target: "/api/v1/messages", body: `{"content":"2"}`, header: bearer(slow.Plain)})
	if ok.Code != 201 || limited.Code != 429 {
		t.Fatalf("status = %d then %d, want 201 then 429", ok.Code, limited.Code)
	}
	if ra := limited.Header().Get("Retry-After"); ra == "" || ra == "0" {
		t.Errorf("Retry-After = %q", ra)
	}
	// Other tokens are not affected.
	if rec := e.do(req{target: "/api/v1/messages", body: `{"content":"3"}`, header: bearer(e.native.Plain)}); rec.Code != 201 {
		t.Errorf("other token: status %d", rec.Code)
	}
}

func TestDiscord(t *testing.T) {
	e := newEnv(t)
	hook := fmt.Sprintf("/api/webhooks/%s/%s", e.discord.WebhookID, e.discord.Plain)
	jsonHeader := map[string]string{"Content-Type": "application/json"}

	t.Run("no wait", func(t *testing.T) {
		rec := e.do(req{target: hook, body: `{"content":"hi","username":"NAS","avatar_url":"https://x.org/a.png"}`, header: jsonHeader})
		if rec.Code != 204 || rec.Body.Len() != 0 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		m := e.lastMessage()
		if m.Content != "hi" || m.AuthorName != "NAS" || m.AuthorIcon != "https://x.org/a.png" || m.Priority != "normal" {
			t.Errorf("message = %+v", m)
		}
	})

	t.Run("wait and extensions", func(t *testing.T) {
		rec := e.do(req{target: hook + "?wait=true&channel=alerts&priority=urgent",
			body: `{"embeds":[{"title":"t"}],"tts":true,"allowed_mentions":{"parse":[]}}`, header: jsonHeader})
		if rec.Code != 200 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		body := decode(t, rec)
		if _, ok := body["id"].(string); !ok {
			t.Errorf("id is not a string: %v", body)
		}
		if body["channel_id"] != fmt.Sprint(e.alerts.ID) || body["timestamp"] == nil {
			t.Errorf("body = %v", body)
		}
		if m := e.lastMessage(); m.Priority != "urgent" || m.ChannelID != e.alerts.ID {
			t.Errorf("message = %+v", m)
		}
	})

	other := e.token("discord", store.AllowList{}, 0)
	errorCases := []struct {
		name   string
		target string
		body   string
		ctype  string
		status int
	}{
		{"wrong secret", "/api/webhooks/" + e.discord.WebhookID + "/nope", `{"content":"x"}`, "", 401},
		{"secret of another webhook", "/api/webhooks/" + e.discord.WebhookID + "/" + other.Plain, `{"content":"x"}`, "", 401},
		{"unknown webhook", "/api/webhooks/1/" + e.discord.Plain, `{"content":"x"}`, "", 401},
		{"content 2001", hook, `{"content":"` + strings.Repeat("x", 2001) + `"}`, "", 400},
		{"username 81", hook, `{"content":"x","username":"` + strings.Repeat("u", 81) + `"}`, "", 400},
		{"bad priority", hook + "?priority=max", `{"content":"x"}`, "", 400},
		{"forbidden channel", hook + "?channel=private", `{"content":"x"}`, "", 403},
		{"multipart", hook, "--x--", "multipart/form-data; boundary=x", 415},
		{"empty", hook, `{}`, "", 400},
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			rec := e.do(req{target: tt.target, body: tt.body, header: map[string]string{"Content-Type": tt.ctype}})
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.status, rec.Body)
			}
			if body := decode(t, rec); body["message"] == nil {
				t.Errorf("not a Discord error: %v", body)
			}
		})
	}

	t.Run("native token in webhook path", func(t *testing.T) {
		rec := e.do(req{target: "/api/webhooks/1/" + e.native.Plain, body: `{"content":"x"}`})
		if rec.Code != 401 {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})
}

// legacyGotifyToken adds a token of the gotify kind, which heraut no longer
// makes, as an older database may hold; it returns its secret.
func legacyGotifyToken(t *testing.T, dbPath string, channelID int64) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+dbPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	prefix := tokens.NewPrefix()
	secret := "gt_" + prefix + "_" + tokens.NewSecret("x")
	if _, err := db.Exec(`INSERT INTO ingest_tokens (name, kind, prefix, secret_hash, default_channel_id, created_at)
		VALUES ('legacy', 'gotify', ?, ?, ?, 0)`, prefix, tokens.Hash(secret), channelID); err != nil {
		t.Fatal(err)
	}
	return secret
}
