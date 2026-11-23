package media

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Signer makes blob URLs that work without a session, for clients that
// load images on their own (the Gotify app loads bigImageUrl without its
// token). The signature is an HMAC of the hash with a key kept in the
// data directory: knowing an image is not enough to build its URL.
type Signer struct {
	key []byte
}

// KeyFile is the name of the signing key in the data directory.
const KeyFile = "blob.key"

// LoadSigner reads the key in dir, creating it on first start.
func LoadSigner(dir string) (*Signer, error) {
	path := filepath.Join(dir, KeyFile)
	key, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, key, 0o600); err != nil {
			return nil, err
		}
		return &Signer{key: key}, nil
	}
	if err != nil {
		return nil, err
	}
	if len(key) < 32 {
		return nil, fmt.Errorf("%s: key too short", path)
	}
	return &Signer{key: key}, nil
}

// NewSigner uses a given key (tests).
func NewSigner(key []byte) *Signer { return &Signer{key: key} }

// Sign returns the signature of a blob hash.
func (s *Signer) Sign(sha string) string {
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte("blob:" + sha))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:18])
}

// Verify checks a signature in constant time.
func (s *Signer) Verify(sha, sig string) bool {
	return hmac.Equal([]byte(s.Sign(sha)), []byte(sig))
}

// SignedURL is the absolute, signed URL of a blob.
func (s *Signer) SignedURL(publicURL, sha string) string {
	return publicURL + Path(sha) + "?sig=" + s.Sign(sha)
}
