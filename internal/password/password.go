// Package password hashes the owner's login password with argon2id and
// checks it. The hash is stored in the PHC string format:
//
//	$argon2id$v=19$m=19456,t=2,p=1$<salt>$<key>
//
// with the parameters OWASP recommends at the least (19 MiB, 2 passes),
// kept low enough for a small server: logins are rare and rate limited.
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// MinLength and MaxLength bound a password, in characters.
const (
	MinLength = 8
	MaxLength = 256
)

const (
	memory  = 19 * 1024 // KiB
	time    = 2
	threads = 1
	keyLen  = 32
	saltLen = 16
)

var b64 = base64.RawStdEncoding

// ErrTooShort and ErrTooLong: the password is refused before hashing.
var (
	ErrTooShort = fmt.Errorf("must be %d characters at least", MinLength)
	ErrTooLong  = fmt.Errorf("must be %d characters at most", MaxLength)
)

// Check tells whether a password may be set.
func Check(pw string) error {
	switch n := utf8.RuneCountInString(pw); {
	case n < MinLength:
		return ErrTooShort
	case n > MaxLength:
		return ErrTooLong
	}
	return nil
}

// Hash returns the encoded argon2id hash of pw, with a new random salt.
func Hash(pw string) (string, error) {
	if err := Check(pw); err != nil {
		return "", err
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, time, memory, threads, keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memory, time, threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// MaxConcurrent bounds the checks computed at once: each takes 19 MiB, and
// a burst of login attempts must not exhaust the server's memory.
const MaxConcurrent = 2

var slots = make(chan struct{}, MaxConcurrent)

// ErrBusy: no slot was free before the context ended.
var ErrBusy = errors.New("too many password checks at once")

// Slot waits for one of the MaxConcurrent check slots until ctx ends; the
// caller calls Verify while holding it, then release.
func Slot(ctx context.Context) (release func(), err error) {
	select {
	case slots <- struct{}{}:
		return func() { <-slots }, nil
	case <-ctx.Done():
		return nil, ErrBusy
	}
}

// Verify tells whether pw matches an encoded hash made by Hash (with
// whatever parameters it records). A malformed hash never matches.
func Verify(pw, encoded string) bool {
	m, t, p, salt, key, err := decode(encoded)
	if err != nil || utf8.RuneCountInString(pw) > MaxLength {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(key)))
	return subtle.ConstantTimeCompare(got, key) == 1
}

func decode(encoded string) (m, t uint32, p uint8, salt, key []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return 0, 0, 0, nil, nil, errors.New("not an argon2id hash")
	}
	var v int
	if _, err = fmt.Sscanf(parts[2], "v=%d", &v); err != nil || v != argon2.Version {
		return 0, 0, 0, nil, nil, errors.New("unsupported argon2 version")
	}
	if _, err = fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || m == 0 || t == 0 || p == 0 {
		return 0, 0, 0, nil, nil, errors.New("bad argon2 parameters")
	}
	if salt, err = b64.DecodeString(parts[4]); err != nil {
		return
	}
	if key, err = b64.DecodeString(parts[5]); err != nil || len(key) == 0 {
		return 0, 0, 0, nil, nil, errors.New("bad argon2 key")
	}
	return m, t, p, salt, key, nil
}
