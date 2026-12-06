package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestHome(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	start := time.Date(2026, 11, 1, 2, 0, 0, 0, time.UTC)
	clock := start
	s.now = func() time.Time { return clock }
	rc, _ := s.CreateChannel(ctx, NewChannel{Slug: "rapports", Name: "Rapports"})
	reports := rc.ID
	ac, _ := s.CreateChannel(ctx, NewChannel{Slug: "alertes", Name: "Alertes"})
	alerts := ac.ID
	send := func(ch int64, nm NewMessage) Message {
		t.Helper()
		nm.ChannelID = ch
		if nm.Priority == "" {
			nm.Priority = PriorityNormal
		}
		c, err := s.CreateMessage(ctx, nm)
		if err != nil {
			t.Fatal(err)
		}
		return c.Message
	}
	// Ten nightly backup reports, then nothing; a monthly check once.
	send(reports, NewMessage{Title: "Test de restauration", ThreadKey: "restic-check"})
	for range 10 {
		send(reports, NewMessage{Title: "Sauvegarde OK", ThreadKey: "sauvegardes"})
		clock = clock.Add(24 * time.Hour)
	}
	// Alerts at random: no rhythm. One resolved, one still open.
	for _, h := range []int{1, 5, 30, 31, 90, 200} {
		clock = start.Add(time.Duration(h) * time.Hour)
		send(alerts, NewMessage{Title: "bruit"})
	}
	clock = start.Add(10*24*time.Hour + 2*time.Hour)
	send(alerts, NewMessage{Title: "Sonde KO", Tone: "error", ThreadKey: "gatus"})
	clock = clock.Add(2 * time.Minute)
	send(alerts, NewMessage{Title: "Sonde OK", Tone: "success", ThreadKey: "gatus"})
	disk := send(alerts, NewMessage{Title: "Disque 94 %", Priority: "urgent"})

	// Day 11 + 13 h: the nightly report is 1.5 days late; the channel too
	// (its own rhythm, daily); the monthly check has no history to judge.
	now := start.Add(11*24*time.Hour + 13*time.Hour)
	quiet, err := s.QuietSeries(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Quiet{}
	for _, q := range quiet {
		got[q.ThreadKey] = q
	}
	if q, ok := got["sauvegardes"]; !ok || q.Label != "Sauvegarde OK" || q.EveryMs != 24*3600*1000 || q.Declared {
		t.Errorf("nightly thread: %+v (all: %+v)", q, quiet)
	}
	if _, ok := got["restic-check"]; ok {
		t.Error("monthly thread judged without history")
	}
	for _, q := range quiet {
		if q.ChannelID == alerts {
			t.Errorf("alert channel judged quiet: %+v", q)
		}
	}
	// Declared monthly: quiet a month and a day later.
	if err := s.SetExpectation(ctx, reports, "restic-check", "1mo", ""); err != nil {
		t.Fatal(err)
	}
	quiet, _ = s.QuietSeries(ctx, start.AddDate(0, 1, 1).Add(time.Hour))
	found := false
	for _, q := range quiet {
		if q.ThreadKey == "restic-check" && q.Declared && q.Months == 1 {
			found = true
		}
	}
	if !found {
		t.Errorf("declared monthly not quiet: %+v", quiet)
	}
	// Declared, never received: late a month and a day after the declaration.
	clock = start
	if err := s.SetExpectation(ctx, reports, "rapport-mensuel", "1mo", ""); err != nil {
		t.Fatal(err)
	}
	never := func(at time.Time) *Quiet {
		quiet, _ := s.QuietSeries(ctx, at)
		for _, q := range quiet {
			if q.ThreadKey == "rapport-mensuel" {
				return &q
			}
		}
		return nil
	}
	if q := never(start.AddDate(0, 1, 0)); q != nil {
		t.Errorf("never received, judged early: %+v", q)
	}
	if q := never(start.AddDate(0, 1, 2)); q == nil || !q.Never || q.LastMs != start.UnixMilli() || q.Label != "rapport-mensuel" {
		t.Errorf("never received: %+v", q)
	}
	// Changing the grace keeps the declaration date; changing the interval resets it.
	clock = start.AddDate(0, 0, 20)
	_ = s.SetExpectation(ctx, reports, "rapport-mensuel", "1mo", "2d")
	if q := never(start.AddDate(0, 1, 3)); q == nil {
		t.Error("grace change reset the declaration date")
	}
	_ = s.SetExpectation(ctx, reports, "rapport-mensuel", "2mo", "")
	if q := never(start.AddDate(0, 1, 3)); q != nil {
		t.Error("interval change kept the declaration date")
	}
	es, _ := s.Expectations(ctx)
	for _, e := range es {
		if e.ThreadKey == "rapport-mensuel" && e.LastMs != nil {
			t.Error("last_at for a thread without messages")
		}
		if e.ThreadKey == "restic-check" && e.LastMs == nil {
			t.Error("no last_at for a thread with messages")
		}
	}

	// Ignored: never.
	if err := s.SetExpectation(ctx, reports, "sauvegardes", "none", ""); err != nil {
		t.Fatal(err)
	}
	quiet, _ = s.QuietSeries(ctx, now)
	for _, q := range quiet {
		if q.ThreadKey == "sauvegardes" {
			t.Error("ignored thread judged")
		}
	}

	problems, err := s.Problems(ctx, start.Add(10*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 2 || problems[0].Message.ID != disk.ID || problems[0].Resolved ||
		problems[1].Message.Title != "Sonde KO" || !problems[1].Resolved || problems[1].OutageMs == nil {
		t.Errorf("problems: %+v", problems)
	}

	// Resolved by hand: an alert that sends no resolution.
	clock = now
	if _, err := s.ResolveMessage(ctx, disk.ID, true); err != nil {
		t.Fatal(err)
	}
	problems, _ = s.Problems(ctx, start.Add(10*24*time.Hour))
	if !problems[0].Resolved || !problems[0].Manual || problems[0].ResolvedMs == nil || *problems[0].ResolvedMs != now.UnixMilli() {
		t.Errorf("resolved by hand: %+v", problems[0])
	}
	if _, err := s.ResolveMessage(ctx, disk.ID, false); err != nil {
		t.Fatal(err)
	}
	problems, _ = s.Problems(ctx, start.Add(10*24*time.Hour))
	if problems[0].Resolved {
		t.Error("reopened, still resolved")
	}
	if _, err := s.ResolveMessage(ctx, 999999, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown message: %v", err)
	}

	unread, err := s.UnreadPreviews(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(unread) != 2 || unread[0].ChannelID != alerts || unread[0].Unread != 9 || len(unread[0].Messages) != 3 ||
		unread[0].Messages[0].ID != disk.ID {
		t.Errorf("unread: %+v", unread)
	}
	// Superseded thread messages are left out of the preview.
	if unread[1].ChannelID != reports || len(unread[1].Messages) != 2 {
		t.Errorf("reports preview: %d messages", len(unread[1].Messages))
	}
	// The latest messages, read or not, newest first.
	recent, err := s.Recent(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) < 3 || recent[0].ID != disk.ID || recent[1].Title != "Sonde OK" || recent[2].Title != "Sonde KO" {
		t.Errorf("recent: %+v", recent)
	}
}

// TestQuietProblems: an error repeated every hour, then fixed, is not a
// quiet series; the same rhythm made of reports is.
func TestQuietProblems(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	clock := start
	s.now = func() time.Time { return clock }
	var reports int64
	for _, c := range []struct {
		slug string
		nm   NewMessage
	}{
		{"erreurs", NewMessage{Title: "Connexion refusée", Tone: ToneError}},
		{"urgences", NewMessage{Title: "Disque plein", Priority: PriorityUrgent}},
		{"rapports", NewMessage{Title: "Tâche faite"}},
	} {
		ch, err := s.CreateChannel(ctx, NewChannel{Slug: c.slug, Name: c.slug})
		if err != nil {
			t.Fatal(err)
		}
		reports = ch.ID // the last one
		clock = start
		for range 12 {
			nm := c.nm
			nm.ChannelID = ch.ID
			if nm.Priority == "" {
				nm.Priority = PriorityNormal
			}
			if _, err := s.CreateMessage(ctx, nm); err != nil {
				t.Fatal(err)
			}
			clock = clock.Add(time.Hour)
		}
	}
	quiet, err := s.QuietSeries(ctx, start.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(quiet) != 1 || quiet[0].ChannelID != reports || quiet[0].EveryMs != 3600*1000 {
		t.Errorf("quiet = %+v; want only the reports", quiet)
	}
}
