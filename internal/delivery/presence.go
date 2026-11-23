package delivery

import (
	"sync"
	"time"
)

// PresenceTTL is how long a "visible" report lasts: the client repeats it
// while the app is on screen, so a closed tab stops counting quickly.
const PresenceTTL = 70 * time.Second

// Presence remembers which devices show the app on screen: they get the
// message through their open stream, a push would be a duplicate.
type Presence struct {
	mu   sync.Mutex
	seen map[int64]time.Time // device → visible until
	now  func() time.Time
}

// NewPresence returns an empty Presence.
func NewPresence() *Presence {
	return &Presence{seen: map[int64]time.Time{}, now: time.Now}
}

// Set records whether a device shows the app.
func (p *Presence) Set(deviceID int64, visible bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	for id, until := range p.seen { // keep the map small
		if now.After(until) {
			delete(p.seen, id)
		}
	}
	if visible {
		p.seen[deviceID] = now.Add(PresenceTTL)
	} else {
		delete(p.seen, deviceID)
	}
}

// Visible reports whether a device showed the app recently.
func (p *Presence) Visible(deviceID int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	until, ok := p.seen[deviceID]
	return ok && !p.now().After(until)
}
