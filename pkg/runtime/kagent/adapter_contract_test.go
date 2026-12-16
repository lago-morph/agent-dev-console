package kagent_test

import (
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/agent"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/inbound"
)

// TestRuntimeAdapterContract runs the RuntimeAdapter contract suite (docs/04
// §4.2.8) on the kagent adapter, composed of packages agent, egress and
// ingress as cmd/adc-console wires it.
func TestRuntimeAdapterContract(t *testing.T) {
	contracttest.RuntimeAdapter(t, func(*testing.T) runtime.RuntimeAdapter {
		return kagent.New(kagent.Config{
			ConsoleNamespace: "adc-system", RuntimeNamespace: "adc-runtime",
			HarnessImage:        "registry.example.com/adc/kagent-harness@sha256:0123",
			DefaultTemplateName: "adc-default-kagent",
			Agent:               agent.Config{HarnessName: "adc-kagent"},
			Inbound:             inbound.Config{IngressGateway: "adc-ingress", KagentBackend: "adc-kagent-a2a"},
		})
	})
}
