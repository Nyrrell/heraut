package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestBlobs(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	clock := time.UnixMilli(1_763_694_120_000)
	s.now = func() time.Time { return clock }
	ch, _ := s.CreateChannel(ctx, NewChannel{Slug: "a", Name: "A"})

	for _, sha := range []string{"aa", "bb", "cc"} {
		if err := s.AddBlob(ctx, Blob{SHA256: sha, MIME: "image/png", Size: 10}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddBlob(ctx, Blob{SHA256: "aa", MIME: "image/gif", Size: 99}); err != nil {
		t.Fatalf("adding a known blob: %v", err)
	}
	if b, err := s.BlobByHash(ctx, "aa"); err != nil || b.MIME != "image/png" || b.Size != 10 {
		t.Errorf("BlobByHash = %+v, %v", b, err)
	}
	if _, err := s.BlobByHash(ctx, "zz"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown blob: %v", err)
	}

	m1, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, Priority: PriorityNormal, Content: "1", Blobs: []string{"aa", "bb", "aa"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, Priority: PriorityNormal, Content: "2", Blobs: []string{"bb"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateMessage(ctx, NewMessage{ChannelID: ch.ID, Priority: PriorityNormal, Content: "3", Blobs: []string{"missing"}}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown blob in a message: %v", err)
	}

	orphans := func(before time.Time) []string {
		t.Helper()
		o, err := s.OrphanBlobs(ctx, before)
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(o)
		return o
	}
	if got := orphans(clock); len(got) != 0 {
		t.Errorf("within the grace delay: %v", got)
	}
	later := clock.Add(time.Hour)
	if got := orphans(later); !slices.Equal(got, []string{"cc"}) {
		t.Errorf("orphans = %v, want [cc]", got)
	}

	// Deleting the message frees "aa" but not "bb", still used by message 2.
	if err := s.DeleteMessage(ctx, m1.Message.ID); err != nil {
		t.Fatal(err)
	}
	if got := orphans(later); !slices.Equal(got, []string{"aa", "cc"}) {
		t.Errorf("orphans after delete = %v", got)
	}
	if ok, err := s.DeleteOrphanBlob(ctx, "bb"); ok || err != nil {
		t.Errorf("deleting a used blob: %v, %v", ok, err)
	}
	if ok, err := s.DeleteOrphanBlob(ctx, "aa"); !ok || err != nil {
		t.Errorf("deleting an orphan: %v, %v", ok, err)
	}

	// Deleting the channel deletes its messages, which frees "bb".
	if err := s.DeleteChannel(ctx, ch.ID); err != nil {
		t.Fatal(err)
	}
	if got := orphans(later); !slices.Equal(got, []string{"bb", "cc"}) {
		t.Errorf("orphans after channel deletion = %v", got)
	}
}
