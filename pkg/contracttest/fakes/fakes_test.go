package fakes_test

import (
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakes"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
	"github.com/lago-morph/agent-dev-console/pkg/ingress"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/secretstore"
)

func TestObjectStoreContract(t *testing.T) {
	contracttest.ObjectStore(t, func(*testing.T) contracttest.ObjectStoreHarness {
		object := func(s objectstore.Snapshot, kind core.Kind, name string) *fakes.Object {
			if o, ok := s.Get(core.ObjectRef{Kind: kind, Name: name}); ok {
				return o.(*fakes.Object)
			}
			return &fakes.Object{Kind: kind, Name: name}
		}
		return contracttest.ObjectStoreHarness{
			Store: fakes.NewObjectStore(),
			Prompt: func(s objectstore.Snapshot, name, text string) core.Object {
				o := object(s, core.KindPrompt, name)
				o.Content = text
				return o
			},
			Model:    func(s objectstore.Snapshot, name string) core.Object { return object(s, core.KindModel, name) },
			Endpoint: func(s objectstore.Snapshot, name string) core.Object { return object(s, core.KindEndpoint, name) },
			Worker: func(s objectstore.Snapshot, name string, models, endpoints []string) core.Object {
				o := object(s, core.KindWorker, name)
				o.Relations = nil
				for _, m := range models {
					o.Relations = append(o.Relations, core.Association{
						Target: core.ObjectRef{Kind: core.KindModel, Name: m}, Role: "model", AS: "AS-3",
					})
				}
				for _, e := range endpoints {
					o.Relations = append(o.Relations, core.Association{
						Target: core.ObjectRef{Kind: core.KindEndpoint, Name: e}, Role: "endpoint", AS: "AS-11",
					})
				}
				return o
			},
		}
	})
}

func TestCredentialStoreContract(t *testing.T) {
	contracttest.CredentialStore(t, func(*testing.T) credentials.CredentialStore { return fakes.NewCredentialStore() })
}

func TestRuntimeAdapterContract(t *testing.T) {
	contracttest.RuntimeAdapter(t, func(*testing.T) runtime.RuntimeAdapter { return fakes.NewRuntimeAdapter() })
}

func TestSecretStoreContract(t *testing.T) {
	contracttest.SecretStore(t, func(*testing.T) secretstore.Generator { return fakes.NewSecretStore() })
}

func TestIngressGeneratorContract(t *testing.T) {
	contracttest.IngressGenerator(t, func(*testing.T) ingress.Generator { return fakes.NewIngressGenerator() })
}

// The permissive stub is not a fake of the PolicyEngine: it runs only the
// cases that do not depend on a permission rule.
func TestPermissivePolicyEngine(t *testing.T) {
	contracttest.PolicyEngineStub(t, func(*testing.T, authz.KindDefaults) authz.PolicyEngine {
		return fakes.PermissivePolicyEngine{}
	})
}

func TestFakeSessionReader(t *testing.T) {
	contracttest.SessionReader(t, func(_ *testing.T, sessions []runtime.Session) runtime.SessionReader {
		return fakes.NewSessionReader(sessions...)
	})
}
