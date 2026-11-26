package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSearch(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	infra, _ := s.CreateChannel(ctx, NewChannel{Slug: "infra", Name: "Infra"})
	backups, _ := s.CreateChannel(ctx, NewChannel{Slug: "backups", Name: "Backups"})
	clock := s.now()
	s.now = func() time.Time { return clock }
	send := func(nm NewMessage) Message {
		t.Helper()
		clock = clock.Add(time.Hour)
		if nm.Priority == "" {
			nm.Priority = PriorityNormal
		}
		c, err := s.CreateMessage(ctx, nm)
		if err != nil {
			t.Fatal(err)
		}
		return c.Message
	}
	failed := send(NewMessage{ChannelID: backups.ID, Title: "Sauvegarde échouée", Content: "Le NAS ne répond pas", Tone: ToneError, AuthorName: "restic"})
	ok := send(NewMessage{ChannelID: backups.ID, Title: "Sauvegarde terminée", Tone: ToneSuccess, AuthorName: "restic"})
	embed := send(NewMessage{ChannelID: infra.ID, Priority: PriorityUrgent, AuthorName: "Gatus",
		Embeds: json.RawMessage(`[{"title":"Gatus","description":"An alert for **core/nas** has been triggered","fields":[{"name":"Hôte","value":"serveur-web"}]}]`)})
	ids := func(q SearchQuery) []int64 {
		t.Helper()
		hits, _, err := s.Search(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		var out []int64
		for _, h := range hits {
			out = append(out, h.Message.ID)
		}
		return out
	}
	eq := func(name string, got []int64, want ...int64) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s: %v, want %v", name, got, want)
			return
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: %v, want %v", name, got, want)
				return
			}
		}
	}

	eq("prefix, newest first", ids(SearchQuery{Text: "sauv"}), ok.ID, failed.ID)
	eq("accents ignored", ids(SearchQuery{Text: "echouee"}), failed.ID)
	eq("every word", ids(SearchQuery{Text: "sauvegarde nas"}), failed.ID)
	eq("embed description and field", ids(SearchQuery{Text: "serveur core"}), embed.ID)
	eq("sender", ids(SearchQuery{Text: "gatus"}), embed.ID)
	eq("FTS syntax is ignored", ids(SearchQuery{Text: `"nas*" -(`}), embed.ID, failed.ID)
	eq("channel", ids(SearchQuery{Text: "nas", ChannelID: infra.ID}), embed.ID)
	eq("tone", ids(SearchQuery{Tones: []string{ToneError}}), failed.ID)
	eq("no tone", ids(SearchQuery{Tones: []string{"none"}}), embed.ID)
	eq("priority", ids(SearchQuery{Priorities: []string{PriorityUrgent}}), embed.ID)
	eq("sender filter", ids(SearchQuery{Sender: "RES"}), ok.ID, failed.ID)
	eq("since", ids(SearchQuery{Sender: "restic", Since: ok.CreatedAtMs}), ok.ID)
	eq("until", ids(SearchQuery{Sender: "restic", Until: ok.CreatedAtMs}), failed.ID)
	eq("punctuation only", ids(SearchQuery{Text: "%%"}))

	hits, more, _ := s.Search(ctx, SearchQuery{Text: "sauvegarde", Limit: 1})
	if !more || len(hits) != 1 || hits[0].Message.ID != ok.ID {
		t.Fatalf("page 1 = %v %v", hits, more)
	}
	eq("page 2", ids(SearchQuery{Text: "sauvegarde", Limit: 1, Before: ok.ID}), failed.ID)
	if h, _, _ := s.Search(ctx, SearchQuery{Text: "repond"}); len(h) != 1 || !strings.Contains(h[0].Snippet, SnippetStart+"répond"+SnippetEnd) {
		t.Errorf("snippet = %v", h)
	}

	if _, _, err := s.Search(ctx, SearchQuery{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty query: %v", err)
	}
	if senders, _ := s.Senders(ctx); strings.Join(senders, ",") != "Gatus,restic" {
		t.Errorf("senders = %v", senders)
	}

	// The index follows deletions, with a channel too.
	if err := s.DeleteMessage(ctx, failed.ID); err != nil {
		t.Fatal(err)
	}
	eq("deleted message", ids(SearchQuery{Text: "echouee"}))
	if err := s.DeleteChannel(ctx, infra.ID); err != nil {
		t.Fatal(err)
	}
	eq("deleted channel", ids(SearchQuery{Text: "gatus"}))
}
