package delivery

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/nyrrell/heraut/internal/store"
)

func TestPayloadOutage(t *testing.T) {
	d := int64(12 * 60_000)
	m := store.Message{ID: 3, Title: "NAS", Content: "joignable", Embeds: json.RawMessage("[]"), OutageMs: &d, Replaces: []int64{1, 2}}
	b, err := BuildPayload(m, store.Channel{ID: 1, Name: "Infra", Slug: "infra"}, Normal, 0, store.PayloadContent)
	if err != nil {
		t.Fatal(err)
	}
	var p Payload
	_ = json.Unmarshal(b, &p)
	// The device writes "Recovered after 12 min" in its own language.
	if p.Body != "joignable" || p.OutageMs == nil || *p.OutageMs != d || len(p.Replaces) != 2 {
		t.Errorf("payload = %+v", p)
	}
}

func TestPayloadActions(t *testing.T) {
	done := int64(1)
	m := store.Message{ID: 7, Title: "Portail", Actions: []store.ActionView{
		{Label: "Fermer", Type: store.ActionTypeHTTP, Confirm: true},
		{Label: "Allumer", Type: store.ActionTypeHTTP, DoneAt: &done},
		{Label: "Caméra", Type: store.ActionTypeView, URL: "https://cam.lan/"},
	}}
	ch := store.Channel{ID: 1, Slug: "maison", Name: "Maison"}
	web, _ := BuildPayload(m, ch, Normal, 1, store.PayloadContent)
	if strings.Contains(string(web), `"ac"`) {
		t.Errorf("web push payload has the buttons: %s", web)
	}
	native, _ := BuildNativePayload(m, ch, Normal, 1)
	var p Payload
	_ = json.Unmarshal(native, &p)
	want := []PayloadAction{{Index: 0, Label: "Fermer", Type: "http", Confirm: true}, {Index: 2, Label: "Caméra", Type: "view", URL: "https://cam.lan/"}}
	if !reflect.DeepEqual(p.Actions, want) {
		t.Errorf("native actions = %+v", p.Actions)
	}
}
