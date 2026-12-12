package inbound

import (
	"context"
	"net/http"
)

// EndpointAuthenticator authenticates one request for one Endpoint type
// (docs/04 §4.2.14). Implementations: "open" (always OK), "bearer-token"
// (constant-time compare of Authorization: Bearer <t> with the credential
// value), "webhook" (webhook.WebhookVerifier, docs/04 §4.2.11).
type EndpointAuthenticator interface {
	// Type is the Endpoint type this implementation authenticates.
	Type() string
	// Authenticate is called for an Endpoint that is known and enabled on the
	// side, with the body read in full (no limit). It returns no error: a
	// failure is AuthResult{OK: false} → 401 without detail;
	// "secret_unavailable" → 503.
	Authenticate(ctx context.Context, e EndpointEntry, secret []byte, r *http.Request, rawBody []byte) AuthResult
}

// AuthResult is the result of one authentication.
type AuthResult struct {
	OK bool
	// Reason is one of the Reason constants when OK is false.
	Reason string
}

// The values of AuthResult.Reason.
const (
	ReasonMissingCredentials = "missing_credentials"
	ReasonBadToken           = "bad_token"
	ReasonBadSignature       = "bad_signature"
	ReasonSecretUnavailable  = "secret_unavailable"
)

// HeaderFilter removes authentication and client identity headers on every
// Endpoint type (FR-191, A-05) and keeps the allow-listed ones. It is applied
// to an authenticated request.
//
// Whether X-Share-Token is always stripped is an open owner question (docs/09
// A-50; stripped pending that answer); how forwarding headers (client
// address) are treated is open too (docs/09 Q-62).
type HeaderFilter interface {
	// Filter strips every Authorization, webhook-signature,
	// X-Hub-Signature-256, Cookie, Proxy-Authorization, X-User-Id,
	// X-Forwarded-User, X-Share-Token and identity header from out, and keeps
	// traceparent, baggage, A2A-Version, Content-Type, Accept and the
	// Endpoint's forwardHeaders unchanged.
	Filter(out *http.Request, e EndpointEntry)
}

// IdentityForwarder produces the identity header kagent's trusted-proxy mode
// reads (docs/06 §6.4; SP-05): exactly one "Authorization: Bearer <JWT>" with
// the claims iss (constant), sub and exp.
//
// Whether the JWT is signed, and whether iss is a Helm value or fixed in
// code, are open owner questions (docs/09 A-49); the interface does not
// depend on either.
type IdentityForwarder interface {
	// Forward sets the JWT with sub = "endpoint:<endpoint>" on out, after the
	// HeaderFilter was applied, so that out carries exactly one identity. An
	// error (e.g. a missing signing key) → 503.
	Forward(out *http.Request, endpoint string) error
}
