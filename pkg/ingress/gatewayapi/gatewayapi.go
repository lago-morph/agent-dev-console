// Package gatewayapi is the Gateway API implementation of ingress.Generator
// (docs/04 §4.4; docs/06 §6.2): one plain Gateway API HTTPRoute
// adc-ep-<e>-<side> per enabled side, from the side's ingress Gateway to the
// Inbound Auth Proxy instance Service serving that side. external-dns (or
// any controller reading route hostnames) publishes the side hostname.
package gatewayapi

import (
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/ingress"
	"github.com/lago-morph/agent-dev-console/pkg/manifest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// Config is the Helm configuration of the side routes (docs/04 §9.1).
type Config struct {
	ConsoleNamespace string // <console-ns>
	// ProxyInstances are inbound.proxy.instances: the side route of a side
	// has the instance serving that side, at its port for the side, as its
	// backend (docs/06 §6.2).
	ProxyInstances []endpoints.ProxyInstance
}

const (
	routeAPIVersion = "gateway.networking.k8s.io/v1"
	routeKind       = "HTTPRoute"
)

// Generator generates the side routes. It is safe for concurrent use.
type Generator struct {
	cfg Config
}

var _ ingress.Generator = (*Generator)(nil)

// New returns a Gateway API side route generator.
func New(cfg Config) *Generator { return &Generator{cfg: cfg} }

// GenerateEndpointRoutes returns one route adc-ep-<e>-<side> per enabled
// side that has an Ingress (docs/06 §6.2). A disabled Endpoint (no sides)
// gets nothing.
func (g *Generator) GenerateEndpointRoutes(e runtime.EndpointDesired) ([]core.Manifest, error) {
	var us []*unstructured.Unstructured
	for _, s := range e.Sides {
		if s.Ingress == nil {
			continue
		}
		u, err := g.sideRoute(e.Endpoint, s)
		if err != nil {
			return nil, err
		}
		us = append(us, u)
	}
	return manifest.Manifests(us...)
}

// sideRoute is HTTPRoute adc-ep-<e>-<side> (docs/06 §6.2): on the side's
// ingress Gateway listener, for the side hostname (which external-dns
// publishes; no annotation, SP-29), matching <basePath>/<e> segment-wise (rule
// endpoint) and every other path under <basePath> (rule other), to the proxy
// instance serving the side; path and query unchanged.
func (g *Generator) sideRoute(endpoint string, s runtime.EndpointSide) (*unstructured.Unstructured, error) {
	instance, port, ok := g.instanceFor(s.Side)
	if !ok {
		return nil, fmt.Errorf("ingress: no proxy instance in inbound.proxy.instances serves side %q", s.Side)
	}
	parent := map[string]any{"name": s.Ingress.Gateway.Name}
	if s.Ingress.Gateway.Namespace != "" {
		parent["namespace"] = s.Ingress.Gateway.Namespace
	}
	if s.Ingress.Gateway.SectionName != "" {
		parent["sectionName"] = s.Ingress.Gateway.SectionName
	}
	base := strings.TrimRight(s.BasePath, "/")
	other := base
	if other == "" {
		other = "/"
	}
	backend := func() []any { return []any{map[string]any{"name": instance, "port": int64(port)}} }
	spec := map[string]any{
		"parentRefs": []any{parent},
		"rules": []any{
			map[string]any{
				"name": "endpoint",
				"matches": []any{map[string]any{
					"path": map[string]any{"type": "PathPrefix", "value": base + "/" + endpoint},
				}},
				"backendRefs": backend(),
			},
			// Every other path of the side (an unknown or disabled Endpoint,
			// no agent address) also goes to the proxy, which answers the
			// same 404 as for a missing subscription (docs/00 §15.1, docs/08
			// AC-ENDPOINT-07/-08; bead adc-80w.6). Every side route carries
			// this identical rule, so it exists while any Endpoint is enabled
			// on the side, like the side DNS record.
			map[string]any{
				"name": "other",
				"matches": []any{map[string]any{
					"path": map[string]any{"type": "PathPrefix", "value": other},
				}},
				"backendRefs": backend(),
			},
		},
	}
	if s.Ingress.Hostname != "" {
		spec["hostnames"] = []any{s.Ingress.Hostname}
	}
	u := manifest.New(routeAPIVersion, routeKind, g.cfg.ConsoleNamespace, "adc-ep-"+endpoint+"-"+s.Side,
		manifest.Owner{Kind: core.KindEndpoint, Name: endpoint})
	u.Object["spec"] = spec
	return u, nil
}

func (g *Generator) instanceFor(side string) (string, int, bool) {
	for _, in := range g.cfg.ProxyInstances {
		for _, s := range in.Sides {
			if string(s) == side {
				port, ok := in.Ports[s]
				return in.Name, port, ok
			}
		}
	}
	return "", 0, false
}
