package contracttest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/mockoidc"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
)

// AuthenticatorConfig is what the suite configures an Authenticator with: the
// Helm values auth.oidc.* and auth.adminGroup (docs/04 §9.1) and the URL the
// IdP sends the browser back to.
type AuthenticatorConfig struct {
	IssuerURL    string // auth.oidc.issuerURL (a mockoidc provider)
	ClientID     string // auth.oidc.clientID
	ClientSecret string // the value of auth.oidc.clientSecret
	GroupsClaim  string // auth.oidc.groupsClaim
	AdminGroup   string // auth.adminGroup
	// RedirectURL is the console's callback URL; the suite passes the request
	// that arrives there to CompleteLogin.
	RedirectURL string
	// HTTPClient reaches the IdP.
	HTTPClient *http.Client
}

// Authenticator is the contract suite of authz.Authenticator (docs/04
// §4.2.1): the OIDC login round trip against package mockoidc (docs/07
// IT-AUTHN-04) and the admin role from the configured group (IT-AUTHN-05,
// FR-002, A-23). newAuth returns an Authenticator for the given
// configuration.
//
// The suite drives a login through the interface alone: it follows the URL
// from BeginLogin to the IdP and hands the IdP's redirect to CompleteLogin.
//
// Not covered, because session, cookie and token handling are outside the
// interface (docs/00 §19.1.3): Authenticate for a logged-in request, and
// Logout. Also not covered: *errs.UnavailableError{idp}.
func Authenticator(t *testing.T, newAuth func(t *testing.T, cfg AuthenticatorConfig) authz.Authenticator) {
	ctx := context.Background()
	const redirectURL = "http://console.test/auth/callback"

	setup := func(t *testing.T, adminGroup string) (*mockoidc.Provider, authz.Authenticator) {
		t.Helper()
		idp := mockoidc.New(t)
		return idp, newAuth(t, AuthenticatorConfig{
			IssuerURL: idp.Issuer(), ClientID: "adc-console", ClientSecret: "client-secret",
			GroupsClaim: "groups", AdminGroup: adminGroup,
			RedirectURL: redirectURL, HTTPClient: idp.Client(),
		})
	}
	// callback begins a login, lets the IdP sign the person in and returns
	// the request the IdP sends the browser back with.
	callback := func(t *testing.T, idp *mockoidc.Provider, a authz.Authenticator) *http.Request {
		t.Helper()
		to, err := a.BeginLogin(ctx, "/workers")
		if err != nil {
			t.Fatalf("BeginLogin: %v", err)
		}
		if !strings.HasPrefix(to, idp.AuthorizationEndpoint()+"?") {
			t.Fatalf("BeginLogin redirects to %q, want the IdP's authorization endpoint %s", to, idp.AuthorizationEndpoint())
		}
		browser := &http.Client{
			Transport:     idp.Client().Transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		resp, err := browser.Get(to)
		if err != nil {
			t.Fatalf("GET %s: %v", to, err)
		}
		_ = resp.Body.Close()
		back := resp.Header.Get("Location")
		if resp.StatusCode != http.StatusFound || !strings.HasPrefix(back, redirectURL+"?") {
			t.Fatalf("the IdP answered %d with Location %q, want a redirect to %s", resp.StatusCode, back, redirectURL)
		}
		return httptest.NewRequest(http.MethodGet, back, nil)
	}
	login := func(t *testing.T, idp *mockoidc.Provider, a authz.Authenticator) core.Principal {
		t.Helper()
		p, err := a.CompleteLogin(ctx, callback(t, idp, a))
		if err != nil {
			t.Fatalf("CompleteLogin: %v", err)
		}
		return p
	}

	t.Run("LoginRoundTrip", func(t *testing.T) {
		idp, a := setup(t, "adc-admins")
		idp.SetClaims(map[string]any{"sub": "sub-alice"})
		p := login(t, idp, a)
		if p.Subject != "sub-alice" || p.Issuer != idp.Issuer() {
			t.Errorf("Principal = %+v, want subject sub-alice of issuer %s", p, idp.Issuer())
		}
		if p.Role != core.RoleUser {
			t.Errorf("Role = %q without a groups claim, want %q", p.Role, core.RoleUser)
		}
	})

	t.Run("AdminGroup", func(t *testing.T) {
		// Role is admin iff the person is in auth.adminGroup (FR-002, A-23).
		for _, c := range []struct {
			name       string
			adminGroup string
			groups     any // nil = no groups claim
			want       core.Role
		}{
			{"in the admin group", "adc-admins", []string{"adc-admins"}, core.RoleAdmin},
			{"in the admin group and another", "adc-admins", []string{"other", "adc-admins"}, core.RoleAdmin},
			{"in another group", "adc-admins", []string{"other"}, core.RoleUser},
			{"no groups", "adc-admins", []string{}, core.RoleUser},
			{"no groups claim", "adc-admins", nil, core.RoleUser},
			{"admin group changed: in the new one", "other", []string{"other"}, core.RoleAdmin},
			{"admin group changed: in the old one", "other", []string{"adc-admins"}, core.RoleUser},
		} {
			idp, a := setup(t, c.adminGroup)
			claims := map[string]any{"sub": "sub-alice"}
			if c.groups != nil {
				claims["groups"] = c.groups
			}
			idp.SetClaims(claims)
			if p := login(t, idp, a); p.Role != c.want {
				t.Errorf("%s: Role = %q, want %q", c.name, p.Role, c.want)
			}
		}
	})

	t.Run("InvalidIDToken", func(t *testing.T) {
		for name, prepare := range map[string]func(idp *mockoidc.Provider){
			"wrong aud":     func(idp *mockoidc.Provider) { idp.SetClaims(map[string]any{"aud": "another-client"}) },
			"wrong iss":     func(idp *mockoidc.Provider) { idp.SetClaims(map[string]any{"iss": "https://other-idp.test"}) },
			"expired":       func(idp *mockoidc.Provider) { idp.SetClaims(map[string]any{"exp": time.Now().Add(-time.Hour).Unix()}) },
			"bad signature": func(idp *mockoidc.Provider) { idp.SetBadSignature(true) },
		} {
			idp, a := setup(t, "adc-admins")
			r := callback(t, idp, a)
			prepare(idp)
			_, err := a.CompleteLogin(ctx, r)
			if err == nil {
				t.Errorf("%s: CompleteLogin succeeded", name)
				continue
			}
			requireErr[*errs.UnauthenticatedError](t, err)
		}
	})

	t.Run("CompleteLoginWithoutBeginLogin", func(t *testing.T) {
		_, a := setup(t, "adc-admins")
		r := httptest.NewRequest(http.MethodGet, redirectURL+"?code=never-issued&state=never-issued", nil)
		_, err := a.CompleteLogin(ctx, r)
		requireErr[*errs.UnauthenticatedError](t, err)
	})

	t.Run("AuthenticateWhenNotLoggedIn", func(t *testing.T) {
		_, a := setup(t, "adc-admins")
		_, err := a.Authenticate(ctx, httptest.NewRequest(http.MethodGet, "http://console.test/api/v1/workers", nil))
		requireErr[*errs.UnauthenticatedError](t, err)
	})
}
