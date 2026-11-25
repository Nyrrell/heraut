package ingest

import (
	"regexp"
	"strings"
	"unicode"
)

// DeriveThreadKey takes a thread key from a message in Discord's format,
// for tools that post all their alerts to one webhook URL (Gatus, Uptime
// Kuma...): the key must be the same for an alert and its "resolved".
// spec says where to look:
//
//	title        the first embed's title, else the content's first line
//	author       the first embed's author name
//	bold         the first **bold** text of the first embed's description,
//	             else of the content
//	field:NAME   the value of the first embed field called NAME
//	content      the content
//
// The text is then normalized (normalizeThreadKey): lower case, no
// Markdown, emoji nor punctuation, and without the words that tell the
// state ("down", "up", "resolved", "triggered"...). Nothing found or left:
// no key, the message stands alone.
func DeriveThreadKey(spec, content string, embeds []Embed) (string, *validationError) {
	var first Embed
	if len(embeds) > 0 {
		first = embeds[0]
	}
	var text string
	switch {
	case spec == "title":
		text = first.Title
		if text == "" {
			text, _, _ = strings.Cut(strings.TrimSpace(content), "\n")
		}
	case spec == "author":
		if first.Author != nil {
			text = first.Author.Name
		}
	case spec == "bold":
		text = firstBold(first.Description)
		if text == "" {
			text = firstBold(content)
		}
	case strings.HasPrefix(spec, "field:"):
		name := strings.TrimSpace(strings.TrimPrefix(spec, "field:"))
		for _, f := range first.Fields {
			if strings.EqualFold(strings.TrimSpace(f.Name), name) {
				text = f.Value
				break
			}
		}
	case spec == "content":
		text = content
	default:
		return "", invalid("thread_from", "must be title, author, bold, field:NAME or content")
	}
	key := normalizeThreadKey(text)
	if r := []rune(key); len(r) > maxThreadKey {
		key = string(r[:maxThreadKey])
	}
	return key, nil
}

var boldRE = regexp.MustCompile(`\*\*(.+?)\*\*`)

func firstBold(s string) string {
	if m := boldRE.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// stateWords tell the state of what is watched, not what it is: they
// differ between an alert and its resolution, so they leave the key.
var stateWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`
		down up is are was went goes going has have been now again back
		your the a an service monitor endpoint
		resolved resolve resolution triggered trigger firing fired alert alerts alerting
		recovered recovery recovering healthy unhealthy ok okay ko
		problem problems failed failing failure fail failures success succeeded successful
		online offline unreachable reachable available unavailable error errors warning critical
		en panne rétabli rétablie résolu résolue déclenché déclenchée hors ligne de nouveau
		est sont à nouveau`) {
		stateWords[w] = true
	}
}

// normalizeThreadKey keeps the words that name the subject, in lower case.
func normalizeThreadKey(s string) string {
	s = strings.ToLower(s)
	words := strings.FieldsFunc(s, func(r rune) bool {
		// Kept inside words: host names, paths, versions (nas.lan, /srv, v1.2).
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(".-/:_", r))
	})
	var kept []string
	for _, w := range words {
		w = strings.Trim(w, ".-/:_")
		if w == "" || stateWords[w] {
			continue
		}
		kept = append(kept, w)
	}
	return strings.Join(kept, " ")
}
