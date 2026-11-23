package api_test

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/api"
	"github.com/nyrrell/heraut/internal/delivery"
	"github.com/nyrrell/heraut/internal/logging"
	"github.com/nyrrell/heraut/internal/server"
	"github.com/nyrrell/heraut/internal/store"
	"github.com/nyrrell/heraut/internal/transport/webpush"
)

func newPushEnv(t *testing.T) (*env, *api.Push) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	v, _ := webpush.NewVAPID(key, "")
	push := &api.Push{Sender: webpush.NewSender(v, webpush.SenderOptions{}), Presence: delivery.NewPresence()}
	e := newEnvStore(t, func(st *store.Store) []server.Option {
		push.Worker = delivery.NewWorker(st, logging.New(io.Discard, slog.LevelInfo), push.Presence)
		return []server.Option{server.WithPush(push)}
	})
	return e, push
}

func subscription(t *testing.T, endpoint string) string {
	t.Helper()
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	rand.Read(auth)
	enc := base64.RawURLEncoding.EncodeToString
	return fmt.Sprintf(`{"endpoint":%q,"expirationTime":null,"keys":{"p256dh":%q,"auth":%q}}`,
		endpoint, enc(ua.PublicKey().Bytes()), enc(auth))
}

func TestPushRoutes(t *testing.T) {
	e, push := newPushEnv(t)
	if k := e.call("GET", "/api/v1/push/vapid", "", 200)["public_key"].(string); k != push.Sender.VAPID().PublicKey() {
		t.Errorf("public key = %q", k)
	}

	body := `{"kind":"webpush","config":` + subscription(t, "https://fcm.googleapis.com/fcm/send/abc") + `}`
	tr := e.call("POST", "/api/v1/devices/current/transports", body, 201)["transport"].(map[string]any)
	if tr["kind"] != "webpush" || tr["payload_mode"] != "content" || tr["enabled"] != true {
		t.Errorf("transport = %v", tr)
	}
	id := int64(tr["id"].(float64))

	resp := e.request("GET", "/api/v1/devices/current/transports", "", nil)
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if strings.Contains(string(raw), "fcm.googleapis") || strings.Contains(string(raw), "p256dh") {
		t.Errorf("subscription leaked: %s", raw)
	}

	// Subscribing again (same endpoint) replaces it.
	tr2 := e.call("POST", "/api/v1/devices/current/transports", body, 201)["transport"].(map[string]any)
	if trs, _ := e.st.DeviceTransports(context.Background(), e.device.ID); len(trs) != 1 || trs[0].ID != int64(tr2["id"].(float64)) {
		t.Errorf("transports after resubscribe: %+v", trs)
	}
	id = int64(tr2["id"].(float64))
	_ = id

	for _, bad := range []string{
		`{"kind":"webpush","config":` + subscription(t, "http://push.example/x") + `}`,
		`{"kind":"webpush","config":` + subscription(t, "https://192.168.1.10/x") + `}`,
		`{"kind":"webpush","config":{"endpoint":"https://push.example/x","keys":{"p256dh":"AAAA","auth":"AAAA"}}}`,
		`{"kind":"gotify_ws","config":` + subscription(t, "https://push.example/x") + `}`,
		`{"kind":"webpush","config":{"endpoint":"https://push.example/x","payload_mode":"loud"}}`,
	} {
		e.call("POST", "/api/v1/devices/current/transports", bad, 400)
	}

	path := fmt.Sprintf("/api/v1/devices/current/transports/%d", id)
	if got := e.call("PATCH", path, `{"payload_mode":"signal"}`, 200)["transport"].(map[string]any); got["payload_mode"] != "signal" {
		t.Errorf("patched = %v", got)
	}
	e.call("PATCH", path, `{"payload_mode":"loud"}`, 400)
	e.call("PATCH", "/api/v1/devices/current/transports/999", `{"enabled":false}`, 404)

	e.call("POST", "/api/v1/presence", `{"visible":true}`, 204)
	if !push.Presence.Visible(e.device.ID) {
		t.Error("presence not recorded")
	}
	e.call("POST", "/api/v1/presence", `{"visible":false}`, 204)
	if push.Presence.Visible(e.device.ID) {
		t.Error("presence not cleared")
	}

	e.call("DELETE", path, "", 204)
	e.call("DELETE", path, "", 404)

	// Logging out removes the browser's subscription.
	e.call("POST", "/api/v1/devices/current/transports", body, 201)
	e.call("POST", "/api/v1/auth/logout", "", 204)
	if trs, _ := e.st.DeviceTransports(context.Background(), e.device.ID); len(trs) != 0 {
		t.Errorf("transports after logout: %+v", trs)
	}
}

func TestPushDisabled(t *testing.T) {
	e := newEnv(t)
	e.call("GET", "/api/v1/push/vapid", "", 404)
	e.call("POST", "/api/v1/presence", `{"visible":true}`, 204)
}
