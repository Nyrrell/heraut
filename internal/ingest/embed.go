package ingest

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nyrrell/heraut/internal/store"
)

// Discord limits, kept as is so that a payload valid for Discord is valid
// here, and the reverse.
const (
	maxEmbeds           = 10
	maxEmbedTotal       = 6000
	maxEmbedTitle       = 256
	maxEmbedDescription = 4096
	maxEmbedFields      = 25
	maxFieldName        = 256
	maxFieldValue       = 1024
	maxFooterText       = 2048
	maxAuthorName       = 256
	maxURL              = 2048
)

// Embed is the supported subset of a Discord embed. Unknown fields are
// ignored when decoding, and left out when the embed is stored.
type Embed struct {
	Title       string       `json:"title,omitempty"`
	URL         string       `json:"url,omitempty"`
	Description string       `json:"description,omitempty"`
	Color       *Color       `json:"color,omitempty"`
	Timestamp   string       `json:"timestamp,omitempty"`
	Author      *EmbedAuthor `json:"author,omitempty"`
	Footer      *EmbedFooter `json:"footer,omitempty"`
	Image       *EmbedMedia  `json:"image,omitempty"`
	Thumbnail   *EmbedMedia  `json:"thumbnail,omitempty"`
	Fields      []EmbedField `json:"fields,omitempty"`
}

type EmbedAuthor struct {
	Name    string `json:"name"`
	URL     string `json:"url,omitempty"`
	IconURL string `json:"icon_url,omitempty"`
}

type EmbedFooter struct {
	Text    string `json:"text"`
	IconURL string `json:"icon_url,omitempty"`
}

type EmbedMedia struct {
	URL string `json:"url"`
	// Unavailable is set by heraut when the image could not be downloaded
	// (the URL is then empty): clients show a placeholder.
	Unavailable bool `json:"unavailable,omitempty"`
}

type EmbedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

// Color is 0xRRGGBB. It is decoded from a number (Discord) or from a
// "#RRGGBB" string (heraut extension), and always encoded as a number.
type Color int

func (c *Color) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		v, err := store.ParseColor(s)
		if err != nil {
			return invalid("", "color %q must be #RRGGBB", s)
		}
		*c = Color(v)
		return nil
	}
	var n int64
	if err := json.Unmarshal(b, &n); err != nil || n < 0 || n > 0xFFFFFF {
		return invalid("", "color must be an integer from 0 to 16777215 or \"#RRGGBB\"")
	}
	*c = Color(n)
	return nil
}

// validationError points at the invalid part of a request. format and
// args are the message before formatting: the preview translates them
// (french.go).
type validationError struct {
	field   string
	message string
	format  string
	args    []any
}

func (e *validationError) Error() string {
	if e.field == "" {
		return e.message
	}
	return e.field + ": " + e.message
}

func invalid(field, format string, args ...any) *validationError {
	return &validationError{field: field, message: fmt.Sprintf(format, args...), format: format, args: args}
}

func runes(s string) int { return utf8.RuneCountInString(s) }

func checkLen(field, value string, max int) *validationError {
	if n := runes(value); n > max {
		return invalid(field, "is %d characters long, the limit is %d", n, max)
	}
	return nil
}

// checkURL accepts absolute http and https URLs only: anything else
// (javascript:, data:, relative paths) would be unsafe once rendered.
func checkURL(field, raw string) *validationError {
	if raw == "" {
		return nil
	}
	if len(raw) > maxURL {
		return invalid(field, "URL is longer than %d bytes", maxURL)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return invalid(field, "must be an absolute http or https URL")
	}
	return nil
}

// normalizeEmbeds checks the embeds against Discord's limits, normalizes
// them (trimmed text, UTC timestamps) and returns their stored JSON form.
func normalizeEmbeds(embeds []Embed) (json.RawMessage, *validationError) {
	if len(embeds) > maxEmbeds {
		return nil, invalid("embeds", "has %d embeds, the limit is %d", len(embeds), maxEmbeds)
	}
	total := 0
	for i := range embeds {
		e := &embeds[i]
		n, err := normalizeEmbed(fmt.Sprintf("embeds[%d]", i), e)
		if err != nil {
			return nil, err
		}
		total += n
	}
	if total > maxEmbedTotal {
		return nil, invalid("embeds", "contain %d characters in total, the limit is %d", total, maxEmbedTotal)
	}
	if embeds == nil {
		embeds = []Embed{}
	}
	b, err := json.Marshal(embeds)
	if err != nil {
		return nil, invalid("embeds", "%v", err)
	}
	return b, nil
}

// normalizeEmbed returns the number of characters that count towards the
// 6000 total.
func normalizeEmbed(path string, e *Embed) (int, *validationError) {
	e.Title = strings.TrimSpace(e.Title)
	e.Description = strings.TrimSpace(e.Description)
	checks := []*validationError{
		checkLen(path+".title", e.Title, maxEmbedTitle),
		checkLen(path+".description", e.Description, maxEmbedDescription),
		checkURL(path+".url", e.URL),
	}
	total := runes(e.Title) + runes(e.Description)

	if e.Timestamp != "" {
		ts, err := time.Parse(time.RFC3339Nano, e.Timestamp)
		if err != nil {
			return 0, invalid(path+".timestamp", "must be an ISO 8601 date with a time zone, e.g. 2026-11-21T03:02:00Z")
		}
		e.Timestamp = ts.UTC().Format(time.RFC3339Nano)
	}
	if a := e.Author; a != nil {
		a.Name = strings.TrimSpace(a.Name)
		if a.Name == "" {
			return 0, invalid(path+".author.name", "is required")
		}
		checks = append(checks,
			checkLen(path+".author.name", a.Name, maxAuthorName),
			checkURL(path+".author.url", a.URL),
			checkURL(path+".author.icon_url", a.IconURL))
		total += runes(a.Name)
	}
	if f := e.Footer; f != nil {
		f.Text = strings.TrimSpace(f.Text)
		if f.Text == "" {
			return 0, invalid(path+".footer.text", "is required")
		}
		checks = append(checks,
			checkLen(path+".footer.text", f.Text, maxFooterText),
			checkURL(path+".footer.icon_url", f.IconURL))
		total += runes(f.Text)
	}
	for _, media := range []struct {
		name string
		m    *EmbedMedia
	}{{"image", e.Image}, {"thumbnail", e.Thumbnail}} {
		name, m := media.name, media.m
		if m == nil {
			continue
		}
		if m.URL == "" {
			return 0, invalid(path+"."+name+".url", "is required")
		}
		checks = append(checks, checkURL(path+"."+name+".url", m.URL))
	}
	if len(e.Fields) > maxEmbedFields {
		return 0, invalid(path+".fields", "has %d fields, the limit is %d", len(e.Fields), maxEmbedFields)
	}
	for j := range e.Fields {
		f := &e.Fields[j]
		fp := fmt.Sprintf("%s.fields[%d]", path, j)
		f.Name = strings.TrimSpace(f.Name)
		f.Value = strings.TrimSpace(f.Value)
		if f.Name == "" {
			return 0, invalid(fp+".name", "is required")
		}
		if f.Value == "" {
			return 0, invalid(fp+".value", "is required")
		}
		checks = append(checks, checkLen(fp+".name", f.Name, maxFieldName), checkLen(fp+".value", f.Value, maxFieldValue))
		total += runes(f.Name) + runes(f.Value)
	}
	for _, err := range checks {
		if err != nil {
			return 0, err
		}
	}
	if e.Title == "" && e.Description == "" && len(e.Fields) == 0 && e.Author == nil &&
		e.Footer == nil && e.Image == nil && e.Thumbnail == nil {
		return 0, invalid(path, "is empty")
	}
	return total, nil
}
