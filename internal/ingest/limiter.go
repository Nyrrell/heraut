package ingest

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// limiter holds one token bucket per ingest token, in memory: a restart
// resets the buckets, which is acceptable for a personal server.
type limiter struct {
	mu      sync.Mutex
	now     func() time.Time
	buckets map[int64]*bucket
}

type bucket struct {
	perMin int
	lim    *rate.Limiter
}

func newLimiter(now func() time.Time) *limiter {
	return &limiter{now: now, buckets: make(map[int64]*bucket)}
}

// allow takes one message from the token's bucket. When the bucket is
// empty it returns false and how long to wait. A change of the token's
// rate replaces its bucket.
func (l *limiter) allow(tokenID int64, perMin int) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.buckets[tokenID]
	if b == nil || b.perMin != perMin {
		burst := min(burstPerToken, perMin)
		b = &bucket{perMin: perMin, lim: rate.NewLimiter(rate.Limit(float64(perMin)/60), burst)}
		l.buckets[tokenID] = b
	}
	now := l.now()
	r := b.lim.ReserveN(now, 1)
	if !r.OK() {
		return false, time.Minute
	}
	if d := r.DelayFrom(now); d > 0 {
		r.CancelAt(now)
		return false, d
	}
	return true, 0
}
