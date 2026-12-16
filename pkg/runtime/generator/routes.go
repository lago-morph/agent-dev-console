package generator

import (
	"fmt"
	"sort"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/manifest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// routeTable builds the Inbound Auth Proxy routing table (docs/06 §6.5,
// docs/04 §4.2.14) from the desired Endpoints of one tree (DM-INV-38): the
// configured sides, the enabled Endpoints sorted by name and one route per
// (enabled Endpoint, Runtime Agent) subscription sorted by Endpoint, then
// Runtime Agent; hashes set by inbound.SetHashes. filters (per Worker,
// repoFilters; bead adc-eye.1) go onto the routes of webhook Endpoints.
func (g *Generator) routeTable(eps []runtime.EndpointDesired, filters map[string][]inbound.RepoFilter) (inbound.RouteTable, error) {
	t := inbound.RouteTable{
		Version:   inbound.RouteTableVersion,
		Sides:     map[string]inbound.SideConf{},
		Upstream:  g.cfg.InboundUpstream,
		Identity:  inbound.IdentityConf{SubjectPrefix: IdentitySubjectPrefix},
		Endpoints: []inbound.EndpointEntry{},
		Routes:    []inbound.Route{},
	}
	for _, s := range []endpoints.Side{endpoints.SideInternal, endpoints.SideExternal} {
		if !g.resolver.SideConfigured(s) {
			continue
		}
		in, port, _ := g.resolver.InstanceFor(s)
		t.Sides[string(s)] = inbound.SideConf{BasePath: g.resolver.BasePath(s), Port: port, Instance: in.Name}
	}
	sorted := append([]runtime.EndpointDesired(nil), eps...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Endpoint < sorted[j].Endpoint })
	for _, e := range sorted {
		if len(e.Sides) == 0 {
			continue // disabled: omitted (-> 404)
		}
		entry := inbound.EndpointEntry{Name: e.Endpoint, Type: e.Type}
		for _, s := range e.Sides {
			entry.Sides = append(entry.Sides, s.Side)
		}
		if e.Credential != nil {
			entry.Credential = &inbound.SecretKey{Secret: e.Credential.Name, Key: e.Credential.Key}
		}
		if e.Type == "webhook" {
			fh := []string{}
			if e.Webhook != nil {
				fh = append(fh, e.Webhook.Payload.IncludeHeaders...)
			}
			entry.Webhook = &inbound.WebhookEntry{ForwardHeaders: fh}
		}
		t.Endpoints = append(t.Endpoints, entry)
		subs := append([]runtime.Subscriber(nil), e.Subscribers...)
		sort.Slice(subs, func(i, j int) bool { return subs[i].RuntimeAgent < subs[j].RuntimeAgent })
		for _, s := range subs {
			route := inbound.Route{Endpoint: e.Endpoint, RuntimeAgent: s.RuntimeAgent, Worker: s.Worker,
				UpstreamPath: "/" + e.Endpoint + "/" + s.RuntimeAgent}
			if e.Type == "webhook" {
				route.Filters = filters[s.Worker]
			}
			t.Routes = append(t.Routes, route)
		}
	}
	if err := inbound.SetHashes(&t); err != nil {
		return inbound.RouteTable{}, err
	}
	return t, nil
}

// RouteTableConfigMap returns the ConfigMap adc-inbound-routes in namespace
// (the console namespace) with the routing table t under the key routes.yaml
// (docs/06 §6.5). It has no runtime dependency, so the generator core
// generates it itself (bead adc-eye.19). The ConfigMap aggregates many
// owners, so it carries only the labels managed-by and adapter-version. The
// hashes are recomputed with inbound.SetHashes on a copy of t, so the table
// always passes the proxy's hash check (inbound.ParseTable); t is not
// modified.
func RouteTableConfigMap(namespace string, t inbound.RouteTable) (core.Manifest, error) {
	c := t
	c.Endpoints = append([]inbound.EndpointEntry(nil), t.Endpoints...)
	if err := inbound.SetHashes(&c); err != nil {
		return core.Manifest{}, fmt.Errorf("generator: routing table: %w", err)
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return core.Manifest{}, fmt.Errorf("generator: routing table: %w", err)
	}
	u := manifest.New("v1", "ConfigMap", namespace, inbound.RouteTableConfigMap, manifest.Owner{})
	u.SetLabels(map[string]string{
		manifest.LabelManagedBy:      manifest.ManagedBy,
		manifest.LabelAdapterVersion: manifest.AdapterVersion,
	})
	u.Object["data"] = map[string]any{inbound.RouteTableKey: string(data)}
	return manifest.Manifest(u)
}
