// Package secretstore is the secret-store backend contract point (docs/04
// §4.4): the interface the generator core writes the External Secrets
// objects of every Credential through. Its implementation is package
// secretstore/eso, wired only in cmd/adc-console/compose.go; the console
// core is tested with fakes.SecretStore.
package secretstore

import (
	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
)

// Generator translates a console Credential into the manifests that make its
// value available to its consumers (docs/04 §3.5, §4.4; docs/06 §3.1,
// §3.1.1). It generates manifests for the GitOps commit; it applies nothing,
// reads no cluster state and calls no network. Generation is deterministic:
// the same input and Helm values produce byte-identical manifests.
type Generator interface {
	// GenerateCredential is called for every Credential of the tree. It
	// returns one ExternalSecret adc-cred-<name> per consuming namespace
	// (consumerNamespaces: the namespaces of the consumers that reference the
	// Credential through credentialRef; may be empty; secretRef slots
	// generate nothing) and, when the configured store is outside Kubernetes,
	// the PushSecret adc-push-<id> in the console namespace (docs/04 §3.5,
	// D-Q-48; docs/06 §3.1.1), whether or not the Credential has consumers.
	// The stable id is c.Labels[v1alpha1.LabelID] (docs/05 §2.0).
	// Provisional R0 decision (bead adc-mee): docs/04 §4.2.8 lists only the
	// ExternalSecrets, but no other method can return the PushSecret.
	GenerateCredential(c *v1alpha1.Credential, consumerNamespaces []string) ([]core.Manifest, error)
}
