package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/nyrrell/heraut/internal/store"
)

// handleSearch serves GET /api/v1/search: q (words), channel (id), tone
// and priority (comma-separated lists; tone "none" for no tone), sender
// (part of the name), since and until (ms), before (id, next page), limit.
// The matched words of each snippet are between \x02 and \x03.
func (h *Handler) handleSearch(w http.ResponseWriter, r *http.Request) {
	qs := r.URL.Query()
	channel, ok1 := queryInt(r, "channel", 0)
	since, ok2 := queryInt(r, "since", 0)
	until, ok3 := queryInt(r, "until", 0)
	before, ok4 := queryInt(r, "before", 0)
	limit, ok5 := queryInt(r, "limit", 50)
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		writeError(w, http.StatusBadRequest, "invalid_request", "channel, since, until, before and limit must be positive integers")
		return
	}
	list := func(name string) []string {
		var out []string
		for v := range strings.SplitSeq(qs.Get(name), ",") {
			if v = strings.TrimSpace(v); v != "" {
				out = append(out, v)
			}
		}
		return out
	}
	hits, more, err := h.store.Search(r.Context(), store.SearchQuery{
		Text: qs.Get("q"), ChannelID: channel, Tones: list("tone"), Priorities: list("priority"),
		Sender: strings.TrimSpace(qs.Get("sender")), Since: since, Until: until, Before: before, Limit: int(min(limit, 100)),
	})
	if errors.Is(err, store.ErrInvalid) {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err != nil {
		h.fail(w, "search", err)
		return
	}
	if hits == nil {
		hits = []store.SearchHit{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": hits, "more": more})
}

// handleSenders serves GET /api/v1/search/senders: the sender names, for
// the search form.
func (h *Handler) handleSenders(w http.ResponseWriter, r *http.Request) {
	names, err := h.store.Senders(r.Context())
	if err != nil {
		h.fail(w, "senders", err)
		return
	}
	if names == nil {
		names = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"senders": names})
}
