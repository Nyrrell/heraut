package gotifyws

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"github.com/nyrrell/heraut/internal/delivery"
	"github.com/nyrrell/heraut/internal/store"
)

const writeTimeout = 10 * time.Second

// handleStream serves the WebSocket: one Gotify Message per text frame,
// for each new message, unless the device muted its channel. The priority
// is the level computed for this device (a normal message in a silent
// channel arrives with a low priority).
//
// The stream starts at the current position: on reconnection, the app
// fetches what it missed with GET /message itself.
func (h *Handler) handleStream(w http.ResponseWriter, r *http.Request, dev store.Device) {
	var sess store.Session
	if _, ok := h.authenticateSession(r, &sess); !ok {
		writeError(w, http.StatusUnauthorized, "invalid token")
		return
	}
	wake, unsubscribe := h.hub.Subscribe()
	defer unsubscribe()
	since, err := h.store.CurrentSeq(r.Context())
	if err != nil {
		h.internal(w, "stream", err)
		return
	}

	// The app (OkHttp) sends no Origin header; browsers do, and are kept
	// to heraut's own origin by the default check.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return // Accept already answered
	}
	defer conn.CloseNow()
	// CloseRead answers the app's pings (every minute) and ends ctx when
	// the app closes the connection.
	ctx := conn.CloseRead(r.Context())

	check := time.NewTicker(h.checkEvery)
	defer check.Stop()
	for {
		var err error
		since, err = h.send(ctx, conn, dev.ID, since)
		if err != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-h.hub.Done():
			conn.Close(websocket.StatusGoingAway, "server stopping")
			return
		case <-wake:
		case <-check.C:
		}
		// Revoked: close. The app then calls GET /current/user, gets a
		// 401 and shows "logged out" instead of reconnecting.
		if valid, err := h.store.SessionValid(ctx, sess.ID); err != nil || !valid {
			conn.Close(websocket.StatusPolicyViolation, "device revoked")
			return
		}
	}
}

// send writes the messages created after since and returns the new
// position.
func (h *Handler) send(ctx context.Context, conn *websocket.Conn, deviceID, since int64) (int64, error) {
	for {
		events, more, err := h.store.EventsAfter(ctx, since, 500)
		if errors.Is(err, store.ErrResync) {
			// Purged or restored log: skip to now, the app catches up
			// through REST when it reconnects.
			return h.store.CurrentSeq(ctx)
		}
		if err != nil {
			return since, err
		}
		apps := map[int64]int64{}
		for _, e := range events {
			since = e.Seq
			if e.Type != store.EventMessageCreated {
				continue
			}
			if err := h.sendMessage(ctx, conn, deviceID, e, apps); err != nil {
				return since, err
			}
		}
		if !more {
			return since, nil
		}
	}
}

func (h *Handler) sendMessage(ctx context.Context, conn *websocket.Conn, deviceID int64, e store.Event, apps map[int64]int64) error {
	var payload struct {
		Message struct {
			ID int64 `json:"id"`
		} `json:"message"`
	}
	if err := json.Unmarshal(e.Payload, &payload); err != nil {
		return nil // not ours to fix; skip
	}
	// Read the stored message: the event does not carry the Gotify extras.
	m, err := h.store.MessageByID(ctx, payload.Message.ID)
	if errors.Is(err, store.ErrNotFound) {
		return nil // deleted since
	}
	if err != nil {
		return err
	}
	mode, err := h.store.EffectiveMode(ctx, deviceID, m.ChannelID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	level := delivery.LevelFor(m.Priority, mode)
	if level == delivery.None {
		return nil // muted on this device
	}
	appID, ok := apps[m.ChannelID]
	if !ok {
		ch, err := h.store.ChannelByID(ctx, m.ChannelID)
		if err != nil {
			return nil
		}
		appID = ch.AppID()
		apps[m.ChannelID] = appID
	}
	frame, err := json.Marshal(toGotify(m, appID, level, h.imageURL))
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return conn.Write(wctx, websocket.MessageText, frame)
}
