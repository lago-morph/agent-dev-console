package eso_test

import (
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/secretstore"
	"github.com/lago-morph/agent-dev-console/pkg/secretstore/eso"
)

// TestSecretStoreContract runs the secret-store contract suite (docs/04
// §4.4) on the ESO implementation, with a store outside Kubernetes and with
// the chart's Kubernetes-backed one.
func TestSecretStoreContract(t *testing.T) {
	for name, cfg := range map[string]eso.Config{
		"OutsideKubernetes": {ConsoleNamespace: "adc-system"},
		"KubernetesStore": {ConsoleNamespace: "adc-system",
			KubernetesStore: &eso.StoreRef{Kind: "ClusterSecretStore", Name: "adc-store"}},
	} {
		t.Run(name, func(t *testing.T) {
			contracttest.SecretStore(t, func(*testing.T) secretstore.Generator { return eso.New(cfg) })
		})
	}
}
