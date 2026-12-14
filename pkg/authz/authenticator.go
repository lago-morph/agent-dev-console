package authz

import (
	"context"
	"net/http"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// Authenticator is the seam between the HTTP layer and the OIDC library
// (docs/04 §4.2.1). The console login uses OIDC. Session, cookie, CSRF, token
// and key handling are outside this effort (docs/00 §19.1.3) and are not
// designed here; they are the implementation's own, which is why the methods
// that start, finish and end a login get the http.ResponseWriter (to set or
// clear its cookies) and CompleteLogin returns the returnTo given to
// BeginLogin. Provisional R0 decision (bead adc-mee): docs/04 §4.2.1 shows
// the methods without the ResponseWriter, which leaves no way to keep a
// login.
//
// Role (docs/00 §23, provisional answer to docs/09 A-70, bead adc-mee):
// Principal.Role is admin iff the ID token's sub is in the admin subject list
// (ConfigMap adc-admins in the console namespace, key subjects, one sub per
// line, mounted into the console) or, when auth.oidc.groupsClaim is set, the
// person is in auth.adminGroup (FR-002, A-23). Otherwise user.
//
// Errors: *errs.UnauthenticatedError (not logged in, login failed),
// *errs.UnavailableError{idp}.
type Authenticator interface {
	// BeginLogin starts the OIDC login and returns the IdP URL to redirect
	// to; it may set cookies on w (e.g. the login state).
	BeginLogin(ctx context.Context, w http.ResponseWriter, returnTo string) (redirectURL string, err error)
	// CompleteLogin finishes the OIDC login from the IdP's redirect r, sets
	// the login on w and returns the Principal and the returnTo of
	// BeginLogin.
	CompleteLogin(ctx context.Context, w http.ResponseWriter, r *http.Request) (p core.Principal, returnTo string, err error)
	// Authenticate resolves the Principal of a logged-in request.
	Authenticate(ctx context.Context, r *http.Request) (core.Principal, error)
	// Logout ends the console login of r; afterwards the cookies of r, as
	// updated by what Logout set on w, no longer authenticate.
	Logout(ctx context.Context, w http.ResponseWriter, r *http.Request) error
}
