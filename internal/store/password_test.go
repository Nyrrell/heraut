package store

import (
	"context"
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	ctx := context.Background()
	s := openTest(t)
	if _, ok, err := s.PasswordHash(ctx); ok || err != nil {
		t.Fatalf("no password yet: ok=%v err=%v", ok, err)
	}
	expires := time.Now().Add(time.Hour)
	_, mine, _ := s.CreateDeviceSession(ctx, newWebSession("h-mine", &expires))
	_, _, _ = s.CreateDeviceSession(ctx, newWebSession("h-other", &expires))
	phone, _, _ := s.CreateDeviceSession(ctx, NewSession{DeviceName: "Phone", DeviceKind: DeviceAndroid,
		TokenHash: []byte("h-app"), Kind: SessionBearer})
	// The app's WebView has a cookie session too: it stays, as the app.
	if _, err := s.ReplaceCookieSession(ctx, phone.ID, []byte("h-app-web"), expires, "WebView"); err != nil {
		t.Fatal(err)
	}

	// The first password closes nothing.
	if n, err := s.SetPassword(ctx, "$argon2id$1", false, 0); n != 0 || err != nil {
		t.Fatalf("first set: %d, %v", n, err)
	}
	if h, ok, _ := s.PasswordHash(ctx); !ok || h != "$argon2id$1" {
		t.Errorf("hash = %q, %v", h, ok)
	}
	// A change closes the other browsers' sessions only.
	n, err := s.SetPassword(ctx, "$argon2id$2", true, mine.ID)
	if n != 1 || err != nil {
		t.Fatalf("change: %d, %v", n, err)
	}
	for hash, want := range map[string]bool{"h-mine": true, "h-other": false, "h-app": true, "h-app-web": true} {
		if _, _, err := s.SessionByTokenHash(ctx, []byte(hash)); (err == nil) != want {
			t.Errorf("session %s: err=%v, want valid=%v", hash, err, want)
		}
	}
	if h, _, _ := s.PasswordHash(ctx); h != "$argon2id$2" {
		t.Errorf("hash after change = %q", h)
	}
	if err := s.ClearPassword(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.PasswordHash(ctx); ok {
		t.Error("password still set after clear")
	}
}
