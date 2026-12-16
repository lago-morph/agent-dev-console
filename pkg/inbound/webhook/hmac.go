package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strings"
)

// The headers the verifier reads.
const (
	HeaderID        = "webhook-id"
	HeaderTimestamp = "webhook-timestamp"
	HeaderSignature = "webhook-signature"
	HeaderGitHub    = "X-Hub-Signature-256"
	// HeaderBitbucket is Bitbucket Cloud's signature header (bead adc-eye.1;
	// NOT tested against a live Bitbucket endpoint): "sha256=<hex>" of
	// HMAC-SHA256(secret, body). GitHub also sends this header with a legacy
	// "sha1=" value, which is ignored.
	HeaderBitbucket = "X-Hub-Signature"
)

const secretPrefix = "whsec_"

// HMACVerifier is the WebhookVerifier of docs/04 §4.2.11: Standard Webhooks
// v1.0.0 (symmetric), GitHub X-Hub-Signature-256 or Bitbucket Cloud
// X-Hub-Signature (sha256), any valid one suffices.
type HMACVerifier struct{}

var _ WebhookVerifier = HMACVerifier{}

// Verify implements WebhookVerifier. When no format verifies, the reason is
// ReasonBadSignature if a signature was present in a checkable form and
// wrong, otherwise ReasonBadSecretFormat if the Standard Webhooks headers
// were present but the secret is not "whsec_<base64>", otherwise
// ReasonMissingSignature.
func (HMACVerifier) Verify(_ context.Context, secret []byte, h http.Header, rawBody []byte) Result {
	reason := ReasonMissingSignature

	if v := h.Get(HeaderGitHub); v != "" {
		if verifyGitHub(secret, v, rawBody) {
			return Result{OK: true}
		}
		reason = ReasonBadSignature
	}
	// Only the sha256 form counts; GitHub's legacy "sha1=" value is neither
	// checked nor a failure.
	if v := h.Get(HeaderBitbucket); strings.HasPrefix(v, "sha256=") {
		if verifyGitHub(secret, v, rawBody) {
			return Result{OK: true}
		}
		reason = ReasonBadSignature
	}

	id, ts, sigs := h.Get(HeaderID), h.Get(HeaderTimestamp), h.Get(HeaderSignature)
	if id != "" && ts != "" && sigs != "" {
		key, ok := standardKey(secret)
		switch {
		case !ok:
			if reason == ReasonMissingSignature {
				reason = ReasonBadSecretFormat
			}
		case verifyStandard(key, id, ts, sigs, rawBody):
			return Result{OK: true}
		default:
			reason = ReasonBadSignature
		}
	}
	return Result{Reason: reason}
}

// standardKey returns the base64-decoded remainder of "whsec_<base64>".
func standardKey(secret []byte) ([]byte, bool) {
	s, ok := strings.CutPrefix(string(secret), secretPrefix)
	if !ok || s == "" {
		return nil, false
	}
	key, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	return key, true
}

// verifyStandard checks the space-separated "v1,<base64>" entries of
// webhook-signature against HMAC-SHA256(key, id.timestamp.body). Entries with
// another version tag are ignored. There is no timestamp tolerance check.
func verifyStandard(key []byte, id, ts, sigs string, body []byte) bool {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id))
	mac.Write([]byte{'.'})
	mac.Write([]byte(ts))
	mac.Write([]byte{'.'})
	mac.Write(body)
	want := mac.Sum(nil)
	for _, entry := range strings.Fields(sigs) {
		b64, ok := strings.CutPrefix(entry, "v1,")
		if !ok {
			continue
		}
		got, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			continue
		}
		if hmac.Equal(got, want) {
			return true
		}
	}
	return false
}

// verifyGitHub checks "sha256=<hex>" against HMAC-SHA256(secret, body), the
// secret used exactly as stored (GitHub X-Hub-Signature-256 and Bitbucket
// Cloud X-Hub-Signature share this form).
func verifyGitHub(secret []byte, value string, body []byte) bool {
	h, ok := strings.CutPrefix(value, "sha256=")
	if !ok {
		return false
	}
	got, err := hex.DecodeString(h)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}
