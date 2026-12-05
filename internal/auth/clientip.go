package auth

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/nyrrell/heraut/internal/lang"
)

// ClientIP returns the address of the client. X-Forwarded-For is only
// believed when the connection comes from a trusted proxy, and then read
// from the right: the rightmost address that is not itself a trusted proxy
// is the client (anything further left can be forged by the client).
func ClientIP(r *http.Request, trusted []netip.Prefix) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	remote, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	remote = remote.Unmap()
	if !isTrusted(remote, trusted) {
		return remote
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		addr = addr.Unmap()
		if !isTrusted(addr, trusted) {
			return addr
		}
	}
	return remote
}

func isTrusted(addr netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// ipLimiter limits attempts per client IP on the unauthenticated routes
// that check a secret (OIDC callback, rescue link, password, pairing):
// 5 per minute. An IPv6 client counts by its /64, the block a single
// host or customer usually gets: per address, rotating within it would
// escape the limit.
type ipLimiter struct {
	mu      sync.Mutex
	now     func() time.Time
	buckets map[netip.Addr]*rate.Limiter
}

const (
	attemptsPerMinute = 5
	maxTrackedIPs     = 10000
)

func newIPLimiter(now func() time.Time) *ipLimiter {
	return &ipLimiter{now: now, buckets: make(map[netip.Addr]*rate.Limiter)}
}

// limitKey is what the limit counts: the address, or its /64 for IPv6.
func limitKey(ip netip.Addr) netip.Addr {
	if ip.Is6() && !ip.Is4In6() {
		return netip.PrefixFrom(ip, 64).Masked().Addr()
	}
	return ip
}

func (l *ipLimiter) allow(ip netip.Addr) bool {
	ip = limitKey(ip)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b := l.buckets[ip]
	if b == nil {
		if len(l.buckets) >= maxTrackedIPs {
			// Forget the IPs whose bucket is full again: they are not
			// being limited anymore.
			for k, v := range l.buckets {
				if v.TokensAt(now) >= attemptsPerMinute {
					delete(l.buckets, k)
				}
			}
		}
		b = rate.NewLimiter(rate.Every(time.Minute/attemptsPerMinute), attemptsPerMinute)
		l.buckets[ip] = b
	}
	return b.AllowN(now, 1)
}

// AllowAttempt takes one attempt from the client IP's budget (5 per
// minute). Other packages call it before checking a secret sent without a
// session (pairing codes of the Android app).
func (s *Service) AllowAttempt(r *http.Request) bool {
	s.warnUntrustedProxy(r)
	return s.ipLimit.allow(ClientIP(r, s.trusted))
}

// warnUntrustedProxy logs once that a request carried X-Forwarded-For
// from a peer that is not a trusted proxy: behind a reverse proxy left
// out of HERAUT_TRUSTED_PROXIES, every client has the proxy's address and
// shares a single budget of attempts, which anyone can use up.
func (s *Service) warnUntrustedProxy(r *http.Request) {
	if r.Header.Get("X-Forwarded-For") == "" {
		return
	}
	peer := ClientIP(r, nil)
	if !peer.IsValid() || isTrusted(peer, s.trusted) {
		return
	}
	s.proxyWarning.Do(func() {
		s.log.Warn("X-Forwarded-For received from a peer that is not a trusted proxy: behind a reverse proxy, "+
			"set HERAUT_TRUSTED_PROXIES, or every client shares one limit of login attempts", "peer", peer.String())
	})
}

// TrustedProxies returns the proxies whose X-Forwarded-For is believed.
func (s *Service) TrustedProxies() []netip.Prefix {
	return s.trusted
}

func (s *Service) allowAttempt(w http.ResponseWriter, r *http.Request) bool {
	if s.AllowAttempt(r) {
		return true
	}
	w.Header().Set("Retry-After", "60")
	l := lang.FromRequest(r)
	writePage(w, r, http.StatusTooManyRequests, page{Title: l.Pick("Too many attempts", "Trop de tentatives"),
		Message: l.Pick("Try again in a minute.", "Réessaie dans une minute.")})
	return false
}
