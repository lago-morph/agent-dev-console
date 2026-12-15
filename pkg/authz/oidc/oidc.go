// Package oidc is the console's authz.Authenticator: the OIDC login of the
// console (docs/04 §3.3, §4.2.1, §7.1; FR-001) and the role resolution of
// docs/00 §23 / A-23 (FR-002, FR-003).
//
// Session, cookie and key handling are outside this effort (docs/00 §19.1.3)
// and are this implementation's own: the login in progress and the login
// itself are kept in HMAC-signed cookies, so the console keeps no session
// state. The provisional choices are logged in
// docs/owner-review/2026-12-14-orch/adc-24f.md.
package oidc

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	coreoidc "github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// SubjectClaim is the ID token claim matched against the admin subject list
// (docs/00 §23; provisional answer to docs/09 A-70, bead adc-mee item 19).
const SubjectClaim = "sub"

// Cookie names and lifetimes (implementation's own, docs/00 §19.1.3).
const (
	SessionCookie = "adc_session"
	LoginCookie   = "adc_login"
	// SessionLifetime is how long a login lasts.
	SessionLifetime = 12 * time.Hour
	// LoginLifetime is how long a begun login may take at the IdP.
	LoginLifetime = 10 * time.Minute
)

// Config configures the Authenticator from the Helm values (docs/04 §9.1).
type Config struct {
	IssuerURL    string // auth.oidc.issuerURL
	ClientID     string // auth.oidc.clientID
	ClientSecret string // the value of auth.oidc.clientSecret
	// RedirectURL is the console's OIDC callback URL. Its scheme decides the
	// Secure attribute of the cookies.
	RedirectURL string
	// Scopes is auth.oidc.scopes, the scopes requested at login; openid is
	// always requested, also when absent here.
	Scopes []string
	// GroupsClaim is auth.oidc.groupsClaim; empty turns the group rule off.
	GroupsClaim string
	AdminGroup  string // auth.adminGroup (A-23)
	// AdminSubjects is the admin subject list (ConfigMap adc-admins, see
	// SubjectsFile). Nil means an empty list.
	AdminSubjects SubjectList
	// SessionKey signs the cookies; at least 32 bytes. Empty: a random key
	// per process (every console restart ends all logins).
	SessionKey []byte
	// HTTPClient reaches the IdP; nil is http.DefaultClient.
	HTTPClient *http.Client
	// Now is the clock; nil is time.Now. For tests.
	Now func() time.Time
}

// Authenticator implements authz.Authenticator.
type Authenticator struct {
	cfg      Config
	oauth    oauth2.Config
	verifier *coreoidc.IDTokenVerifier
	issuer   string
	signer   signer
	secure   bool
}

var _ authz.Authenticator = (*Authenticator)(nil)

// New discovers the IdP (an unreachable IdP is a start-up error: the console
// is not ready, docs/04 §3.3 failure modes) and returns the Authenticator.
func New(ctx context.Context, cfg Config) (*Authenticator, error) {
	if cfg.IssuerURL == "" || cfg.ClientID == "" || cfg.RedirectURL == "" {
		return nil, errors.New("oidc: auth.oidc.issuerURL, auth.oidc.clientID and the redirect URL are required")
	}
	redirect, err := url.Parse(cfg.RedirectURL)
	if err != nil || !redirect.IsAbs() {
		return nil, fmt.Errorf("oidc: redirect URL %q is not an absolute URL", cfg.RedirectURL)
	}
	key := cfg.SessionKey
	if len(key) == 0 {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
	} else if len(key) < 32 {
		return nil, errors.New("oidc: the session key must have at least 32 bytes")
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = http.DefaultClient
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.AdminSubjects == nil {
		cfg.AdminSubjects = StaticSubjects(nil)
	}
	provider, err := coreoidc.NewProvider(coreoidc.ClientContext(ctx, cfg.HTTPClient), cfg.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("oidc: discovery of %s: %w", cfg.IssuerURL, &errs.UnavailableError{Dependency: errs.DependencyIDP})
	}
	var claims struct {
		Issuer string `json:"issuer"`
	}
	if err := provider.Claims(&claims); err != nil {
		return nil, fmt.Errorf("oidc: discovery of %s: %w", cfg.IssuerURL, err)
	}
	a := &Authenticator{
		cfg: cfg,
		oauth: oauth2.Config{
			ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, RedirectURL: cfg.RedirectURL,
			Endpoint: provider.Endpoint(), Scopes: scopes(cfg.Scopes),
		},
		verifier: provider.Verifier(&coreoidc.Config{ClientID: cfg.ClientID, Now: cfg.Now}),
		issuer:   claims.Issuer,
		signer:   signer{key: key},
		secure:   redirect.Scheme == "https",
	}
	return a, nil
}

// loginState is the content of the login cookie between BeginLogin and
// CompleteLogin.
type loginState struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"` // PKCE code verifier
	ReturnTo string `json:"r"`
	Expires  int64  `json:"e"`
}

// session is the content of the session cookie. The role is not stored:
// Authenticate resolves it on every request, so a change of the admin
// subject list applies at once. GroupAdmin records the group rule, which
// needs the ID token.
type session struct {
	Subject     string `json:"sub"`
	Issuer      string `json:"iss"`
	DisplayName string `json:"dn,omitempty"`
	GroupAdmin  bool   `json:"ga,omitempty"`
	Expires     int64  `json:"e"`
}

// BeginLogin implements authz.Authenticator. A returnTo that is not a path
// on the console (absolute URL, "//host") becomes "/".
func (a *Authenticator) BeginLogin(_ context.Context, w http.ResponseWriter, returnTo string) (string, error) {
	st := loginState{
		State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(),
		ReturnTo: localPath(returnTo), Expires: a.cfg.Now().Add(LoginLifetime).Unix(),
	}
	value, err := a.signer.encode(st)
	if err != nil {
		return "", err
	}
	a.setCookie(w, LoginCookie, value, LoginLifetime)
	return a.oauth.AuthCodeURL(st.State, coreoidc.Nonce(st.Nonce), oauth2.S256ChallengeOption(st.Verifier)), nil
}

// CompleteLogin implements authz.Authenticator.
func (a *Authenticator) CompleteLogin(ctx context.Context, w http.ResponseWriter, r *http.Request) (core.Principal, string, error) {
	fail := func(cause error) (core.Principal, string, error) {
		return core.Principal{}, "", &errs.UnauthenticatedError{Cause: cause}
	}
	c, err := r.Cookie(LoginCookie)
	if err != nil {
		return fail(errors.New("no login in progress"))
	}
	a.clearCookie(w, LoginCookie) // a login cookie is used once
	var st loginState
	if err := a.signer.decode(c.Value, &st); err != nil {
		return fail(err)
	}
	if a.cfg.Now().Unix() > st.Expires {
		return fail(errors.New("login expired"))
	}
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		return fail(fmt.Errorf("the IdP answered %s", e))
	}
	if q.Get("state") != st.State {
		return fail(errors.New("state mismatch"))
	}
	ctx = coreoidc.ClientContext(ctx, a.cfg.HTTPClient)
	tok, err := a.oauth.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(st.Verifier))
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) {
			return fail(err)
		}
		return core.Principal{}, "", &errs.UnavailableError{Dependency: errs.DependencyIDP}
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return fail(errors.New("no id_token in the token response"))
	}
	idt, err := a.verifier.Verify(ctx, raw)
	if err != nil {
		return fail(err)
	}
	if idt.Nonce != st.Nonce {
		return fail(errors.New("nonce mismatch"))
	}
	var claims map[string]any
	if err := idt.Claims(&claims); err != nil {
		return fail(err)
	}
	sub, _ := claims[SubjectClaim].(string)
	if sub == "" {
		return fail(errors.New("no sub claim"))
	}
	s := session{
		Subject: sub, Issuer: idt.Issuer, DisplayName: displayName(claims),
		GroupAdmin: inGroup(claims, a.cfg.GroupsClaim, a.cfg.AdminGroup),
		Expires:    a.cfg.Now().Add(SessionLifetime).Unix(),
	}
	value, err := a.signer.encode(s)
	if err != nil {
		return core.Principal{}, "", err
	}
	a.setCookie(w, SessionCookie, value, SessionLifetime)
	return a.principal(s), st.ReturnTo, nil
}

// Authenticate implements authz.Authenticator.
func (a *Authenticator) Authenticate(_ context.Context, r *http.Request) (core.Principal, error) {
	c, err := r.Cookie(SessionCookie)
	if err != nil {
		return core.Principal{}, &errs.UnauthenticatedError{Cause: errors.New("not logged in")}
	}
	var s session
	if err := a.signer.decode(c.Value, &s); err != nil {
		return core.Principal{}, &errs.UnauthenticatedError{Cause: err}
	}
	if a.cfg.Now().Unix() > s.Expires {
		return core.Principal{}, &errs.UnauthenticatedError{Cause: errors.New("login expired")}
	}
	return a.principal(s), nil
}

// Logout implements authz.Authenticator: it clears the session cookie. The
// login is stateless, so a copy of the cookie taken before Logout stays
// valid until it expires.
func (a *Authenticator) Logout(_ context.Context, w http.ResponseWriter, _ *http.Request) error {
	a.clearCookie(w, SessionCookie)
	return nil
}

// principal resolves the role (docs/00 §23, A-23; FR-002): admin iff the
// subject is in the admin subject list or the login was in the admin group.
func (a *Authenticator) principal(s session) core.Principal {
	p := core.Principal{Subject: s.Subject, Issuer: s.Issuer, DisplayName: s.DisplayName, Role: core.RoleUser}
	if s.GroupAdmin || a.cfg.AdminSubjects.Contains(s.Subject) {
		p.Role = core.RoleAdmin
	}
	return p
}

// inGroup reports whether the groups claim (a list of strings, or one
// string) contains group. An empty claim name turns the rule off.
func inGroup(claims map[string]any, claim, group string) bool {
	if claim == "" || group == "" {
		return false
	}
	switch v := claims[claim].(type) {
	case string:
		return v == group
	case []any:
		for _, g := range v {
			if g == group {
				return true
			}
		}
	}
	return false
}

// displayName is for the UI only (core.Principal.DisplayName): the name
// claim, else the email claim.
func displayName(claims map[string]any) string {
	for _, c := range []string{"name", "email"} {
		if s, ok := claims[c].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// localPath returns p if it is a path on this host, else "/".
func localPath(p string) string {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.HasPrefix(p, "/\\") {
		return "/"
	}
	u, err := url.Parse(p)
	if err != nil || u.IsAbs() || u.Host != "" {
		return "/"
	}
	return p
}

func (a *Authenticator) setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: int(maxAge.Seconds()),
		HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode,
	})
}

func (a *Authenticator) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: a.secure, SameSite: http.SameSiteLaxMode,
	})
}

// scopes is openid followed by the configured scopes, without duplicates.
func scopes(configured []string) []string {
	out := []string{coreoidc.ScopeOpenID}
	for _, s := range configured {
		if s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
