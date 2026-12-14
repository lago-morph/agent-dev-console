package egress

import (
	"context"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kagenttest"
)

func egressWorker() runtime.WorkerDesired {
	return runtime.WorkerDesired{Worker: "review", RuntimeAgents: []runtime.RuntimeAgentDesired{
		{Name: "review-alpha", Model: "alpha", Connections: []string{"github-api-ro", "widgets-repo"}},
		{Name: "review-beta", Model: "beta", Connections: []string{"github-api-ro"}},
	}}
}

// IT-RAG-06 (egress part): per Runtime Agent EgressPolicy <a>-egress with
// one destination per Connection / GitRepository, the origin of Service
// <gw>-<c>, no authentication (docs/06 §4; G1 SP-A6).
func TestWorkerEgressPolicy(t *testing.T) {
	out, err := New(testConfig()).Worker(context.Background(), egressWorker())
	if err != nil {
		t.Fatal(err)
	}
	kagenttest.Golden(t, "worker-egress-policy", out)
}

// IT-RAG-07: a Runtime Agent without Connections or GitRepositories gets no
// EgressPolicy.
func TestWorkerNoEgress(t *testing.T) {
	w := egressWorker()
	w.RuntimeAgents[0].Connections, w.RuntimeAgents[1].Connections = nil, nil
	out, err := New(testConfig()).Worker(context.Background(), w)
	if err != nil || len(out) != 0 {
		t.Fatalf("got %d manifests, %v; want none", len(out), err)
	}
}

// The agent-facing URL helpers follow the Helm values (docs/06 §2.3).
func TestConnectionURL(t *testing.T) {
	cfg := testConfig()
	if got, want := cfg.ConnectionURL("github"), "http://adc-egress-github.adc-system.svc.cluster.local:8080"; got != want {
		t.Errorf("default: %s, want %s", got, want)
	}
	cfg.GatewayName, cfg.ListenerPort = "gw", 9080
	if got, want := cfg.ConnectionURL("github"), "http://gw-github.adc-system.svc.cluster.local:9080"; got != want {
		t.Errorf("values: %s, want %s", got, want)
	}
}
