package store

import (
	"context"
	"fmt"
	"strings"
	"unicode"
)

// SearchQuery selects messages. Every field is optional, but a query has
// at least one: text or a filter.
type SearchQuery struct {
	Text       string   // words, each matched as a prefix ("sauv" finds "sauvegarde")
	ChannelID  int64    // 0: every channel
	Tones      []string // any of them; "none" for no tone
	Priorities []string // any of them
	Sender     string   // part of the sender's name, any case
	Since      int64    // created at or after (ms); 0: no bound
	Until      int64    // created before (ms); 0: no bound
	Before     int64    // only ids below: the next page
	Limit      int
}

// SearchHit is one result: the message, and an excerpt of the text that
// matched, the matched words between SnippetStart and SnippetEnd.
type SearchHit struct {
	Message Message `json:"message"`
	Snippet string  `json:"snippet,omitempty"`
}

// Markers around the matched words in a snippet: control characters, never
// in a message, that the client turns into highlights.
const (
	SnippetStart = "\x02"
	SnippetEnd   = "\x03"
)

// ftsQuery turns what was typed into an FTS5 query: every word must match,
// as a prefix. FTS5 operators typed by the user are taken as words.
func ftsQuery(text string) string {
	var terms []string
	for w := range strings.FieldsFuncSeq(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		terms = append(terms, `"`+w+`"*`)
	}
	return strings.Join(terms, " ")
}

// Search finds messages, newest first.
func (s *Store) Search(ctx context.Context, q SearchQuery) ([]SearchHit, bool, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 50
	}
	match := ftsQuery(q.Text)
	var (
		where []string
		args  []any
	)
	// The index's columns (title, content...) share names with the
	// messages': it is read in a subquery, whose only columns are fid and snip.
	query := "SELECT " + messageColumns + ", "
	if match != "" {
		query += `snip FROM messages JOIN (
			SELECT rowid AS fid, snippet(messages_fts, -1, ?, ?, '…', 16) AS snip
			FROM messages_fts WHERE messages_fts MATCH ?) ON fid = messages.id`
		args = append(args, SnippetStart, SnippetEnd, match)
	} else {
		if strings.TrimSpace(q.Text) != "" {
			return nil, false, nil // only punctuation: nothing to find
		}
		if q.ChannelID == 0 && len(q.Tones) == 0 && len(q.Priorities) == 0 && q.Sender == "" && q.Since == 0 && q.Until == 0 {
			return nil, false, fmt.Errorf("%w: give words or a filter", ErrInvalid)
		}
		query += "'' FROM messages"
	}
	if q.ChannelID != 0 {
		where = append(where, "channel_id = ?")
		args = append(args, q.ChannelID)
	}
	if len(q.Tones) > 0 {
		var or []string
		for _, t := range q.Tones {
			switch {
			case t == "none":
				or = append(or, "tone IS NULL")
			case ValidTone(t) && t != "":
				or = append(or, "tone = ?")
				args = append(args, t)
			default:
				return nil, false, fmt.Errorf("%w: tone %q", ErrInvalid, t)
			}
		}
		where = append(where, "("+strings.Join(or, " OR ")+")")
	}
	if len(q.Priorities) > 0 {
		var in []string
		for _, p := range q.Priorities {
			switch p {
			case PrioritySilent, PriorityNormal, PriorityUrgent:
			default:
				return nil, false, fmt.Errorf("%w: priority %q", ErrInvalid, p)
			}
			in = append(in, "?")
			args = append(args, p)
		}
		where = append(where, "priority IN ("+strings.Join(in, ", ")+")")
	}
	if q.Sender != "" {
		where = append(where, "author_name LIKE ? ESCAPE '\\'")
		args = append(args, "%"+likeEscape(q.Sender)+"%")
	}
	if q.Since > 0 {
		where = append(where, "created_at >= ?")
		args = append(args, q.Since)
	}
	if q.Until > 0 {
		where = append(where, "created_at < ?")
		args = append(args, q.Until)
	}
	if q.Before > 0 {
		where = append(where, "id < ?")
		args = append(args, q.Before)
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY messages.id DESC LIMIT ?"
	args = append(args, q.Limit+1)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var out []SearchHit
	for rows.Next() {
		var h SearchHit
		m, err := scanMessage(extraScanner{rows, []any{&h.Snippet}})
		if err != nil {
			return nil, false, err
		}
		h.Message = m
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(out) > q.Limit
	if more {
		out = out[:q.Limit]
	}
	return out, more, nil
}

// Senders lists the sender names of stored messages, for the search form.
func (s *Store) Senders(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT DISTINCT author_name FROM messages WHERE author_name IS NOT NULL AND author_name <> '' ORDER BY author_name COLLATE NOCASE LIMIT 500")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
