package ingress

import (
	"errors"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// Config is the Helm configuration the inbound generator uses. Epic C15 adds
// the fields it needs.
type Config struct {
	ConsoleNamespace string // <console-ns>
	RuntimeNamespace string // namespaces.runtime
}

// Generator generates the inbound objects. Package kagent calls Endpoint
// from GenerateEndpoint, Inbound from GenerateInbound and Worker from
// GenerateWorker.
type Generator struct {
	cfg Config
}

// New returns an inbound generator.
func New(cfg Config) *Generator { return &Generator{cfg: cfg} }

// errNotImplemented marks the skeleton (bead adc-w4m); epic C15 replaces it.
var errNotImplemented = errors.New("ingress: not implemented")

// Endpoint returns the side routes of one Endpoint
// (runtime.RuntimeAdapter.GenerateEndpoint).
func (g *Generator) Endpoint(e runtime.EndpointDesired) ([]core.Manifest, error) {
	return nil, errNotImplemented
}

// Inbound returns the routing table ConfigMap
// (runtime.RuntimeAdapter.GenerateInbound).
func (g *Generator) Inbound(t inbound.RouteTable) ([]core.Manifest, error) {
	return nil, errNotImplemented
}

// Worker returns, for every Runtime Agent of w whose Worker subscribes to at
// least one enabled Endpoint, its inbound route and policies (part of
// runtime.RuntimeAdapter.GenerateWorker); nothing for the others.
func (g *Generator) Worker(w runtime.WorkerDesired) ([]core.Manifest, error) {
	return nil, errNotImplemented
}
