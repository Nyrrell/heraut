package ingest

import (
	"cmp"
	"regexp"
	"strings"
	"unicode"
)

// DeriveThreadKey takes a thread key from a message, for tools that post
// all their alerts to one URL (Gatus, Uptime Kuma, Beszel...): the key must
// be the same for an alert and its "resolved". spec (thread_from in the
// native API, ?thread_from= for webhooks) says where to look:
//
//	title        the message's title, else the first embed's, else the
//	             content's first line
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
func DeriveThreadKey(spec, title, content string, embeds []Embed) (string, *validationError) {
	text, verr := threadText(spec, title, content, embeds)
	if verr != nil {
		return "", verr
	}
	key := normalizeThreadKey(text)
	if r := []rune(key); len(r) > maxThreadKey {
		key = string(r[:maxThreadKey])
	}
	return key, nil
}

// threadText is the part of a message spec points to (see DeriveThreadKey).
func threadText(spec, title, content string, embeds []Embed) (string, *validationError) {
	var first Embed
	if len(embeds) > 0 {
		first = embeds[0]
	}
	var text string
	switch {
	case spec == "title":
		text = cmp.Or(title, first.Title)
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
	return text, nil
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

// Among them, recoveryWords announce a return to normal and alertWords a
// trouble: tone=auto tells a resolution from a repeated alert with them.
var recoveryWords, alertWords = map[string]bool{}, map[string]bool{}

func init() {
	recovery := `up back resolved resolve resolution recovered recovery recovering healthy ok okay
		success succeeded successful successfully online reachable available below normal
		rétabli rétablie rétablis résolu résolue résolus revenu revenue`
	alert := `down triggered trigger firing fired unhealthy ko problem problems failed failing failure fail
		failures offline unreachable unavailable error errors critical above exceeded exceeds exceeding
		panne déclenché déclenchée dépassé dépassée`
	other := `is are was went goes going has have been now again
		your the a an service monitor endpoint alert alerts alerting warning threshold
		en hors ligne de nouveau est sont à`
	for w := range strings.FieldsSeq(recovery) {
		stateWords[w], recoveryWords[w] = true, true
	}
	for w := range strings.FieldsSeq(alert) {
		stateWords[w], alertWords[w] = true, true
	}
	for w := range strings.FieldsSeq(other) {
		stateWords[w] = true
	}
}

// announcesRecovery tells whether a text says that things are back to
// normal: a recovery word, and no alert word. "en ligne" (« de nouveau en
// ligne ») is a recovery, "hors ligne" an alert: the word alone is neither.
func announcesRecovery(text string) bool {
	recovered := false
	prev := ""
	for _, w := range words(text) {
		if alertWords[w] || (w == "ligne" && prev == "hors") {
			return false
		}
		recovered = recovered || recoveryWords[w] || (w == "ligne" && prev == "en")
		prev = w
	}
	return recovered
}

// normalizeThreadKey keeps the words that name the subject, in lower case.
func normalizeThreadKey(s string) string {
	var kept []string
	for _, w := range words(s) {
		if !stateWords[w] {
			kept = append(kept, w)
		}
	}
	return strings.Join(kept, " ")
}

// words splits a text into lower-case words, without Markdown, emoji nor
// punctuation.
func words(s string) []string {
	var out []string
	for w := range strings.FieldsFuncSeq(strings.ToLower(s), func(r rune) bool {
		// Kept inside words: host names, paths, versions (nas.lan, /srv, v1.2).
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(".-/:_", r))
	}) {
		if w = strings.Trim(w, ".-/:_"); w != "" {
			out = append(out, w)
		}
	}
	return out
}
