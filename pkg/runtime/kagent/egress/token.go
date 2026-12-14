package egress

import "github.com/lago-morph/agent-dev-console/pkg/credentials"

// Gateway-token names (docs/06 §1.2, §2.4; docs/04 §7.4).
const (
	// TokenProperty is the property of a token entry and the key of the
	// token in the value Secret and in Secret <a>-gw-token.
	TokenProperty = "token"
)

// TokenRemoteKey is the remote entry of a Runtime Agent's gateway token,
// <secrets.remoteKeyPrefix>gateway-tokens/<a> (docs/06 §2.4 item 1).
func (g *Generator) TokenRemoteKey(runtimeAgent string) string {
	return g.cfg.RemoteKeyPrefix + "gateway-tokens/" + runtimeAgent
}

// TokenValueSecretName is the value Secret the CredentialStore writes for
// the token in the console namespace (credentials.SystemSecretName, C12
// decision 1 of docs/owner-review/2026-12-14-orch/adc-pyd.md), and the name
// of its PushSecret.
func (g *Generator) TokenValueSecretName(runtimeAgent string) string {
	return credentials.SystemSecretName(g.TokenRemoteKey(runtimeAgent))
}

// GatewayKeysName is the ExternalSecret (and Secret) adc-gwkeys-<c>
// (docs/06 §1.2, §2.4 item 3).
func GatewayKeysName(connection string) string { return "adc-gwkeys-" + connection }

// tokenStoreKey is the remote key an ExternalSecret reads a token from: the
// value Secret itself for a Kubernetes-backed store (G1 SP-15: a Secret
// name in the store's remote namespace, '/' is rejected), else the remote
// entry.
func (g *Generator) tokenStoreKey(runtimeAgent string) string {
	if g.cfg.TokenStoreInKubernetes {
		return g.TokenValueSecretName(runtimeAgent)
	}
	return g.TokenRemoteKey(runtimeAgent)
}
