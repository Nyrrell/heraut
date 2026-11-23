// Package webpush sends notifications with the Web Push protocol: message
// encryption (RFC 8291, aes128gcm of RFC 8188), VAPID authentication
// (RFC 8292) and delivery to the push service (RFC 8030).
//
// UnifiedPush (V2) uses the same format: only the endpoint changes.
package webpush

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	saltLen    = 16
	authLen    = 16
	keyLen     = 65 // uncompressed P-256 point
	headerLen  = saltLen + 4 + 1 + keyLen
	tagLen     = 16
	recordSize = 4096
	// Overhead is what encryption adds to the plaintext (header, padding
	// delimiter, GCM tag).
	Overhead = headerLen + 1 + tagLen
)

// ErrPayloadTooLarge means the plaintext does not fit the largest size.
var ErrPayloadTooLarge = errors.New("push payload too large")

// PadSizes are the sizes encrypted bodies are padded to, so that the push
// service cannot guess the content from its length.
var PadSizes = []int{1024, 2048, 3500}

// Keys are a subscription's keys, as PushSubscription.toJSON() gives them
// (decoded from base64url).
type Keys struct {
	P256dh []byte // the browser's public key
	Auth   []byte // the authentication secret
}

// Encrypt encrypts plaintext for a subscription and pads the result to
// the next size of PadSizes.
func Encrypt(plaintext []byte, k Keys) ([]byte, error) {
	size := 0
	for _, s := range PadSizes {
		if len(plaintext)+Overhead <= s {
			size = s
			break
		}
	}
	if size == 0 {
		return nil, fmt.Errorf("%w: %d bytes", ErrPayloadTooLarge, len(plaintext))
	}
	asKey, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	return encrypt(plaintext, k, asKey, salt, size-Overhead-len(plaintext))
}

// encrypt is Encrypt with its random parts given (RFC 8291 test vectors).
func encrypt(plaintext []byte, k Keys, asKey *ecdh.PrivateKey, salt []byte, padding int) ([]byte, error) {
	if len(k.Auth) != authLen {
		return nil, errors.New("auth secret must be 16 bytes")
	}
	uaPub, err := ecdh.P256().NewPublicKey(k.P256dh)
	if err != nil {
		return nil, fmt.Errorf("p256dh: %w", err)
	}
	secret, err := asKey.ECDH(uaPub)
	if err != nil {
		return nil, err
	}
	asPub := asKey.PublicKey().Bytes()

	// RFC 8291 §3.4: combine the ECDH secret with the auth secret...
	prkKey, err := hkdf.Extract(sha256.New, secret, k.Auth)
	if err != nil {
		return nil, err
	}
	info := append(append([]byte("WebPush: info\x00"), k.P256dh...), asPub...)
	ikm, err := hkdf.Expand(sha256.New, prkKey, string(info), 32)
	if err != nil {
		return nil, err
	}
	// ...then derive the content key and nonce (RFC 8188 §2.2, §2.3).
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}

	// A single record: plaintext, the last-record delimiter, then zeros.
	record := make([]byte, len(plaintext)+1+padding, len(plaintext)+1+padding+tagLen)
	copy(record, plaintext)
	record[len(plaintext)] = 0x02
	if len(record)+tagLen > recordSize {
		return nil, ErrPayloadTooLarge
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	out := make([]byte, 0, headerLen+len(record)+tagLen)
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, recordSize)
	out = append(out, keyLen)
	out = append(out, asPub...)
	return gcm.Seal(out, nonce, record, nil), nil
}
