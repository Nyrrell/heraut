package auth

import (
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/nyrrell/heraut/internal/lang"
)

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.89.0.0/24")}
	tests := []struct {
		name, remote, xff, want string
	}{
		{"direct", "203.0.113.7:5000", "", "203.0.113.7"},
		{"untrusted peer, forged header", "203.0.113.7:5000", "1.2.3.4", "203.0.113.7"},
		{"through proxy", "10.89.0.2:5000", "198.51.100.9", "198.51.100.9"},
		{"client forges the left part", "10.89.0.2:5000", "1.2.3.4, 198.51.100.9", "198.51.100.9"},
		{"several trusted hops", "10.89.0.2:5000", "198.51.100.9, 10.89.0.3", "198.51.100.9"},
		{"proxy without header", "10.89.0.2:5000", "", "10.89.0.2"},
		{"garbage header", "10.89.0.2:5000", "not-an-ip", "10.89.0.2"},
		{"ipv6", "[2001:db8::1]:5000", "", "2001:db8::1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tt.remote
			if tt.xff != "" {
				r.Header.Set("X-Forwarded-For", tt.xff)
			}
			if got := ClientIP(r, trusted).String(); got != tt.want {
				t.Errorf("ClientIP = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestIPLimiter(t *testing.T) {
	now := time.Unix(1_763_694_120, 0)
	l := newIPLimiter(func() time.Time { return now })
	a, b := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")
	for i := range attemptsPerMinute {
		if !l.allow(a) {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	if l.allow(a) {
		t.Error("attempt over the limit allowed")
	}
	if !l.allow(b) {
		t.Error("another IP is limited")
	}
	now = now.Add(time.Minute / attemptsPerMinute)
	if !l.allow(a) {
		t.Error("no new attempt after the refill delay")
	}
}

func TestDefaultDeviceName(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0":                        "Firefox - Linux",
		"Mozilla/5.0 (Linux; Android 16; Pixel 8) AppleWebKit/537.36 Chrome/140.0 Mobile Safari/537.36": "Chrome - Android",
		"curl/8.0": "Browser",
	} {
		if got := defaultDeviceName(ua, lang.EN); got != want {
			t.Errorf("defaultDeviceName(%q) = %q, want %q", ua, got, want)
		}
	}
	if got := defaultDeviceName("curl/8.0", lang.FR); got != "Navigateur" {
		t.Errorf("French default name = %q", got)
	}
}

// TestIPLimiterIPv6Block: the addresses of one IPv6 /64 share a budget,
// another /64 has its own.
func TestIPLimiterIPv6Block(t *testing.T) {
	now := time.Unix(1_763_694_120, 0)
	l := newIPLimiter(func() time.Time { return now })
	for i := range attemptsPerMinute {
		if !l.allow(netip.AddrFrom16([16]byte{0x20, 0x01, 0x0d, 0xb8, 15: byte(i + 1)})) {
			t.Fatalf("attempt %d refused", i+1)
		}
	}
	if l.allow(netip.MustParseAddr("2001:db8::ffff:1")) {
		t.Error("another address of the same /64 escapes the limit")
	}
	if !l.allow(netip.MustParseAddr("2001:db8:0:1::1")) {
		t.Error("another /64 is limited")
	}
}

func TestFailureGate(t *testing.T) {
	now := time.Unix(1_763_694_120, 0)
	var g failureGate
	for i := range maxPasswordFailures - 1 {
		if g.fail(now) {
			t.Fatalf("suspended after %d failures", i+1)
		}
	}
	// Failures older than the window no longer count.
	now = now.Add(failureWindow)
	if g.fail(now) {
		t.Fatal("old failures still counted")
	}
	for range maxPasswordFailures - 2 {
		g.fail(now)
	}
	if g.blocked(now) != 0 {
		t.Fatal("suspended too early")
	}
	if !g.fail(now) {
		t.Fatal("not suspended after the maximum of failures")
	}
	if g.blocked(now) != suspension || g.blocked(now.Add(suspension)) != 0 {
		t.Errorf("suspension: %v, then %v", g.blocked(now), g.blocked(now.Add(suspension)))
	}
	// A success forgets the failures.
	for range maxPasswordFailures - 1 {
		g.fail(now)
	}
	g.succeed()
	if g.fail(now) {
		t.Error("failures before a success still counted")
	}
}
