package contracttest_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// testAuthenticator is a minimal OIDC client that exists only to run the
// Authenticator suite and package mockoidc in this package. It is not the
// console's Authenticator and not a fake of it: it keeps logins and sessions
// in memory, with a session cookie.
type testAuthenticator struct {
	cfg contracttest.AuthenticatorConfig

	mu       sync.Mutex
	logins   map[string]begun          // state -> begun login
	sessions map[string]core.Principal // session cookie value -> Principal
}

type begun struct{ nonce, returnTo string }

const sessionCookie = "adc_test_session"

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

type discovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}

func (a *testAuthenticator) getJSON(ctx context.Context, u string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := a.cfg.HTTPClient.Do(req)
	if err != nil {
		return &errs.UnavailableError{Dependency: errs.DependencyIDP}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return &errs.UnavailableError{Dependency: errs.DependencyIDP}
	}
	return json.NewDecoder(resp.Body).Decode(into)
}

func (a *testAuthenticator) discover(ctx context.Context) (discovery, error) {
	var d discovery
	err := a.getJSON(ctx, strings.TrimSuffix(a.cfg.IssuerURL, "/")+"/.well-known/openid-configuration", &d)
	return d, err
}

func (a *testAuthenticator) BeginLogin(ctx context.Context, _ http.ResponseWriter, returnTo string) (string, error) {
	d, err := a.discover(ctx)
	if err != nil {
		return "", err
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	state, nonce := hex.EncodeToString(b[:16]), hex.EncodeToString(b[16:])
	a.mu.Lock()
	a.logins[state] = begun{nonce: nonce, returnTo: returnTo}
	a.mu.Unlock()
	q := url.Values{
		"response_type": {"code"}, "scope": {"openid"}, "client_id": {a.cfg.ClientID},
		"redirect_uri": {a.cfg.RedirectURL}, "state": {state}, "nonce": {nonce},
	}
	return d.AuthorizationEndpoint + "?" + q.Encode(), nil
}

func (a *testAuthenticator) CompleteLogin(ctx context.Context, w http.ResponseWriter, r *http.Request) (core.Principal, string, error) {
	state := r.URL.Query().Get("state")
	a.mu.Lock()
	b, ok := a.logins[state]
	delete(a.logins, state)
	a.mu.Unlock()
	if !ok {
		return core.Principal{}, "", &errs.UnauthenticatedError{Cause: errors.New("unknown state")}
	}
	p, err := a.complete(ctx, r, b.nonce)
	if err != nil {
		return core.Principal{}, "", err
	}
	id, err := randomHex(16)
	if err != nil {
		return core.Principal{}, "", err
	}
	a.mu.Lock()
	a.sessions[id] = p
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: id, Path: "/", HttpOnly: true})
	return p, b.returnTo, nil
}

func (a *testAuthenticator) complete(ctx context.Context, r *http.Request, nonce string) (core.Principal, error) {
	fail := func(cause error) (core.Principal, error) {
		return core.Principal{}, &errs.UnauthenticatedError{Cause: cause}
	}
	d, err := a.discover(ctx)
	if err != nil {
		return core.Principal{}, err
	}
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {r.URL.Query().Get("code")},
		"redirect_uri": {a.cfg.RedirectURL}, "client_id": {a.cfg.ClientID}, "client_secret": {a.cfg.ClientSecret},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fail(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.cfg.HTTPClient.Do(req)
	if err != nil {
		return core.Principal{}, &errs.UnavailableError{Dependency: errs.DependencyIDP}
	}
	defer func() { _ = resp.Body.Close() }()
	var tok struct {
		IDToken string `json:"id_token"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&tok) != nil {
		return fail(fmt.Errorf("token endpoint answered %d", resp.StatusCode))
	}
	claims, err := a.verify(ctx, d, tok.IDToken)
	if err != nil {
		return fail(err)
	}
	if claims["nonce"] != nonce {
		return fail(errors.New("nonce mismatch"))
	}
	p := core.Principal{Issuer: d.Issuer, Role: core.RoleUser}
	p.Subject, _ = claims["sub"].(string)
	for _, s := range a.cfg.AdminSubjects {
		if s == p.Subject {
			p.Role = core.RoleAdmin
		}
	}
	if a.cfg.GroupsClaim != "" {
		if groups, ok := claims[a.cfg.GroupsClaim].([]any); ok {
			for _, g := range groups {
				if g == a.cfg.AdminGroup {
					p.Role = core.RoleAdmin
				}
			}
		}
	}
	return p, nil
}

// verify checks the signature and the iss, aud and exp claims of an ID token.
func (a *testAuthenticator) verify(ctx context.Context, d discovery, token string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("not a JWT")
	}
	var jwks struct {
		Keys []struct {
			N string `json:"n"`
			E string `json:"e"`
		} `json:"keys"`
	}
	if err := a.getJSON(ctx, d.JWKSURI, &jwks); err != nil {
		return nil, err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	verified := false
	for _, k := range jwks.Keys {
		n, _ := base64.RawURLEncoding.DecodeString(k.N)
		e, _ := base64.RawURLEncoding.DecodeString(k.E)
		pub := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
		if rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], sig) == nil {
			verified = true
		}
	}
	if !verified {
		return nil, errors.New("bad signature")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, err
	}
	exp, _ := claims["exp"].(float64)
	switch {
	case claims["iss"] != d.Issuer:
		return nil, errors.New("wrong iss")
	case claims["aud"] != a.cfg.ClientID:
		return nil, errors.New("wrong aud")
	case time.Now().After(time.Unix(int64(exp), 0)):
		return nil, errors.New("expired")
	}
	return claims, nil
}

func (a *testAuthenticator) Authenticate(_ context.Context, r *http.Request) (core.Principal, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return core.Principal{}, &errs.UnauthenticatedError{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.sessions[c.Value]
	if !ok {
		return core.Principal{}, &errs.UnauthenticatedError{}
	}
	return p, nil
}

func (a *testAuthenticator) Logout(_ context.Context, w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(sessionCookie); err == nil {
		a.mu.Lock()
		delete(a.sessions, c.Value)
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1})
	return nil
}

func TestAuthenticatorSuite(t *testing.T) {
	contracttest.Authenticator(t, func(_ *testing.T, cfg contracttest.AuthenticatorConfig) authz.Authenticator {
		return &testAuthenticator{cfg: cfg, logins: map[string]begun{}, sessions: map[string]core.Principal{}}
	})
}
