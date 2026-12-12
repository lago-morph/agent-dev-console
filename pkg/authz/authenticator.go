package authz

import (
	"context"
	"net/http"

	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// Authenticator is the seam between the HTTP layer and the OIDC library
// (docs/04 §4.2.1). The console login uses OIDC; the role is admin iff the
// person is in the group configured as auth.adminGroup in the Helm values
// (FR-002, A-23). Session, cookie, CSRF, token and key handling are outside
// this effort (docs/00 §19.1.3) and are not part of the interface.
//
// Errors: *errs.UnauthenticatedError (not logged in, login failed),
// *errs.UnavailableError{idp}.
type Authenticator interface {
	// BeginLogin starts the OIDC login and returns the IdP URL to redirect to.
	BeginLogin(ctx context.Context, returnTo string) (redirectURL string, err error)
	// CompleteLogin finishes the OIDC login; Principal.Role is admin iff the
	// person is in auth.adminGroup (FR-002, A-23).
	CompleteLogin(ctx context.Context, r *http.Request) (core.Principal, error)
	// Authenticate resolves the Principal of a logged-in request.
	Authenticate(ctx context.Context, r *http.Request) (core.Principal, error)
	// Logout ends the console login.
	Logout(ctx context.Context, r *http.Request) error
}
