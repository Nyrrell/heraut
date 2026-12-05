package auth

import (
	"strings"
	"testing"
	"time"
)

func TestLoginSealer(t *testing.T) {
	s := newLoginSealer()
	now := time.Unix(1_763_694_120, 0)
	l := pendingLogin{State: "st_x", Verifier: "v", Nonce: "nc_x", DeviceName: "Firefox - Linux", Expires: now.Add(loginTTL).Unix()}
	sealed := s.seal(l)
	if strings.Contains(sealed, "st_x") || strings.Contains(sealed, "Firefox") {
		t.Error("the cookie shows its content")
	}
	if got, err := s.open(sealed, now); err != nil || got != l {
		t.Fatalf("open = %+v, %v", got, err)
	}
	if _, err := s.open(sealed, now.Add(loginTTL)); err == nil {
		t.Error("expired login opened")
	}
	b := []byte(sealed)
	b[len(b)/2] ^= 1
	if _, err := s.open(string(b), now); err == nil {
		t.Error("tampered cookie opened")
	}
	if _, err := newLoginSealer().open(sealed, now); err == nil {
		t.Error("cookie of another key (before a restart) opened")
	}
	for _, bad := range []string{"", "x", "!!!"} {
		if _, err := s.open(bad, now); err == nil {
			t.Errorf("open(%q) succeeded", bad)
		}
	}
}
