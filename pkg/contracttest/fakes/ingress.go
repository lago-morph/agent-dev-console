package fakes

import (
	"sync"

	"github.com/lago-morph/agent-dev-console/pkg/ingress"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// IngressGenerator is a fake ingress.Generator, the stand-in for the Gateway
// API side routes in the generator and API tests. It records the Endpoints
// it gets and returns the route adc-ep-<e>-<side> (HTTPRoute, no spec) per
// enabled side that has an Ingress.
type IngressGenerator struct {
	mu    sync.Mutex
	calls []runtime.EndpointDesired
}

var _ ingress.Generator = (*IngressGenerator)(nil)

// NewIngressGenerator returns a fake ingress generator with no recorded calls.
func NewIngressGenerator() *IngressGenerator { return &IngressGenerator{} }

// Calls returns the Endpoints passed so far, in order.
func (g *IngressGenerator) Calls() []runtime.EndpointDesired {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]runtime.EndpointDesired(nil), g.calls...)
}

// GenerateEndpointRoutes implements ingress.Generator.
func (g *IngressGenerator) GenerateEndpointRoutes(e runtime.EndpointDesired) ([]runtime.Manifest, error) {
	g.mu.Lock()
	g.calls = append(g.calls, e)
	g.mu.Unlock()
	var out []runtime.Manifest
	for _, side := range e.Sides {
		if side.Ingress == nil {
			continue
		}
		out = append(out, manifest("gateway.networking.k8s.io/v1", "HTTPRoute", ConsoleNamespace, "adc-ep-"+e.Endpoint+"-"+side.Side, nil))
	}
	return out, nil
}
