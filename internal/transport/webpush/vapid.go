package webpush

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// VAPIDFile is the name of the VAPID key in the data directory. Losing it
// invalidates every subscription: it is backed up with the data.
const VAPIDFile = "vapid.pem"

// VAPID identifies heraut to push services (RFC 8292).
type VAPID struct {
	key     *ecdsa.PrivateKey
	public  []byte // uncompressed point
	contact string // JWT "sub"
}

// LoadVAPID reads the key in dir, creating it on first start. contact is
// the "sub" claim: a mailto: or https: URL, neutral (push services see it).
func LoadVAPID(dir, contact string) (*VAPID, error) {
	path := filepath.Join(dir, VAPIDFile)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return nil, err
		}
		pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
		if err := os.WriteFile(path, pemBytes, 0o600); err != nil {
			return nil, err
		}
		return NewVAPID(key, contact)
	}
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("%s: no PEM block", path)
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%s: not a P-256 key", path)
	}
	return NewVAPID(key, contact)
}

// NewVAPID uses a given key (tests).
func NewVAPID(key *ecdsa.PrivateKey, contact string) (*VAPID, error) {
	pub, err := key.PublicKey.ECDH()
	if err != nil {
		return nil, err
	}
	return &VAPID{key: key, public: pub.Bytes(), contact: contact}, nil
}

// PublicKey is the applicationServerKey of pushManager.subscribe, in
// base64url.
func (v *VAPID) PublicKey() string { return base64.RawURLEncoding.EncodeToString(v.public) }

// Authorization returns the Authorization header for a push service
// (audience: its origin, e.g. https://fcm.googleapis.com).
func (v *VAPID) Authorization(audience string, now time.Time) (string, error) {
	enc := base64.RawURLEncoding
	header := enc.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims := map[string]any{"aud": audience, "exp": now.Add(12 * time.Hour).Unix()}
	if v.contact != "" {
		claims["sub"] = v.contact
	}
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	signed := header + "." + enc.EncodeToString(body)
	digest := sha256.Sum256([]byte(signed))
	r, s, err := ecdsa.Sign(rand.Reader, v.key, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return "vapid t=" + signed + "." + enc.EncodeToString(sig) + ", k=" + v.PublicKey(), nil
}
