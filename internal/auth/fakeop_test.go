package auth_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
)

// fakeOP is a minimal OpenID provider: discovery, JWKS, and a token
// endpoint that checks the client credentials and the PKCE verifier like
// Authelia does. The authorization step (user login) is skipped: a test
// grants a code directly with grant().
type fakeOP struct {
	t        *testing.T
	srv      *httptest.Server
	key      *rsa.PrivateKey
	clientID string
	secret   string

	mu       sync.Mutex
	grants   map[string]grant
	exchange int // successful token requests
}

type grant struct {
	sub, nonce, challenge string
	// audience overrides the "aud" claim (default: the client id).
	audience string
}

func newFakeOP(t *testing.T) *fakeOP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	op := &fakeOP{t: t, key: key, clientID: "heraut", secret: "client-s3cret", grants: map[string]grant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", op.discovery)
	mux.HandleFunc("GET /jwks", op.jwks)
	mux.HandleFunc("POST /token", op.token)
	op.srv = httptest.NewServer(mux)
	t.Cleanup(op.srv.Close)
	return op
}

func (op *fakeOP) discovery(w http.ResponseWriter, _ *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"issuer":                                op.srv.URL,
		"authorization_endpoint":                op.srv.URL + "/authorize",
		"token_endpoint":                        op.srv.URL + "/token",
		"jwks_uri":                              op.srv.URL + "/jwks",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
	})
}

func (op *fakeOP) jwks(w http.ResponseWriter, _ *http.Request) {
	_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
		{Key: &op.key.PublicKey, KeyID: "k1", Algorithm: "RS256", Use: "sig"},
	}})
}

// grantCode simulates the user logging in at the provider for an
// authorization request with this nonce and PKCE challenge.
func (op *fakeOP) grantCode(g grant) string {
	op.mu.Lock()
	defer op.mu.Unlock()
	code := rand.Text()
	op.grants[code] = g
	return code
}

func (op *fakeOP) token(w http.ResponseWriter, r *http.Request) {
	fail := func(code string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
	}
	id, secret, ok := r.BasicAuth()
	if !ok || id != op.clientID || secret != op.secret {
		fail("invalid_client")
		return
	}
	if r.PostFormValue("grant_type") != "authorization_code" {
		fail("unsupported_grant_type")
		return
	}
	op.mu.Lock()
	g, ok := op.grants[r.PostFormValue("code")]
	delete(op.grants, r.PostFormValue("code"))
	op.mu.Unlock()
	if !ok {
		fail("invalid_grant")
		return
	}
	sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge {
		fail("invalid_grant") // PKCE verifier does not match the challenge
		return
	}

	aud := g.audience
	if aud == "" {
		aud = op.clientID
	}
	now := time.Now()
	claims, _ := json.Marshal(map[string]any{
		"iss": op.srv.URL, "sub": g.sub, "aud": aud, "nonce": g.nonce,
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	})
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: op.key, KeyID: "k1"}},
		(&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		op.t.Error(err)
		fail("server_error")
		return
	}
	jws, err := signer.Sign(claims)
	if err != nil {
		op.t.Error(err)
		fail("server_error")
		return
	}
	idToken, _ := jws.CompactSerialize()
	op.mu.Lock()
	op.exchange++
	op.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": "at", "token_type": "Bearer", "expires_in": 300, "id_token": idToken,
	})
}
