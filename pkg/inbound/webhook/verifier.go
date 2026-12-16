// Package webhook holds the WebhookVerifier of the Inbound Auth Proxy
// (docs/04 §4.2.11): the webhook implementation of
// inbound.EndpointAuthenticator checks a delivery's signature with it.
package webhook

import (
	"context"
	"net/http"
)

// Result is the result of one verification.
type Result struct {
	OK bool
	// Reason is one of the Reason constants when OK is false.
	Reason string
}

// The values of Result.Reason.
const (
	ReasonMissingSignature = "missing_signature"
	ReasonBadSignature     = "bad_signature"
	ReasonBadSecretFormat  = "bad_secret_format"
)

// WebhookVerifier verifies the signature of a webhook delivery with the
// Endpoint's one credential. A delivery is accepted if it carries a valid
// signature in one of three fixed formats (docs/00 §19.6 Q-50, §19.7 Q-58;
// FR-172; Bitbucket Cloud added by bead adc-eye.1); there is no format selector, no timestamp-tolerance (replay) check
// and no webhook-id deduplication (A-21, A-40).
type WebhookVerifier interface {
	// Verify returns OK iff
	//
	// (a) Standard Webhooks v1.0.0 (symmetric): the headers webhook-id,
	// webhook-timestamp and webhook-signature are present, secret has the
	// prefix "whsec_" and a valid base64 remainder, and one "v1,<sig>" entry
	// of the space-separated webhook-signature equals
	// base64(HMAC-SHA256(key, id + "." + timestamp + "." + rawBody)) with key
	// the base64-decoded remainder (other version tags are ignored); or
	//
	// (b) GitHub: X-Hub-Signature-256 is "sha256=<hex>" and the hex-decoded
	// <hex> equals HMAC-SHA256(secret, rawBody) with secret the stored bytes
	// unchanged (the whole "whsec_…" string; no decoding); or
	//
	// (c) Bitbucket Cloud (bead adc-eye.1; not tested against a live
	// Bitbucket endpoint): X-Hub-Signature is "sha256=<hex>", checked as in
	// (b). Any other X-Hub-Signature value (GitHub's legacy "sha1=") is
	// ignored.
	//
	// secret is the stored value ("whsec_<base64>"); rawBody is the exact
	// received body, read in full before any parsing. Comparisons are
	// constant-time (hmac.Equal). Verify returns no error: a failure is
	// Result{OK: false}.
	Verify(ctx context.Context, secret []byte, h http.Header, rawBody []byte) Result
}
