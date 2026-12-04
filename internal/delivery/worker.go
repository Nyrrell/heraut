package delivery

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/nyrrell/heraut/internal/store"
)

const (
	// MessageTTL: after this, a notification is no longer worth sending
	// (also the TTL given to push services).
	MessageTTL = 24 * time.Hour
	// MaxAttempts bounds the retries of one delivery.
	MaxAttempts = 8
	batchSize   = 50
	parallel    = 4
	idleWait    = 5 * time.Minute
)

// Worker sends the queued deliveries.
type Worker struct {
	store      *store.Store
	log        *slog.Logger
	presence   *Presence
	transports map[string]Transport
	now        func() time.Time
}

// NewWorker returns a worker using the given transports.
func NewWorker(st *store.Store, logger *slog.Logger, presence *Presence, transports ...Transport) *Worker {
	w := &Worker{store: st, log: logger, presence: presence, transports: map[string]Transport{}, now: time.Now}
	for _, t := range transports {
		w.transports[t.Kind()] = t
	}
	return w
}

// Run sends deliveries until ctx ends. wake receives a value when new
// messages may have been queued (the hub).
func (w *Worker) Run(ctx context.Context, wake <-chan struct{}) {
	for {
		w.RunOnce(ctx)
		wait := idleWait
		if next, ok, err := w.store.NextDeliveryAt(ctx); err == nil && ok {
			wait = min(max(next.Sub(w.now()), 0), idleWait)
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// RunOnce sends every delivery that is due.
func (w *Worker) RunOnce(ctx context.Context) {
	for ctx.Err() == nil {
		due, err := w.store.DueDeliveries(ctx, w.now(), batchSize)
		if err != nil {
			if ctx.Err() == nil {
				w.log.Error("deliveries", "error", err)
			}
			return
		}
		if len(due) == 0 {
			return
		}
		var wg sync.WaitGroup
		sem := make(chan struct{}, parallel)
		for _, d := range due {
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				w.deliver(ctx, d)
			}()
		}
		wg.Wait()
		if len(due) < batchSize {
			return
		}
	}
}

func (w *Worker) finish(ctx context.Context, d store.Delivery, status, reason string) {
	if err := w.store.FinishDelivery(ctx, d.ID, status, reason); err != nil && ctx.Err() == nil {
		w.log.Error("delivery", "id", d.ID, "error", err)
	}
}

func (w *Worker) deliver(ctx context.Context, d store.Delivery) {
	t, err := w.store.TransportByID(ctx, d.TransportID)
	if errors.Is(err, store.ErrNotFound) {
		return // deleted with its deliveries in between
	}
	if err != nil {
		w.log.Error("delivery", "id", d.ID, "error", err)
		return
	}
	switch {
	case !t.Enabled:
		w.finish(ctx, d, store.DeliverySkipped, "transport disabled")
		return
	case w.now().Sub(d.CreatedAt) > MessageTTL:
		w.finish(ctx, d, store.DeliveryFailed, "expired")
		return
	case d.Kind == store.DeliveryNotify && d.Attempts == 0 && w.presence.Visible(t.DeviceID):
		// Shown by the open app; a later retry is sent anyway.
		w.finish(ctx, d, store.DeliverySkipped, "on screen")
		return
	}
	tr, ok := w.transports[t.Kind]
	if !ok {
		w.finish(ctx, d, store.DeliveryFailed, "no transport for "+t.Kind)
		return
	}
	n, err := w.notification(ctx, d, t)
	if errors.Is(err, store.ErrNotFound) {
		return // message deleted in between
	}
	if err != nil {
		w.log.Error("delivery payload", "id", d.ID, "error", err)
		return
	}

	err = tr.Deliver(ctx, t, n)
	switch {
	case err == nil:
		w.finish(ctx, d, store.DeliverySent, "")
		_ = w.store.TransportResult(ctx, t.ID, true, false)
	case errors.Is(err, ErrGone):
		w.log.Info("push subscription gone, transport disabled", "device", t.DeviceID, "transport", t.ID)
		w.finish(ctx, d, store.DeliveryFailed, err.Error())
		_ = w.store.TransportResult(ctx, t.ID, false, true)
	case errors.Is(err, ErrRejected):
		w.log.Warn("push rejected", "device", t.DeviceID, "transport", t.ID, "error", err)
		w.finish(ctx, d, store.DeliveryFailed, err.Error())
		_ = w.store.TransportResult(ctx, t.ID, false, false)
	case ctx.Err() != nil:
		// Stopping: the delivery stays pending for the next start.
	default:
		if d.Attempts+1 >= MaxAttempts {
			w.log.Warn("push failed", "device", t.DeviceID, "transport", t.ID, "attempts", d.Attempts+1, "error", err)
			w.finish(ctx, d, store.DeliveryFailed, err.Error())
			return
		}
		delay := Backoff(d.Attempts)
		var r *Retry
		if errors.As(err, &r) && r.After > delay {
			delay = min(r.After, time.Hour)
		}
		if err := w.store.RetryDelivery(ctx, d.ID, w.now().Add(delay), err.Error()); err != nil && ctx.Err() == nil {
			w.log.Error("delivery", "id", d.ID, "error", err)
		}
	}
}

// Backoff is the delay before attempt n+1: 30 s, 1 min, 2 min... 1 h.
func Backoff(attempts int) time.Duration {
	return min(30*time.Second<<attempts, time.Hour)
}

func (w *Worker) notification(ctx context.Context, d store.Delivery, t store.DeviceTransport) (Notification, error) {
	m, err := w.store.MessageByID(ctx, d.MessageID)
	if err != nil {
		return Notification{}, err
	}
	if d.Kind == store.DeliveryDismiss {
		payload, err := DismissPayload(m.ChannelID, m.ID)
		return Notification{MessageID: m.ID, ChannelID: m.ChannelID, Level: Silent, Payload: payload}, err
	}
	ch, err := w.store.ChannelByID(ctx, m.ChannelID)
	if err != nil {
		return Notification{}, err
	}
	unread, err := w.store.Unread(ctx, ch.ID)
	if err != nil {
		return Notification{}, err
	}
	payload, err := BuildPayload(m, ch, Level(d.Level), unread, t.PayloadMode)
	if err != nil {
		return Notification{}, err
	}
	return Notification{MessageID: m.ID, ChannelID: ch.ID, Level: Level(d.Level), Payload: payload}, nil
}

// SendTest sends a test notification to a transport, now, and returns the
// transport's error.
func (w *Worker) SendTest(ctx context.Context, t store.DeviceTransport) error {
	tr, ok := w.transports[t.Kind]
	if !ok {
		return ErrRejected
	}
	payload, err := TestPayload(w.now())
	if err != nil {
		return err
	}
	err = tr.Deliver(ctx, t, Notification{Level: Normal, Payload: payload})
	switch {
	case err == nil:
		_ = w.store.TransportResult(ctx, t.ID, true, false)
	case errors.Is(err, ErrGone):
		_ = w.store.TransportResult(ctx, t.ID, false, true)
	}
	return err
}
