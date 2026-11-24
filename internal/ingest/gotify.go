package ingest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/store"
)

// gotifyRequest is the body of Gotify's POST /message.
type gotifyRequest struct {
	Title    string                     `json:"title"`
	Message  string                     `json:"message"`
	Priority *flexInt                   `json:"priority"`
	Extras   map[string]json.RawMessage `json:"extras"`
}

// flexInt accepts 5 and "5": form values are strings, and some scripts
// quote the priority in JSON too.
type flexInt int

func (f *flexInt) UnmarshalJSON(b []byte) error {
	var n int
	if err := json.Unmarshal(b, &n); err == nil {
		*f = flexInt(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return fmt.Errorf("priority must be an integer")
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return fmt.Errorf("priority must be an integer")
	}
	*f = flexInt(n)
	return nil
}

// GotifyPriority maps Gotify's 0-10 scale: 0-3 silent, 4-7 normal,
// 8-10 urgent. Values out of range are clamped, as Gotify accepts any int.
func GotifyPriority(p int) string {
	switch {
	case p <= 3:
		return store.PrioritySilent
	case p <= 7:
		return store.PriorityNormal
	default:
		return store.PriorityUrgent
	}
}

// writeGotifyError writes Gotify's error format, which Gotify clients and
// scripts may parse.
func writeGotifyError(w http.ResponseWriter, e *apiError) {
	desc := e.message
	if e.field != "" {
		desc = e.field + ": " + desc
	}
	writeError(w, e, map[string]any{
		"error":            http.StatusText(e.status),
		"errorCode":        e.status,
		"errorDescription": desc,
	})
}

// gotifyToken looks in the three places Gotify accepts a token.
func gotifyToken(r *http.Request) string {
	if t := r.Header.Get("X-Gotify-Key"); t != "" {
		return strings.TrimSpace(t)
	}
	if t := r.URL.Query().Get("token"); t != "" {
		return t
	}
	return bearer(r)
}

// handleGotify serves POST /message with a JSON, urlencoded or multipart
// body, and answers like Gotify.
func (h *Handler) handleGotify(w http.ResponseWriter, r *http.Request) {
	tok, aerr := h.authenticate(r.Context(), "gotify", gotifyToken(r))
	if aerr != nil {
		writeGotifyError(w, aerr)
		return
	}
	limitBody(w, r)
	req, aerr := decodeGotify(r)
	if aerr != nil {
		writeGotifyError(w, aerr)
		return
	}

	sub, extras, verr := req.submission()
	if verr != nil {
		writeGotifyError(w, errInvalid(verr))
		return
	}
	created, ch, aerr := h.accept(r.Context(), tok, sub)
	if aerr != nil {
		writeGotifyError(w, aerr)
		return
	}
	priority := 5
	if req.Priority != nil {
		priority = int(*req.Priority)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":       created.Message.ID,
		"appid":    ch.ID,
		"message":  req.Message,
		"title":    req.Title,
		"priority": priority,
		"extras":   extras,
		"date":     created.Message.CreatedAt.UTC().Format(time.RFC3339Nano),
	})
}

func decodeGotify(r *http.Request) (gotifyRequest, *apiError) {
	var req gotifyRequest
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	switch mediaType {
	case "application/x-www-form-urlencoded", "multipart/form-data":
		var err error
		if mediaType == "multipart/form-data" {
			err = r.ParseMultipartForm(maxBody)
			if r.MultipartForm != nil {
				defer r.MultipartForm.RemoveAll()
			}
		} else {
			err = r.ParseForm()
		}
		if err != nil {
			return req, decodeError(err)
		}
		// r.PostForm holds the body only, never the query string (which
		// holds ?token=).
		req.Title = r.PostForm.Get("title")
		req.Message = r.PostForm.Get("message")
		if p := r.PostForm.Get("priority"); p != "" {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil {
				return req, errInvalid(invalid("priority", "must be an integer"))
			}
			fi := flexInt(n)
			req.Priority = &fi
		}
	default:
		// JSON, also when no Content-Type is sent.
		if aerr := decodeJSON(r, &req); aerr != nil {
			return req, aerr
		}
	}
	return req, nil
}

// submission translates the Gotify request. It returns the extras to
// echo back in the response.
func (req gotifyRequest) submission() (submission, map[string]json.RawMessage, *validationError) {
	sub := submission{title: req.Title, content: req.Message, contentFormat: store.FormatText}
	sub.priority = store.PriorityNormal
	if req.Priority != nil {
		sub.priority = GotifyPriority(int(*req.Priority))
	}

	extras := req.Extras
	if extras == nil {
		extras = map[string]json.RawMessage{}
	}
	stored := make(map[string]json.RawMessage, len(extras))
	for k, v := range extras {
		// heraut:: keys are instructions for heraut, not data to keep.
		if !strings.HasPrefix(k, "heraut::") {
			stored[k] = v
		}
	}

	if raw, ok := extras["client::display"]; ok {
		var display struct {
			ContentType string `json:"contentType"`
		}
		if err := json.Unmarshal(raw, &display); err != nil {
			return sub, nil, invalid("extras.client::display", "must be an object")
		}
		if display.ContentType == "text/markdown" {
			sub.contentFormat = store.FormatMarkdown
		}
	}
	bigImage := ""
	if raw, ok := extras["client::notification"]; ok {
		var notif struct {
			Click struct {
				URL string `json:"url"`
			} `json:"click"`
			BigImageURL string `json:"bigImageUrl"`
		}
		if err := json.Unmarshal(raw, &notif); err != nil {
			return sub, nil, invalid("extras.client::notification", "must be an object")
		}
		sub.clickURL = notif.Click.URL
		bigImage = notif.BigImageURL
		if notif.BigImageURL != "" {
			// The image becomes an embed, downloaded by heraut: the original
			// URL must not reach clients through the echoed extras.
			stored["client::notification"] = withoutKey(raw, "bigImageUrl")
			if string(stored["client::notification"]) == "{}" {
				delete(stored, "client::notification")
			}
		}
	}
	// Images of the Markdown content and bigImageUrl become image embeds.
	content, images := GotifyImages(sub.content, sub.contentFormat == store.FormatMarkdown, bigImage)
	sub.content = content
	for _, u := range images {
		sub.embeds = append(sub.embeds, Embed{Image: &EmbedMedia{URL: u}})
	}
	if raw, ok := extras["heraut::channel"]; ok {
		if err := json.Unmarshal(raw, &sub.channel); err != nil {
			return sub, nil, invalid("extras.heraut::channel", "must be a channel slug")
		}
	}
	if raw, ok := extras["heraut::tone"]; ok {
		if err := json.Unmarshal(raw, &sub.tone); err != nil {
			return sub, nil, invalid("extras.heraut::tone", "must be success, info, warning or error")
		}
	}
	if raw, ok := extras["heraut::sender"]; ok {
		if err := json.Unmarshal(raw, &sub.authorName); err != nil {
			return sub, nil, invalid("extras.heraut::sender", "must be a string")
		}
	}
	if raw, ok := extras["heraut::avatar"]; ok {
		if err := json.Unmarshal(raw, &sub.avatar); err != nil {
			return sub, nil, invalid("extras.heraut::avatar", "must be a string")
		}
	}
	if raw, ok := extras["heraut::embeds"]; ok {
		var embeds []Embed
		dec := json.NewDecoder(bytes.NewReader(raw))
		if err := dec.Decode(&embeds); err != nil {
			return sub, nil, invalid("extras.heraut::embeds", "%v", err)
		}
		// Embeds from the extension come first, the images last (dropped
		// past the limit).
		if room := maxEmbeds - len(embeds); len(sub.embeds) > room {
			sub.embeds = sub.embeds[:max(room, 0)]
		}
		sub.embeds = append(embeds, sub.embeds...)
	}

	b, err := json.Marshal(stored)
	if err != nil {
		return sub, nil, invalid("extras", "%v", err)
	}
	sub.extras = b
	return sub, extras, nil
}

// withoutKey removes a key from a JSON object.
func withoutKey(raw json.RawMessage, key string) json.RawMessage {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return raw
	}
	delete(m, key)
	b, err := json.Marshal(m)
	if err != nil {
		return raw
	}
	return b
}
