package kagent_test

import (
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/agent"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/ingress"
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
			Ingress: ingress.Config{
				ProxyInstances: []endpoints.ProxyInstance{{Name: "adc-inbound",
					Sides: []endpoints.Side{endpoints.SideInternal, endpoints.SideExternal},
					Ports: map[endpoints.Side]int{endpoints.SideInternal: 8080, endpoints.SideExternal: 8081}}},
				IngressGateway: "adc-ingress", KagentBackend: "adc-kagent-a2a",
			},
		})
	})
}
