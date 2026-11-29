package ingest_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/ingest"
	"github.com/nyrrell/heraut/internal/logging"
	"github.com/nyrrell/heraut/internal/store"
)

// TestPreview: the preview validates like the API and answers the message
// the clients would show, without storing anything.
func TestPreview(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	h := ingest.New(e.st, logging.New(e.logs, slog.LevelDebug), nil).PreviewHandler()
	tokenID := func(prefix string) int64 {
		tok, err := e.st.TokenByPrefix(ctx, prefix)
		if err != nil {
			t.Fatal(err)
		}
		return tok.ID
	}
	native := tokenID(e.native.Prefix)
	if _, err := e.st.UpdateToken(ctx, native, store.TokenUpdate{
		Name: "native", DefaultChannelID: e.backups.ID, Allowed: store.AllowList{IDs: []int64{e.alerts.ID}},
		RatePerMin: 60, Defaults: store.TokenDefaults{Sender: "Gatus", Tone: store.ToneInfo},
	}); err != nil {
		t.Fatal(err)
	}
	before, _ := e.st.EventsSince(ctx, 0, 100)
	preview := func(query, body string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/preview?"+query, strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		return decode(t, rec)
	}
	errOf := func(res map[string]any) string {
		if e, ok := res["error"].(map[string]any); ok {
			return fmt.Sprint(e["field"], ": ", e["message"])
		}
		return ""
	}

	res := preview("format=native", `{"title":"NAS","content":"Disque plein","tone":"warning","titel":"x"}`)
	m := res["message"].(map[string]any)
	if m["title"] != "NAS" || m["tone"] != "warning" || m["content_format"] != "markdown" || res["channel"] != nil {
		t.Errorf("native = %v", res)
	}
	if fmt.Sprint(res["ignored"]) != "[titel]" {
		t.Errorf("ignored = %v", res["ignored"])
	}

	// With a token: its defaults and its channel.
	res = preview(fmt.Sprintf("format=native&token=%d", native), `{"content":"x"}`)
	m = res["message"].(map[string]any)
	if m["author_name"] != "Gatus" || m["tone"] != "info" || res["channel"].(map[string]any)["slug"] != "backups" {
		t.Errorf("with token = %v", res)
	}
	if got := errOf(preview(fmt.Sprintf("format=native&token=%d", native), `{"content":"x","channel":"private"}`)); !strings.Contains(got, "channel") {
		t.Errorf("forbidden channel = %q", got)
	}
	if got := errOf(preview(fmt.Sprintf("format=discord&token=%d", native), `{"content":"x"}`)); !strings.Contains(got, "native token") {
		t.Errorf("wrong kind = %q", got)
	}
	if got := errOf(preview(fmt.Sprintf("format=native&token=%d", tokenID(e.revoked.Prefix)), `{"content":"x"}`)); !strings.Contains(got, "revoked") {
		t.Errorf("revoked = %q", got)
	}

	// Refused like the API.
	for body, want := range map[string]string{
		`{"tone":"orange","content":"x"}`: "tone",
		`{}`:                              "empty",
		`{"title":`:                       "not valid JSON",
	} {
		if got := errOf(preview("format=native", body)); !strings.Contains(got, want) {
			t.Errorf("%s: error %q, want %q", body, got, want)
		}
	}

	// In French for the web client, the API's message unchanged.
	frOf := func(res map[string]any) string {
		e, _ := res["error"].(map[string]any)
		return fmt.Sprint(e["message_fr"])
	}
	for body, want := range map[string]string{
		`{"tone":"orange","content":"x"}`:                                                    "doit valoir success, info, warning, error, auto ou none",
		`{"content":"x","embeds":[{"color":"rouge"}]}`:                                       `la couleur "rouge" doit être au format #RRGGBB`,
		`{"content":"x","actions":[{"type":"ftp","label":"a","url":"https://example.org"}]}`: "doit valoir http ou view",
		`{"title":`: "ce n'est pas du JSON valide : unexpected end of JSON input",
	} {
		if got := frOf(preview("format=native", body)); got != want {
			t.Errorf("%s: message_fr %q, want %q", body, got, want)
		}
	}
	if got := frOf(preview(fmt.Sprintf("format=native&token=%d", native), `{"content":"x","channel":"private"}`)); got != `ce token ne peut pas envoyer dans "private"` {
		t.Errorf("forbidden channel in French = %q", got)
	}

	// Discord: the embed's color gives the tone; unused fields are listed.
	res = preview("format=discord", `{"username":"Gatus","embeds":[{"title":"Down","color":15158332}],"tts":false}`)
	m = res["message"].(map[string]any)
	if m["author_name"] != "Gatus" || m["tone"] != "error" || fmt.Sprint(res["ignored"]) != "[tts]" {
		t.Errorf("discord = %v", res)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/preview?format=gotify", strings.NewReader("{}")))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("bad format: %d", rec.Code)
	}

	// Nothing was stored.
	if after, _ := e.st.EventsSince(ctx, 0, 100); len(after) != len(before) {
		t.Errorf("events: %d before the previews, %d after", len(before), len(after))
	}
}
