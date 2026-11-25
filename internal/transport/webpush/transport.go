package webpush

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/nyrrell/heraut/internal/delivery"
	"github.com/nyrrell/heraut/internal/store"
)

// Transport is the delivery.Transport of Web Push subscriptions (and, in
// V2, UnifiedPush ones: same protocol, see Kind).
type Transport struct {
	sender *Sender
	kind   string
}

// NewTransport sends kind's transports (store.TransportWebPush) with s.
func NewTransport(s *Sender, kind string) *Transport { return &Transport{sender: s, kind: kind} }

func (t *Transport) Kind() string { return t.kind }

// Urgency is the RFC 8030 urgency of a level. Only "high" wakes an Android
// phone in Doze at once (to be checked by measure on a real phone).
func Urgency(l delivery.Level) string {
	if l == delivery.Silent {
		return UrgencyNormal
	}
	return UrgencyHigh
}

// Deliver sends a notification to a subscription.
func (t *Transport) Deliver(ctx context.Context, dt store.DeviceTransport, n delivery.Notification) error {
	sub, err := ParseSubscription(dt.Config)
	if err != nil {
		return fmt.Errorf("%w: %v", delivery.ErrRejected, err)
	}
	err = t.sender.Send(ctx, sub, Message{Payload: n.Payload, Urgency: Urgency(n.Level), TTL: delivery.MessageTTL})
	var te *TemporaryError
	var ue *url.Error
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrGone):
		return fmt.Errorf("%w: %v", delivery.ErrGone, err)
	case errors.Is(err, ErrRejected):
		return fmt.Errorf("%w: %v", delivery.ErrRejected, err)
	case errors.As(err, &te):
		return &delivery.Retry{After: te.After, Err: te}
	case errors.As(err, &ue):
		// Keep the cause, not the URL: the endpoint is a secret of sorts.
		return &delivery.Retry{Err: ue.Err}
	}
	return &delivery.Retry{Err: err}
}
