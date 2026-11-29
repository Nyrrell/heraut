package ingest

import (
	"context"
	"encoding/json"
	"time"

	"github.com/nyrrell/heraut/internal/icons"
	"github.com/nyrrell/heraut/internal/media"
	"github.com/nyrrell/heraut/internal/store"
)

// imagesBudget bounds the time spent downloading the images of one
// message (each download also has its own 10 s limit).
const imagesBudget = 15 * time.Second

// localizeImages downloads the images of a message (embed image,
// thumbnail, author and footer icons, avatar) and points the message to
// the local copies. A failed image is dropped; a failed embed image
// becomes {"url": "", "unavailable": true} so that clients can say so.
// The message is accepted either way.
func (h *Handler) localizeImages(ctx context.Context, tokenPrefix string, nm *store.NewMessage) error {
	// An icon named as avatar: downloaded now, dropped if unknown.
	if ref, ok := icons.Parse(nm.AuthorEmoji); ok && h.icons != nil {
		ictx, cancel := context.WithTimeout(ctx, imagesBudget)
		err := h.icons.Ensure(ictx, ref)
		cancel()
		if err != nil {
			h.log.Warn("avatar icon not downloaded", "token", tokenPrefix, "icon", ref.String(), "error", err)
			nm.AuthorEmoji = ""
		}
	}
	if h.media == nil {
		return nil
	}
	var embeds []Embed
	if len(nm.Embeds) > 0 {
		if err := json.Unmarshal(nm.Embeds, &embeds); err != nil {
			return err
		}
	}

	// Every place an image URL can be, as a pointer to rewrite.
	var slots []*string
	add := func(p *string) {
		if *p != "" {
			slots = append(slots, p)
		}
	}
	add(&nm.AuthorIcon)
	for i := range embeds {
		e := &embeds[i]
		if e.Author != nil {
			add(&e.Author.IconURL)
		}
		if e.Footer != nil {
			add(&e.Footer.IconURL)
		}
		if e.Image != nil {
			e.Image.Unavailable = false // set by heraut only
			add(&e.Image.URL)
		}
		if e.Thumbnail != nil {
			e.Thumbnail.Unavailable = false
			add(&e.Thumbnail.URL)
		}
	}
	if len(slots) == 0 {
		return nil
	}

	urls := make([]string, len(slots))
	for i, p := range slots {
		urls[i] = *p
	}
	ctx, cancel := context.WithTimeout(ctx, imagesBudget)
	defer cancel()
	results := h.media.FetchAll(ctx, urls)

	seen := map[string]bool{}
	for _, p := range slots {
		r := results[*p]
		if r.Err != nil {
			h.log.Warn("image not downloaded", "token", tokenPrefix, "error", r.Err)
			*p = ""
			continue
		}
		*p = media.Path(r.SHA)
		if !seen[r.SHA] {
			seen[r.SHA] = true
			nm.Blobs = append(nm.Blobs, r.SHA)
		}
	}
	for i := range embeds {
		e := &embeds[i]
		if e.Image != nil && e.Image.URL == "" {
			e.Image.Unavailable = true
		}
		if e.Thumbnail != nil && e.Thumbnail.URL == "" {
			e.Thumbnail = nil
		}
	}
	if len(embeds) > 0 {
		b, err := json.Marshal(embeds)
		if err != nil {
			return err
		}
		nm.Embeds = b
	}
	return nil
}
