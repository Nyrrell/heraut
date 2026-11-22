package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func newWebSession(hash string, expires *time.Time) NewSession {
	return NewSession{
		DeviceName: "PC bureau", DeviceKind: DeviceWeb, TokenHash: []byte(hash),
		Kind: SessionCookie, ExpiresAt: expires, UserAgent: "Firefox", OIDCSub: "uuid-1",
	}
}

func TestDeviceSessions(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	start := s.now()
	expires := start.Add(90 * 24 * time.Hour)

	d, sess, err := s.CreateDeviceSession(ctx, newWebSession("h1", &expires))
	if err != nil {
		t.Fatal(err)
	}
	gotSess, gotDev, err := s.SessionByTokenHash(ctx, []byte("h1"))
	if err != nil {
		t.Fatal(err)
	}
	if gotSess.ID != sess.ID || gotDev.ID != d.ID || gotDev.Name != "PC bureau" || gotDev.Kind != DeviceWeb ||
		!gotSess.ExpiresAt.Equal(time.UnixMilli(expires.UnixMilli())) {
		t.Errorf("session = %+v, device = %+v", gotSess, gotDev)
	}
	if _, _, err := s.SessionByTokenHash(ctx, []byte("nope")); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown hash: %v", err)
	}

	// Expiry, then sliding it.
	s.now = func() time.Time { return expires.Add(time.Second) }
	if _, _, err := s.SessionByTokenHash(ctx, []byte("h1")); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired session: err = %v, want ErrNotFound", err)
	}
	s.now = func() time.Time { return start.Add(time.Hour) }
	later := expires.Add(time.Hour)
	if err := s.TouchSession(ctx, gotSess, &later); err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return expires.Add(time.Second) }
	if _, dev, err := s.SessionByTokenHash(ctx, []byte("h1")); err != nil || !dev.LastSeenAt.Equal(start.Add(time.Hour)) {
		t.Errorf("after sliding: %+v, %v", dev, err)
	}

	// Bearer sessions without expiry.
	_, bearer, err := s.CreateDeviceSession(ctx, NewSession{DeviceName: "Gotify", DeviceKind: DeviceGotify,
		TokenHash: []byte("h2"), Kind: SessionGotify})
	if err != nil || bearer.ExpiresAt != nil {
		t.Fatalf("bearer = %+v, %v", bearer, err)
	}
	s.now = func() time.Time { return start.Add(10 * 365 * 24 * time.Hour) }
	if _, _, err := s.SessionByTokenHash(ctx, []byte("h2")); err != nil {
		t.Errorf("long-lived session: %v", err)
	}
}

func TestCreateDeviceSessionRejects(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	if _, _, err := s.CreateDeviceSession(ctx, newWebSession("h1", nil)); err != nil {
		t.Fatal(err)
	}
	dup := newWebSession("h1", nil)
	noName := newWebSession("h2", nil)
	noName.DeviceName = " "
	badKind := newWebSession("h3", nil)
	badKind.DeviceKind = "tv"
	for name, ns := range map[string]NewSession{"duplicate hash": dup, "no name": noName, "bad kind": badKind} {
		if _, _, err := s.CreateDeviceSession(ctx, ns); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestLogoutAndRevoke(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	_, a, _ := s.CreateDeviceSession(ctx, newWebSession("a", nil))
	devB, _, _ := s.CreateDeviceSession(ctx, newWebSession("b", nil))

	if err := s.DeleteSession(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SessionByTokenHash(ctx, []byte("a")); !errors.Is(err, ErrNotFound) {
		t.Errorf("after logout: %v", err)
	}
	if err := s.DeleteSession(ctx, a.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second logout: %v", err)
	}

	_, sessB, _ := s.SessionByTokenHash(ctx, []byte("b"))
	if ok, err := s.SessionValid(ctx, sessB.ID); !ok || err != nil {
		t.Errorf("valid session reported invalid: %v", err)
	}
	if err := s.RevokeDevice(ctx, devB.ID); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.SessionValid(ctx, sessB.ID); ok {
		t.Error("session of a revoked device reported valid")
	}
	if _, _, err := s.SessionByTokenHash(ctx, []byte("b")); !errors.Is(err, ErrNotFound) {
		t.Errorf("after revoke: %v", err)
	}
	devices, _ := s.Devices(ctx)
	if len(devices) != 2 || devices[1].ID != devB.ID || devices[1].RevokedAt == nil {
		t.Errorf("devices = %+v (revoked listed last)", devices)
	}
	if err := s.RevokeDevice(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown device: %v", err)
	}
}

func TestOneTimeCodes(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	start := s.now()

	if _, err := s.CreateOneTimeCode(ctx, CodePairGotify, []byte("c1"), "Pixel - Gotify", 10*time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConsumeOneTimeCode(ctx, CodeLoginLink, []byte("c1")); !errors.Is(err, ErrNotFound) {
		t.Errorf("other kind: %v", err)
	}
	name, err := s.ConsumeOneTimeCode(ctx, CodePairGotify, []byte("c1"))
	if err != nil || name != "Pixel - Gotify" {
		t.Errorf("consume = %q, %v", name, err)
	}
	if _, err := s.ConsumeOneTimeCode(ctx, CodePairGotify, []byte("c1")); !errors.Is(err, ErrNotFound) {
		t.Errorf("reuse: %v", err)
	}

	if _, err := s.CreateOneTimeCode(ctx, CodeLoginLink, []byte("c2"), "", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return start.Add(5 * time.Minute) }
	if _, err := s.ConsumeOneTimeCode(ctx, CodeLoginLink, []byte("c2")); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired: %v", err)
	}

	// Creating a code purges used and expired ones.
	if _, err := s.CreateOneTimeCode(ctx, CodeLoginLink, []byte("c3"), "", 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM one_time_codes").Scan(&n)
	if n != 1 {
		t.Errorf("codes left = %d, want 1", n)
	}
	if _, err := s.CreateOneTimeCode(ctx, "magic", []byte("c4"), "", time.Minute); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad kind: %v", err)
	}
}
