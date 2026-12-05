package auth

import (
	"sync"
	"time"
)

// failureGate suspends the password login for everyone after too many
// failures, whatever their addresses: the per-IP limit alone lets an
// attacker with many addresses (an IPv6 block) guess on. The owner can
// still log in through the identity provider or a rescue link.
type failureGate struct {
	mu        sync.Mutex
	failures  []time.Time // within the window, oldest first
	suspended time.Time   // until then, no password login
}

const (
	maxPasswordFailures = 20
	failureWindow       = 10 * time.Minute
	suspension          = 15 * time.Minute
)

// blocked tells how long the password login stays suspended (0: open).
func (g *failureGate) blocked(now time.Time) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	if now.Before(g.suspended) {
		return g.suspended.Sub(now)
	}
	return 0
}

// fail records a failure; it returns true when it suspends the login.
func (g *failureGate) fail(now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	cut := 0
	for cut < len(g.failures) && now.Sub(g.failures[cut]) >= failureWindow {
		cut++
	}
	g.failures = append(g.failures[cut:], now)
	if len(g.failures) < maxPasswordFailures {
		return false
	}
	g.failures = g.failures[:0]
	g.suspended = now.Add(suspension)
	return true
}

// succeed forgets the failures: the owner is in.
func (g *failureGate) succeed() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.failures = g.failures[:0]
}
