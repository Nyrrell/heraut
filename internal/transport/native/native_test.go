package native_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nyrrell/heraut/internal/auth"
	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/hub"
	"github.com/nyrrell/heraut/internal/logging"
	"github.com/nyrrell/heraut/internal/server"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/tokens"
)

type env struct {
	t    *testing.T
	dir  string // data directory
	st   *store.Store
	srv  *httptest.Server
	a, b store.Channel
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	u, _ := url.Parse("https://heraut.example.org")
	h := hub.New()
	dir := t.TempDir()
	handler := server.New(config.Config{PublicURL: u, DataDir: dir}, logging.New(io.Discard, slog.LevelInfo), st,
		server.WithHub(h), server.WithPingInterval(50*time.Millisecond))
	srv := httptest.NewServer(handler)
	t.Cleanup(func() { h.Close(); srv.Close() })
	e := &env{t: t, dir: dir, st: st, srv: srv}
	e.a, _ = st.CreateChannel(ctx, store.NewChannel{Slug: "a", Name: "Alpha"})
	e.b, _ = st.CreateChannel(ctx, store.NewChannel{Slug: "b", Name: "Beta", Position: 1})
	return e
}

func (e *env) post(path, body string) (int, map[string]any) {
	e.t.Helper()
	res, err := http.Post(e.srv.URL+path, "application/json", strings.NewReader(body))
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

// pair makes a code as the web client would and pairs with it.
func (e *env) pair() (deviceID int64, token string) {
	e.t.Helper()
	code, _, err := auth.CreatePairingCode(context.Background(), e.st, store.CodePairNative, "Téléphone")
	if err != nil {
		e.t.Fatal(err)
	}
	// Typed by hand: lower case and spaces are accepted.
	typed := strings.ToLower(code[:4] + " " + code[4:])
	status, out := e.post("/api/v1/native/pair", `{"code":"`+typed+`","model":"Pixel 8"}`)
	if status != http.StatusCreated {
		e.t.Fatalf("pair: %d %v", status, out)
	}
	if out["device_name"] != "Téléphone (Pixel 8)" || !strings.HasPrefix(out["token"].(string), "na_") {
		e.t.Fatalf("pair = %v", out)
	}
	return int64(out["device_id"].(float64)), out["token"].(string)
}

type sseEvent struct {
	id   int64
	name string
	data map[string]any
}

// stream opens the stream and returns its events, without the pings.
func (e *env) stream(token string, lastID string) (<-chan sseEvent, *http.Response) {
	e.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	e.t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, e.srv.URL+"/api/v1/native/stream", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	ch := make(chan sseEvent, 64)
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		close(ch)
		return ch, res
	}
	go func() {
		defer close(ch)
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		var ev sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if ev.name != "" {
					ch <- ev
				}
				ev = sseEvent{}
			case strings.HasPrefix(line, "id: "):
				ev.id, _ = strconv.ParseInt(line[4:], 10, 64)
			case strings.HasPrefix(line, "event: "):
				ev.name = line[7:]
			case strings.HasPrefix(line, "data: "):
				_ = json.Unmarshal([]byte(line[6:]), &ev.data)
			}
		}
	}()
	return ch, res
}

// next returns the next event other than pos.
func next(t *testing.T, ch <-chan sseEvent) sseEvent {
	t.Helper()
	timeout := time.After(3 * time.Second)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				t.Fatal("stream closed")
			}
			if ev.name != "pos" && ev.name != "ping" {
				return ev
			}
		case <-timeout:
			t.Fatal("no event")
		}
	}
}

func (e *env) message(ch store.Channel, priority, title string) int64 {
	e.t.Helper()
	c, err := e.st.CreateMessage(context.Background(), store.NewMessage{ChannelID: ch.ID, Priority: priority, Title: title, Content: "corps"})
	if err != nil {
		e.t.Fatal(err)
	}
	return c.Message.ID
}

func TestStream(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	dev, token := e.pair()
	if _, err := e.st.SetDeviceChannelModes(ctx, dev, map[int64]string{e.b.ID: store.ModeMute}); err != nil {
		t.Fatal(err)
	}
	events, _ := e.stream(token, "")

	e.message(e.b, store.PriorityUrgent, "muted channel") // not even urgent passes a mute
	id := e.message(e.a, store.PriorityNormal, "Sauvegarde")
	ev := next(t, events)
	if ev.name != "notify" || ev.data["t"] != "Sauvegarde" || ev.data["level"] != "normal" ||
		ev.data["url"] != "/c/a/m/"+strconv.FormatInt(id, 10) || ev.data["ch"] != "Alpha" || ev.data["unread"] != float64(1) {
		t.Fatalf("event = %+v", ev)
	}

	if _, err := e.st.MarkRead(ctx, e.a.ID, id, false); err != nil {
		t.Fatal(err)
	}
	ev = next(t, events)
	if ev.name != "dismiss" || ev.data["cid"] != float64(e.a.ID) || ev.data["up_to"] != float64(id) {
		t.Fatalf("read event = %+v", ev)
	}
	id2 := e.message(e.a, store.PrioritySilent, "Rapport")
	ev = next(t, events)
	if ev.name != "notify" || ev.data["level"] != "silent" {
		t.Fatalf("silent = %+v", ev)
	}
	last := ev.id
	if err := e.st.DeleteMessage(ctx, id2); err != nil {
		t.Fatal(err)
	}
	ev = next(t, events)
	if ev.name != "dismiss" || ev.data["mid"] != float64(id2) {
		t.Fatalf("delete event = %+v", ev)
	}

	// Reconnection: what came after Last-Event-ID is replayed.
	again, _ := e.stream(token, strconv.FormatInt(last, 10))
	if ev := next(t, again); ev.name != "dismiss" || ev.data["mid"] != float64(id2) {
		t.Fatalf("replay = %+v", ev)
	}

	// Unpaired by the app: the stream ends and the token is refused.
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/v1/native/unpair", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != http.StatusNoContent {
		t.Fatalf("unpair: %v %v", res, err)
	}
	res.Body.Close()
	if devs, _ := e.st.Devices(ctx); len(devs) != 1 || devs[0].ID != dev || devs[0].RevokedAt == nil {
		t.Errorf("devices after unpair = %+v", devs)
	}
	timeout := time.After(3 * time.Second)
	for closed := false; !closed; {
		select {
		case _, ok := <-events:
			closed = !ok
		case <-timeout:
			t.Fatal("stream still open after revocation")
		}
	}
	if _, res := e.stream(token, ""); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("revoked token: %d", res.StatusCode)
	}
}

func TestPairRefusals(t *testing.T) {
	e := newEnv(t)
	if status, _ := e.post("/api/v1/native/pair", `{"code":"AAAA-BBBB"}`); status != http.StatusUnauthorized {
		t.Errorf("unknown code: %d", status)
	}
	if status, _ := e.post("/api/v1/native/pair", `{}`); status != http.StatusBadRequest {
		t.Errorf("no code: %d", status)
	}
	// A login link's code does not pair the Android app.
	code, _, _ := auth.CreatePairingCode(context.Background(), e.st, store.CodeLoginLink, "x")
	if status, _ := e.post("/api/v1/native/pair", `{"code":"`+code+`"}`); status != http.StatusUnauthorized {
		t.Errorf("login link code: %d", status)
	}
	// Another kind of session cannot open the stream.
	tok := tokens.NewSecret("ss")
	if _, _, err := e.st.CreateDeviceSession(context.Background(), store.NewSession{DeviceName: "PC",
		DeviceKind: store.DeviceWeb, TokenHash: tokens.Hash(tok), Kind: store.SessionBearer}); err != nil {
		t.Fatal(err)
	}
	if _, res := e.stream(tok, ""); res.StatusCode != http.StatusForbidden {
		t.Errorf("web device: %d", res.StatusCode)
	}
}

func (e *env) get(path, token string) (*http.Response, []byte) {
	e.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res, body
}

func TestApp(t *testing.T) {
	e := newEnv(t)
	_, token := e.pair()
	if res, _ := e.get("/api/v1/native/app", token); res.StatusCode != http.StatusNotFound {
		t.Fatalf("no apk: %d", res.StatusCode)
	}

	// What the deployment puts there (a GitHub release of the tag).
	dir := filepath.Join(e.dir, "android")
	apk := []byte("PK fake apk")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "heraut.apk"), apk, 0o644)
	_ = os.WriteFile(filepath.Join(dir, "version.json"), []byte(`{"version_code":100200,"version_name":"0.2.0",
		"sha256":"`+strings.Repeat("a", 64)+`","size":11}`), 0o644)

	res, body := e.get("/api/v1/native/app", token)
	var v map[string]any
	_ = json.Unmarshal(body, &v)
	if res.StatusCode != 200 || v["version_code"] != float64(100200) || v["url"] != "/api/v1/native/app.apk" {
		t.Fatalf("app = %d %s", res.StatusCode, body)
	}
	res, body = e.get("/api/v1/native/app.apk", token)
	if res.StatusCode != 200 || string(body) != string(apk) ||
		res.Header.Get("Content-Type") != "application/vnd.android.package-archive" {
		t.Fatalf("apk = %d %q %v", res.StatusCode, body, res.Header)
	}
	if res, _ := e.get("/api/v1/native/app.apk", "nope"); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("apk without session: %d", res.StatusCode)
	}

	// The stream announces the version at connection.
	events, _ := e.stream(token, "")
	if ev := next(t, events); ev.name != "app" || ev.data["version_code"] != float64(100200) {
		t.Fatalf("app event = %+v", ev)
	}

	// A size that does not match (copy in progress): not offered.
	_ = os.WriteFile(filepath.Join(dir, "heraut.apk"), apk[:5], 0o644)
	if res, _ := e.get("/api/v1/native/app", token); res.StatusCode != http.StatusNotFound {
		t.Errorf("truncated apk: %d", res.StatusCode)
	}
}

// webSession asks for the WebView's session cookie.
func (e *env) webSession(token string) (int, map[string]any) {
	e.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/v1/native/web-session", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

// bootstrapAs calls the web client's bootstrap with a session cookie and
// returns the status and the device it runs as.
func (e *env) bootstrapAs(name, value string) (int, int64) {
	e.t.Helper()
	req, _ := http.NewRequest(http.MethodGet, e.srv.URL+"/api/v1/bootstrap", nil)
	req.AddCookie(&http.Cookie{Name: name, Value: value})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct {
		Device struct {
			ID int64 `json:"id"`
		} `json:"device"`
	}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out.Device.ID
}

func TestWebSession(t *testing.T) {
	e := newEnv(t)
	id, token := e.pair()

	status, c := e.webSession(token)
	if status != http.StatusCreated || c["name"] != "__Host-heraut_session" || c["max_age"].(float64) <= 0 {
		t.Fatalf("web session = %d %v", status, c)
	}
	name, first := c["name"].(string), c["value"].(string)
	// The web client runs as the paired device, not as a new one.
	if status, dev := e.bootstrapAs(name, first); status != http.StatusOK || dev != id {
		t.Fatalf("bootstrap with the cookie = %d, device %d (want %d)", status, dev, id)
	}
	devices, _ := e.st.Devices(context.Background())
	if len(devices) != 1 {
		t.Errorf("%d devices, want 1", len(devices))
	}

	// A new session replaces the previous one.
	_, c = e.webSession(token)
	second := c["value"].(string)
	if status, _ := e.bootstrapAs(name, first); status != http.StatusUnauthorized {
		t.Errorf("replaced cookie: %d", status)
	}
	if status, _ := e.bootstrapAs(name, second); status != http.StatusOK {
		t.Errorf("new cookie: %d", status)
	}

	// The cookie session cannot ask for another one (only the app's token).
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/v1/native/web-session", nil)
	req.AddCookie(&http.Cookie{Name: name, Value: second})
	req.Header.Set("Origin", "https://heraut.example.org")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("web-session with the cookie: %d", res.StatusCode)
	}

	// Unpairing closes the WebView's session too.
	if status, _ := e.unpair(token); status != http.StatusNoContent {
		t.Fatalf("unpair: %d", status)
	}
	if status, _ := e.bootstrapAs(name, second); status != http.StatusUnauthorized {
		t.Errorf("cookie after unpair: %d", status)
	}
	if status, _ := e.webSession(token); status != http.StatusUnauthorized {
		t.Errorf("web-session after unpair: %d", status)
	}
}

func (e *env) unpair(token string) (int, map[string]any) {
	e.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/v1/native/unpair", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode, nil
}
