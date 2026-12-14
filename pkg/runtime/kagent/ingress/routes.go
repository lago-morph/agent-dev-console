package ingress

import (
	"fmt"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kobj"
)

// routeTable returns the ConfigMap adc-inbound-routes in the console
// namespace with the routing table t under the key routes.yaml (docs/06
// §6.5). The ConfigMap aggregates many owners, so it carries only the labels
// managed-by and adapter-version. The hashes are recomputed with
// inbound.SetHashes on a copy of t, so the table always passes the proxy's
// hash check (inbound.ParseTable); t is not modified.
func (g *Generator) routeTable(t inbound.RouteTable) (core.Manifest, error) {
	c := t
	c.Endpoints = append([]inbound.EndpointEntry(nil), t.Endpoints...)
	if err := inbound.SetHashes(&c); err != nil {
		return core.Manifest{}, fmt.Errorf("ingress: routing table: %w", err)
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return core.Manifest{}, fmt.Errorf("ingress: routing table: %w", err)
	}
	u := kobj.New("v1", "ConfigMap", g.cfg.ConsoleNamespace, inbound.RouteTableConfigMap, kobj.Owner{})
	u.SetLabels(map[string]string{
		kobj.LabelManagedBy:      kobj.ManagedBy,
		kobj.LabelAdapterVersion: kobj.AdapterVersion,
	})
	u.Object["data"] = map[string]any{inbound.RouteTableKey: string(data)}
	return kobj.Manifest(u)
}
