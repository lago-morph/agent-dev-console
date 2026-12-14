package credentials

import "strings"

// Names and keys of the value Secrets in the console namespace (docs/04 §3.5,
// §7.4; docs/06 §2.4 item 1, §3.1.1). The Runtime Adapter uses the same names
// for the PushSecrets and, with a Kubernetes-backed store, as remote keys.
const (
	// ValueKey is the one key of a Credential value (docs/05 §3.1).
	ValueKey = "value"
	// LabelCredential is set on Secret adc-push-<cred-id> to the Credential's
	// stable id (docs/04 §3.5 "Owned data").
	LabelCredential = "console.adc.dev/credential"
)

// ValueSecretName is the value Secret adc-push-<cred-id> of a Credential: named
// by the stable id, so a rename moves no value (docs/05 §2.0, Q-47).
func ValueSecretName(id string) string { return "adc-push-" + id }

// SystemSecretName is the value Secret of a system value (gateway token)
// written with WriteSystemValue under remoteKey (e.g.
// "adc/gateway-tokens/review-alpha" -> "adc-sys-adc-gateway-tokens-review-alpha").
// The docs name no Secret for system values (docs/06 §2.4 item 1 only says
// "a value Secret in the console namespace"); provisional decision 1 of
// docs/owner-review/2026-12-14-orch/adc-pyd.md. The remote key is lower-cased
// and every character outside [a-z0-9.-] becomes "-".
func SystemSecretName(remoteKey string) string {
	var b strings.Builder
	b.WriteString("adc-sys-")
	for _, r := range strings.ToLower(remoteKey) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return strings.TrimRight(b.String(), "-.")
}
