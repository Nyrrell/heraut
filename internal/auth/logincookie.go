package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

// pendingLogin is what the callback needs from the start of an OIDC
// login: the state, the PKCE verifier, the nonce and the device's name.
// It travels in the login cookie, sealed (AES-GCM) with a key drawn at
// startup: the server keeps nothing per login, so anonymous requests to
// /login cannot fill anything up. A restart during a login only means
// logging in again.
type pendingLogin struct {
	State      string `json:"s"`
	Verifier   string `json:"v"`
	Nonce      string `json:"n"`
	DeviceName string `json:"d"`
	Expires    int64  `json:"e"` // Unix seconds
}

// loginSealer seals and opens pending logins.
type loginSealer struct{ aead cipher.AEAD }

func newLoginSealer() *loginSealer {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(err) // crypto/rand does not fail on supported systems
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return &loginSealer{aead: aead}
}

var errBadLoginCookie = errors.New("login cookie invalid or expired")

// The additional data binds a sealed value to this use.
var loginAD = []byte("heraut login v1")

func (s *loginSealer) seal(l pendingLogin) string {
	plain, _ := json.Marshal(l)
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(s.aead.Seal(nonce, nonce, plain, loginAD))
}

func (s *loginSealer) open(v string, now time.Time) (pendingLogin, error) {
	raw, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil || len(raw) < s.aead.NonceSize() {
		return pendingLogin{}, errBadLoginCookie
	}
	n := s.aead.NonceSize()
	plain, err := s.aead.Open(nil, raw[:n], raw[n:], loginAD)
	if err != nil {
		return pendingLogin{}, errBadLoginCookie
	}
	var l pendingLogin
	if json.Unmarshal(plain, &l) != nil || now.Unix() >= l.Expires {
		return pendingLogin{}, errBadLoginCookie
	}
	return l, nil
}
