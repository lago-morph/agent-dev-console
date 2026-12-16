// Package generatortest holds test fixtures of the generator core shared by
// the tests of several packages: the routing table of the worked example
// (docs/06 §9.3), used by the generator core's routing-table goldens and by
// the kagent inbound worked-example golden.
package generatortest

import "github.com/lago-morph/agent-dev-console/pkg/inbound"

// WorkedExampleRouteTable is the routing table of the worked example (docs/06 §9.3):
// Endpoints github (webhook, external) and api (bearer-token, both sides),
// subscribed by the Runtime Agents review-alpha and review-beta. The hashes
// are left empty; generator.RouteTableConfigMap sets them.
func WorkedExampleRouteTable() inbound.RouteTable {
	return inbound.RouteTable{
		Version: inbound.RouteTableVersion,
		Sides: map[string]inbound.SideConf{
			inbound.SideInternal: {BasePath: "", Port: 8080, Instance: "adc-inbound"},
			inbound.SideExternal: {BasePath: "", Port: 8081, Instance: "adc-inbound"},
		},
		Upstream: "http://adc-ingress.adc-system.svc.cluster.local:8080",
		Identity: inbound.IdentityConf{SubjectPrefix: "endpoint:"},
		Endpoints: []inbound.EndpointEntry{
			{Name: "api", Type: inbound.TypeBearerToken, Sides: []string{"internal", "external"},
				Credential: &inbound.SecretKey{Secret: "adc-cred-api-bearer-token", Key: "value"}},
			{Name: "github", Type: inbound.TypeWebhook, Sides: []string{"external"},
				Credential: &inbound.SecretKey{Secret: "adc-cred-github-webhook-secret", Key: "value"},
				Webhook:    &inbound.WebhookEntry{ForwardHeaders: []string{"X-GitHub-Event", "X-GitHub-Delivery"}}},
		},
		Routes: []inbound.Route{
			{Endpoint: "api", RuntimeAgent: "review-alpha", Worker: "review", UpstreamPath: "/api/review-alpha"},
			{Endpoint: "api", RuntimeAgent: "review-beta", Worker: "review", UpstreamPath: "/api/review-beta"},
			{Endpoint: "github", RuntimeAgent: "review-alpha", Worker: "review", UpstreamPath: "/github/review-alpha"},
			{Endpoint: "github", RuntimeAgent: "review-beta", Worker: "review", UpstreamPath: "/github/review-beta"},
		},
	}
}
