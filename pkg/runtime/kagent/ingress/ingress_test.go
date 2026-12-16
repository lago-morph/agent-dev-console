package ingress

import (
	"reflect"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/manifest/manifesttest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/generator"
)

// testConfig is the Helm configuration of the worked example (docs/06
// §6.1, §9.3).
func testConfig() Config {
	return Config{
		ConsoleNamespace: "adc-system", RuntimeNamespace: "adc-runtime",
		IngressGateway: "adc-ingress",
		KagentBackend:  "adc-kagent-a2a",
	}
}

func internalSide() runtime.EndpointSide {
	return runtime.EndpointSide{Side: "internal", BaseURL: "https://agents.internal.example.com",
		Ingress: &runtime.IngressConfig{Gateway: runtime.GatewayRef{Name: "adc-internal", Namespace: "adc-system", SectionName: "https"},
			Hostname: "agents.internal.example.com"},
		DNS: &runtime.DNSConfig{Provider: "external-dns", Zone: "internal.example.com"}}
}

func externalSide() runtime.EndpointSide {
	return runtime.EndpointSide{Side: "external", BaseURL: "https://api.example.com",
		Ingress: &runtime.IngressConfig{Gateway: runtime.GatewayRef{Name: "adc-edge", Namespace: "adc-system", SectionName: "https"},
			Hostname: "api.example.com"},
		DNS: &runtime.DNSConfig{Provider: "external-dns", Zone: "example.com"}}
}

var reviewSubscribers = []runtime.Subscriber{{Worker: "review", RuntimeAgent: "review-alpha"}, {Worker: "review", RuntimeAgent: "review-beta"}}

// The Endpoints and the Worker of the worked example (docs/06 §9.3).
func githubEndpoint() runtime.EndpointDesired {
	return runtime.EndpointDesired{
		Endpoint: "github", Type: "webhook", Modes: []string{"async"}, Sides: []runtime.EndpointSide{externalSide()},
		Credential: &runtime.SecretKeyRef{Name: "adc-cred-github-webhook-secret", Key: "value", FromCredential: "github-webhook-secret"},
		Webhook: &v1alpha1.WebhookEndpointSpec{Payload: v1alpha1.WebhookPayload{
			Preamble:       "A GitHub webhook event was received. Review it according to your instructions.",
			IncludeHeaders: []string{"X-GitHub-Event", "X-GitHub-Delivery"},
		}},
		Subscribers: reviewSubscribers,
	}
}

func apiEndpoint() runtime.EndpointDesired {
	return runtime.EndpointDesired{
		Endpoint: "api", Type: "bearer-token", Modes: []string{"async", "sync", "sync-streaming"},
		Sides:       []runtime.EndpointSide{internalSide(), externalSide()},
		Credential:  &runtime.SecretKeyRef{Name: "adc-cred-api-bearer-token", Key: "value", FromCredential: "api-bearer-token"},
		Subscribers: reviewSubscribers,
	}
}

func reviewWorker(subs ...runtime.EndpointSubscription) runtime.WorkerDesired {
	return runtime.WorkerDesired{
		Worker:        "review",
		RuntimeAgents: []runtime.RuntimeAgentDesired{{Name: "review-alpha", Model: "alpha"}, {Name: "review-beta", Model: "beta"}},
		Subscriptions: subs,
	}
}

var (
	subGithub = runtime.EndpointSubscription{Endpoint: "github", Type: "webhook", Enabled: true, Sides: []string{"external"}}
	subAPI    = runtime.EndpointSubscription{Endpoint: "api", Type: "bearer-token", Enabled: true, Sides: []string{"internal", "external"}}
	subOff    = runtime.EndpointSubscription{Endpoint: "off", Type: "open"}
)

// must(t)(g.Endpoint(e)) fails the test on an error.
// workedTable is the routing table of the worked example (docs/06 §9.3):
// Endpoints github (webhook, external) and api (bearer-token, both sides),
// subscribed by the Runtime Agents review-alpha and review-beta. The hashes
// are left empty; generator.RouteTableConfigMap sets them. The same table is
// in the generator core's tests (routetable_test.go); here it completes the
// worked-example golden.
func workedTable() inbound.RouteTable {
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

func must(t *testing.T) func([]core.Manifest, error) []core.Manifest {
	return func(ms []core.Manifest, err error) []core.Manifest {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return ms
	}
}

func names(ms []core.Manifest) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Kind+"/"+m.Name)
	}
	return out
}

// TestWorkedExampleGolden: the runtime inbound objects of docs/06 §9.3
// (Endpoints github and api, Worker review with review-alpha and
// review-beta, the routing table generated by the generator core) in one
// golden file; object count as in §9.4 (2 inbound routes, 2 rewrite and 2
// webhook policies, 1 ConfigMap). The 3 side routes of the same example are
// the golden file pkg/ingress/gatewayapi/testdata/worked-example.golden.yaml.
func TestWorkedExampleGolden(t *testing.T) {
	g := New(testConfig())
	var all []core.Manifest
	all = append(all, must(t)(g.Endpoint(githubEndpoint()))...)
	all = append(all, must(t)(g.Endpoint(apiEndpoint()))...)
	all = append(all, must(t)(g.Worker(reviewWorker(subGithub, subAPI, subOff)))...)
	rt, err := generator.RouteTableConfigMap(testConfig().ConsoleNamespace, workedTable())
	if err != nil {
		t.Fatal(err)
	}
	all = append(all, rt)
	want := []string{
		"AgentgatewayPolicy/review-alpha-ep-github-webhook", "AgentgatewayPolicy/review-beta-ep-github-webhook",
		"HTTPRoute/review-alpha-inbound", "AgentgatewayPolicy/review-alpha-inbound-rewrite",
		"HTTPRoute/review-beta-inbound", "AgentgatewayPolicy/review-beta-inbound-rewrite",
		"ConfigMap/adc-inbound-routes",
	}
	if got := names(all); !reflect.DeepEqual(got, want) {
		t.Errorf("objects %v\nwant %v", got, want)
	}
	manifesttest.Golden(t, "worked-example", all)
}

// TestEndpoint: an Endpoint's runtime objects are the webhook policies of
// its subscribers; an open or bearer-token Endpoint, a webhook Endpoint
// without subscribers and a disabled Endpoint get nothing.
func TestEndpoint(t *testing.T) {
	g := New(testConfig())
	if got, want := names(must(t)(g.Endpoint(githubEndpoint()))),
		[]string{"AgentgatewayPolicy/review-alpha-ep-github-webhook", "AgentgatewayPolicy/review-beta-ep-github-webhook"}; !reflect.DeepEqual(got, want) {
		t.Errorf("webhook: %v, want %v", got, want)
	}
	bare := githubEndpoint()
	bare.Webhook, bare.Subscribers = nil, nil
	disabled := githubEndpoint()
	disabled.Sides = nil
	for name, e := range map[string]runtime.EndpointDesired{"bearer-token": apiEndpoint(), "webhook without subscribers": bare, "disabled": disabled} {
		if out := must(t)(g.Endpoint(e)); len(out) != 0 {
			t.Errorf("%s: got %v", name, names(out))
		}
	}
}

func TestWorker(t *testing.T) {
	g := New(testConfig())
	// Only disabled subscriptions, or no Runtime Agents: nothing.
	if out := must(t)(g.Worker(reviewWorker(subOff))); len(out) != 0 {
		t.Errorf("no enabled subscription: got %v", names(out))
	}
	noAgents := reviewWorker(subAPI)
	noAgents.RuntimeAgents = nil
	if out := must(t)(g.Worker(noAgents)); len(out) != 0 {
		t.Errorf("no Runtime Agents: got %v", names(out))
	}
	// Webhook only: the route, no rewrite policy (the webhook policy sets
	// :path itself).
	out := must(t)(g.Worker(reviewWorker(subGithub)))
	if got, want := names(out), []string{"HTTPRoute/review-alpha-inbound", "HTTPRoute/review-beta-inbound"}; !reflect.DeepEqual(got, want) {
		t.Errorf("webhook only: %v, want %v", got, want)
	}
	manifesttest.Golden(t, "worker-webhook-only", out[:1])
	// The subscription order does not matter.
	a := must(t)(g.Worker(reviewWorker(subAPI, subGithub)))
	b := must(t)(g.Worker(reviewWorker(subGithub, subOff, subAPI, subAPI)))
	if !reflect.DeepEqual(a, b) {
		t.Error("output depends on the order of the subscriptions")
	}
	cfg := testConfig()
	cfg.IngressGateway = ""
	if _, err := New(cfg).Worker(reviewWorker(subAPI)); err == nil {
		t.Error("no error without inbound.ingressGateway.name")
	}
}
