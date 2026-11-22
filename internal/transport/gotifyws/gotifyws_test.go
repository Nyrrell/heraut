package gotifyws_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/hub"
	"github.com/nyrrell/heraut/internal/logging"
	"github.com/nyrrell/heraut/internal/server"
	"github.com/nyrrell/heraut/internal/store"
)

type env struct {
	t    *testing.T
	st   *store.Store
	hub  *hub.Hub
	srv  *httptest.Server
	a, b store.Channel
}

func newEnv(t *testing.T, compat bool) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	u, _ := url.Parse("https://heraut.example.org")
	h := hub.New()
	handler := server.New(config.Config{PublicURL: u, GotifyClientCompat: compat},
		logging.New(io.Discard, slog.LevelInfo), st, server.WithHub(h), server.WithVersion("1.2.3"))
	srv := httptest.NewServer(handler)
	t.Cleanup(func() { h.Close(); srv.Close() })
	color := 0xff0000
	e := &env{t: t, st: st, hub: h, srv: srv}
	e.a, _ = st.CreateChannel(ctx, store.NewChannel{Slug: "a", Name: "Alpha", Color: &color})
	e.b, _ = st.CreateChannel(ctx, store.NewChannel{Slug: "b", Name: "Beta", Position: 1})
	return e
}

type resp struct {
	status int
	body   []byte
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
}

// do sends a request; auth is "basic:<password>", "key:<token>" or "".
func (e *env) do(method, path, auth, body string) resp {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	if p, ok := strings.CutPrefix(auth, "basic:"); ok {
		req.SetBasicAuth("whoever", p)
	} else if k, ok := strings.CutPrefix(auth, "key:"); ok {
		req.Header.Set("X-Gotify-Key", k)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{res.StatusCode, b}
}

func (e *env) pairingCode() string {
	e.t.Helper()
	code, _, err := auth.CreatePairingCode(context.Background(), e.st, store.CodePairGotify, "Gotify")
	if err != nil {
		e.t.Fatal(err)
	}
	return code
}

// login runs the app's login sequence and returns its client token.
func (e *env) login() string {
	e.t.Helper()
	code := e.pairingCode()
	if r := e.do("GET", "/current/user", "basic:"+code, ""); r.status != 200 {
		e.t.Fatalf("check = %d %s", r.status, r.body)
	}
	r := e.do("POST", "/client", "basic:"+code, `{"name":"Pixel 9"}`)
	if r.status != 200 {
		e.t.Fatalf("client = %d %s", r.status, r.body)
	}
	var c struct{ Token string }
	r.json(e.t, &c)
	return c.Token
}

func (e *env) message(ch store.Channel, nm store.NewMessage) store.Message {
	e.t.Helper()
	nm.ChannelID = ch.ID
	if nm.Priority == "" {
		nm.Priority = store.PriorityNormal
	}
	c, err := e.st.CreateMessage(context.Background(), nm)
	if err != nil {
		e.t.Fatal(err)
	}
	return c.Message
}

func TestDisabledByDefault(t *testing.T) {
	e := newEnv(t, false)
	for _, path := range []string{"/version", "/application", "/stream", "/current/user"} {
		if r := e.do("GET", path, "", ""); r.status != 404 {
			t.Errorf("%s = %d, want 404", path, r.status)
		}
	}
}

func TestLogin(t *testing.T) {
	e := newEnv(t, true)
	var v map[string]string
	r := e.do("GET", "/version", "", "")
	r.json(t, &v)
	if r.status != 200 || v["version"] != "1.2.3-heraut" {
		t.Errorf("version = %d %v", r.status, v)
	}

	if r := e.do("GET", "/current/user", "basic:AAAA-BBBB-CCCC-DDDD", ""); r.status != 401 {
		t.Errorf("bad code = %d", r.status)
	}
	if r := e.do("POST", "/client", "", `{"name":"x"}`); r.status != 401 {
		t.Errorf("no auth = %d", r.status)
	}

	code := e.pairingCode()
	// Checking does not consume, and typing is tolerant.
	for range 2 {
		if r := e.do("GET", "/current/user", "basic:"+strings.ToLower(code), ""); r.status != 200 {
			t.Fatalf("check = %d %s", r.status, r.body)
		}
	}
	r = e.do("POST", "/client", "basic:"+code, `{"name":"Pixel 9"}`)
	var c struct {
		ID    int64
		Token string
		Name  string
	}
	r.json(t, &c)
	if r.status != 200 || c.Token == "" || c.Name != "Gotify (Pixel 9)" {
		t.Fatalf("client = %d %s", r.status, r.body)
	}
	if r := e.do("POST", "/client", "basic:"+code, `{}`); r.status != 401 {
		t.Errorf("code reused = %d", r.status)
	}

	var user map[string]any
	r = e.do("GET", "/current/user", "key:"+c.Token, "")
	r.json(t, &user)
	if r.status != 200 || user["name"] != "owner" || user["admin"] != true {
		t.Errorf("user = %d %v", r.status, user)
	}
	// ?token= works too (the WebSocket uses it).
	if r := e.do("GET", "/current/user?token="+c.Token, "", ""); r.status != 200 {
		t.Errorf("query token = %d", r.status)
	}

	devices, _ := e.st.Devices(context.Background())
	if len(devices) != 1 || devices[0].Kind != store.DeviceGotify {
		t.Fatalf("devices = %+v", devices)
	}
	trs, _ := e.st.DeviceTransports(context.Background(), devices[0].ID)
	if len(trs) != 1 || trs[0].Kind != "gotify_ws" {
		t.Errorf("transports = %+v", trs)
	}

	// A web session token is not a Gotify client token.
	if r := e.do("GET", "/application", "key:hs_nope", ""); r.status != 401 {
		t.Errorf("bad token = %d", r.status)
	}

	// Logout revokes the device.
	if r := e.do("POST", "/auth/logout", "key:"+c.Token, ""); r.status != 200 {
		t.Errorf("logout = %d", r.status)
	}
	if r := e.do("GET", "/current/user", "key:"+c.Token, ""); r.status != 401 {
		t.Errorf("after logout = %d", r.status)
	}
}

func TestLoginRateLimited(t *testing.T) {
	e := newEnv(t, true)
	last := 0
	for range 6 {
		last = e.do("GET", "/current/user", "basic:AAAA-BBBB-CCCC-DDDD", "").status
	}
	if last != 429 {
		t.Errorf("6th attempt = %d, want 429", last)
	}
}

func TestApplicationsAndIcon(t *testing.T) {
	e := newEnv(t, true)
	token := e.login()
	var apps []map[string]any
	r := e.do("GET", "/application", "key:"+token, "")
	r.json(t, &apps)
	if r.status != 200 || len(apps) != 2 || apps[0]["name"] != "Alpha" || apps[0]["id"] != float64(e.a.ID) {
		t.Fatalf("apps = %d %s", r.status, r.body)
	}
	img := apps[0]["image"].(string)
	if strings.HasPrefix(img, "/") {
		t.Errorf("image path %q must be relative", img)
	}
	res, err := http.Get(e.srv.URL + "/" + img) // no token, like the app
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" {
		t.Errorf("icon = %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if r := e.do("GET", "/gotify/icon/999.png", "", ""); r.status != 404 {
		t.Errorf("unknown icon = %d", r.status)
	}
}

type paged struct {
	Paging struct {
		Size  int
		Since int64
		Limit int
		Next  *string
	}
	Messages []struct {
		ID       int64
		AppID    int64
		Message  string
		Title    string
		Priority int
		Extras   map[string]any
		Date     string
	}
}

func TestMessagesPaging(t *testing.T) {
	e := newEnv(t, true)
	token := e.login()
	var ids []int64
	for i := range 5 {
		ch := e.a
		if i%2 == 1 {
			ch = e.b
		}
		ids = append(ids, e.message(ch, store.NewMessage{Content: fmt.Sprint("m", i)}).ID)
	}

	var p paged
	e.do("GET", "/message?limit=2&since=0", "key:"+token, "").json(t, &p)
	if len(p.Messages) != 2 || p.Messages[0].ID != ids[4] || p.Paging.Since != ids[3] || p.Paging.Next == nil {
		t.Fatalf("page 1 = %+v", p)
	}
	if _, err := time.Parse(time.RFC3339Nano, p.Messages[0].Date); err != nil {
		t.Errorf("date %q: %v", p.Messages[0].Date, err)
	}
	if p.Messages[0].Priority != 5 || p.Messages[0].AppID != e.a.ID {
		t.Errorf("message = %+v", p.Messages[0])
	}
	var p2 paged
	e.do("GET", fmt.Sprintf("/message?limit=3&since=%d", p.Paging.Since), "key:"+token, "").json(t, &p2)
	if len(p2.Messages) != 3 || p2.Messages[2].ID != ids[0] {
		t.Fatalf("page 2 = %+v", p2)
	}
	// Last page: next must be absent (the app only checks for null).
	if p2.Paging.Next != nil {
		t.Errorf("next on last page = %q", *p2.Paging.Next)
	}

	var pb paged
	e.do("GET", fmt.Sprintf("/application/%d/message", e.b.ID), "key:"+token, "").json(t, &pb)
	if len(pb.Messages) != 2 || pb.Messages[0].ID != ids[3] {
		t.Errorf("app b = %+v", pb)
	}
	if r := e.do("GET", "/application/999/message", "key:"+token, ""); r.status != 404 {
		t.Errorf("unknown app = %d", r.status)
	}
	if r := e.do("GET", "/message?limit=500", "key:"+token, ""); r.status != 400 {
		t.Errorf("limit 500 = %d", r.status)
	}

	// Deletions.
	if r := e.do("DELETE", fmt.Sprintf("/message/%d", ids[4]), "key:"+token, ""); r.status != 200 {
		t.Errorf("delete = %d", r.status)
	}
	if r := e.do("DELETE", fmt.Sprintf("/message/%d", ids[4]), "key:"+token, ""); r.status != 404 {
		t.Errorf("delete again = %d", r.status)
	}
	if r := e.do("DELETE", fmt.Sprintf("/application/%d/message", e.b.ID), "key:"+token, ""); r.status != 200 {
		t.Errorf("delete app = %d", r.status)
	}
	var left paged
	e.do("GET", "/message", "key:"+token, "").json(t, &left)
	if len(left.Messages) != 2 {
		t.Errorf("left = %+v", left)
	}
	if r := e.do("DELETE", "/message", "key:"+token, ""); r.status != 200 {
		t.Errorf("delete all = %d", r.status)
	}
	var none paged
	e.do("GET", "/message", "key:"+token, "").json(t, &none)
	if len(none.Messages) != 0 || none.Paging.Next != nil {
		t.Errorf("none = %+v", none)
	}
}

func TestConversion(t *testing.T) {
	e := newEnv(t, true)
	token := e.login()
	e.message(e.a, store.NewMessage{
		Priority: store.PriorityUrgent, Content: "Disk *full*", ClickURL: "https://example.org/disk",
		Embeds: json.RawMessage(`[{"title":"Backup","description":"ok","fields":[{"name":"Size","value":"3 GB"}],
			"image":{"url":"https://example.org/i.png"}}]`),
		Extras: json.RawMessage(`{"client::notification":"broken","android::action":{"onReceive":{"intentUrl":"https://x"}}}`),
	})
	e.message(e.a, store.NewMessage{Content: "a <b> *c*", ContentFormat: store.FormatText, Priority: store.PrioritySilent})

	var p paged
	e.do("GET", "/message", "key:"+token, "").json(t, &p)
	plain, rich := p.Messages[0], p.Messages[1]
	if plain.Priority != 2 || plain.Message != "a <b> *c*" || plain.Extras["client::display"] != nil {
		t.Errorf("plain = %+v", plain)
	}
	if rich.Priority != 8 || rich.Title != "Backup" {
		t.Errorf("rich = %+v", rich)
	}
	for _, want := range []string{"Disk *full*", "ok", "**Size** : 3 GB", "![](https://example.org/i.png)"} {
		if !strings.Contains(rich.Message, want) {
			t.Errorf("message %q lacks %q", rich.Message, want)
		}
	}
	if strings.Contains(rich.Message, "**Backup**") {
		t.Errorf("title repeated in body: %q", rich.Message)
	}
	notif, _ := rich.Extras["client::notification"].(map[string]any)
	click, _ := notif["click"].(map[string]any)
	if click["url"] != "https://example.org/disk" || notif["bigImageUrl"] != "https://example.org/i.png" {
		t.Errorf("notification extras = %v", rich.Extras)
	}
	if display, _ := rich.Extras["client::display"].(map[string]any); display["contentType"] != "text/markdown" {
		t.Errorf("display = %v", rich.Extras)
	}
	if rich.Extras["android::action"] == nil {
		t.Errorf("original extras lost: %v", rich.Extras)
	}
}

// --- WebSocket ---

func (e *env) dial(token string) *websocket.Conn {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(e.srv.URL, "http")+"/stream?token="+token, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { conn.CloseNow() })
	return conn
}

type frame struct {
	ID       int64
	AppID    int64
	Message  string
	Priority int
}

func read(t *testing.T, conn *websocket.Conn) (frame, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, b, err := conn.Read(ctx)
	if err != nil {
		return frame{}, err
	}
	var f frame
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatalf("frame %s: %v", b, err)
	}
	return f, nil
}

func TestStream(t *testing.T) {
	e := newEnv(t, true)
	token := e.login()
	before := e.message(e.a, store.NewMessage{Content: "old"})
	conn := e.dial(token)
	time.Sleep(100 * time.Millisecond) // let the stream subscribe

	devices, _ := e.st.Devices(context.Background())
	dev := devices[0].ID
	silent, _ := e.st.CreateChannel(context.Background(), store.NewChannel{Slug: "s", Name: "S", DefaultMode: store.ModeSilent})
	if _, err := e.st.SetDeviceChannelModes(context.Background(), dev, map[int64]string{e.b.ID: store.ModeMute}); err != nil {
		t.Fatal(err)
	}

	e.message(e.b, store.NewMessage{Content: "muted"})
	m1 := e.message(e.a, store.NewMessage{Content: "hello"})
	m2 := e.message(silent, store.NewMessage{Content: "quiet"})
	m3 := e.message(silent, store.NewMessage{Content: "fire", Priority: store.PriorityUrgent})
	e.message(e.b, store.NewMessage{Content: "muted urgent", Priority: store.PriorityUrgent})

	want := []frame{
		{ID: m1.ID, AppID: e.a.ID, Message: "hello", Priority: 5},
		{ID: m2.ID, AppID: silent.ID, Message: "quiet", Priority: 2},
		{ID: m3.ID, AppID: silent.ID, Message: "fire", Priority: 8},
	}
	for _, w := range want {
		f, err := read(t, conn)
		if err != nil {
			t.Fatal(err)
		}
		if f != w {
			t.Errorf("frame = %+v, want %+v", f, w)
		}
		if f.ID == before.ID {
			t.Error("message from before the connection replayed")
		}
	}
	m4 := e.message(e.a, store.NewMessage{Content: "after"})
	if f, err := read(t, conn); err != nil || f.ID != m4.ID {
		t.Errorf("muted messages leaked: %+v, %v", f, err)
	}

	// Revocation closes the stream at once.
	if err := e.st.RevokeDevice(context.Background(), dev); err != nil {
		t.Fatal(err)
	}
	if _, err := read(t, conn); websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Errorf("after revocation: %v", err)
	}
}

func TestStreamRefusesBadToken(t *testing.T) {
	e := newEnv(t, true)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, res, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(e.srv.URL, "http")+"/stream?token=gc_nope", nil)
	if err == nil || res == nil || res.StatusCode != 401 {
		t.Errorf("dial = %v, %v", res, err)
	}
}

func TestStreamClosesOnShutdown(t *testing.T) {
	e := newEnv(t, true)
	conn := e.dial(e.login())
	time.Sleep(100 * time.Millisecond)
	e.hub.Close()
	if _, err := read(t, conn); websocket.CloseStatus(err) != websocket.StatusGoingAway {
		t.Errorf("after shutdown: %v", err)
	}
}
