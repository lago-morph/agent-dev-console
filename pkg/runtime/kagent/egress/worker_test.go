package egress

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakes"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/credentials"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kagenttest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kobj"
)

func egressWorker() runtime.WorkerDesired {
	return runtime.WorkerDesired{Worker: "review", RuntimeAgents: []runtime.RuntimeAgentDesired{
		{Name: "review-alpha", Model: "alpha", Connections: []string{"github-api-ro", "widgets-repo"}},
		{Name: "review-beta", Model: "beta", Connections: []string{"github-api-ro", "widgets-repo"}},
	}}
}

// IT-RAG-06 (egress part): per Runtime Agent ExternalSecret <a>-gw-token,
// the token's PushSecret (store outside Kubernetes) and EgressPolicy
// <a>-egress (docs/06 §2.4, §4); one fresh 256-bit token written per agent
// with the gateway-token label.
func TestWorkerTokens(t *testing.T) {
	store := fakes.NewCredentialStore()
	out, err := New(testConfig(), store).Worker(context.Background(), egressWorker())
	if err != nil {
		t.Fatal(err)
	}
	kagenttest.Golden(t, "worker-tokens", out)
	var tokens [][]byte
	for _, a := range []string{"review-alpha", "review-beta"} {
		v, ok := store.SystemValue("adc/gateway-tokens/"+a, TokenProperty)
		if !ok {
			t.Fatalf("no token written for %s", a)
		}
		if len(v.Value) != TokenBytes || v.Labels[LabelType] != TypeGatewayToken {
			t.Errorf("%s: token of %d bytes, labels %v", a, len(v.Value), v.Labels)
		}
		tokens = append(tokens, v.Value)
	}
	if bytes.Equal(tokens[0], tokens[1]) {
		t.Error("both agents got the same token")
	}
}

// IT-RAG-07: a Worker without Connections or GitRepositories gets no
// EgressPolicy and no token.
func TestWorkerNoEgress(t *testing.T) {
	store := fakes.NewCredentialStore()
	w := egressWorker()
	w.RuntimeAgents[0].Connections, w.RuntimeAgents[1].Connections = nil, nil
	out, err := New(testConfig(), store).Worker(context.Background(), w)
	if err != nil || len(out) != 0 {
		t.Fatalf("got %d manifests, %v; want none", len(out), err)
	}
	if _, ok := store.SystemValue("adc/gateway-tokens/review-alpha", TokenProperty); ok {
		t.Error("token written for an agent without egress")
	}
	// nil store is fine when no token is needed.
	if _, err := New(testConfig(), nil).Worker(context.Background(), w); err != nil {
		t.Error(err)
	}
}

// A Kubernetes-backed store: no PushSecret; <a>-gw-token reads the value
// Secret (G1 SP-15). Only the agent with egress gets objects; Helm values
// change the EgressPolicy origin and header.
func TestWorkerKubernetesStore(t *testing.T) {
	cfg := testConfig()
	cfg.TokenStoreInKubernetes = true
	cfg.TokenStore = kobj.StoreRef{Kind: "ClusterSecretStore", Name: "adc-k8s"}
	cfg.BaseURL, cfg.TokenHeader = "http://egress.adc-system.svc.cluster.local:8080/", "X-Token"
	w := egressWorker()
	w.RuntimeAgents[1].Connections = nil
	out, err := New(cfg, fakes.NewCredentialStore()).Worker(context.Background(), w)
	if err != nil {
		t.Fatal(err)
	}
	kagenttest.Golden(t, "worker-kubernetes-store", out)
}

type failingStore struct {
	credentials.CredentialStore
	err error
}

func (f failingStore) WriteSystemValue(context.Context, string, string, []byte, map[string]string) error {
	return f.err
}

// A store failure is *errs.UnavailableError{secretStore} (or the store's
// own UnavailableError) and nothing is generated.
func TestWorkerStoreUnavailable(t *testing.T) {
	for _, storeErr := range []error{errors.New("boom"), &errs.UnavailableError{Dependency: errs.DependencyKubernetes}} {
		out, err := New(testConfig(), failingStore{err: storeErr}).Worker(context.Background(), egressWorker())
		var ue *errs.UnavailableError
		if !errors.As(err, &ue) || out != nil {
			t.Errorf("store error %v: got %v, %d manifests", storeErr, err, len(out))
		}
	}
	if _, err := New(testConfig(), nil).Worker(context.Background(), egressWorker()); err == nil {
		t.Error("nil store: no error")
	}
}
