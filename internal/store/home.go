package store

import (
	"context"
	"time"

	"github.com/nyrrell/heraut/internal/rhythm"
)

// What the home page shows: the quiet channels and threads, the recent
// problems, and a preview of the unread messages.

// Quiet is a channel (ThreadKey "") or a thread that has gone quiet.
type Quiet struct {
	ChannelID int64  `json:"channel_id"`
	ThreadKey string `json:"thread_key,omitempty"`
	// The thread's latest title (or sender, or key).
	Label    string `json:"label,omitempty"`
	LastMs   int64  `json:"last_at"`
	EveryMs  int64  `json:"every_ms,omitempty"`
	Months   int    `json:"every_months,omitempty"`
	Declared bool   `json:"declared"`
	// Declared, and nothing received yet: LastMs is the declaration.
	Never bool `json:"never,omitempty"`
}

// problemSQL tells a problem: an urgent, error or warning message.
const problemSQL = `(priority = 'urgent' OR tone IN ('error', 'warning'))`

// seriesLength is how many of the latest messages of a series are read.
const seriesLength = 60

// QuietSeries judges every channel and thread at now (rhythm.Judge).
func (s *Store) QuietSeries(ctx context.Context, now time.Time) ([]Quiet, error) {
	type key struct {
		channel int64
		thread  string
	}
	exps := map[key]rhythm.Expect{}
	list, err := s.Expectations(ctx)
	if err != nil {
		return nil, err
	}
	for _, e := range list {
		exp := rhythm.Expect{Every: e.Every, Grace: e.Grace}
		if e.SinceMs != nil {
			exp.Since = time.UnixMilli(*e.SinceMs)
		}
		exps[key{e.ChannelID, e.ThreadKey}] = exp
	}

	// The latest messages of each channel, then of each thread.
	// problems: how many of them are problems, as on the home page.
	series := map[key][]time.Time{}
	problems := map[key]int{}
	var order []key
	rows, err := s.db.QueryContext(ctx, `
		SELECT channel_id, '', created_at, problem FROM (
			SELECT channel_id, created_at, COALESCE(`+problemSQL+`, 0) AS problem,
				ROW_NUMBER() OVER (PARTITION BY channel_id ORDER BY id DESC) AS n
			FROM messages)
		WHERE n <= ?
		UNION ALL
		SELECT channel_id, thread_key, created_at, problem FROM (
			SELECT channel_id, thread_key, created_at, COALESCE(`+problemSQL+`, 0) AS problem,
				ROW_NUMBER() OVER (PARTITION BY channel_id, thread_key ORDER BY id DESC) AS n
			FROM messages WHERE thread_key IS NOT NULL)
		WHERE n <= ?
		ORDER BY 1, 2, 3`, seriesLength, seriesLength)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k key
		var at int64
		var problem bool
		if err := rows.Scan(&k.channel, &k.thread, &at, &problem); err != nil {
			return nil, err
		}
		if _, ok := series[k]; !ok {
			order = append(order, k)
		}
		series[k] = append(series[k], time.UnixMilli(at))
		if problem {
			problems[k]++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	// Declared series that have sent nothing yet.
	for _, e := range list {
		k := key{e.ChannelID, e.ThreadKey}
		if _, ok := series[k]; !ok && e.Every != "" && e.Every != rhythm.None {
			order = append(order, k)
		}
	}

	out := []Quiet{}
	for _, k := range order {
		exp := exps[k]
		// A channel never watched: neither are its threads, unless declared.
		if k.thread != "" && exp.Every == "" && exps[key{k.channel, ""}].Every == rhythm.None {
			continue
		}
		st, quiet := rhythm.Judge(series[k], problems[k], exp, now)
		if !quiet {
			continue
		}
		q := Quiet{ChannelID: k.channel, ThreadKey: k.thread, LastMs: st.Last.UnixMilli(),
			EveryMs: st.Every.D.Milliseconds(), Months: st.Every.Months, Declared: st.Declared, Never: st.Never}
		if k.thread != "" && st.Never {
			q.Label = k.thread
		} else if k.thread != "" {
			if err := s.db.QueryRowContext(ctx, `
				SELECT COALESCE(NULLIF(title, ''), NULLIF(author_name, ''), thread_key) FROM messages
				WHERE channel_id = ? AND thread_key = ? ORDER BY id DESC LIMIT 1`, k.channel, k.thread).Scan(&q.Label); err != nil {
				return nil, err
			}
		}
		out = append(out, q)
	}
	return out, nil
}

// Problem is a recent urgent, error or warning message (the latest of its
// thread's), and whether its thread has been resolved since.
type Problem struct {
	Message  Message `json:"message"`
	Resolved bool    `json:"resolved"`
	// The resolution: when, and how long the trouble lasted.
	ResolvedMs *int64 `json:"resolved_at,omitempty"`
	OutageMs   *int64 `json:"outage_ms,omitempty"`
	// Marked as resolved by hand.
	Manual bool `json:"manual,omitempty"`
}

const maxProblems = 50

// Problems lists the problems since a time, newest first, one per thread.
func (s *Store) Problems(ctx context.Context, since time.Time) ([]Problem, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+messageColumns+` FROM messages
		WHERE created_at >= ? AND `+problemSQL+`
		ORDER BY id DESC LIMIT 500`, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	var msgs []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		msgs = append(msgs, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	type thread struct {
		channel int64
		key     string
	}
	seen := map[thread]bool{}
	out := []Problem{}
	for _, m := range msgs {
		if len(out) == maxProblems {
			break
		}
		p := Problem{Message: m}
		if m.ResolvedAtMs != nil {
			// By hand (a later message of its thread is a new problem).
			outage := *m.ResolvedAtMs - m.CreatedAtMs
			p.Resolved, p.Manual, p.ResolvedMs, p.OutageMs = true, true, m.ResolvedAtMs, &outage
		}
		if m.ThreadKey != "" {
			t := thread{m.ChannelID, m.ThreadKey}
			if seen[t] {
				continue
			}
			seen[t] = true
			// The latest of the thread: a resolution after it?
			var tone string
			var at int64
			var outage *int64
			err := s.db.QueryRowContext(ctx, `
				SELECT COALESCE(tone, ''), created_at, outage_ms FROM messages
				WHERE channel_id = ? AND thread_key = ? AND id > ? ORDER BY id DESC LIMIT 1`,
				m.ChannelID, m.ThreadKey, m.ID).Scan(&tone, &at, &outage)
			if err == nil && tone == "success" && !p.Resolved {
				p.Resolved, p.ResolvedMs, p.OutageMs = true, &at, outage
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// UnreadGroup is the preview of a channel's unread messages: the latest
// few (the latest of each thread), and how many there are.
type UnreadGroup struct {
	ChannelID int64     `json:"channel_id"`
	Unread    int       `json:"unread"`
	Messages  []Message `json:"messages"`
}

const unreadPreview = 3

// UnreadPreviews lists the channels with unread messages, the most
// recently active first.
func (s *Store) UnreadPreviews(ctx context.Context) ([]UnreadGroup, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.id, c.last_read_msg_id, COUNT(m.id), MAX(m.id) FROM channels c
		JOIN messages m ON m.channel_id = c.id AND m.id > c.last_read_msg_id
		GROUP BY c.id ORDER BY MAX(m.id) DESC`)
	if err != nil {
		return nil, err
	}
	type unread struct {
		id, lastRead int64
		count        int
	}
	var chans []unread
	for rows.Next() {
		var u unread
		var max int64
		if err := rows.Scan(&u.id, &u.lastRead, &u.count, &max); err != nil {
			rows.Close()
			return nil, err
		}
		chans = append(chans, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []UnreadGroup{}
	for _, u := range chans {
		g := UnreadGroup{ChannelID: u.id, Unread: u.count, Messages: []Message{}}
		mrows, err := s.db.QueryContext(ctx, "SELECT "+messageColumns+` FROM messages
			WHERE channel_id = ? AND id > ? AND superseded_by IS NULL ORDER BY id DESC LIMIT ?`,
			u.id, u.lastRead, unreadPreview)
		if err != nil {
			return nil, err
		}
		for mrows.Next() {
			m, err := scanMessage(mrows)
			if err != nil {
				mrows.Close()
				return nil, err
			}
			g.Messages = append(g.Messages, m)
		}
		mrows.Close()
		if err := mrows.Err(); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, nil
}

// recentLength is how many of the latest messages the home page gets: it
// shows ten, once the channels muted on the device are left out.
const recentLength = 50

// Recent lists the latest messages, read or not, newest first, a thread's
// earlier ones included.
func (s *Store) Recent(ctx context.Context) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+messageColumns+` FROM messages
		ORDER BY id DESC LIMIT ?`, recentLength)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
