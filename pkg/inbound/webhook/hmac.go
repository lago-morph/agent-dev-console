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
)

const secretPrefix = "whsec_"

// HMACVerifier is the WebhookVerifier of docs/04 §4.2.11: Standard Webhooks
// v1.0.0 (symmetric) or GitHub X-Hub-Signature-256, either valid suffices.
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
// secret used exactly as stored.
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
