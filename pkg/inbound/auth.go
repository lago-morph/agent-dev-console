package inbound

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/lago-morph/agent-dev-console/pkg/inbound/webhook"
)

// Authenticators returns the EndpointAuthenticator of each Endpoint type
// (docs/04 §3.17 step 4a, §4.2.14), keyed by type.
func Authenticators() map[string]EndpointAuthenticator {
	return map[string]EndpointAuthenticator{
		TypeOpen:        OpenAuthenticator{},
		TypeBearerToken: BearerTokenAuthenticator{},
		TypeWebhook:     WebhookAuthenticator{Verifier: webhook.HMACVerifier{}},
	}
}

// OpenAuthenticator authenticates "open" Endpoints: every request is OK.
type OpenAuthenticator struct{}

func (OpenAuthenticator) Type() string { return TypeOpen }

func (OpenAuthenticator) Authenticate(context.Context, EndpointEntry, []byte, *http.Request, []byte) AuthResult {
	return AuthResult{OK: true}
}

// BearerTokenAuthenticator authenticates "bearer-token" Endpoints: exactly
// one Authorization header "Bearer <token>" (scheme case-insensitive, one
// space, RFC 6750) whose token equals the credential value. The comparison
// is constant-time over SHA-256 digests, so neither content nor length
// leaks through timing.
type BearerTokenAuthenticator struct{}

func (BearerTokenAuthenticator) Type() string { return TypeBearerToken }

func (BearerTokenAuthenticator) Authenticate(_ context.Context, _ EndpointEntry, secret []byte, r *http.Request, _ []byte) AuthResult {
	if secret == nil {
		return AuthResult{Reason: ReasonSecretUnavailable}
	}
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return AuthResult{Reason: ReasonMissingCredentials}
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return AuthResult{Reason: ReasonMissingCredentials}
	}
	got, want := sha256.Sum256([]byte(token)), sha256.Sum256(secret)
	if subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
		return AuthResult{Reason: ReasonBadToken}
	}
	return AuthResult{OK: true}
}

// WebhookAuthenticator authenticates "webhook" Endpoints with a
// WebhookVerifier over the raw body (docs/04 §4.2.11).
type WebhookAuthenticator struct {
	Verifier webhook.WebhookVerifier
}

func (WebhookAuthenticator) Type() string { return TypeWebhook }

func (a WebhookAuthenticator) Authenticate(ctx context.Context, _ EndpointEntry, secret []byte, r *http.Request, rawBody []byte) AuthResult {
	if secret == nil {
		return AuthResult{Reason: ReasonSecretUnavailable}
	}
	res := a.Verifier.Verify(ctx, secret, r.Header, rawBody)
	switch {
	case res.OK:
		return AuthResult{OK: true}
	case res.Reason == webhook.ReasonMissingSignature:
		return AuthResult{Reason: ReasonMissingCredentials}
	default:
		return AuthResult{Reason: ReasonBadSignature}
	}
}
