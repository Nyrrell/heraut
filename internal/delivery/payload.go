package delivery

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nyrrell/heraut/internal/store"
)

// BodyMax is the length of the notification text in a push, in
// characters: the push service sees the size (padding hides the rest).
const BodyMax = 200

// Payload is the versioned content of a push (kept in sync with web/src/lib/notify.ts).
// In signal mode only v, mid, cid and level are set: the service worker
// fetches the message.
type Payload struct {
	V       int    `json:"v"`
	Message int64  `json:"mid,omitempty"`
	Channel int64  `json:"cid,omitempty"`
	Level   Level  `json:"level"`
	Name    string `json:"ch,omitempty"`
	Title   string `json:"t,omitempty"`
	Body    string `json:"b,omitempty"`
	URL     string `json:"url,omitempty"`
	Unread  int    `json:"unread,omitempty"`
	TS      int64  `json:"ts,omitempty"`
	Test    bool   `json:"test,omitempty"`
	// OutageMs: how long the alert this message resolves lasted. The
	// device writes "Recovered after …" in its own language (content mode;
	// in signal mode it reads it from the message).
	OutageMs *int64 `json:"om,omitempty"`
	// Replaces: the messages this one superseded (same thread), whose
	// notifications the device removes. Ids only, sent in signal mode too.
	Replaces []int64 `json:"rp,omitempty"`
	// Actions: the message's buttons, for the notification of the Android
	// app (BuildNativePayload): index, label, and whether it asks first
	// (then the app opens). Not in Web Push: browsers do not show them.
	Actions []PayloadAction `json:"ac,omitempty"`
	// Dismiss: the messages of the channel up to Message were read or
	// dealt with elsewhere; the browser closes the channel's notification
	// if it shows one of them (DismissPayload).
	Dismiss bool `json:"dis,omitempty"`
}

// PayloadAction is a button of a notification.
type PayloadAction struct {
	Index   int    `json:"i"`
	Label   string `json:"l"`
	Type    string `json:"ty"`
	URL     string `json:"u,omitempty"` // a view action's link
	Confirm bool   `json:"c,omitempty"`
}

// MessageURL is the stable deep link of a message.
func MessageURL(slug string, id int64) string { return fmt.Sprintf("/c/%s/m/%d", slug, id) }

// BuildPayload makes the push payload of a message.
func BuildPayload(m store.Message, ch store.Channel, level Level, unread int, mode string) ([]byte, error) {
	return json.Marshal(payload(m, ch, level, unread, mode))
}

// BuildNativePayload is BuildPayload for the Android app, which shows the
// buttons not yet done on the notification.
func BuildNativePayload(m store.Message, ch store.Channel, level Level, unread int) ([]byte, error) {
	p := payload(m, ch, level, unread, store.PayloadContent)
	for i, a := range m.Actions {
		if a.DoneAt == nil {
			p.Actions = append(p.Actions, PayloadAction{Index: i, Label: a.Label, Type: a.Type, URL: a.URL, Confirm: a.Confirm})
		}
	}
	return json.Marshal(p)
}

func payload(m store.Message, ch store.Channel, level Level, unread int, mode string) Payload {
	p := Payload{V: 1, Message: m.ID, Channel: ch.ID, Level: level, Replaces: m.Replaces}
	if mode != store.PayloadSignal {
		title, body := summary(m)
		p.Name, p.Title, p.Body = ch.Name, title, truncate(body, BodyMax)
		p.URL, p.Unread, p.TS = MessageURL(ch.Slug, m.ID), unread, m.CreatedAtMs
		p.OutageMs = m.OutageMs
	}
	return p
}

// summary picks a title and a text for the notification: the message's
// own, else its first embed's.
func summary(m store.Message) (title, body string) {
	title, body = m.Title, m.Content
	var embeds []struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal(m.Embeds, &embeds)
	if len(embeds) > 0 {
		if title == "" {
			title = embeds[0].Title
		}
		if body == "" {
			body = embeds[0].Description
		}
	}
	if title == "" {
		title = m.AuthorName
	}
	// Keep the lines, not the blank ones nor runs of spaces.
	var lines []string
	for l := range strings.SplitSeq(body, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines = append(lines, l)
		}
	}
	return title, strings.Join(lines, "\n")
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// DismissPayload is the payload of a dismiss delivery: close the
// notification of channelID if it shows upTo or an older message.
func DismissPayload(channelID, upTo int64) ([]byte, error) {
	return json.Marshal(Payload{V: 1, Message: upTo, Channel: channelID, Level: Silent, Dismiss: true})
}

// TestPayload is the payload of a test notification.
func TestPayload(now time.Time) ([]byte, error) {
	return json.Marshal(Payload{V: 1, Level: Normal, Test: true, Name: "Héraut", Title: "Notification de test",
		Body: "Les notifications fonctionnent sur cet appareil.", URL: "/settings/notifications", TS: now.UnixMilli()})
}
