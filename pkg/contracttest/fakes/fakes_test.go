package fakes_test

import (
	"context"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/authz"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakes"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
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

// WriteSystemValue is create-only (bead adc-xq7.5): a second write keeps the
// first value.
func TestCredentialStoreSystemValueCreateOnly(t *testing.T) {
	s := fakes.NewCredentialStore()
	for _, v := range []string{"first", "second"} {
		if err := s.WriteSystemValue(context.Background(), "adc/gateway-tokens/a", "token", []byte(v), nil); err != nil {
			t.Fatal(err)
		}
	}
	if v, ok := s.SystemValue("adc/gateway-tokens/a", "token"); !ok || string(v.Value) != "first" {
		t.Errorf("SystemValue = %q, %v; want the first value", v.Value, ok)
	}
}

func TestRuntimeAdapterContract(t *testing.T) {
	contracttest.RuntimeAdapter(t, func(*testing.T) runtime.RuntimeAdapter { return fakes.NewRuntimeAdapter() })
}

// The permissive stub is not a fake of the PolicyEngine: it runs only the
// cases that do not depend on a permission rule.
func TestPermissivePolicyEngine(t *testing.T) {
	contracttest.PolicyEngineStub(t, func(*testing.T, authz.KindDefaults) authz.PolicyEngine {
		return fakes.PermissivePolicyEngine{}
	})
}
