package api_test

import (
	"context"

	"github.com/nyrrell/heraut/internal/store"

	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestCategoriesAPI(t *testing.T) {
	e := newEnv(t)
	c := e.call("POST", "/api/v1/categories", `{"name":"Infra","position":2}`, 201)["category"].(map[string]any)
	id := int64(c["id"].(float64))
	path := fmt.Sprintf("/api/v1/categories/%d", id)

	e.call("POST", "/api/v1/categories", `{"name":"Infra"}`, 409)
	e.call("POST", "/api/v1/categories", `{"name":""}`, 400)
	e.call("POST", "/api/v1/categories", `{"nom":"x"}`, 400) // unknown field

	// Fields left out keep their value.
	up := e.call("PATCH", path, `{"name":"Serveurs"}`, 200)["category"].(map[string]any)
	if up["name"] != "Serveurs" || up["position"] != float64(2) {
		t.Errorf("updated = %v", up)
	}
	list := e.call("GET", "/api/v1/categories", "", 200)["categories"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["name"] != "Serveurs" {
		t.Errorf("list = %v", list)
	}
	e.call("PATCH", "/api/v1/categories/999", `{"name":"x"}`, 404)
	e.call("DELETE", path, "", 204)
	e.call("DELETE", path, "", 404)

	ev := e.call("GET", "/api/v1/events?since=0", "", 200)["events"].([]any)
	var types []string
	for _, x := range ev {
		types = append(types, x.(map[string]any)["type"].(string))
	}
	if got := strings.Join(types, " "); !strings.Contains(got, "category.created category.updated category.deleted") {
		t.Errorf("events = %s", got)
	}
}

func TestChannelsAPI(t *testing.T) {
	e := newEnv(t)
	ch := e.call("POST", "/api/v1/channels",
		`{"slug":"nas","name":"NAS","icon":"💾","color":3066993,"default_mode":"silent","retention_days":30}`, 201)["channel"].(map[string]any)
	id := int64(ch["id"].(float64))
	path := fmt.Sprintf("/api/v1/channels/%d", id)
	if ch["default_mode"] != "silent" || ch["color"] != float64(3066993) || ch["retention_days"] != float64(30) {
		t.Errorf("created = %v", ch)
	}

	e.call("POST", "/api/v1/channels", `{"slug":"nas","name":"Autre"}`, 409)
	e.call("POST", "/api/v1/channels", `{"slug":"Pas Bon","name":"x"}`, 400)
	e.call("POST", "/api/v1/channels", `{"slug":"x","name":"x","category_id":999}`, 404)
	e.call("POST", "/api/v1/channels", `{"slug":"x","name":"x","default_mode":"fort"}`, 400)

	// null clears a nullable field; others keep their value.
	up := e.call("PATCH", path, `{"name":"Stockage","color":null,"retention_days":null,"retention_count":500}`, 200)["channel"].(map[string]any)
	if up["name"] != "Stockage" || up["slug"] != "nas" || up["color"] != nil || up["retention_days"] != nil ||
		up["retention_count"] != float64(500) || up["icon"] != "💾" || up["default_mode"] != "silent" {
		t.Errorf("updated = %v", up)
	}
	e.call("PATCH", path, `{"slug":"a"}`, 409) // taken by the env
	e.call("PATCH", "/api/v1/channels/999", `{"name":"x"}`, 404)

	list := e.call("GET", "/api/v1/channels", "", 200)["channels"].([]any)
	if len(list) != 3 {
		t.Errorf("list = %v", list)
	}

	// A channel used as a token's default cannot be deleted.
	tok := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"t","default_channel_id":%d}`, id), 201)["token"].(map[string]any)
	e.call("DELETE", path, "", 409)
	e.call("PATCH", fmt.Sprintf("/api/v1/tokens/%v", tok["id"]), fmt.Sprintf(`{"default_channel_id":%d}`, e.a.ID), 200)
	e.call("DELETE", path, "", 204)
}

func TestTokensAPI(t *testing.T) {
	e := newEnv(t)
	res := e.call("POST", "/api/v1/tokens",
		fmt.Sprintf(`{"name":"nas","default_channel_id":%d,"allowed_channels":[%d],"rate_per_min":10}`, e.a.ID, e.b.ID), 201)
	secret, _ := res["secret"].(string)
	tok := res["token"].(map[string]any)
	if !strings.HasPrefix(secret, "nt_") || tok["kind"] != "native" || tok["rate_per_min"] != float64(10) ||
		tok["allow_all"] != false || len(tok["allowed_channels"].([]any)) != 1 {
		t.Fatalf("created = %v", res)
	}

	// The secret is never shown again.
	list := e.call("GET", "/api/v1/tokens", "", 200)["tokens"].([]any)
	raw := fmt.Sprint(list)
	if len(list) != 1 || strings.Contains(raw, secret) || strings.Contains(raw, secret[3:]) {
		t.Errorf("list leaks the secret: %v", list)
	}

	path := fmt.Sprintf("/api/v1/tokens/%v", tok["id"])
	up := e.call("PATCH", path, `{"name":"nas-2","allow_all":true}`, 200)["token"].(map[string]any)
	if up["name"] != "nas-2" || up["allow_all"] != true || up["rate_per_min"] != float64(10) {
		t.Errorf("updated = %v", up)
	}
	e.call("PATCH", path, `{"kind":"gotify"}`, 400)
	e.call("PATCH", path, `{"rate_per_min":0}`, 400)
	e.call("PATCH", path, `{"default_channel_id":999}`, 404)

	e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"x","kind":"slack","default_channel_id":%d}`, e.a.ID), 400)
	e.call("POST", "/api/v1/tokens", `{"name":"x","default_channel_id":999}`, 404)

	// Deleting needs a revocation first.
	e.call("DELETE", path, "", 409)
	rev := e.call("POST", path+"/revoke", "", 200)["token"].(map[string]any)
	if rev["revoked_at"] == nil {
		t.Errorf("revoked = %v", rev)
	}
	e.call("DELETE", path, "", 204)
	e.call("POST", path+"/revoke", "", 404)

	// A Discord token comes with its webhook id.
	d := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"d","kind":"discord","default_channel_id":%d}`, e.a.ID), 201)
	if d["token"].(map[string]any)["webhook_id"] == nil || d["secret"] == "" {
		t.Errorf("discord token = %v", d)
	}
}

// ingest sends a message with an ingest token, like a script.
func (e *env) ingest(path, body string, header map[string]string) (int, string) {
	e.t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

// TestRevokedTokenRefusedAtOnce checks that a token
// revoked from the web client is refused by the very next request.
func TestRevokedTokenRefusedAtOnce(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		kind string
		send func(secret, webhookID string) (int, string)
	}{
		{"native", func(s, _ string) (int, string) {
			return e.ingest("/api/v1/messages", `{"content":"hello"}`, map[string]string{"Authorization": "Bearer " + s})
		}},
		{"discord", func(s, id string) (int, string) {
			return e.ingest("/api/webhooks/"+id+"/"+s, `{"content":"hello"}`, nil)
		}},
	}
	for _, c := range cases {
		res := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"%s","kind":"%s","default_channel_id":%d}`, c.kind, c.kind, e.a.ID), 201)
		secret := res["secret"].(string)
		tok := res["token"].(map[string]any)
		webhookID, _ := tok["webhook_id"].(string)

		if status, body := c.send(secret, webhookID); status >= 300 {
			t.Fatalf("%s before revocation: %d %s", c.kind, status, body)
		}
		e.call("POST", fmt.Sprintf("/api/v1/tokens/%v/revoke", tok["id"]), "", 200)
		if status, body := c.send(secret, webhookID); status != http.StatusUnauthorized {
			t.Errorf("%s after revocation: %d %s, want 401", c.kind, status, body)
		}
	}
}

func TestManageNeedsSameOrigin(t *testing.T) {
	e := newEnv(t)
	resp := e.request("POST", "/api/v1/categories", `{"name":"x"}`, map[string]string{"Origin": "https://evil.example"})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-origin create: %d, want 403", resp.StatusCode)
	}
	resp, _ = http.Post(e.srv.URL+"/api/v1/tokens", "application/json", strings.NewReader(`{}`))
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("token creation without session: %d, want 401", resp.StatusCode)
	}
}

func TestRenameDeviceAPI(t *testing.T) {
	e := newEnv(t)
	path := fmt.Sprintf("/api/v1/devices/%d", e.device.ID)
	e.call("PATCH", path, `{"name":"PC bureau"}`, 204)
	devs := e.call("GET", "/api/v1/devices", "", 200)["devices"].([]any)
	if devs[0].(map[string]any)["name"] != "PC bureau" {
		t.Errorf("devices = %v", devs)
	}
	e.call("PATCH", path, `{"name":""}`, 400)
	e.call("PATCH", "/api/v1/devices/999", `{"name":"x"}`, 404)
}

// TestRegenerateToken: a new secret replaces the old one at once; an old
// gotify token becomes a native one, keeping its channel and settings.
func TestRegenerateToken(t *testing.T) {
	e := newEnv(t)
	native := func(s string) (int, string) {
		return e.ingest("/api/v1/messages", `{"content":"hello"}`, map[string]string{"Authorization": "Bearer " + s})
	}

	// An old gotify token is refused, and says what to do.
	old := e.legacyGotifyToken(e.a.ID, 7)
	if st, body := native(old); st != http.StatusUnauthorized || !strings.Contains(body, "regenerate") {
		t.Errorf("gotify token: %d %s", st, body)
	}
	toks := e.call("GET", "/api/v1/tokens", "", 200)["tokens"].([]any)
	path := fmt.Sprintf("/api/v1/tokens/%v", toks[0].(map[string]any)["id"])

	// Regenerated, it becomes a heraut token, even without "native".
	res := e.call("POST", path+"/regenerate", `{}`, 200)
	second := res["secret"].(string)
	tok := res["token"].(map[string]any)
	if tok["kind"] != "native" || !strings.HasPrefix(second, "nt_") || tok["rate_per_min"] != float64(7) ||
		tok["default_channel_id"] != float64(e.a.ID) {
		t.Fatalf("converted = %v %q", tok, second)
	}
	if st, body := native(second); st >= 300 {
		t.Errorf("converted token: %d %s", st, body)
	}
	if st, _ := native(old); st != http.StatusUnauthorized {
		t.Errorf("old secret: %d, want 401", st)
	}

	// Same kind: a new native secret; the previous one is refused at once.
	third := e.call("POST", path+"/regenerate", `{}`, 200)["secret"].(string)
	if st, _ := native(second); st != http.StatusUnauthorized {
		t.Errorf("previous secret: %d, want 401", st)
	}
	if st, _ := native(third); st >= 300 {
		t.Errorf("new secret: %d", st)
	}

	// No new gotify token.
	e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"g","kind":"gotify","default_channel_id":%d}`, e.a.ID), 400)

	// A revoked token stays revoked.
	e.call("POST", path+"/revoke", "", 200)
	e.call("POST", path+"/regenerate", `{}`, 400)
	e.call("POST", "/api/v1/tokens/999/regenerate", `{}`, 404)
}

// TestTokenDefaults: a token's sender, avatar, priority and tone apply to
// the messages that do not set them; for the Discord format, the embed
// color comes before the token's tone, and ?tone= before both; ?tone=none
// gives no tone at all.
func TestTokenDefaults(t *testing.T) {
	e := newEnv(t)
	res := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"gatus","kind":"discord","default_channel_id":%d,
		"default_sender":"Gatus","default_avatar":"🩺","default_priority":"urgent","default_tone":"info"}`, e.a.ID), 201)
	tok := res["token"].(map[string]any)
	if tok["default_sender"] != "Gatus" || tok["default_avatar"] != "🩺" || tok["default_tone"] != "info" {
		t.Fatalf("token = %v", tok)
	}
	hook := fmt.Sprintf("/api/webhooks/%v/%v?wait=true", tok["webhook_id"], res["secret"])

	last := func() map[string]any {
		t.Helper()
		msgs := e.call("GET", fmt.Sprintf("/api/v1/channels/%d/messages", e.a.ID), "", 200)["messages"].([]any)
		return msgs[len(msgs)-1].(map[string]any)
	}
	send := func(query, body string) {
		t.Helper()
		if st, b := e.ingest(hook+query, body, nil); st != http.StatusOK {
			t.Fatalf("send: %d %s", st, b)
		}
	}

	send("", `{"embeds":[{"title":"down","color":15158332}]}`)
	m := last()
	if m["author_name"] != "Gatus" || m["author_emoji"] != "🩺" || m["priority"] != "urgent" || m["tone"] != "error" {
		t.Errorf("red embed = %v", m)
	}
	send("", `{"username":"Kuma","embeds":[{"title":"up","color":"#2ecc71"}]}`)
	if m = last(); m["author_name"] != "Kuma" || m["tone"] != "success" {
		t.Errorf("green embed with username = %v", m)
	}
	send("", `{"content":"no color"}`)
	if m = last(); m["tone"] != "info" {
		t.Errorf("no color = %v", m)
	}
	send("&tone=warning&priority=silent", `{"embeds":[{"title":"x","color":15158332}]}`)
	if m = last(); m["tone"] != "warning" || m["priority"] != "silent" {
		t.Errorf("?tone= = %v", m)
	}
	send("&tone=none", `{"embeds":[{"title":"x","color":15158332}]}`)
	m = last()
	if embeds, _ := m["embeds"].([]any); m["tone"] != nil || len(embeds) != 1 || embeds[0].(map[string]any)["color"] != float64(15158332) {
		t.Errorf("?tone=none with a color = %v", m)
	}
	send("&tone=none", `{"content":"no color"}`)
	if m = last(); m["tone"] != nil {
		t.Errorf("?tone=none without a color = %v", m)
	}

	path := fmt.Sprintf("/api/v1/tokens/%v", tok["id"])
	e.call("PATCH", path, `{"default_avatar":"not an avatar"}`, 400)
	e.call("PATCH", path, `{"default_priority":"loud"}`, 400)
	if up := e.call("PATCH", path, `{"default_sender":""}`, 200)["token"].(map[string]any); up["default_sender"] != "" || up["default_tone"] != "info" {
		t.Errorf("patched = %v", up)
	}
}

// TestNativeToneNone: "tone": "none" in the native API leaves the message
// without a tone, even when the token has a default one.
func TestNativeToneNone(t *testing.T) {
	e := newEnv(t)
	nt := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"cron","default_channel_id":%d,"default_tone":"info"}`, e.a.ID), 201)["secret"].(string)
	auth := map[string]string{"Authorization": "Bearer " + nt}
	for _, body := range []string{`{"content":"x","tone":"none"}`, `{"content":"y"}`} {
		if st, b := e.ingest("/api/v1/messages", body, auth); st != http.StatusCreated {
			t.Fatalf("send: %d %s", st, b)
		}
	}
	msgs := e.call("GET", fmt.Sprintf("/api/v1/channels/%d/messages", e.a.ID), "", 200)["messages"].([]any)
	if none, def := msgs[0].(map[string]any), msgs[1].(map[string]any); none["tone"] != nil || def["tone"] != "info" {
		t.Errorf("tones: %v / %v", none["tone"], def["tone"])
	}
}

// TestThreadsEndToEnd: an alert and its resolution, sent by a tool to one
// webhook URL, are linked by the key read from the message (?thread_from=).
func TestThreadsEndToEnd(t *testing.T) {
	e := newEnv(t)
	res := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"gatus","kind":"discord","default_channel_id":%d}`, e.a.ID), 201)
	tok := res["token"].(map[string]any)
	hook := fmt.Sprintf("/api/webhooks/%v/%v?wait=true&thread_from=bold", tok["webhook_id"], res["secret"])
	send := func(body string) {
		t.Helper()
		if st, b := e.ingest(hook, body, nil); st != http.StatusOK {
			t.Fatalf("send: %d %s", st, b)
		}
	}
	send(`{"embeds":[{"title":"Gatus","description":"An alert for **core/nas** has been triggered","color":15158332}]}`)
	send(`{"embeds":[{"title":"Gatus","description":"An alert for **core/web** has been triggered","color":15158332}]}`)
	send(`{"embeds":[{"title":"Gatus","description":"An alert for **core/nas** has been resolved","color":3066993}]}`)

	msgs := e.call("GET", fmt.Sprintf("/api/v1/channels/%d/messages", e.a.ID), "", 200)["messages"].([]any)
	if len(msgs) != 3 {
		t.Fatalf("%d messages", len(msgs))
	}
	nasDown, webDown, nasUp := msgs[0].(map[string]any), msgs[1].(map[string]any), msgs[2].(map[string]any)
	if nasDown["superseded_by"] != nasUp["id"] || webDown["superseded_by"] != nil {
		t.Errorf("superseded_by: nas down %v, web down %v (nas up is %v)", nasDown["superseded_by"], webDown["superseded_by"], nasUp["id"])
	}
	if rp, _ := nasUp["replaces"].([]any); len(rp) != 1 || rp[0] != nasDown["id"] || nasUp["thread_key"] != "core/nas" || nasUp["tone"] != "success" {
		t.Errorf("nas up = %v", nasUp)
	}
	// The thread, from any of its messages, oldest first.
	th := e.call("GET", fmt.Sprintf("/api/v1/messages/%v/thread", nasDown["id"]), "", 200)
	if tm := th["messages"].([]any); len(tm) != 2 || tm[0].(map[string]any)["id"] != nasDown["id"] ||
		tm[1].(map[string]any)["id"] != nasUp["id"] || th["more"] != false {
		t.Errorf("thread = %v", th)
	}
	e.call("GET", "/api/v1/messages/9999/thread", "", 404)

	// The native API takes the key as is.
	nt := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"n","default_channel_id":%d}`, e.a.ID), 201)["secret"].(string)
	for _, body := range []string{`{"title":"disk full","thread_key":"disk"}`, `{"title":"disk ok","thread_key":"disk"}`} {
		if st, b := e.ingest("/api/v1/messages", body, map[string]string{"Authorization": "Bearer " + nt}); st != http.StatusCreated {
			t.Fatalf("native: %d %s", st, b)
		}
	}
	msgs = e.call("GET", fmt.Sprintf("/api/v1/channels/%d/messages", e.a.ID), "", 200)["messages"].([]any)
	if last := msgs[len(msgs)-1].(map[string]any); len(last["replaces"].([]any)) != 1 {
		t.Errorf("native thread = %v", last)
	}
	if st, _ := e.ingest(fmt.Sprintf("/api/webhooks/%v/%v?thread_from=colour", tok["webhook_id"], res["secret"]), `{"content":"x"}`, nil); st != http.StatusBadRequest {
		t.Errorf("unknown thread_from: %d", st)
	}
}

// TestManagedReadOnly: items declared in an applied file cannot be changed
// through the API, but for channels: all of it except the slug.
func TestManagedReadOnly(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if err := e.st.SetManaged(ctx, store.ManagedChannel, e.a.ID, true); err != nil {
		t.Fatal(err)
	}
	ch := e.call("PATCH", fmt.Sprintf("/api/v1/channels/%d", e.a.ID), `{"slug":"autre"}`, 409)
	if ch["error"].(map[string]any)["code"] != "managed" {
		t.Errorf("patch slug = %v", ch)
	}
	ch = e.call("PATCH", fmt.Sprintf("/api/v1/channels/%d", e.a.ID), `{"name":"Renommé","icon":"🔥"}`, 200)
	if c := ch["channel"].(map[string]any); c["name"] != "Renommé" || c["icon"] != "🔥" || c["managed"] != true {
		t.Errorf("patch = %v", ch)
	}
	e.call("DELETE", fmt.Sprintf("/api/v1/channels/%d", e.a.ID), "", 409)

	// Arranging: into a category, in order, declared channels too.
	cat := e.call("POST", "/api/v1/categories", `{"name":"Infra"}`, 201)["category"].(map[string]any)
	e.call("PUT", "/api/v1/channels/arrangement", fmt.Sprintf(`{"category_id":%v,"channels":[%d,%d]}`, cat["id"], e.b.ID, e.a.ID), 204)
	if a, _ := e.st.ChannelByID(ctx, e.a.ID); a.CategoryID == nil || float64(*a.CategoryID) != cat["id"] || a.Position != 1 {
		t.Errorf("a after arranging = %+v", a)
	}
	e.call("PUT", "/api/v1/channels/arrangement", fmt.Sprintf(`{"category_id":null,"channels":[%d]}`, e.a.ID), 400)
	e.call("PUT", "/api/v1/channels/arrangement", `{"category_id":999,"channels":[1]}`, 404)

	// The top level: categories, a declared one included, and channels
	// without a category (b leaves Infra between them); every one listed.
	maison := e.call("POST", "/api/v1/categories", `{"name":"Maison"}`, 201)["category"].(map[string]any)
	if err := e.st.SetManaged(ctx, store.ManagedCategory, int64(cat["id"].(float64)), true); err != nil {
		t.Fatal(err)
	}
	loose := ""
	all, _ := e.st.Channels(ctx)
	for _, c := range all {
		if c.CategoryID == nil {
			loose += fmt.Sprintf(`,{"channel":%d}`, c.ID)
		}
	}
	e.call("PUT", "/api/v1/arrangement",
		fmt.Sprintf(`{"items":[{"category":%v},{"channel":%d},{"category":%v}%s]}`, maison["id"], e.b.ID, cat["id"], loose), 204)
	if cats, _ := e.st.Categories(ctx); cats[0].Name != "Maison" || cats[1].Name != "Infra" || cats[1].Position != 2 {
		t.Errorf("categories after arranging = %+v", cats)
	}
	if b, _ := e.st.ChannelByID(ctx, e.b.ID); b.CategoryID != nil || b.Position != 1 {
		t.Errorf("b after arranging = %+v", b)
	}
	e.call("PUT", "/api/v1/arrangement", fmt.Sprintf(`{"items":[{"category":%v}]}`, maison["id"]), 400)

	// A declared category takes an icon, but keeps its name.
	path := fmt.Sprintf("/api/v1/categories/%v", cat["id"])
	got := e.call("PATCH", path, `{"icon":"🖥️"}`, 200)["category"].(map[string]any)
	if got["icon"] != "🖥️" || got["name"] != "Infra" || got["position"] != float64(2) {
		t.Errorf("icon set = %v", got)
	}
	if res := e.call("PATCH", path, `{"name":"Serveurs"}`, 409); res["error"].(map[string]any)["code"] != "managed" {
		t.Errorf("rename = %v", res)
	}
	e.call("PATCH", path, `{"icon":"`+strings.Repeat("x", 33)+`"}`, 400)
	e.call("POST", "/api/v1/categories", `{"name":"Perso","icon":"🙂"}`, 201)
	e.call("PUT", "/api/v1/arrangement", fmt.Sprintf(`{"items":[{"category":%v},{"category":999}]}`, maison["id"]), 404)
	list := e.call("GET", "/api/v1/channels", "", 200)["channels"].([]any)
	for _, c := range list {
		if c := c.(map[string]any); c["id"] == float64(e.a.ID) && c["managed"] != true {
			t.Errorf("channel listed as %v", c)
		}
	}
	tok := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"n","default_channel_id":%d}`, e.a.ID), 201)["token"].(map[string]any)
	id := int64(tok["id"].(float64))
	if err := e.st.SetManaged(ctx, store.ManagedToken, id, true); err != nil {
		t.Fatal(err)
	}
	e.call("POST", fmt.Sprintf("/api/v1/tokens/%d/regenerate", id), `{}`, 409)
	e.call("PATCH", fmt.Sprintf("/api/v1/tokens/%d", id), `{"name":"m"}`, 409)
	// Revoking stays possible (a leaked secret); deleting does not.
	e.call("POST", fmt.Sprintf("/api/v1/tokens/%d/revoke", id), "", 200)
	e.call("DELETE", fmt.Sprintf("/api/v1/tokens/%d", id), "", 409)
	if err := e.st.SetManaged(ctx, store.ManagedToken, id, false); err != nil {
		t.Fatal(err)
	}
	e.call("DELETE", fmt.Sprintf("/api/v1/tokens/%d", id), "", 204)
}

// TestToneAuto: with ?tone=auto, the message that resolves an alert of its
// thread is a success; a repeated alert is not.
func TestToneAuto(t *testing.T) {
	e := newEnv(t)
	res := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"beszel","kind":"discord","default_channel_id":%d}`, e.a.ID), 201)
	tok := res["token"].(map[string]any)
	hook := fmt.Sprintf("/api/webhooks/%v/%v?thread_from=title&tone=auto", tok["webhook_id"], res["secret"])
	for _, title := range []string{
		"Disk usage above threshold on nas",
		"Disk usage above threshold on nas",   // repeated alert
		"Disk usage below threshold on nas",   // resolution
		"Memory usage below threshold on nas", // alone: nothing to resolve
	} {
		if st, b := e.ingest(hook, `{"embeds":[{"title":"`+title+`"}]}`, nil); st != http.StatusNoContent {
			t.Fatalf("send: %d %s", st, b)
		}
	}
	msgs := e.call("GET", fmt.Sprintf("/api/v1/channels/%d/messages", e.a.ID), "", 200)["messages"].([]any)
	var tones []any
	for _, m := range msgs {
		tones = append(tones, m.(map[string]any)["tone"])
	}
	if fmt.Sprint(tones) != "[<nil> <nil> success <nil>]" {
		t.Errorf("tones = %v", tones)
	}
	if msgs[2].(map[string]any)["outage_ms"] == nil {
		t.Error("resolution without outage")
	}
}

// TestNativeThreadFrom: the native API reads the thread key from the
// message too (Beszel through shoutrrr: one URL for every metric).
func TestNativeThreadFrom(t *testing.T) {
	e := newEnv(t)
	nt := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"beszel","default_channel_id":%d}`, e.a.ID), 201)["secret"].(string)
	auth := map[string]string{"Authorization": "Bearer " + nt}
	for _, title := range []string{"CPU above threshold on nas", "Disk usage above threshold on nas", "CPU below threshold on nas"} {
		body := `{"title":"` + title + `","content":"x","thread_from":"title","tone":"auto"}`
		if st, b := e.ingest("/api/v1/messages", body, auth); st != http.StatusCreated {
			t.Fatalf("send: %d %s", st, b)
		}
	}
	msgs := e.call("GET", fmt.Sprintf("/api/v1/channels/%d/messages", e.a.ID), "", 200)["messages"].([]any)
	cpu, disk, back := msgs[0].(map[string]any), msgs[1].(map[string]any), msgs[2].(map[string]any)
	if back["thread_key"] != "cpu on nas" || back["tone"] != "success" || back["outage_ms"] == nil || cpu["superseded_by"] != back["id"] {
		t.Errorf("cpu thread: %v / %v", cpu, back)
	}
	if disk["thread_key"] != "disk usage on nas" || disk["superseded_by"] != nil {
		t.Errorf("disk = %v", disk)
	}
	if st, _ := e.ingest("/api/v1/messages", `{"title":"x","thread_from":"colour"}`, auth); st != http.StatusBadRequest {
		t.Errorf("unknown thread_from: %d", st)
	}
}
