package password

import (
	"strings"
	"testing"
)

func TestHashVerify(t *testing.T) {
	h, err := Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("hash = %s", h)
	}
	if !Verify("correct horse", h) {
		t.Error("the right password is refused")
	}
	for _, wrong := range []string{"", "correct hors", "Correct horse", "correct horse "} {
		if Verify(wrong, h) {
			t.Errorf("%q accepted", wrong)
		}
	}
	h2, _ := Hash("correct horse")
	if h2 == h {
		t.Error("two hashes of the same password share their salt")
	}
	for _, bad := range []string{"", "$argon2id$", "$bcrypt$x$y$z$w", strings.Replace(h, "v=19", "v=16", 1)} {
		if Verify("correct horse", bad) {
			t.Errorf("malformed hash %q accepted", bad)
		}
	}
}

func TestCheck(t *testing.T) {
	if Check("short") != ErrTooShort || Check(strings.Repeat("é", 8)) != nil || Check(strings.Repeat("a", 257)) != ErrTooLong {
		t.Error("length bounds")
	}
	if _, err := Hash("short"); err != ErrTooShort {
		t.Errorf("Hash(short) = %v", err)
	}
}
