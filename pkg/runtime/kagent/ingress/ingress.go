package ingress

import (
	"fmt"
	"sort"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/manifest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/inboundpolicy"
)

// Config is the Helm configuration the inbound generator uses (docs/04
// §9.1).
type Config struct {
	ConsoleNamespace string // <console-ns>
	RuntimeNamespace string // namespaces.runtime
	// ProxyInstances are inbound.proxy.instances: the side route of a side
	// has the instance serving that side, at its port for the side, as its
	// backend (docs/06 §6.2).
	ProxyInstances []endpoints.ProxyInstance
	// IngressGateway is inbound.ingressGateway.name, the agentgateway Gateway
	// the routes <a>-inbound attach to (e.g. adc-ingress, docs/06 §6.1).
	IngressGateway string
	// KagentBackend is inbound.kagentBackend.name, the AgentgatewayBackend of
	// the kagent A2A listener (e.g. adc-kagent-a2a, docs/06 §6.1).
	KagentBackend string
}

const (
	routeAPIVersion = "gateway.networking.k8s.io/v1"
	routeKind       = "HTTPRoute"
)

// Generator generates the inbound objects. Package kagent calls Endpoint
// from GenerateEndpoint, Inbound from GenerateInbound and Worker from
// GenerateWorker.
type Generator struct {
	cfg      Config
	policies *inboundpolicy.Generator
}

// New returns an inbound generator.
func New(cfg Config) *Generator {
	return &Generator{cfg: cfg, policies: inboundpolicy.New(cfg.ConsoleNamespace)}
}

// rewritePath is the kagent A2A path of a Runtime Agent (docs/06 §6.3).
func (g *Generator) rewritePath(runtimeAgent string) string {
	return "/agents/" + g.cfg.RuntimeNamespace + "/" + runtimeAgent
}

// Endpoint returns the objects of one Endpoint
// (runtime.RuntimeAdapter.GenerateEndpoint): one route adc-ep-<e>-<side> per
// enabled side that has an Ingress (docs/06 §6.2) and, for a webhook
// Endpoint, the policy <a>-ep-<e>-webhook of every subscribed Runtime Agent
// (docs/06 §6.4; generated here because only the Endpoint carries the
// webhook payload, decision 1 of docs/owner-review/2026-12-14-orch/adc-bbt.md).
// A disabled Endpoint (no sides) gets nothing.
func (g *Generator) Endpoint(e runtime.EndpointDesired) ([]core.Manifest, error) {
	if len(e.Sides) == 0 {
		return nil, nil
	}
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
	if e.Type == inbound.TypeWebhook {
		in := &inboundpolicy.WebhookPolicyInput{}
		if e.Webhook != nil {
			in.Preamble = e.Webhook.Payload.Preamble
			in.IncludeHeaders = e.Webhook.Payload.IncludeHeaders
		}
		for _, sub := range e.Subscribers {
			p, err := g.policies.Generate([]inboundpolicy.RuleInput{{
				RuntimeAgent: sub.RuntimeAgent, Worker: sub.Worker, Endpoint: e.Endpoint,
				EndpointType: e.Type, RewritePath: g.rewritePath(sub.RuntimeAgent), Webhook: in,
			}})
			if err != nil {
				return nil, err
			}
			us = append(us, p.Webhook)
		}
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

// Worker returns, for every Runtime Agent of w whose Worker subscribes to at
// least one enabled Endpoint, its inbound route <a>-inbound and, if one of
// those Endpoints is open or bearer-token, the policy <a>-inbound-rewrite
// (part of runtime.RuntimeAdapter.GenerateWorker; docs/06 §6.3); nothing for
// the others. The webhook policies come from Endpoint.
func (g *Generator) Worker(w runtime.WorkerDesired) ([]core.Manifest, error) {
	seen := map[string]bool{}
	var subs []runtime.EndpointSubscription
	for _, s := range w.Subscriptions {
		if s.Enabled && !seen[s.Endpoint] {
			seen[s.Endpoint] = true
			subs = append(subs, s)
		}
	}
	if len(subs) == 0 || len(w.RuntimeAgents) == 0 {
		return nil, nil
	}
	sort.Slice(subs, func(i, j int) bool { return subs[i].Endpoint < subs[j].Endpoint })
	if g.cfg.IngressGateway == "" || g.cfg.KagentBackend == "" {
		return nil, fmt.Errorf("ingress: inbound.ingressGateway.name and inbound.kagentBackend.name must be set")
	}
	var us []*unstructured.Unstructured
	for _, a := range w.RuntimeAgents {
		var rules []any
		var rewrite []inboundpolicy.RuleInput
		for _, s := range subs {
			rules = append(rules, g.inboundRule(a.Name, s))
			if s.Type != inbound.TypeWebhook {
				rewrite = append(rewrite, inboundpolicy.RuleInput{
					RuntimeAgent: a.Name, Worker: w.Worker, Endpoint: s.Endpoint,
					EndpointType: s.Type, RewritePath: g.rewritePath(a.Name),
				})
			}
		}
		route := manifest.New(routeAPIVersion, routeKind, g.cfg.ConsoleNamespace, inboundpolicy.InboundRouteName(a.Name),
			manifest.Owner{Kind: core.KindWorker, Name: w.Worker, RuntimeAgent: a.Name})
		route.Object["spec"] = map[string]any{
			"parentRefs": []any{map[string]any{"name": g.cfg.IngressGateway}},
			"rules":      rules,
		}
		us = append(us, route)
		p, err := g.policies.Generate(rewrite)
		if err != nil {
			return nil, err
		}
		if p.Rewrite != nil {
			us = append(us, p.Rewrite)
		}
	}
	return manifest.Manifests(us...)
}

// inboundRule is rule ep-<e> of <a>-inbound (docs/06 §6.3): PathPrefix
// /<e>/<a> (independent of side and base path), POST only for open /
// bearer-token (other methods: agentgateway 404) and no method match for
// webhook (its policy answers 405); ReplaceFullPath equal to the policies'
// ":path" (SP-36); backend the kagent A2A AgentgatewayBackend.
func (g *Generator) inboundRule(runtimeAgent string, s runtime.EndpointSubscription) map[string]any {
	match := map[string]any{"path": map[string]any{"type": "PathPrefix", "value": "/" + s.Endpoint + "/" + runtimeAgent}}
	if s.Type != inbound.TypeWebhook {
		match["method"] = "POST"
	}
	return map[string]any{
		"name":    inboundpolicy.RuleName(s.Endpoint),
		"matches": []any{match},
		"filters": []any{map[string]any{
			"type": "URLRewrite",
			"urlRewrite": map[string]any{"path": map[string]any{
				"type": "ReplaceFullPath", "replaceFullPath": g.rewritePath(runtimeAgent),
			}},
		}},
		"backendRefs": []any{map[string]any{
			"group": "agentgateway.dev", "kind": "AgentgatewayBackend", "name": g.cfg.KagentBackend,
		}},
	}
}

// Inbound returns the routing table ConfigMap adc-inbound-routes
// (runtime.RuntimeAdapter.GenerateInbound; docs/06 §6.5).
func (g *Generator) Inbound(t inbound.RouteTable) ([]core.Manifest, error) {
	m, err := g.routeTable(t)
	if err != nil {
		return nil, err
	}
	return []core.Manifest{m}, nil
}
