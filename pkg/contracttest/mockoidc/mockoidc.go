// Package mockoidc is an in-process OpenID Connect provider for tests
// (docs/07 §1.2 "mock-oidc", docs/10 §2): discovery, authorization code flow,
// token endpoint and JWKS, with configurable ID token claims. It listens on a
// loopback port chosen by the system.
//
// The provider signs in whoever asks: the authorization endpoint redirects
// straight back with a code, and the token endpoint accepts any client. The
// ID token is an RS256 JWT with the claims iss, sub, aud, iat, exp and nonce;
// SetClaims adds to them or replaces them (e.g. a groups claim, a wrong aud,
// an exp in the past). SetBadSignature makes the signature invalid.
package mockoidc

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

// DefaultSubject is the sub claim unless SetClaims sets another.
const DefaultSubject = "mock-subject"

const keyID = "mockoidc-1"

// signingKey is generated once per process: all providers share it.
var signingKey = sync.OnceValue(func() *rsa.PrivateKey {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return k
})

// Provider is one OIDC provider.
type Provider struct {
	srv *httptest.Server

	mu           sync.Mutex
	claims       map[string]any
	badSignature bool
	codes        map[string]login
}

// login is what the authorization request of one code asked for.
type login struct {
	clientID, nonce string
}

// New starts a provider. It stops when the test ends.
func New(t testing.TB) *Provider {
	t.Helper()
	p := &Provider{codes: map[string]login{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("/authorize", p.authorize)
	mux.HandleFunc("/token", p.token)
	mux.HandleFunc("/jwks", p.jwks)
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	return p
}

// Issuer returns the issuer URL (the iss claim and the discovery base).
func (p *Provider) Issuer() string { return p.srv.URL }

// AuthorizationEndpoint returns the URL logins are redirected to.
func (p *Provider) AuthorizationEndpoint() string { return p.srv.URL + "/authorize" }

// Client returns an HTTP client for the provider.
func (p *Provider) Client() *http.Client { return p.srv.Client() }

// SetClaims sets claims of the ID tokens issued from now on. They are merged
// over the default claims, so a key that is also a default claim (iss, sub,
// aud, iat, exp, nonce) replaces it.
func (p *Provider) SetClaims(claims map[string]any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.claims = claims
}

// SetBadSignature makes the ID tokens issued from now on carry a signature
// that does not verify.
func (p *Provider) SetBadSignature(bad bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.badSignature = bad
}

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                p.Issuer(),
		"authorization_endpoint":                p.AuthorizationEndpoint(),
		"token_endpoint":                        p.srv.URL + "/token",
		"jwks_uri":                              p.srv.URL + "/jwks",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"scopes_supported":                      []string{"openid"},
		"claims_supported":                      []string{"iss", "sub", "aud", "iat", "exp", "nonce"},
	})
}

func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	redirect, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || !redirect.IsAbs() || q.Get("response_type") != "code" || q.Get("client_id") == "" {
		http.Error(w, "invalid authorization request", http.StatusBadRequest)
		return
	}
	code := randomString()
	p.mu.Lock()
	p.codes[code] = login{clientID: q.Get("client_id"), nonce: q.Get("nonce")}
	p.mu.Unlock()

	back := redirect.Query()
	back.Set("code", code)
	if state := q.Get("state"); state != "" {
		back.Set("state", state)
	}
	redirect.RawQuery = back.Encode()
	http.Redirect(w, r, redirect.String(), http.StatusFound)
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.PostFormValue("grant_type") != "authorization_code" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unsupported_grant_type"})
		return
	}
	p.mu.Lock()
	l, ok := p.codes[r.PostFormValue("code")]
	delete(p.codes, r.PostFormValue("code")) // a code is used once
	extra, bad := p.claims, p.badSignature
	p.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
		return
	}
	now := time.Now()
	claims := map[string]any{
		"iss": p.Issuer(),
		"sub": DefaultSubject,
		"aud": l.clientID,
		"iat": now.Unix(),
		"exp": now.Add(time.Hour).Unix(),
	}
	if l.nonce != "" {
		claims["nonce"] = l.nonce
	}
	for k, v := range extra {
		claims[k] = v
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": randomString(),
		"token_type":   "Bearer",
		"expires_in":   3600,
		"id_token":     sign(claims, bad),
	})
}

func (p *Provider) jwks(w http.ResponseWriter, _ *http.Request) {
	pub := signingKey().PublicKey
	writeJSON(w, http.StatusOK, map[string]any{"keys": []map[string]any{{
		"kty": "RSA", "use": "sig", "alg": "RS256", "kid": keyID,
		"n": base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}}})
}

// sign returns the claims as a compact RS256 JWT.
func sign(claims map[string]any, badSignature bool) string {
	enc := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			panic(err) // claims are set by the test
		}
		return base64.RawURLEncoding.EncodeToString(b)
	}
	signed := enc(map[string]any{"alg": "RS256", "typ": "JWT", "kid": keyID}) + "." + enc(claims)
	digest := sha256.Sum256([]byte(signed))
	sig, err := rsa.SignPKCS1v15(rand.Reader, signingKey(), crypto.SHA256, digest[:])
	if err != nil {
		panic(err)
	}
	if badSignature {
		sig[0] ^= 0xff
	}
	return signed + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func randomString() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
