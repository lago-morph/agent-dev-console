package oidc_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/authz/oidc"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/mockoidc"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

const redirectURL = "http://console.test/auth/callback"

func TestAuthenticatorContract(t *testing.T) {
	contracttest.Authenticator(t, func(t *testing.T, cfg contracttest.AuthenticatorConfig) authz.Authenticator {
		a, err := oidc.New(context.Background(), oidc.Config{
			IssuerURL: cfg.IssuerURL, ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret,
			RedirectURL: cfg.RedirectURL, GroupsClaim: cfg.GroupsClaim, AdminGroup: cfg.AdminGroup,
			AdminSubjects: oidc.StaticSubjects(cfg.AdminSubjects), HTTPClient: cfg.HTTPClient,
		})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		return a
	})
}

// browser keeps cookies like a browser: name -> value.
type browser map[string]string

func (b browser) keep(w *httptest.ResponseRecorder) {
	for _, c := range w.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(b, c.Name)
		} else {
			b[c.Name] = c.Value
		}
	}
}

func (b browser) get(u string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, u, nil)
	for n, v := range b {
		r.AddCookie(&http.Cookie{Name: n, Value: v})
	}
	return r
}

type setup struct {
	idp  *mockoidc.Provider
	a    *oidc.Authenticator
	now  time.Time
	jar  browser
	ctx  context.Context
	opts oidc.Config
}

func newSetup(t *testing.T, mutate func(*oidc.Config)) *setup {
	t.Helper()
	s := &setup{idp: mockoidc.New(t), now: time.Now(), jar: browser{}, ctx: context.Background()}
	s.opts = oidc.Config{
		IssuerURL: s.idp.Issuer(), ClientID: "adc-console", ClientSecret: "client-secret",
		RedirectURL: redirectURL, HTTPClient: s.idp.Client(), Now: func() time.Time { return s.now },
	}
	if mutate != nil {
		mutate(&s.opts)
	}
	a, err := oidc.New(s.ctx, s.opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	s.a = a
	return s
}

// begin runs BeginLogin and the IdP and returns the callback request.
func (s *setup) begin(t *testing.T, returnTo string) *http.Request {
	t.Helper()
	w := httptest.NewRecorder()
	to, err := s.a.BeginLogin(s.ctx, w, returnTo)
	if err != nil {
		t.Fatalf("BeginLogin: %v", err)
	}
	s.jar.keep(w)
	c := &http.Client{Transport: s.idp.Client().Transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Get(to)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return s.jar.get(resp.Header.Get("Location"))
}

func (s *setup) login(t *testing.T, returnTo string) (core.Principal, string) {
	t.Helper()
	w := httptest.NewRecorder()
	p, back, err := s.a.CompleteLogin(s.ctx, w, s.begin(t, returnTo))
	if err != nil {
		t.Fatalf("CompleteLogin: %v", err)
	}
	s.jar.keep(w)
	return p, back
}

func TestReturnToIsLocal(t *testing.T) {
	s := newSetup(t, nil)
	for in, want := range map[string]string{
		"/workers?x=1":        "/workers?x=1",
		"":                    "/",
		"https://evil.test/x": "/",
		"//evil.test/x":       "/",
		"/\\evil.test":        "/",
		"workers":             "/",
		"javascript:alert(1)": "/",
	} {
		if _, got := s.login(t, in); got != want {
			t.Errorf("returnTo %q came back as %q, want %q", in, got, want)
		}
	}
}

// auth.oidc.scopes: openid is always requested, then the configured scopes
// (adc-cy3.md item 10).
func TestScopes(t *testing.T) {
	for _, tc := range []struct {
		scopes []string
		want   string
	}{
		{nil, "openid"},
		{[]string{"openid"}, "openid"},
		{[]string{"user-details.read"}, "openid user-details.read"},
		{[]string{"openid", "user-details.read", "user-details.read"}, "openid user-details.read"},
	} {
		s := newSetup(t, func(c *oidc.Config) { c.Scopes = tc.scopes })
		to, err := s.a.BeginLogin(s.ctx, httptest.NewRecorder(), "/")
		if err != nil {
			t.Fatalf("BeginLogin: %v", err)
		}
		u, err := url.Parse(to)
		if err != nil {
			t.Fatal(err)
		}
		if got := u.Query().Get("scope"); got != tc.want {
			t.Errorf("scopes %q: scope=%q, want %q", tc.scopes, got, tc.want)
		}
	}
}

func TestCookies(t *testing.T) {
	s := newSetup(t, func(c *oidc.Config) { c.RedirectURL = "https://console.test/auth/callback" })
	w := httptest.NewRecorder()
	if _, err := s.a.BeginLogin(s.ctx, w, "/"); err != nil {
		t.Fatal(err)
	}
	for _, c := range w.Result().Cookies() {
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
			t.Errorf("cookie %s: HttpOnly=%v Secure=%v SameSite=%v, want HttpOnly, Secure (https callback), Lax", c.Name, c.HttpOnly, c.Secure, c.SameSite)
		}
	}
}

func requireUnauthenticated(t *testing.T, name string, err error) {
	t.Helper()
	var ue *errs.UnauthenticatedError
	if !errors.As(err, &ue) {
		t.Errorf("%s: err = %v, want *errs.UnauthenticatedError", name, err)
	}
}

func TestTamperedAndExpired(t *testing.T) {
	s := newSetup(t, nil)
	s.login(t, "/")
	if _, err := s.a.Authenticate(s.ctx, s.jar.get("http://console.test/")); err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	// A session cookie with a changed payload or signature is rejected.
	v := s.jar[oidc.SessionCookie]
	payload, sig, _ := strings.Cut(v, ".")
	for name, bad := range map[string]string{
		"payload changed":   "e30." + sig,
		"signature changed": payload + ".AAAA",
		"no signature":      payload,
	} {
		r := httptest.NewRequest(http.MethodGet, "http://console.test/", nil)
		r.AddCookie(&http.Cookie{Name: oidc.SessionCookie, Value: bad})
		_, err := s.a.Authenticate(s.ctx, r)
		requireUnauthenticated(t, name, err)
	}
	// Another console's key does not verify.
	other := newSetup(t, nil)
	_, err := other.a.Authenticate(s.ctx, s.jar.get("http://console.test/"))
	requireUnauthenticated(t, "other key", err)
	// The login ends after SessionLifetime.
	s.now = s.now.Add(oidc.SessionLifetime + time.Second)
	_, err = s.a.Authenticate(s.ctx, s.jar.get("http://console.test/"))
	requireUnauthenticated(t, "expired session", err)
}

func TestLoginStateChecks(t *testing.T) {
	s := newSetup(t, nil)
	r := s.begin(t, "/")
	// The state must match the login cookie.
	q := r.URL.Query()
	q.Set("state", "other")
	bad := s.jar.get(redirectURL + "?" + q.Encode())
	_, _, err := s.a.CompleteLogin(s.ctx, httptest.NewRecorder(), bad)
	requireUnauthenticated(t, "state mismatch", err)
	// The IdP's error answer.
	r = s.begin(t, "/")
	_, _, err = s.a.CompleteLogin(s.ctx, httptest.NewRecorder(), s.jar.get(redirectURL+"?error=access_denied&state="+r.URL.Query().Get("state")))
	requireUnauthenticated(t, "IdP error", err)
	// A login takes at most LoginLifetime.
	r = s.begin(t, "/")
	s.now = s.now.Add(oidc.LoginLifetime + time.Second)
	_, _, err = s.a.CompleteLogin(s.ctx, httptest.NewRecorder(), r)
	requireUnauthenticated(t, "login expired", err)
	// CompleteLogin clears the login cookie.
	s.now = time.Now()
	r = s.begin(t, "/")
	w := httptest.NewRecorder()
	if _, _, err := s.a.CompleteLogin(s.ctx, w, r); err != nil {
		t.Fatal(err)
	}
	s.jar.keep(w)
	if _, ok := s.jar[oidc.LoginCookie]; ok {
		t.Error("login cookie still set after CompleteLogin")
	}
}

// TestRoleResolution: admin iff the sub is listed or, with a groups claim
// configured, the groups claim holds the admin group (docs/00 §23, A-23).
// The list is consulted on every request.
func TestRoleResolution(t *testing.T) {
	for _, c := range []struct {
		name        string
		groupsClaim string
		claims      map[string]any
		subjects    []string
		want        core.Role
	}{
		{"listed, no groups claim configured", "", map[string]any{"sub": "alice"}, []string{"alice"}, core.RoleAdmin},
		{"in group, but no groups claim configured", "", map[string]any{"sub": "alice", "groups": []string{"adc-admins"}}, nil, core.RoleUser},
		{"group claim as one string", "groups", map[string]any{"sub": "alice", "groups": "adc-admins"}, nil, core.RoleAdmin},
		{"other claim name", "roles", map[string]any{"sub": "alice", "roles": []string{"adc-admins"}, "groups": []string{"x"}}, nil, core.RoleAdmin},
		{"listed and in another group", "groups", map[string]any{"sub": "alice", "groups": []string{"x"}}, []string{"alice"}, core.RoleAdmin},
		{"neither", "groups", map[string]any{"sub": "alice", "email": "alice@example.test"}, []string{"bob"}, core.RoleUser},
	} {
		s := newSetup(t, func(cfg *oidc.Config) {
			cfg.GroupsClaim, cfg.AdminGroup, cfg.AdminSubjects = c.groupsClaim, "adc-admins", oidc.StaticSubjects(c.subjects)
		})
		s.idp.SetClaims(c.claims)
		if p, _ := s.login(t, "/"); p.Role != c.want {
			t.Errorf("%s: Role = %q, want %q", c.name, p.Role, c.want)
		}
	}

	// The list file is re-read: adding and removing a subject applies to a
	// running login.
	path := filepath.Join(t.TempDir(), oidc.AdminsKey)
	write := func(content string, mod time.Time) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	write("bob\n", time.Unix(1000, 0))
	s := newSetup(t, func(cfg *oidc.Config) { cfg.AdminSubjects = oidc.NewSubjectsFile(path) })
	s.idp.SetClaims(map[string]any{"sub": "alice", "email": "alice@example.test"})
	p, _ := s.login(t, "/")
	if p.Role != core.RoleUser || p.DisplayName != "alice@example.test" {
		t.Errorf("before listing: %+v, want user with the email as display name", p)
	}
	write("bob\nalice\n", time.Unix(2000, 0))
	if p, err := s.a.Authenticate(s.ctx, s.jar.get("http://console.test/")); err != nil || p.Role != core.RoleAdmin {
		t.Errorf("after listing: %+v, %v; want admin", p, err)
	}
}

func TestAdminSubjectsFile(t *testing.T) {
	got := oidc.ParseSubjects("  alice \n\n\tbob\r\n\n")
	if len(got) != 2 || got[0] != "alice" || got[1] != "bob" {
		t.Errorf("ParseSubjects = %q, want [alice bob]", got)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, oidc.AdminsKey)
	f := oidc.NewSubjectsFile(path)
	if f.Contains("alice") {
		t.Error("missing file: alice is listed")
	}
	if err := os.WriteFile(path, []byte("alice\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !f.Contains("alice") || f.Contains("bob") {
		t.Error("after write: want alice listed, bob not")
	}
	// A mounted ConfigMap is updated by swapping a symlink.
	other := filepath.Join(dir, "v2")
	if err := os.WriteFile(other, []byte("bob\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(other, time.Unix(3000, 0), time.Unix(3000, 0)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Fatal(err)
	}
	if f.Contains("alice") || !f.Contains("bob") {
		t.Error("after symlink swap: want bob listed, alice not")
	}
	if oidc.AdminsConfigMap != "adc-admins" || oidc.AdminsKey != "subjects" || oidc.SubjectClaim != "sub" {
		t.Error("the provisional A-70 names changed; update docs/owner-review/2026-12-14-orch/adc-24f.md")
	}
}

func TestNewFailsWhenTheIdPIsUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	_, err := oidc.New(context.Background(), oidc.Config{IssuerURL: srv.URL, ClientID: "c", RedirectURL: redirectURL})
	var ue *errs.UnavailableError
	if !errors.As(err, &ue) || ue.Dependency != errs.DependencyIDP {
		t.Errorf("err = %v, want *errs.UnavailableError{idp}", err)
	}
	if _, err := oidc.New(context.Background(), oidc.Config{IssuerURL: srv.URL, ClientID: "c", RedirectURL: redirectURL, SessionKey: []byte("short")}); err == nil {
		t.Error("a short session key was accepted")
	}
}
