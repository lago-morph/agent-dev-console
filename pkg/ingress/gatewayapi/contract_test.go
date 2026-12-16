package gatewayapi_test

import (
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/contracttest"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/ingress"
	"github.com/lago-morph/agent-dev-console/pkg/ingress/gatewayapi"
)

// TestIngressContract runs the ingress.Generator contract suite against the
// Gateway API implementation.
func TestIngressContract(t *testing.T) {
	contracttest.IngressGenerator(t, func(*testing.T) ingress.Generator {
		return gatewayapi.New(gatewayapi.Config{
			ConsoleNamespace: "adc-system",
			ProxyInstances: []endpoints.ProxyInstance{{Name: "adc-inbound",
				Sides: []endpoints.Side{endpoints.SideInternal, endpoints.SideExternal},
				Ports: map[endpoints.Side]int{endpoints.SideInternal: 8080, endpoints.SideExternal: 8081}}},
		})
	})
}
