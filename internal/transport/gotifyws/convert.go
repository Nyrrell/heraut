package gotifyws

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/delivery"
	"github.com/nyrrell/heraut/internal/ingest"
	"github.com/nyrrell/heraut/internal/store"
)

// gotifyMessage is Gotify's Message model. id, appid, message and date are
// required by the app; priority is always set because the app reads a
// missing priority as 0 (minimum importance).
type gotifyMessage struct {
	ID       int64          `json:"id"`
	AppID    int64          `json:"appid"`
	Message  string         `json:"message"`
	Title    string         `json:"title"`
	Priority int            `json:"priority"`
	Extras   map[string]any `json:"extras,omitempty"`
	Date     string         `json:"date"`
}

// gotifyPriority maps a level to the Gotify app's notification channels:
// 1-3 low importance (no sound), 4-7 default, 8+ high.
func gotifyPriority(level delivery.Level) int {
	switch level {
	case delivery.Silent:
		return 2
	case delivery.Urgent:
		return 8
	}
	return 5
}

// toGotify converts a message. level is the message priority for the REST
// API, or the level computed for the device on the WebSocket. imageURL
// makes image URLs loadable by the app.
func toGotify(m store.Message, appID int64, level delivery.Level, imageURL func(string) string) gotifyMessage {
	var embeds []ingest.Embed
	_ = json.Unmarshal(m.Embeds, &embeds) // stored embeds are valid JSON
	for i := range embeds {
		if img := embeds[i].Image; img != nil {
			if img.URL == "" { // could not be downloaded
				embeds[i].Image = nil
			} else {
				img.URL = imageURL(img.URL)
			}
		}
	}

	title := m.Title
	text := m.Content
	markdown := m.ContentFormat == store.FormatMarkdown
	if len(embeds) > 0 {
		// The notification needs a title: borrow the first embed's.
		skipTitle := false
		if title == "" && embeds[0].Title != "" {
			title, skipTitle = embeds[0].Title, true
		}
		if !markdown {
			text = escapeMarkdown(text)
			markdown = true
		}
		text = joinNonEmpty("\n\n", text, embedsMarkdown(embeds, skipTitle))
	}

	extras := map[string]any{}
	_ = json.Unmarshal(m.Extras, &extras) // original Gotify extras, if any
	if markdown {
		extras["client::display"] = map[string]any{"contentType": "text/markdown"}
	}
	notif, _ := extras["client::notification"].(map[string]any)
	if notif == nil {
		// Also replaces a malformed value: the app crashes on a scalar here.
		notif = map[string]any{}
	}
	if m.ClickURL != "" {
		if _, ok := notif["click"].(map[string]any); !ok {
			notif["click"] = map[string]any{"url": m.ClickURL}
		}
	}
	if _, ok := notif["bigImageUrl"]; !ok {
		for _, e := range embeds {
			if e.Image != nil {
				notif["bigImageUrl"] = e.Image.URL
				break
			}
		}
	}
	if len(notif) > 0 {
		extras["client::notification"] = notif
	} else {
		delete(extras, "client::notification")
	}

	return gotifyMessage{
		ID: m.ID, AppID: appID, Message: text, Title: title,
		Priority: gotifyPriority(level), Extras: extras,
		Date: m.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
}

// embedsMarkdown renders embeds as Markdown for the Gotify app, which has
// no notion of embeds.
func embedsMarkdown(embeds []ingest.Embed, skipFirstTitle bool) string {
	var parts []string
	for i, e := range embeds {
		var lines []string
		if e.Author != nil {
			lines = append(lines, "_"+escapeMarkdown(e.Author.Name)+"_")
		}
		if e.Title != "" && !(i == 0 && skipFirstTitle) {
			if e.URL != "" {
				lines = append(lines, "**["+escapeMarkdown(e.Title)+"]("+e.URL+")**")
			} else {
				lines = append(lines, "**"+escapeMarkdown(e.Title)+"**")
			}
		}
		if e.Description != "" {
			lines = append(lines, e.Description) // already Markdown
		}
		for _, f := range e.Fields {
			lines = append(lines, "**"+escapeMarkdown(f.Name)+"** : "+f.Value)
		}
		if e.Image != nil {
			lines = append(lines, "![]("+e.Image.URL+")")
		}
		var footer []string
		if e.Footer != nil {
			footer = append(footer, escapeMarkdown(e.Footer.Text))
		}
		if e.Timestamp != "" {
			if ts, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil {
				footer = append(footer, ts.UTC().Format("2006-01-02 15:04 UTC"))
			}
		}
		if len(footer) > 0 {
			lines = append(lines, "_"+strings.Join(footer, " · ")+"_")
		}
		parts = append(parts, strings.Join(lines, "  \n"))
	}
	return strings.Join(parts, "\n\n---\n\n")
}

var markdownEscaper = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`,
	"#", `\#`, "|", `\|`, "<", `\<`, ">", `\>`, "~", `\~`,
)

// escapeMarkdown makes plain text safe to embed in Markdown.
func escapeMarkdown(s string) string {
	return markdownEscaper.Replace(s)
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}
