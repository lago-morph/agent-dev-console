// Package ingress is the ingress backend contract point (docs/04 §4.4): the
// routes that carry an Endpoint side's traffic from the side's ingress to
// the Inbound Auth Proxy. Implementations live in sub-packages
// (ingress/gatewayapi) and are wired only in cmd/adc-console.
package ingress

import (
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// Generator turns the desired state of one Endpoint into the manifests of
// its side routes for the GitOps commit. It reads no cluster and calls no
// network; the same input and configuration give byte-identical manifests.
type Generator interface {
	// GenerateEndpointRoutes returns, for a valid Endpoint (DM-INV-33…39),
	// one route per enabled side that has an Ingress (docs/06 §6.2); nothing
	// for a disabled Endpoint (no sides).
	GenerateEndpointRoutes(e runtime.EndpointDesired) ([]core.Manifest, error)
}
