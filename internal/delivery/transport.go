package delivery

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nyrrell/heraut/internal/store"
)

// Notification is what a transport sends for a message.
type Notification struct {
	MessageID int64
	ChannelID int64
	Level     Level
	Payload   []byte // versioned JSON, see Payload
}

// Transport sends notifications to one kind of device transport.
type Transport interface {
	Kind() string
	// Deliver returns nil, an error wrapping ErrGone (the subscription no
	// longer exists: disable the transport) or ErrRejected (this message
	// will never pass), or any other error, worth retrying (a *Retry may
	// say when).
	Deliver(ctx context.Context, t store.DeviceTransport, n Notification) error
}

var (
	ErrGone     = errors.New("transport gone")
	ErrRejected = errors.New("notification rejected")
)

// Retry is a temporary failure; After, when not zero, is the delay asked
// by the service.
type Retry struct {
	After time.Duration
	Err   error
}

func (r *Retry) Error() string { return fmt.Sprintf("temporary: %v", r.Err) }
func (r *Retry) Unwrap() error { return r.Err }
