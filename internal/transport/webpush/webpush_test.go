package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nyrrell/heraut/internal/media"
)

func b64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestRFC8291Vector checks Encrypt against RFC 8291, Appendix A.
func TestRFC8291Vector(t *testing.T) {
	plaintext := []byte("When I grow up, I want to be a watermelon")
	asKey, err := ecdh.P256().NewPrivateKey(b64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	if got := base64.RawURLEncoding.EncodeToString(asKey.PublicKey().Bytes()); got !=
		"BP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A8" {
		t.Fatalf("application server public key = %s", got)
	}
	keys := Keys{
		P256dh: b64(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		Auth:   b64(t, "BTBZMqHH6r4Tts7J_aSIgg"),
	}
	got, err := encrypt(plaintext, keys, asKey, b64(t, "DGv6ra1nlYgDCS1FRnbzlw"), 0)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if s := base64.RawURLEncoding.EncodeToString(got); s != want {
		t.Errorf("body =\n%s\nwant\n%s", s, want)
	}
}

// decrypt is the browser side, to check padded messages.
func decrypt(t *testing.T, body []byte, ua *ecdh.PrivateKey, auth []byte) []byte {
	t.Helper()
	salt, rs, idlen := body[:16], binary.BigEndian.Uint32(body[16:20]), int(body[20])
	asPub, err := ecdh.P256().NewPublicKey(body[21 : 21+idlen])
	if err != nil {
		t.Fatal(err)
	}
	if rs != recordSize {
		t.Errorf("rs = %d", rs)
	}
	secret, _ := ua.ECDH(asPub)
	prkKey, _ := hkdf.Extract(sha256.New, secret, auth)
	info := append(append([]byte("WebPush: info\x00"), ua.PublicKey().Bytes()...), asPub.Bytes()...)
	ikm, _ := hkdf.Expand(sha256.New, prkKey, string(info), 32)
	prk, _ := hkdf.Extract(sha256.New, ikm, salt)
	cek, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil {
		t.Fatal(err)
	}
	plain = bytes.TrimRight(plain, "\x00")
	if len(plain) == 0 || plain[len(plain)-1] != 0x02 {
		t.Fatal("missing last-record delimiter")
	}
	return plain[:len(plain)-1]
}

func newUA(t *testing.T) (*ecdh.PrivateKey, Keys) {
	t.Helper()
	ua, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	rand.Read(auth)
	return ua, Keys{P256dh: ua.PublicKey().Bytes(), Auth: auth}
}

func TestEncryptPadding(t *testing.T) {
	ua, keys := newUA(t)
	for _, c := range []struct{ n, size int }{{10, 1024}, {1024 - Overhead, 1024}, {1024 - Overhead + 1, 2048}, {3000, 3500}, {3500 - Overhead, 3500}} {
		plain := bytes.Repeat([]byte("x"), c.n)
		body, err := Encrypt(plain, keys)
		if err != nil {
			t.Fatalf("%d bytes: %v", c.n, err)
		}
		if len(body) != c.size {
			t.Errorf("%d bytes → body of %d, want %d", c.n, len(body), c.size)
		}
		if got := decrypt(t, body, ua, keys.Auth); !bytes.Equal(got, plain) {
			t.Errorf("%d bytes: round trip differs", c.n)
		}
	}
	if _, err := Encrypt(make([]byte, 3500-Overhead+1), keys); !errors.Is(err, ErrPayloadTooLarge) {
		t.Errorf("too large: %v", err)
	}
}

func TestVAPID(t *testing.T) {
	dir := t.TempDir()
	v, err := LoadVAPID(dir, "mailto:push@example.invalid")
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(dir, VAPIDFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v %v", info, err)
	}
	again, err := LoadVAPID(dir, "")
	if err != nil || again.PublicKey() != v.PublicKey() {
		t.Fatalf("reloaded key differs: %v", err)
	}
	if len(b64(t, v.PublicKey())) != 65 {
		t.Error("public key is not an uncompressed point")
	}

	now := time.Unix(1_763_694_120, 0)
	h, err := v.Authorization("https://push.example", now)
	if err != nil {
		t.Fatal(err)
	}
	rest, ok := strings.CutPrefix(h, "vapid t=")
	tok, k, ok2 := strings.Cut(rest, ", k=")
	if !ok || !ok2 || k != v.PublicKey() {
		t.Fatalf("header = %q", h)
	}
	parts := strings.Split(tok, ".")
	var claims map[string]any
	_ = json.Unmarshal(b64(t, parts[1]), &claims)
	if claims["aud"] != "https://push.example" || claims["sub"] != "mailto:push@example.invalid" ||
		claims["exp"].(float64) != float64(now.Add(12*time.Hour).Unix()) {
		t.Errorf("claims = %v", claims)
	}
	sig := b64(t, parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	x, y := elliptic.Unmarshal(elliptic.P256(), b64(t, k)) //nolint:staticcheck // test only
	pub := &ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}
	if !ecdsa.Verify(pub, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Error("bad JWT signature")
	}
}

func TestSubscriptionDecode(t *testing.T) {
	_, keys := newUA(t)
	sub := func(endpoint string) Subscription {
		var s Subscription
		s.Endpoint = endpoint
		s.Keys.P256dh = base64.RawURLEncoding.EncodeToString(keys.P256dh)
		s.Keys.Auth = base64.RawURLEncoding.EncodeToString(keys.Auth)
		return s
	}
	g := media.Guard{}
	if _, err := sub("https://fcm.googleapis.com/fcm/send/abc").Decode(g); err != nil {
		t.Errorf("valid: %v", err)
	}
	for _, e := range []string{"http://fcm.googleapis.com/x", "https://127.0.0.1/x", "https://[::1]/x",
		"https://10.0.0.1/x", "https://169.254.169.254/x", "https://u:p@push.example/x", "ftp://x", ""} {
		if _, err := sub(e).Decode(g); !errors.Is(err, ErrBadSubscription) {
			t.Errorf("%q accepted", e)
		}
	}
	bad := sub("https://push.example/x")
	bad.Keys.Auth = "AAAA"
	if _, err := bad.Decode(g); !errors.Is(err, ErrBadSubscription) {
		t.Error("short auth accepted")
	}
	bad = sub("https://push.example/x")
	bad.Keys.P256dh = base64.RawURLEncoding.EncodeToString(make([]byte, 65))
	if _, err := bad.Decode(g); !errors.Is(err, ErrBadSubscription) {
		t.Error("invalid point accepted")
	}
}

func TestSend(t *testing.T) {
	ua, keys := newUA(t)
	status := http.StatusCreated
	var got *http.Request
	var body []byte
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "30")
		}
		w.WriteHeader(status)
	}))
	l, err := net.Listen("tcp", "127.0.0.2:0")
	if err != nil {
		t.Skipf("cannot listen on 127.0.0.2: %v", err)
	}
	srv.Listener.Close()
	srv.Listener = l
	srv.StartTLS()
	defer srv.Close()
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())

	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	v, _ := NewVAPID(key, "")
	mkSender := func(allowed ...netip.Prefix) *Sender {
		return NewSender(v, SenderOptions{Allowed: allowed, TLS: &tls.Config{RootCAs: pool}})
	}
	s := mkSender(netip.MustParsePrefix("127.0.0.2/32"))
	var sub Subscription
	// The test certificate is for 127.0.0.1 and example.com: name the
	// server example.com and dial 127.0.0.2.
	s.client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		d := net.Dialer{Control: s.guard.Control}
		return d.DialContext(ctx, network, l.Addr().String())
	}
	sub.Endpoint = "https://example.com/push/abc"
	sub.Keys.P256dh = base64.RawURLEncoding.EncodeToString(keys.P256dh)
	sub.Keys.Auth = base64.RawURLEncoding.EncodeToString(keys.Auth)
	msg := Message{Payload: []byte(`{"v":1}`), Urgency: UrgencyHigh, TTL: 24 * time.Hour}

	if err := s.Send(context.Background(), sub, msg); err != nil {
		t.Fatal(err)
	}
	h := got.Header
	if h.Get("Content-Encoding") != "aes128gcm" || h.Get("TTL") != "86400" || h.Get("Urgency") != "high" ||
		h.Get("Topic") != "" || !strings.HasPrefix(h.Get("Authorization"), "vapid t=") || got.URL.Path != "/push/abc" {
		t.Errorf("request headers: %v %s", h, got.URL)
	}
	if len(body) != 1024 || string(decrypt(t, body, ua, keys.Auth)) != `{"v":1}` {
		t.Errorf("body: %d bytes", len(body))
	}

	for _, c := range []struct {
		status int
		check  func(error) bool
	}{
		{http.StatusGone, func(e error) bool { return errors.Is(e, ErrGone) }},
		{http.StatusNotFound, func(e error) bool { return errors.Is(e, ErrGone) }},
		{http.StatusForbidden, func(e error) bool { return errors.Is(e, ErrRejected) }},
		{http.StatusTooManyRequests, func(e error) bool {
			var te *TemporaryError
			return errors.As(e, &te) && te.After == 30*time.Second
		}},
		{http.StatusBadGateway, func(e error) bool { var te *TemporaryError; return errors.As(e, &te) }},
	} {
		status = c.status
		if err := s.Send(context.Background(), sub, msg); !c.check(err) {
			t.Errorf("status %d: %v", c.status, err)
		}
	}

	// Without the allowlist, the private address is refused at connection.
	status = http.StatusCreated
	strict := mkSender()
	strict.client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		d := net.Dialer{Control: strict.guard.Control}
		return d.DialContext(ctx, network, l.Addr().String())
	}
	if err := strict.Send(context.Background(), sub, msg); !errors.Is(err, media.ErrForbiddenAddress) {
		t.Errorf("private address: %v", err)
	}
}
