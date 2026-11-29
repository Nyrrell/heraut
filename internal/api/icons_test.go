package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/icons"
	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/server"
	"github.com/nyrrell/heraut/internal/store"
)

// cdn serves the icon sets from memory, at https://cdn.test.
type cdn map[string]string

func (c cdn) Download(_ context.Context, url string, _ int64, _ string) ([]byte, string, error) {
	body, ok := c[url]
	if !ok {
		return nil, "", &media.StatusError{Code: 404}
	}
	return []byte(body), "", nil
}

func newIconEnv(t *testing.T) *env {
	t.Helper()
	sets := cdn{"https://cdn.test/npm/@mdi/svg/svg/server.svg": `<svg viewBox="0 0 24 24"><path d="M4,1H20V6H4Z"/></svg>`}
	return newEnvStore(t, func(st *store.Store) []server.Option {
		return []server.Option{server.WithIcons(icons.New(st, sets, "https://cdn.test"))}
	})
}

func TestIconNames(t *testing.T) {
	e := newIconEnv(t)

	c := e.call("POST", "/api/v1/categories", `{"name":"Infra","icon":" mdi-server "}`, 201)
	if got := c["category"].(map[string]any)["icon"]; got != "mdi-server" {
		t.Errorf("category icon = %v", got)
	}
	res := e.call("POST", "/api/v1/categories", `{"name":"X","icon":"mdi-nope"}`, 400)
	if res["error"].(map[string]any)["code"] != "unknown_icon" {
		t.Errorf("unknown icon: %v", res)
	}
	// An emoji is no icon name: kept as is, nothing downloaded.
	e.call("POST", "/api/v1/categories", `{"name":"Y","icon":"🔥"}`, 201)
	e.call("PATCH", fmt.Sprintf("/api/v1/channels/%d", e.a.ID), `{"icon":"sh-nope.svg"}`, 400)

	resp := e.request("GET", "/api/v1/icons/mdi-server", "", nil)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/svg+xml" ||
		!strings.Contains(string(body), `<path d="M4,1H20V6H4Z"/>`) {
		t.Errorf("GET icon: %d %s %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Error("an icon is served sandboxed")
	}
	for _, path := range []string{"/api/v1/icons/mdi-nope", "/api/v1/icons/Bad%20name"} {
		resp := e.request("GET", path, "", nil)
		resp.Body.Close()
		if resp.StatusCode != 404 {
			t.Errorf("GET %s: %d, want 404", path, resp.StatusCode)
		}
	}
}

func TestIconAvatar(t *testing.T) {
	e := newIconEnv(t)
	res := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"n","default_channel_id":%d}`, e.a.ID), 201)
	auth := map[string]string{"Authorization": "Bearer " + res["secret"].(string)}
	for avatar, want := range map[string]string{"mdi-server": "mdi-server", "mdi-nope": ""} {
		status, raw := e.ingest("/api/v1/messages", `{"content":"x","avatar":"`+avatar+`"}`, auth)
		if status != 201 {
			t.Fatalf("%s: %d %s", avatar, status, raw)
		}
		var created struct{ ID int64 }
		_ = json.Unmarshal([]byte(raw), &created)
		m, err := e.st.MessageByID(context.Background(), created.ID)
		if err != nil {
			t.Fatal(err)
		}
		if m.AuthorEmoji != want {
			t.Errorf("avatar %s: author_emoji %q, want %q", avatar, m.AuthorEmoji, want)
		}
	}
}
