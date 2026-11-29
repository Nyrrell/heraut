package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/logging"
	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/server"
	"github.com/nyrrell/heraut/internal/store"
)

// imageEnv is an env whose server downloads images; img serves a PNG on
// 127.0.0.2, the only address allowed besides public ones.
type imageEnv struct {
	*env
	img     *httptest.Server
	png     []byte
	fetcher *media.Fetcher
}

func newImageEnv(t *testing.T) *imageEnv {
	t.Helper()
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2)))
	data := b.Bytes()

	l, err := net.Listen("tcp", "127.0.0.2:0")
	if err != nil {
		t.Skipf("cannot listen on 127.0.0.2: %v", err)
	}
	img := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(data)
	}))
	img.Listener.Close()
	img.Listener = l
	img.Start()
	t.Cleanup(img.Close)

	// The fetcher needs the env's store: it is built once the store exists.
	ie := &imageEnv{png: data, img: img}
	dir := t.TempDir()
	ie.env = newEnvStore(t, func(st *store.Store) []server.Option {
		f, err := media.New(st, logging.New(io.Discard, slog.LevelInfo), media.Options{
			Dir: filepath.Join(dir, "blobs"), Allowed: []netip.Prefix{netip.MustParsePrefix("127.0.0.2/32")},
		})
		if err != nil {
			t.Fatal(err)
		}
		ie.fetcher = f
		return []server.Option{server.WithMedia(f)}
	})
	return ie
}

func (e *imageEnv) nativeToken() string {
	e.t.Helper()
	res := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"n","default_channel_id":%d}`, e.a.ID), 201)
	return res["secret"].(string)
}

func TestIngestDownloadsImages(t *testing.T) {
	e := newImageEnv(t)
	secret := e.nativeToken()
	body := fmt.Sprintf(`{"content":"x","avatar_url":%[1]q,"embeds":[
		{"title":"ok","image":{"url":%[1]q},"thumbnail":{"url":%[1]q},"author":{"name":"a","icon_url":%[1]q},"footer":{"text":"f","icon_url":%[1]q}},
		{"title":"refused","image":{"url":%[2]q},"thumbnail":{"url":%[2]q},"author":{"name":"b","icon_url":%[2]q}}]}`,
		e.img.URL+"/a.png", "http://127.0.0.1:9/secret.png")
	status, raw := e.ingest("/api/v1/messages", body, map[string]string{"Authorization": "Bearer " + secret})
	if status != 201 {
		t.Fatalf("ingest: %d %s", status, raw)
	}
	var created struct{ ID int64 }
	_ = json.Unmarshal([]byte(raw), &created)
	m, err := e.st.MessageByID(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	var embeds []map[string]any
	_ = json.Unmarshal(m.Embeds, &embeds)

	path, ok := embeds[0]["image"].(map[string]any)["url"].(string)
	_, isBlob := media.HashFromPath(path)
	if !ok || !isBlob {
		t.Fatalf("image not rewritten: %s", m.Embeds)
	}
	for _, got := range []string{
		embeds[0]["thumbnail"].(map[string]any)["url"].(string),
		embeds[0]["author"].(map[string]any)["icon_url"].(string),
		embeds[0]["footer"].(map[string]any)["icon_url"].(string),
	} {
		if got != path {
			t.Errorf("URL %q not rewritten to %q", got, path)
		}
	}
	// The refused image is marked, the others dropped; the message is kept.
	if img := embeds[1]["image"].(map[string]any); img["url"] != "" || img["unavailable"] != true {
		t.Errorf("refused image = %v", img)
	}
	if embeds[1]["thumbnail"] != nil || embeds[1]["author"].(map[string]any)["icon_url"] != nil {
		t.Errorf("refused thumbnail or icon kept: %v", embeds[1])
	}
	if strings.Contains(string(m.Embeds), "127.0.0.") {
		t.Errorf("original URLs left: %s", m.Embeds)
	}

	// With the session.
	resp := e.request("GET", path, "", nil)
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	h := resp.Header
	if resp.StatusCode != 200 || !bytes.Equal(got, e.png) || h.Get("Content-Type") != "image/png" ||
		h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") ||
		!strings.Contains(h.Get("Cache-Control"), "immutable") {
		t.Errorf("blob: %d %v", resp.StatusCode, h)
	}
	// Without a session: refused, signature or not.
	for _, query := range []string{"", "?sig=x"} {
		resp, err := http.Get(e.srv.URL + path + query)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Errorf("GET %s%s without session: %d, want 401", path, query, resp.StatusCode)
		}
	}
	e.call("GET", "/api/v1/blobs/"+strings.Repeat("0", 64), "", 404)

	// The Discord avatar is downloaded too.
	d := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"d","kind":"discord","default_channel_id":%d}`, e.a.ID), 201)
	hook := fmt.Sprintf("/api/webhooks/%s/%s?wait=true", d["token"].(map[string]any)["webhook_id"], d["secret"])
	status, raw = e.ingest(hook, fmt.Sprintf(`{"content":"x","avatar_url":%q}`, e.img.URL+"/avatar.png"), nil)
	var dm struct{ ID string }
	_ = json.Unmarshal([]byte(raw), &dm)
	var id int64
	fmt.Sscan(dm.ID, &id)
	if m, err := e.st.MessageByID(context.Background(), id); status != 200 || err != nil || m.AuthorIcon != path {
		t.Errorf("discord avatar: %d %s, author_icon %q, %v", status, raw, m.AuthorIcon, err)
	}
	e.call("GET", "/api/v1/blobs/not-a-hash", "", 404)
}

func TestCheckImage(t *testing.T) {
	e := newImageEnv(t)
	res := e.call("POST", "/api/v1/images/check", fmt.Sprintf(`{"url":%q}`, e.img.URL+"/a.png"), 200)
	if _, ok := media.HashFromPath(res["path"].(string)); !ok {
		t.Errorf("check: %v", res)
	}
	res = e.call("POST", "/api/v1/images/check", `{"url":"http://127.0.0.1:9/a.png"}`, 422)
	if code := res["error"].(map[string]any)["code"]; code != "image_private_address" {
		t.Errorf("private address: %v", code)
	}

	// A token's default avatar is checked when it is set.
	body := `{"name":"%s","default_channel_id":%d,"default_avatar":%q}`
	res = e.call("POST", "/api/v1/tokens", fmt.Sprintf(body, "bad", e.a.ID, "http://127.0.0.1:9/a.png"), 422)
	if res["error"].(map[string]any)["field"] != "default_avatar" {
		t.Errorf("token: %v", res)
	}
	res = e.call("POST", "/api/v1/tokens", fmt.Sprintf(body, "good", e.a.ID, e.img.URL+"/a.png"), 201)
	id := int64(res["token"].(map[string]any)["id"].(float64))
	e.call("PATCH", fmt.Sprintf("/api/v1/tokens/%d", id), `{"default_avatar":"http://127.0.0.1:9/b.png"}`, 422)
	e.call("PATCH", fmt.Sprintf("/api/v1/tokens/%d", id), `{"default_avatar":"🩺"}`, 200)
}
