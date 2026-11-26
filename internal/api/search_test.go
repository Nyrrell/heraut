package api_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/nyrrell/heraut/internal/store"
)

func TestSearchAPI(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	for _, nm := range []store.NewMessage{
		{ChannelID: e.a.ID, Priority: store.PriorityUrgent, Title: "Disque plein", Tone: store.ToneError, AuthorName: "nas"},
		{ChannelID: e.b.ID, Priority: store.PriorityNormal, Title: "Disque vérifié", AuthorName: "smartd"},
	} {
		if _, err := e.st.CreateMessage(ctx, nm); err != nil {
			t.Fatal(err)
		}
	}
	res := e.call("GET", "/api/v1/search?q=disque", "", 200)
	if r := res["results"].([]any); len(r) != 2 || res["more"] != false {
		t.Fatalf("search = %v", res)
	}
	res = e.call("GET", fmt.Sprintf("/api/v1/search?q=disque&channel=%d&tone=error&priority=urgent,normal&sender=NA", e.a.ID), "", 200)
	r := res["results"].([]any)
	if len(r) != 1 || r[0].(map[string]any)["message"].(map[string]any)["title"] != "Disque plein" || r[0].(map[string]any)["snippet"] == "" {
		t.Errorf("filtered = %v", res)
	}
	e.call("GET", "/api/v1/search", "", 400)
	e.call("GET", "/api/v1/search?tone=pink", "", 400)
	e.call("GET", "/api/v1/search?since=-1", "", 400)
	if s := e.call("GET", "/api/v1/search/senders", "", 200)["senders"].([]any); len(s) != 2 {
		t.Errorf("senders = %v", s)
	}
}
