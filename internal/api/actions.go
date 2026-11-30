package api

import (
	"context"
	"net/http"
	"strconv"
	"sync"

	"github.com/nyrrell/heraut/internal/actions"
	"github.com/nyrrell/heraut/internal/store"
)

// The buttons of messages: POST /api/v1/messages/{id}/actions/{index}
// runs one (an http action; a view action is a link the client opens).
// A success greys the button and posts a follow-up in the message's
// thread, without notification: "Fait : <label>". A failure is kept on the
// button, which can be tried again.

// SetActions enables http actions, run by r.
func (h *Handler) SetActions(r *actions.Runner) { h.actions = r }

// running: the buttons being run, "id/index" (one call at a time).
var running sync.Map

func (h *Handler) handleRunAction(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	index, err := strconv.Atoi(r.PathValue("index"))
	if !ok || err != nil || index < 0 {
		writeError(w, http.StatusNotFound, "not_found", "action not found")
		return
	}
	m, a, err := h.store.MessageAction(r.Context(), id, index)
	if err != nil {
		h.fail(w, "action", err)
		return
	}
	switch {
	case a.Type != store.ActionTypeHTTP:
		writeError(w, http.StatusBadRequest, "not_http", "this button opens a link: the client does it")
		return
	case a.DoneAt != nil:
		writeError(w, http.StatusConflict, "done", "this action was already done")
		return
	case h.actions == nil || len(h.actions.Hosts) == 0:
		writeError(w, http.StatusServiceUnavailable, "disabled", "http actions are disabled (HERAUT_ACTION_HOSTS)")
		return
	}
	key := strconv.FormatInt(id, 10) + "/" + strconv.Itoa(index)
	if _, busy := running.LoadOrStore(key, true); busy {
		writeError(w, http.StatusConflict, "running", "this action is running")
		return
	}
	defer running.Delete(key)

	// Carried through even if the client goes away (a notification button).
	ctx := context.WithoutCancel(r.Context())
	reason := h.actions.Run(ctx, a)
	view, err := h.store.RecordAction(ctx, id, index, reason)
	if err != nil {
		h.fail(w, "action", err)
		return
	}
	if reason == "" {
		if err := h.followUp(ctx, m, a); err != nil {
			h.log.Error("action follow-up", "message", id, "error", err)
		}
	} else {
		h.log.Info("action failed", "message", id, "index", index, "reason", reason)
	}
	writeJSON(w, http.StatusOK, map[string]any{"action": view})
}

// followUp posts "Done: <label>" (in the server's language) in the message's thread (given one if it has
// none): it supersedes the message, and resolves it if it was an alert.
// It notifies no one, and stays read if the channel was.
func (h *Handler) followUp(ctx context.Context, m store.Message, a store.Action) error {
	threadKey, err := h.store.ThreadKeyFor(ctx, m.ID)
	if err != nil {
		return err
	}
	unread, err := h.store.Unread(ctx, m.ChannelID)
	if err != nil {
		return err
	}
	c, err := h.store.CreateMessage(ctx, store.NewMessage{
		ChannelID: m.ChannelID, Priority: store.PriorityNormal, Tone: store.ToneSuccess,
		Title: h.actions.Lang.Pick("Done: ", "Fait : ") + a.Label, AuthorName: "Héraut", ThreadKey: threadKey, Quiet: true,
	})
	if err != nil {
		return err
	}
	if unread == 0 {
		_, err = h.store.MarkRead(ctx, m.ChannelID, c.Message.ID, false)
	}
	return err
}
