package egress

import (
	"context"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/manifest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// KagentAPIVersion is the kagent API of EgressPolicy (docs/06 §4; kagent
// v1.1.0-beta1, platform/versions.yaml).
const KagentAPIVersion = "api.kagent.dev/v1alpha3"

// EgressPolicyName is the EgressPolicy <a>-egress of a Runtime Agent with
// egress (docs/06 §1.2); package agent references it from the Agent.
func EgressPolicyName(runtimeAgent string) string { return runtimeAgent + "-egress" }

// Worker returns the EgressPolicy <a>-egress of every Runtime Agent of w
// with at least one Connection or GitRepository (part of
// runtime.RuntimeAdapter.GenerateWorker; docs/04 §3.7 EgressGrant; docs/06
// §4). Nothing for the others (IT-RAG-07).
func (g *Generator) Worker(_ context.Context, w runtime.WorkerDesired) ([]core.Manifest, error) {
	var objs []*unstructured.Unstructured
	for _, a := range w.RuntimeAgents {
		if len(a.Connections) == 0 {
			continue
		}
		owner := manifest.Owner{Kind: core.KindWorker, Name: w.Worker, RuntimeAgent: a.Name}
		objs = append(objs, g.egressPolicy(owner, a))
	}
	return manifest.Manifests(objs...)
}

// egressPolicy is EgressPolicy <a>-egress: one destination per Connection
// or GitRepository of the agent, the origin of its Service <gw>-<c>, without
// authentication (docs/06 §4; G1 SP-A6: kagent EgressPolicy is default deny,
// a host not listed does not resolve). kagent accepts at most 64
// destinations; more are rejected at apply (not checked, docs/06 §4).
func (g *Generator) egressPolicy(owner manifest.Owner, a runtime.RuntimeAgentDesired) *unstructured.Unstructured {
	dest := make([]any, 0, len(a.Connections))
	for _, c := range a.Connections {
		dest = append(dest, map[string]any{"origin": g.cfg.ConnectionURL(c)})
	}
	u := manifest.New(KagentAPIVersion, "EgressPolicy", g.cfg.RuntimeNamespace, EgressPolicyName(a.Name), owner)
	u.Object["spec"] = map[string]any{"destinations": dest}
	return u
}
