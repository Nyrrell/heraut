// Package hub wakes the real-time streams when the event log changes.
//
// It carries no data: a woken stream reads the new events from the
// database, from its own position. Live delivery and catch-up after a
// reconnection are then the same code, and a slow stream cannot lose an
// event (it can only be woken once for several events).
package hub

import "sync"

// Hub is safe for concurrent use.
type Hub struct {
	mu     sync.Mutex
	subs   map[chan struct{}]struct{}
	done   chan struct{}
	closed bool
}

// New returns an open hub.
func New() *Hub {
	return &Hub{subs: make(map[chan struct{}]struct{}), done: make(chan struct{})}
}

// Notify wakes every subscriber. It never blocks.
func (h *Hub) Notify() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.subs {
		select {
		case c <- struct{}{}:
		default: // already has a pending wake-up
		}
	}
}

// Subscribe returns a channel that receives a value after each Notify,
// and a function to unsubscribe.
func (h *Hub) Subscribe() (<-chan struct{}, func()) {
	c := make(chan struct{}, 1)
	h.mu.Lock()
	h.subs[c] = struct{}{}
	h.mu.Unlock()
	return c, func() {
		h.mu.Lock()
		delete(h.subs, c)
		h.mu.Unlock()
	}
}

// Subscribers returns the number of open subscriptions.
func (h *Hub) Subscribers() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// Done is closed by Close: streams must end, the server is stopping.
func (h *Hub) Done() <-chan struct{} {
	return h.done
}

// Close ends every stream. It is safe to call more than once.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.closed {
		h.closed = true
		close(h.done)
	}
}
