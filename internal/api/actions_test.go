package api_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nyrrell/heraut/internal/config"
	"github.com/nyrrell/heraut/internal/lang"
	"github.com/nyrrell/heraut/internal/store"
)

func TestActions(t *testing.T) {
	var calls atomic.Int32
	var gotBody, gotMethod, gotAuth string
	ha := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		b, _ := io.ReadAll(r.Body)
		gotBody, gotMethod, gotAuth = string(b), r.Method, r.Header.Get("Authorization")
		if strings.HasSuffix(r.URL.Path, "/fail") {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer ha.Close()
	hu, _ := url.Parse(ha.URL)
	e := newEnvConfig(t, nil, func(c *config.Config) { c.ActionHosts = []string{hu.Host}; c.Language = lang.FR })
	ctx := context.Background()

	c, err := e.st.CreateMessage(ctx, store.NewMessage{ChannelID: e.a.ID, Priority: store.PriorityNormal,
		Title: "Portail ouvert", Tone: store.ToneWarning, Actions: []store.Action{
			{Label: "Fermer", Type: store.ActionTypeHTTP, URL: ha.URL + "/api/webhook/secret-id", Method: "POST",
				Headers: map[string]string{"Authorization": "Bearer x"}, Body: `{"a":1}`},
			{Label: "Échoue", Type: store.ActionTypeHTTP, URL: ha.URL + "/fail", Method: "POST"},
			{Label: "Caméra", Type: store.ActionTypeView, URL: "https://cam.example.org/"},
		}})
	if err != nil {
		t.Fatal(err)
	}
	id := c.Message.ID
	if _, err := e.st.MarkRead(ctx, e.a.ID, id, false); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/messages/" + itoa(id) + "/actions/"

	// The clients never see what an http action calls.
	page := e.request(http.MethodGet, "/api/v1/channels/"+itoa(e.a.ID)+"/messages", "", nil)
	raw, _ := io.ReadAll(page.Body)
	page.Body.Close()
	if strings.Contains(string(raw), "secret-id") || strings.Contains(string(raw), "Bearer x") {
		t.Errorf("action target sent to the client: %s", raw)
	}
	if !strings.Contains(string(raw), "cam.example.org") {
		t.Errorf("view action link missing: %s", raw)
	}

	res := e.call(http.MethodPost, path+"0", "", http.StatusOK)
	if a := res["action"].(map[string]any); a["done_at"] == nil || a["error"] != nil {
		t.Errorf("run: %v", res)
	}
	if gotMethod != "POST" || gotBody != `{"a":1}` || gotAuth != "Bearer x" {
		t.Errorf("call: %s %q %q", gotMethod, gotBody, gotAuth)
	}
	// Done: greyed, not again.
	e.call(http.MethodPost, path+"0", "", http.StatusConflict)

	// The follow-up: in the message's thread, which it supersedes and
	// resolves, without notification, read as the channel was.
	orig, _ := e.st.MessageByID(ctx, id)
	if orig.ThreadKey != "action-"+itoa(id) || orig.SupersededBy == nil {
		t.Fatalf("original: %+v", orig)
	}
	f, _ := e.st.MessageByID(ctx, *orig.SupersededBy)
	if f.Title != "Fait : Fermer" || f.Tone != store.ToneSuccess || f.Priority != store.PriorityNormal || f.OutageMs == nil {
		t.Errorf("follow-up: %+v", f)
	}
	if n, _ := e.st.Unread(ctx, e.a.ID); n != 0 {
		t.Errorf("follow-up left %d unread", n)
	}
	events, _ := e.st.EventsSince(ctx, 0, 1000)
	quiet := false
	for _, ev := range events {
		if ev.Type == store.EventMessageCreated && strings.Contains(string(ev.Payload), `"quiet":true`) {
			quiet = true
		}
	}
	if !quiet {
		t.Error("follow-up event not quiet")
	}

	// A failure is kept, and can be tried again.
	res = e.call(http.MethodPost, path+"1", "", http.StatusOK)
	if a := res["action"].(map[string]any); a["error"] != "HTTP 500" || a["done_at"] != nil {
		t.Errorf("failure: %v", res)
	}
	e.call(http.MethodPost, path+"1", "", http.StatusOK)
	if calls.Load() != 3 {
		t.Errorf("%d calls", calls.Load())
	}
	// A view action is the client's; an unknown one is not found.
	e.call(http.MethodPost, path+"2", "", http.StatusBadRequest)
	e.call(http.MethodPost, path+"3", "", http.StatusNotFound)

	// The event carries the button's new state.
	found := false
	for _, ev := range events {
		var p struct {
			Index  int              `json:"index"`
			Action store.ActionView `json:"action"`
		}
		if ev.Type == store.EventMessageAction && json.Unmarshal(ev.Payload, &p) == nil && p.Index == 0 && p.Action.DoneAt != nil {
			found = true
		}
	}
	if !found {
		t.Error("no message.action event")
	}
}

func TestActionsDisabled(t *testing.T) {
	e := newEnv(t)
	c, err := e.st.CreateMessage(context.Background(), store.NewMessage{ChannelID: e.a.ID, Priority: store.PriorityNormal,
		Title: "x", Actions: []store.Action{{Label: "Go", Type: store.ActionTypeHTTP, URL: "http://ha.lan/x"}}})
	if err != nil {
		t.Fatal(err)
	}
	e.call(http.MethodPost, "/api/v1/messages/"+itoa(c.Message.ID)+"/actions/0", "", http.StatusServiceUnavailable)
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
