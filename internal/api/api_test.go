package api_test

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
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

	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/hub"
	"github.com/nyrrell/heraut/internal/logging"
	"github.com/nyrrell/heraut/internal/server"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

const publicURL = "https://heraut.example.org"

type env struct {
	t      *testing.T
	st     *store.Store
	hub    *hub.Hub
	srv    *httptest.Server
	cookie string // session token of a logged-in browser
	device store.Device
	a, b   store.Channel
	dbPath string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvStore(t, nil)
}

// newEnvStore builds the env with extra server options made from its store.
func newEnvStore(t *testing.T, opts func(*store.Store) []server.Option) *env {
	t.Helper()
	return newEnvConfig(t, opts, nil)
}

// newEnvConfig builds the env with a configuration changed by cfg.
func newEnvConfig(t *testing.T, opts func(*store.Store) []server.Option, cfg func(*config.Config)) *env {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), store.FileName)
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	u, _ := url.Parse(publicURL)
	h := hub.New()
	all := []server.Option{server.WithHub(h), server.WithPingInterval(50 * time.Millisecond)}
	if opts != nil {
		all = append(all, opts(st)...)
	}
	c := config.Config{PublicURL: u}
	if cfg != nil {
		cfg(&c)
	}
	handler := server.New(c, logging.New(io.Discard, slog.LevelInfo), st, all...)
	srv := httptest.NewServer(handler)
	t.Cleanup(func() { h.Close(); srv.Close() })

	e := &env{t: t, st: st, hub: h, srv: srv, cookie: tokens.NewSecret("hs"), dbPath: dbPath}
	e.device, _, err = st.CreateDeviceSession(ctx, store.NewSession{DeviceName: "PC", DeviceKind: store.DeviceWeb,
		TokenHash: tokens.Hash(e.cookie), Kind: store.SessionCookie})
	if err != nil {
		t.Fatal(err)
	}
	e.a, _ = st.CreateChannel(ctx, store.NewChannel{Slug: "a", Name: "A"})
	e.b, _ = st.CreateChannel(ctx, store.NewChannel{Slug: "b", Name: "B", Position: 1})
	return e
}

func (e *env) message(ch store.Channel, content string) store.Created {
	e.t.Helper()
	c, err := e.st.CreateMessage(context.Background(), store.NewMessage{ChannelID: ch.ID, Priority: store.PriorityNormal, Content: content})
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) request(method, path, body string, header map[string]string) *http.Response {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: "__Host-heraut_session", Value: e.cookie})
	if method != http.MethodGet {
		req.Header.Set("Origin", publicURL)
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	return resp
}

// call does a request and decodes the JSON answer.
func (e *env) call(method, path, body string, wantStatus int) map[string]any {
	e.t.Helper()
	resp := e.request(method, path, body, nil)
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != wantStatus {
		e.t.Fatalf("%s %s: status %d, want %d: %s", method, path, resp.StatusCode, wantStatus, raw)
	}
	var m map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &m); err != nil {
			e.t.Fatalf("%s %s: not JSON: %s", method, path, raw)
		}
	}
	return m
}

func TestRequiresSession(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"/api/v1/bootstrap", "/api/v1/events?since=0", "/api/v1/stream", "/api/v1/messages/1"} {
		resp, _ := http.Get(e.srv.URL + path)
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s without session: %d", path, resp.StatusCode)
		}
	}
	resp, err := http.Post(e.srv.URL+"/api/v1/preview?format=native", "application/json", strings.NewReader(`{"content":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("preview without session: %d", resp.StatusCode)
	}
}

func TestBootstrap(t *testing.T) {
	e := newEnv(t)
	cat, _ := e.st.CreateCategory(context.Background(), store.CategoryFields{Name: "Infra", Position: 0})
	e.message(e.a, "1")
	last := e.message(e.a, "2")

	body := e.call("GET", "/api/v1/bootstrap", "", 200)
	if body["version"] != "dev" {
		t.Errorf("version = %v, want dev", body["version"])
	}
	if body["seq"] != float64(last.Seq) {
		t.Errorf("seq = %v, want %d", body["seq"], last.Seq)
	}
	if dev := body["device"].(map[string]any); dev["name"] != "PC" {
		t.Errorf("device = %v", dev)
	}
	cats := body["categories"].([]any)
	if len(cats) != 1 || cats[0].(map[string]any)["id"] != float64(cat.ID) {
		t.Errorf("categories = %v", cats)
	}
	chans := body["channels"].([]any)
	a := chans[0].(map[string]any)
	if len(chans) != 2 || a["slug"] != "a" || a["unread"] != float64(2) ||
		a["last_message_id"] != float64(last.Message.ID) || a["last_read_id"] != float64(0) {
		t.Errorf("channels = %v", chans)
	}
}

func TestMessagesAPI(t *testing.T) {
	e := newEnv(t)
	var ids []int64
	for i := range 5 {
		ids = append(ids, e.message(e.a, fmt.Sprint(i)).Message.ID)
	}

	page := e.call("GET", fmt.Sprintf("/api/v1/channels/%d/messages?limit=2", e.a.ID), "", 200)
	msgs := page["messages"].([]any)
	if len(msgs) != 2 || page["more"] != true || msgs[1].(map[string]any)["id"] != float64(ids[4]) {
		t.Errorf("latest page = %v", page)
	}
	page = e.call("GET", fmt.Sprintf("/api/v1/channels/%d/messages?before=%d&limit=10", e.a.ID, ids[2]), "", 200)
	if msgs := page["messages"].([]any); len(msgs) != 2 || page["more"] != false {
		t.Errorf("older page = %v", page)
	}
	for _, bad := range []string{"limit=0", "limit=x", "before=-1"} {
		e.call("GET", fmt.Sprintf("/api/v1/channels/%d/messages?%s", e.a.ID, bad), "", 400)
	}
	e.call("GET", "/api/v1/channels/999/messages", "", 404)

	m := e.call("GET", fmt.Sprintf("/api/v1/messages/%d", ids[0]), "", 200)["message"].(map[string]any)
	if m["content"] != "0" || m["channel_id"] != float64(e.a.ID) {
		t.Errorf("message = %v", m)
	}
	if r := e.call("GET", fmt.Sprintf("/api/v1/messages/%d", ids[0]), "", 200)["read"]; r != false {
		t.Errorf("read before marking = %v", r)
	}
	e.call("PUT", fmt.Sprintf("/api/v1/channels/%d/read", e.a.ID), fmt.Sprintf(`{"last_read_id": %d}`, ids[1]), 200)
	for i, want := range map[int]bool{0: true, 1: true, 2: false} {
		if r := e.call("GET", fmt.Sprintf("/api/v1/messages/%d", ids[i]), "", 200)["read"]; r != want {
			t.Errorf("message %d read = %v, want %v", i, r, want)
		}
	}
	e.call("GET", "/api/v1/messages/999", "", 404)

	// Deleting needs the Origin of heraut (cookie session).
	resp := e.request("DELETE", fmt.Sprintf("/api/v1/messages/%d", ids[0]), "", map[string]string{"Origin": "https://evil.example"})
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-origin delete: %d", resp.StatusCode)
	}
	e.call("DELETE", fmt.Sprintf("/api/v1/messages/%d", ids[0]), "", 204)
	e.call("GET", fmt.Sprintf("/api/v1/messages/%d", ids[0]), "", 404)
	e.call("DELETE", fmt.Sprintf("/api/v1/messages/%d", ids[0]), "", 404)
}

func TestReadMarkersAPI(t *testing.T) {
	e := newEnv(t)
	first := e.message(e.a, "1").Message.ID
	e.message(e.a, "2")
	e.message(e.b, "3")

	st := e.call("PUT", fmt.Sprintf("/api/v1/channels/%d/read", e.a.ID), fmt.Sprintf(`{"last_read_id":%d}`, first), 200)
	if st["last_read_id"] != float64(first) || st["unread"] != float64(1) {
		t.Errorf("mark read = %v", st)
	}
	e.call("PUT", fmt.Sprintf("/api/v1/channels/%d/read", e.a.ID), `{}`, 400)
	e.call("PUT", "/api/v1/channels/999/read", `{"last_read_id":1}`, 404)

	all := e.call("POST", "/api/v1/read-all", "", 200)["channels"].([]any)
	if len(all) != 2 {
		t.Errorf("read-all = %v", all)
	}
	for _, c := range e.call("GET", "/api/v1/bootstrap", "", 200)["channels"].([]any) {
		if c.(map[string]any)["unread"] != float64(0) {
			t.Errorf("still unread after read-all: %v", c)
		}
	}
}

func TestEventsAPI(t *testing.T) {
	e := newEnv(t)
	seq0, _ := e.st.CurrentSeq(context.Background())
	e.message(e.a, "1")
	e.message(e.a, "2")

	body := e.call("GET", fmt.Sprintf("/api/v1/events?since=%d&limit=1", seq0), "", 200)
	events := body["events"].([]any)
	if len(events) != 1 || body["more"] != true || body["next"] != float64(seq0+1) {
		t.Fatalf("page = %v", body)
	}
	ev := events[0].(map[string]any)
	data := ev["data"].(map[string]any)["message"].(map[string]any)
	if ev["type"] != "message.created" || data["content"] != "1" {
		t.Errorf("event = %v", ev)
	}
	body = e.call("GET", fmt.Sprintf("/api/v1/events?since=%d", seq0+1), "", 200)
	if len(body["events"].([]any)) != 1 || body["more"] != false || body["next"] != float64(seq0+2) {
		t.Errorf("page 2 = %v", body)
	}
	if body := e.call("GET", fmt.Sprintf("/api/v1/events?since=%d", seq0+2), "", 200); len(body["events"].([]any)) != 0 {
		t.Errorf("up to date = %v", body)
	}

	gone := e.call("GET", "/api/v1/events?since=9999", "", 410)
	if gone["error"].(map[string]any)["code"] != "resync_required" {
		t.Errorf("ahead = %v", gone)
	}
	e.call("GET", "/api/v1/events", "", 400)
}

// --- SSE ---

type sseEvent struct{ id, typ, data string }

type stream struct {
	t      *testing.T
	resp   *http.Response
	events chan sseEvent
	pings  chan struct{}
	closed chan struct{}
}

func (e *env) openStream(header map[string]string, query string) *stream {
	e.t.Helper()
	resp := e.request("GET", "/api/v1/stream"+query, "", header)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
		e.t.Fatalf("stream: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	s := &stream{t: e.t, resp: resp, events: make(chan sseEvent, 100), pings: make(chan struct{}, 100), closed: make(chan struct{})}
	e.t.Cleanup(func() { resp.Body.Close() })
	go func() {
		defer close(s.closed)
		sc := bufio.NewScanner(resp.Body)
		var cur sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if cur.typ != "" {
					s.events <- cur
				}
				cur = sseEvent{}
			case line == ": ping":
				s.pings <- struct{}{}
			case strings.HasPrefix(line, "id: "):
				cur.id = line[4:]
			case strings.HasPrefix(line, "event: "):
				cur.typ = line[7:]
			case strings.HasPrefix(line, "data: "):
				cur.data = line[6:]
			}
		}
	}()
	// Every connection starts with the server's version.
	if ev := s.next(); ev.typ != "hello" || ev.id != "" || !strings.Contains(ev.data, `"version"`) {
		e.t.Fatalf("first event = %+v", ev)
	}
	return s
}

func (s *stream) next() sseEvent {
	s.t.Helper()
	select {
	case ev := <-s.events:
		return ev
	case <-time.After(3 * time.Second):
		s.t.Fatal("no event within 3 s")
		return sseEvent{}
	}
}

func (s *stream) waitClosed() {
	s.t.Helper()
	select {
	case <-s.closed:
	case <-time.After(3 * time.Second):
		s.t.Fatal("stream still open after 3 s")
	}
}

func TestStreamLive(t *testing.T) {
	e := newEnv(t)
	e.message(e.a, "before") // not replayed: no Last-Event-ID, no since
	s := e.openStream(nil, "")

	c := e.message(e.a, "live")
	ev := s.next()
	if ev.typ != "message.created" || ev.id != fmt.Sprint(c.Seq) || !strings.Contains(ev.data, `"content":"live"`) {
		t.Errorf("event = %+v", ev)
	}
	e.call("PUT", fmt.Sprintf("/api/v1/channels/%d/read", e.a.ID), fmt.Sprintf(`{"last_read_id":%d}`, c.Message.ID), 200)
	if ev := s.next(); ev.typ != "channel.read" || !strings.Contains(ev.data, `"unread":0`) {
		t.Errorf("event = %+v", ev)
	}

	select {
	case <-s.pings:
	case <-time.After(time.Second):
		t.Error("no heartbeat")
	}
}

func TestStreamFromIngestion(t *testing.T) {
	e := newEnv(t)
	g, _ := tokens.Generate("native")
	if _, err := e.st.CreateToken(context.Background(), store.NewToken{Name: "nas", Kind: "native", Prefix: g.Prefix,
		SecretHash: g.Hash, DefaultChannelID: e.b.ID}); err != nil {
		t.Fatal(err)
	}
	s := e.openStream(nil, "")

	req, _ := http.NewRequest("POST", e.srv.URL+"/api/v1/messages", strings.NewReader(`{"title":"Sauvegarde OK"}`))
	req.Header.Set("Authorization", "Bearer "+g.Plain)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 201 {
		t.Fatalf("ingest: %v %v", resp.StatusCode, err)
	}
	resp.Body.Close()
	if ev := s.next(); ev.typ != "message.created" || !strings.Contains(ev.data, "Sauvegarde OK") {
		t.Errorf("event = %+v", ev)
	}
}

func TestStreamResume(t *testing.T) {
	e := newEnv(t)
	first := e.message(e.a, "1")
	e.message(e.a, "2")
	e.message(e.a, "3")

	// What EventSource sends after a cut: everything after it, in order.
	s := e.openStream(map[string]string{"Last-Event-ID": fmt.Sprint(first.Seq)}, "")
	for _, want := range []string{`"content":"2"`, `"content":"3"`} {
		if ev := s.next(); !strings.Contains(ev.data, want) {
			t.Errorf("event = %+v, want %s", ev, want)
		}
	}
	// ?since= does the same, and Last-Event-ID wins over it.
	s2 := e.openStream(map[string]string{"Last-Event-ID": fmt.Sprint(first.Seq + 1)}, fmt.Sprintf("?since=%d", first.Seq))
	if ev := s2.next(); !strings.Contains(ev.data, `"content":"3"`) {
		t.Errorf("event = %+v", ev)
	}
}

func TestStreamResync(t *testing.T) {
	e := newEnv(t)
	cur, _ := e.st.CurrentSeq(context.Background())
	s := e.openStream(map[string]string{"Last-Event-ID": "9999"}, "")
	ev := s.next()
	if ev.typ != "resync_required" || ev.id != fmt.Sprint(cur) {
		t.Fatalf("event = %+v, want resync_required with id %d", ev, cur)
	}
	// The stream carries on from the current position.
	c := e.message(e.a, "after")
	if ev := s.next(); ev.typ != "message.created" || ev.id != fmt.Sprint(c.Seq) {
		t.Errorf("event = %+v", ev)
	}
}

func TestStreamClosesOnRevocation(t *testing.T) {
	e := newEnv(t)
	s := e.openStream(nil, "")
	if err := e.st.RevokeDevice(context.Background(), e.device.ID); err != nil {
		t.Fatal(err)
	}
	s.waitClosed()
}

func TestStreamClosesOnShutdown(t *testing.T) {
	e := newEnv(t)
	s := e.openStream(nil, "")
	e.hub.Close()
	s.waitClosed()
	if n := e.hub.Subscribers(); n != 0 {
		// The handler unsubscribes on its way out.
		time.Sleep(100 * time.Millisecond)
		if n = e.hub.Subscribers(); n != 0 {
			t.Errorf("subscribers left: %d", n)
		}
	}
}

func TestStreamBadPosition(t *testing.T) {
	e := newEnv(t)
	resp := e.request("GET", "/api/v1/stream?since=abc", "", nil)
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 400 || !bytes.Contains(body, []byte("invalid_request")) {
		t.Errorf("status %d: %s", resp.StatusCode, body)
	}
}

func TestChannelSettingsAPI(t *testing.T) {
	e := newEnv(t)
	a, b := fmt.Sprint(e.a.ID), fmt.Sprint(e.b.ID)
	if got := e.call("GET", "/api/v1/devices/current/channel-settings", "", 200); len(got) != 0 {
		t.Errorf("initial = %v", got)
	}
	got := e.call("PUT", "/api/v1/devices/current/channel-settings", `{"`+a+`":"mute","`+b+`":"silent"}`, 200)
	if got[a] != "mute" || got[b] != "silent" {
		t.Errorf("put = %v", got)
	}
	got = e.call("PUT", fmt.Sprintf("/api/v1/devices/%d/channel-settings", e.device.ID), `{"`+b+`":null}`, 200)
	if len(got) != 1 || got[a] != "mute" {
		t.Errorf("reset = %v", got)
	}
	boot := e.call("GET", "/api/v1/bootstrap", "", 200)
	if s, _ := boot["channel_settings"].(map[string]any); s[a] != "mute" {
		t.Errorf("bootstrap settings = %v", boot["channel_settings"])
	}
	e.call("PUT", "/api/v1/devices/current/channel-settings", `{"`+a+`":"loud"}`, 400)
	e.call("PUT", "/api/v1/devices/current/channel-settings", `{"x":"mute"}`, 400)
	e.call("PUT", "/api/v1/devices/current/channel-settings", `{"999":"mute"}`, 404)
	e.call("GET", "/api/v1/devices/999/channel-settings", "", 200) // no settings: empty
	e.call("PUT", "/api/v1/devices/999/channel-settings", `{"`+a+`":"mute"}`, 404)
}

// legacyGotifyToken adds a token of the gotify kind, which heraut no longer
// makes, as an older database may hold; it returns its secret.
func (e *env) legacyGotifyToken(channelID int64, rate int) string {
	e.t.Helper()
	db, err := sql.Open("sqlite", "file:"+e.dbPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	prefix := tokens.NewPrefix()
	secret := "gt_" + prefix + "_" + tokens.NewSecret("x")
	if _, err := db.Exec(`INSERT INTO ingest_tokens (name, kind, prefix, secret_hash, default_channel_id, rate_per_min, created_at)
		VALUES ('legacy', 'gotify', ?, ?, ?, ?, 0)`, prefix, tokens.Hash(secret), channelID, rate); err != nil {
		e.t.Fatal(err)
	}
	return secret
}
