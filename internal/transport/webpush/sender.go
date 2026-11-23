package webpush

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nyrrell/heraut/internal/media"
)

// Errors of a delivery.
var (
	// ErrGone: the subscription no longer exists (404, 410). The transport
	// must be disabled.
	ErrGone = errors.New("push subscription gone")
	// ErrRejected: the push service refused this message for good (bad
	// request, VAPID refused, payload too large). Retrying will not help.
	ErrRejected = errors.New("push rejected")
	// ErrBadSubscription: the subscription given by a client is invalid.
	ErrBadSubscription = errors.New("invalid push subscription")
)

// TemporaryError is a failure worth retrying, possibly not before After.
type TemporaryError struct {
	Status int
	After  time.Duration // from Retry-After; 0 if absent
}

func (e *TemporaryError) Error() string { return fmt.Sprintf("push service status %d", e.Status) }

// Subscription is what PushSubscription.toJSON() gives, as stored in
// device_transports.config.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// Decode checks a subscription and returns its keys. The endpoint must be
// https and must not name a private address (heraut would then post to
// the local network for whoever registered it); a host name is checked
// when connecting.
func (s Subscription) Decode(g media.Guard) (Keys, error) {
	u, err := url.Parse(s.Endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(s.Endpoint) > 2048 {
		return Keys{}, fmt.Errorf("%w: endpoint must be an https URL", ErrBadSubscription)
	}
	if ip, err := netip.ParseAddr(strings.Trim(u.Hostname(), "[]")); err == nil {
		if err := g.Check(ip); err != nil {
			return Keys{}, fmt.Errorf("%w: %v", ErrBadSubscription, err)
		}
	}
	dec := func(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "=")) }
	p256dh, err1 := dec(s.Keys.P256dh)
	auth, err2 := dec(s.Keys.Auth)
	if err1 != nil || err2 != nil || len(auth) != authLen {
		return Keys{}, fmt.Errorf("%w: bad keys", ErrBadSubscription)
	}
	if _, err := ecdh.P256().NewPublicKey(p256dh); err != nil {
		return Keys{}, fmt.Errorf("%w: p256dh is not a P-256 point", ErrBadSubscription)
	}
	return Keys{P256dh: p256dh, Auth: auth}, nil
}

// Urgency values (RFC 8030 §5.3).
const (
	UrgencyNormal = "normal"
	UrgencyHigh   = "high"
)

// Message is one push.
type Message struct {
	Payload []byte // plaintext, JSON
	Urgency string
	TTL     time.Duration
}

// Sender posts encrypted messages to push services.
type Sender struct {
	vapid  *VAPID
	client *http.Client
	guard  media.Guard
	now    func() time.Time
}

// SenderOptions configure a Sender.
type SenderOptions struct {
	// Allowed networks may be contacted although private (a ntfy
	// distributor on the LAN, for UnifiedPush).
	Allowed []netip.Prefix
	// RootCAs replaces the system roots (tests).
	TLS *tls.Config
}

// NewSender returns a Sender. Like image downloads, connections only go to
// public addresses (checked on each connection), without proxy.
func NewSender(v *VAPID, opts SenderOptions) *Sender {
	guard := media.Guard{Allowed: opts.Allowed}
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: guard.Control}
	transport := &http.Transport{
		Proxy:                  nil,
		DialContext:            dialer.DialContext,
		TLSClientConfig:        opts.TLS,
		ForceAttemptHTTP2:      true,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  10 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
		IdleConnTimeout:        90 * time.Second,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   15 * time.Second,
		// Push services answer directly; a redirect is not followed.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Sender{vapid: v, client: client, guard: guard, now: time.Now}
}

// Guard is the address policy of the sender, to validate subscriptions.
func (s *Sender) Guard() media.Guard { return s.guard }

// VAPID returns the server's keys.
func (s *Sender) VAPID() *VAPID { return s.vapid }

// Send encrypts and posts a message. It returns nil, ErrGone, ErrRejected,
// a *TemporaryError, or a network error (temporary too).
func (s *Sender) Send(ctx context.Context, sub Subscription, m Message) error {
	keys, err := sub.Decode(s.guard)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrRejected, err)
	}
	body, err := Encrypt(m.Payload, keys)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrRejected, err)
	}
	u, _ := url.Parse(sub.Endpoint) // checked by Decode
	auth, err := s.vapid.Authorization(u.Scheme+"://"+u.Host, s.now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(m.TTL/time.Second)))
	if m.Urgency != "" {
		req.Header.Set("Urgency", m.Urgency)
	}
	// No Topic header: it would be visible to the push service.
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		return ErrGone
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		te := &TemporaryError{Status: resp.StatusCode}
		if secs, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && secs > 0 {
			te.After = time.Duration(secs) * time.Second
		}
		return te
	default:
		return fmt.Errorf("%w: status %d", ErrRejected, resp.StatusCode)
	}
}

// ParseSubscription reads a subscription from JSON.
func ParseSubscription(raw []byte) (Subscription, error) {
	var s Subscription
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, fmt.Errorf("%w: %v", ErrBadSubscription, err)
	}
	return s, nil
}
