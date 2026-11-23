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
	"github.com/nyrrell/heraut/internal/tokens"
)

// imageEnv is an env whose server downloads images; img serves a PNG on
// 127.0.0.2, the only address allowed besides public ones.
type imageEnv struct {
	*env
	img     *httptest.Server
	png     []byte
	fetcher *media.Fetcher
	signer  *media.Signer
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
	ie := &imageEnv{png: data, img: img, signer: media.NewSigner(bytes.Repeat([]byte{7}, 32))}
	dir := t.TempDir()
	ie.env = newEnvStore(t, func(st *store.Store) []server.Option {
		f, err := media.New(st, logging.New(io.Discard, slog.LevelInfo), media.Options{
			Dir: filepath.Join(dir, "blobs"), Allowed: []netip.Prefix{netip.MustParsePrefix("127.0.0.2/32")},
		})
		if err != nil {
			t.Fatal(err)
		}
		ie.fetcher = f
		return []server.Option{server.WithMedia(f, ie.signer)}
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
	sha, isBlob := media.HashFromPath(path)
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
	// Without a session: refused; with the signature: served.
	for _, c := range []struct {
		query string
		want  int
	}{{"", 401}, {"?sig=" + e.signer.Sign(sha), 200}, {"?sig=forged", 403}, {"?sig=" + e.signer.Sign(strings.Repeat("0", 64)), 403}} {
		resp, err := http.Get(e.srv.URL + path + c.query)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("GET %s%s without session: %d, want %d", path, c.query, resp.StatusCode, c.want)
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

func TestGotifyImagesAreSigned(t *testing.T) {
	e := newImageEnv(t)
	res := e.call("POST", "/api/v1/tokens", fmt.Sprintf(`{"name":"g","kind":"gotify","default_channel_id":%d}`, e.a.ID), 201)
	body := fmt.Sprintf(`{"message":"m","extras":{"client::notification":{"bigImageUrl":%q,"click":{"url":"https://x.example"}}}}`,
		e.img.URL+"/big.png")
	status, raw := e.ingest("/message", body, map[string]string{"X-Gotify-Key": res["secret"].(string)})
	if status != 200 {
		t.Fatalf("gotify ingest: %d %s", status, raw)
	}
	// The response echoes the sender's own extras (as Gotify does), but
	// the stored message keeps no trace of the original URL.
	var created struct{ ID int64 }
	_ = json.Unmarshal([]byte(raw), &created)
	if m, err := e.st.MessageByID(context.Background(), created.ID); err != nil ||
		strings.Contains(string(m.Extras)+string(m.Embeds), "127.0.0.2") {
		t.Errorf("stored message: %+v, %v", m, err)
	}

	// The Gotify app reads the message with its client token.
	client := tokens.NewSecret("gc")
	if _, _, err := e.st.CreateDeviceSession(context.Background(), store.NewSession{DeviceName: "Pixel", DeviceKind: store.DeviceGotify,
		TokenHash: tokens.Hash(client), Kind: store.SessionGotify}); err != nil {
		t.Fatal(err)
	}
	resp := e.request("GET", "/message?limit=1", "", map[string]string{"X-Gotify-Key": client})
	out, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	var page struct {
		Messages []struct {
			Message string
			Extras  map[string]map[string]any
		}
	}
	if err := json.Unmarshal(out, &page); err != nil || len(page.Messages) != 1 {
		t.Fatalf("gotify messages: %v %s", err, out)
	}
	big, _ := page.Messages[0].Extras["client::notification"]["bigImageUrl"].(string)
	if !strings.HasPrefix(big, publicURL+"/api/v1/blobs/") || !strings.Contains(big, "?sig=") {
		t.Errorf("bigImageUrl = %q", big)
	}
	if !strings.Contains(page.Messages[0].Message, big) {
		t.Errorf("Markdown image not signed: %q", page.Messages[0].Message)
	}
}
