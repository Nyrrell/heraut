// Package tokens generates and hashes ingest tokens.
//
// Formats (the secret part carries 256 bits or more of randomness):
//
//	native   nt_<prefix>_<secret>          Authorization: Bearer
//	gotify   gt_<prefix>_<secret>          X-Gotify-Key, ?token= or Bearer
//	discord  /api/webhooks/<id>/<token>    id: 19 digits, token: 68 chars
//
// <prefix> is 8 lowercase base32 characters, random and independent of the
// secret (for discord it appears nowhere in the URL). It is not secret: it
// is shown
// in listings and used to name a token on the command line. Only the
// SHA-256 of the secret part sent by the client is stored. A slow hash
// (Argon2, bcrypt) would add nothing for random 256-bit secrets.
package tokens

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"fmt"
	"math/big"
	"strings"
)

// Token kinds.
const (
	KindNative  = "native"
	KindGotify  = "gotify"
	KindDiscord = "discord"
)

// Generated is a new token. Plain is shown once to the user and never
// stored.
type Generated struct {
	Kind string
	// Plain is what the client sends: the full token for native and gotify,
	// the {token} path segment for discord.
	Plain     string
	Prefix    string
	WebhookID string // discord only
	Hash      []byte // SHA-256 of Plain
}

var lowerBase32 = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// Generate returns a new random token of the given kind.
func Generate(kind string) (Generated, error) {
	g := Generated{Kind: kind, Prefix: NewPrefix()}
	switch kind {
	case KindNative, KindGotify:
		tag := "nt_"
		if kind == KindGotify {
			tag = "gt_"
		}
		g.Plain = tag + g.Prefix + "_" + base64.RawURLEncoding.EncodeToString(randomBytes(32))
	case KindDiscord:
		// Discord webhook ids are 64-bit snowflakes, written in decimal.
		// Some client libraries check that the id is numeric, so keep the
		// same shape: 19 digits without a leading zero.
		n, err := rand.Int(rand.Reader, big.NewInt(8e18))
		if err != nil {
			panic(err) // crypto/rand never fails on supported platforms
		}
		g.WebhookID = n.Add(n, big.NewInt(1e18)).String()
		g.Plain = base64.RawURLEncoding.EncodeToString(randomBytes(51)) // 68 characters
	default:
		return Generated{}, fmt.Errorf("unknown token kind %q (want native, gotify or discord)", kind)
	}
	g.Hash = Hash(g.Plain)
	return g, nil
}

// NewPrefix returns a random token prefix: 8 lowercase base32 characters.
// It is used alone for tokens whose secret comes from elsewhere (import of
// Gotify application tokens).
func NewPrefix() string {
	return lowerBase32.EncodeToString(randomBytes(5))
}

// Hash returns the value stored for a token.
func Hash(plain string) []byte {
	sum := sha256.Sum256([]byte(plain))
	return sum[:]
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never returns an error (Go ≥ 1.24)
	return b
}

// NewSecret returns tag + "_" + 256 random bits in base64url, for session
// tokens and login links.
func NewSecret(tag string) string {
	return tag + "_" + base64.RawURLEncoding.EncodeToString(randomBytes(32))
}

// pairingAlphabet is Crockford's base32: no I, L, O or U, so that a code
// read on one screen and typed on another is not misread.
var pairingAlphabet = base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding)

// NewPairingCode returns a code to type into an app, e.g.
// "7KQ2-M9XD-4TBN-W3HF" (80 bits; it is single-use and expires in minutes).
func NewPairingCode() string {
	s := pairingAlphabet.EncodeToString(randomBytes(10)) // 16 characters
	return s[0:4] + "-" + s[4:8] + "-" + s[8:12] + "-" + s[12:16]
}

// NormalizePairingCode undoes what a user may do when typing a code:
// lowercase, spaces or missing dashes, and the letters Crockford's base32
// reads as digits (O → 0, I and L → 1).
func NormalizePairingCode(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch r {
		case ' ', '-', '\t':
			continue
		case 'O':
			r = '0'
		case 'I', 'L':
			r = '1'
		}
		b.WriteRune(r)
	}
	n := b.String()
	if len(n) != 16 {
		return n
	}
	return n[0:4] + "-" + n[4:8] + "-" + n[8:12] + "-" + n[12:16]
}

// PrefixOf derives a stable prefix from a secret's hash, for tokens
// declared in a file without one.
func PrefixOf(hash []byte) string {
	return lowerBase32.EncodeToString(hash[:5])
}
