package gatewayapi

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/manifest/manifesttest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// testConfig is the Helm configuration of the worked example (docs/06
// §6.1, §9.3): one proxy instance adc-inbound serving both sides.
func testConfig() Config {
	return Config{
		ConsoleNamespace: "adc-system",
		ProxyInstances: []endpoints.ProxyInstance{{
			Name: "adc-inbound", Sides: []endpoints.Side{"internal", "external"},
			Ports: map[endpoints.Side]int{"internal": 8080, "external": 8081},
		}},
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

// The Endpoints of the worked example (docs/06 §9.3).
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

// must(t)(g.GenerateEndpointRoutes(e)) fails the test on an error.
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

// TestWorkedExampleGolden: the side routes of docs/06 §9.3 (Endpoints github
// and api) in one golden file; object count as in §9.4 (3 side routes). The
// runtime objects of the same example are the golden file
// pkg/runtime/kagent/inbound/testdata/worked-example.golden.yaml.
func TestWorkedExampleGolden(t *testing.T) {
	g := New(testConfig())
	var all []core.Manifest
	all = append(all, must(t)(g.GenerateEndpointRoutes(githubEndpoint()))...)
	all = append(all, must(t)(g.GenerateEndpointRoutes(apiEndpoint()))...)
	want := []string{"HTTPRoute/adc-ep-github-external", "HTTPRoute/adc-ep-api-internal", "HTTPRoute/adc-ep-api-external"}
	if got := names(all); !reflect.DeepEqual(got, want) {
		t.Errorf("objects %v\nwant %v", got, want)
	}
	manifesttest.Golden(t, "worked-example", all)
}

func TestEndpointGolden(t *testing.T) {
	// A side without ingress gets no route; a base path prefixes the match.
	basePath := apiEndpoint()
	basePath.Type, basePath.Credential = "open", nil
	basePath.Sides = []runtime.EndpointSide{internalSide(), externalSide()}
	basePath.Sides[0].Ingress = nil
	basePath.Sides[1].BaseURL, basePath.Sides[1].BasePath = "https://example.com/agents", "/agents"
	// A webhook Endpoint without payload and without subscribers.
	bare := githubEndpoint()
	bare.Webhook, bare.Subscribers = nil, nil
	bare.Sides = []runtime.EndpointSide{internalSide()}
	for _, c := range []struct {
		name string
		e    runtime.EndpointDesired
	}{
		{"endpoint-basepath-no-ingress", basePath},
		{"endpoint-webhook-bare", bare},
	} {
		t.Run(c.name, func(t *testing.T) {
			manifesttest.Golden(t, c.name, must(t)(New(testConfig()).GenerateEndpointRoutes(c.e)))
		})
	}
}

func TestEndpointDisabled(t *testing.T) {
	for _, e := range []runtime.EndpointDesired{githubEndpoint(), apiEndpoint()} {
		e.Sides = nil
		if out := must(t)(New(testConfig()).GenerateEndpointRoutes(e)); len(out) != 0 {
			t.Errorf("disabled %s: got %v", e.Endpoint, names(out))
		}
	}
}

func TestEndpointNoProxyInstance(t *testing.T) {
	cfg := testConfig()
	cfg.ProxyInstances[0].Sides = []endpoints.Side{"internal"}
	if _, err := New(cfg).GenerateEndpointRoutes(githubEndpoint()); err == nil || !strings.Contains(err.Error(), "external") {
		t.Errorf("err = %v, want an error naming the side", err)
	}
}
