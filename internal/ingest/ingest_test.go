package ingest_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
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
	native, gotify, discord  tokens.Generated
	revoked                  tokens.Generated
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	logs := &bytes.Buffer{}
	e := &env{t: t, st: st, logs: logs, h: server.New(config.Config{}, logging.New(logs, slog.LevelDebug), st)}
	t.Cleanup(e.checkLogs)

	e.backups = e.channel("backups")
	e.alerts = e.channel("alerts")
	e.private = e.channel("private")
	allow := store.AllowList{IDs: []int64{e.alerts.ID}}
	e.native = e.token("native", allow, 0)
	e.gotify = e.token("gotify", allow, 0)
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
		{"sender and emoji avatar", e.native.Plain, `{"title":"OK","sender":"restic","avatar":"💾"}`, 201, "", ""},
		{"zwj emoji avatar", e.native.Plain, `{"title":"OK","avatar":"🧑‍💻"}`, 201, "", ""},
		{"letters avatar", e.native.Plain, `{"title":"OK","avatar":"DB"}`, 201, "", ""},
		{"image avatar", e.native.Plain, `{"title":"OK","avatar":"https://x.org/a.png"}`, 201, "", ""},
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

		{"no token", "", `{"content":"x"}`, 401, "missing_token", ""},
		{"unknown token", "nt_aaaaaaaa_nope", `{"content":"x"}`, 401, "invalid_token", ""},
		{"revoked token", e.revoked.Plain, `{"content":"x"}`, 401, "token_revoked", ""},
		{"gotify token", e.gotify.Plain, `{"content":"x"}`, 401, "wrong_token_kind", ""},
		{"forbidden channel", e.native.Plain, `{"channel":"private","content":"x"}`, 403, "channel_forbidden", "channel"},
		{"unknown channel", e.native.Plain, `{"channel":"nope","content":"x"}`, 404, "unknown_channel", "channel"},
		{"empty", e.native.Plain, `{}`, 400, "invalid_request", ""},
		{"blank", e.native.Plain, `{"content":"  ","title":" "}`, 400, "invalid_request", ""},
		{"bad priority", e.native.Plain, `{"content":"x","priority":"loud"}`, 400, "invalid_request", "priority"},
		{"bad tone", e.native.Plain, `{"content":"x","tone":"pink"}`, 400, "invalid_request", "tone"},
		{"word avatar", e.native.Plain, `{"content":"x","avatar":"backup"}`, 400, "invalid_request", "avatar"},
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

func TestGotify(t *testing.T) {
	e := newEnv(t)
	tok := e.gotify.Plain

	t.Run("json with header", func(t *testing.T) {
		rec := e.do(req{target: "/message", header: map[string]string{"X-Gotify-Key": tok, "Content-Type": "application/json"},
			body: `{"title":"Disque","message":"/srv à 97 %","priority":8,"extras":{"other::key":{"a":1}}}`})
		if rec.Code != 200 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		body := decode(t, rec)
		for _, k := range []string{"id", "appid", "message", "title", "priority", "extras", "date"} {
			if _, ok := body[k]; !ok {
				t.Errorf("response lacks %q: %v", k, body)
			}
		}
		if body["priority"] != float64(8) || body["appid"] != float64(e.backups.ID) {
			t.Errorf("body = %v", body)
		}
		m := e.lastMessage()
		if m.Priority != "urgent" || m.ContentFormat != "text" || m.Title != "Disque" || string(m.Extras) != `{"other::key":{"a":1}}` {
			t.Errorf("message = %+v, extras %s", m, m.Extras)
		}
	})

	t.Run("query token, no content type, no priority", func(t *testing.T) {
		rec := e.do(req{target: "/message?token=" + url.QueryEscape(tok), body: `{"message":"x"}`})
		if rec.Code != 200 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		if body := decode(t, rec); body["priority"] != float64(5) {
			t.Errorf("echoed priority = %v, want 5", body["priority"])
		}
		if m := e.lastMessage(); m.Priority != "normal" {
			t.Errorf("priority = %s, want normal", m.Priority)
		}
	})

	t.Run("bearer, urlencoded form", func(t *testing.T) {
		form := url.Values{"title": {"T"}, "message": {"form body"}, "priority": {"2"}}
		rec := e.do(req{target: "/message", body: form.Encode(), header: map[string]string{
			"Authorization": "Bearer " + tok, "Content-Type": "application/x-www-form-urlencoded"}})
		if rec.Code != 200 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		if m := e.lastMessage(); m.Content != "form body" || m.Priority != "silent" || m.Title != "T" {
			t.Errorf("message = %+v", m)
		}
	})

	t.Run("multipart form (curl -F)", func(t *testing.T) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("title", "Backup")
		_ = mw.WriteField("message", "multipart body")
		_ = mw.WriteField("priority", "5")
		mw.Close()
		rec := e.do(req{target: "/message?token=" + tok, body: buf.String(),
			header: map[string]string{"Content-Type": mw.FormDataContentType()}})
		if rec.Code != 200 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		if m := e.lastMessage(); m.Content != "multipart body" || m.Priority != "normal" {
			t.Errorf("message = %+v", m)
		}
	})

	t.Run("form does not read the token from the query as a field", func(t *testing.T) {
		rec := e.do(req{target: "/message?token=" + tok + "&message=from-query", body: "title=T",
			header: map[string]string{"Content-Type": "application/x-www-form-urlencoded"}})
		if rec.Code != 200 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		if m := e.lastMessage(); m.Content != "" {
			t.Errorf("content taken from the query string: %q", m.Content)
		}
	})

	t.Run("extras", func(t *testing.T) {
		body := `{"message":"**md**","extras":{
			"client::display":{"contentType":"text/markdown"},
			"client::notification":{"click":{"url":"https://nas.lan"},"bigImageUrl":"https://x.org/big.png"},
			"heraut::channel":"alerts",
			"heraut::tone":"warning",
			"heraut::sender":"cron",
			"heraut::avatar":"⏰",
			"heraut::embeds":[{"title":"rich","color":"#ff0000"}]}}`
		rec := e.do(req{target: "/message", body: body, header: map[string]string{"X-Gotify-Key": tok}})
		if rec.Code != 200 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		m := e.lastMessage()
		if m.ContentFormat != "markdown" || m.ClickURL != "https://nas.lan" || m.ChannelID != e.alerts.ID || m.Tone != "warning" ||
			m.AuthorName != "cron" || m.AuthorEmoji != "⏰" {
			t.Errorf("message = %+v", m)
		}
		if want := `[{"title":"rich","color":16711680},{"image":{"url":"https://x.org/big.png"}}]`; string(m.Embeds) != want {
			t.Errorf("embeds = %s, want %s", m.Embeds, want)
		}
		var extras map[string]any
		_ = json.Unmarshal(m.Extras, &extras)
		if _, ok := extras["heraut::embeds"]; ok || extras["client::display"] == nil || extras["client::notification"] == nil {
			t.Errorf("stored extras = %s", m.Extras)
		}
	})

	t.Run("markdown images", func(t *testing.T) {
		body := `{"title":"Dune","message":"Ajouté\n\n![poster](https://x.org/p.jpg)","extras":{
			"client::display":{"contentType":"text/markdown"},
			"client::notification":{"bigImageUrl":"https://x.org/p.jpg"}}}`
		rec := e.do(req{target: "/message", body: body, header: map[string]string{"X-Gotify-Key": tok}})
		if rec.Code != 200 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		m := e.lastMessage()
		if want := `[{"image":{"url":"https://x.org/p.jpg"}}]`; m.Content != "Ajouté" || string(m.Embeds) != want {
			t.Errorf("content %q, embeds %s", m.Content, m.Embeds)
		}
	})

	errorCases := []struct {
		name   string
		r      req
		status int
	}{
		{"no token", req{target: "/message", body: `{"message":"x"}`}, 401},
		{"native token", req{target: "/message", body: `{"message":"x"}`, header: map[string]string{"X-Gotify-Key": e.native.Plain}}, 401},
		{"empty message", req{target: "/message", body: `{"message":""}`, header: map[string]string{"X-Gotify-Key": tok}}, 400},
		{"bad form priority", req{target: "/message", body: "message=x&priority=high",
			header: map[string]string{"X-Gotify-Key": tok, "Content-Type": "application/x-www-form-urlencoded"}}, 400},
		{"string priority in json", req{target: "/message", body: `{"message":"x","priority":"9"}`,
			header: map[string]string{"X-Gotify-Key": tok}}, 200},
		{"forbidden channel", req{target: "/message", body: `{"message":"x","extras":{"heraut::channel":"private"}}`,
			header: map[string]string{"X-Gotify-Key": tok}}, 403},
		{"bad extension embeds", req{target: "/message", body: `{"message":"x","extras":{"heraut::embeds":[{"color":1}]}}`,
			header: map[string]string{"X-Gotify-Key": tok}}, 400},
		{"form over 256 KiB", req{target: "/message", body: "message=" + strings.Repeat("x", 300<<10),
			header: map[string]string{"X-Gotify-Key": tok, "Content-Type": "application/x-www-form-urlencoded"}}, 413},
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			rec := e.do(tt.r)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.status, rec.Body)
			}
			if tt.status >= 400 {
				body := decode(t, rec)
				if body["errorCode"] != float64(tt.status) || body["error"] == nil || body["errorDescription"] == nil {
					t.Errorf("not a Gotify error: %v", body)
				}
			}
		})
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
