package egress

import (
	"errors"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kagenttest"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kobj"
)

const (
	testConsoleNS = "adc-system"
	testRuntimeNS = "adc-runtime"
)

func testConfig() Config {
	return Config{
		ConsoleNamespace: testConsoleNS, RuntimeNamespace: testRuntimeNS,
		TokenStore:      kobj.StoreRef{Kind: "ClusterSecretStore", Name: "adc-store"},
		RemoteKeyPrefix: "adc/",
	}
}

func connection(name string, origins ...v1alpha1.EgressOrigin) *v1alpha1.Connection {
	return &v1alpha1.Connection{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec:       v1alpha1.ConnectionSpec{Egress: v1alpha1.EgressSpec{Origins: origins}},
	}
}

func rule(id, path string, methods ...v1alpha1.HTTPMethod) v1alpha1.EgressRule {
	return v1alpha1.EgressRule{ID: id, Path: path, Methods: methods}
}

var agents = []string{"review-alpha", "review-beta"}

func generate(t *testing.T, cfg Config, d runtime.ConnectionDesired, golden string) {
	t.Helper()
	out, err := New(cfg, nil).Connection(d)
	if err != nil {
		t.Fatal(err)
	}
	kagenttest.Golden(t, golden, out)
}

// IT-RAG-09: one origin with rules: one route rule <r-id>-<method> per
// method (G1 SP-39), URLRewrite hostname + ReplacePrefixMatch, token header
// strip, access policy on adc-gwkeys-<c> with one key per Runtime Agent.
func TestConnectionSingleOrigin(t *testing.T) {
	c := connection("echo-a-items", v1alpha1.EgressOrigin{
		Name: "main", Origin: "https://echo-a.example.com",
		Rules: []v1alpha1.EgressRule{
			rule("r-7f3a9c", "/items", "GET", "HEAD"),
			rule("r-2b81d0", "/rate_limit", "GET"),
			rule("r-0a0a0a", "/", "POST"),
		},
	})
	generate(t, testConfig(), runtime.ConnectionDesired{Connection: c, RuntimeAgents: agents}, "connection-single-origin")
}

// IT-RAG-10: one Backend / HTTPRoute / access policy per origin; an origin
// without rules has the one rule "all" without method; a non-default port.
func TestConnectionMultiOriginNoRules(t *testing.T) {
	c := connection("observability",
		v1alpha1.EgressOrigin{Name: "loki", Origin: "https://loki.example.com", Rules: []v1alpha1.EgressRule{rule("r-1", "/loki/api/v1/query", "GET")}},
		v1alpha1.EgressOrigin{Name: "alertmanager", Origin: "https://am.example.com:9443"},
	)
	generate(t, testConfig(), runtime.ConnectionDesired{Connection: c, RuntimeAgents: agents[:1]}, "connection-multi-origin")
}

// IT-RAG-11: two Connections to the same origin get separate objects.
func TestConnectionSameOrigin(t *testing.T) {
	g := New(testConfig(), nil)
	o := v1alpha1.EgressOrigin{Name: "api", Origin: "https://echo-a.example.com"}
	a, err := g.Connection(runtime.ConnectionDesired{Connection: connection("echo-a-items", o), RuntimeAgents: agents})
	if err != nil {
		t.Fatal(err)
	}
	b, err := g.Connection(runtime.ConnectionDesired{Connection: connection("echo-a-admin", o), RuntimeAgents: agents})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, m := range append(a, b...) {
		key := m.Kind + "/" + m.Name
		if names[key] {
			t.Errorf("duplicate object %s", key)
		}
		names[key] = true
	}
	for _, want := range []string{"HTTPRoute/echo-a-items-api", "HTTPRoute/echo-a-admin-api",
		"ExternalSecret/adc-gwkeys-echo-a-items", "ExternalSecret/adc-gwkeys-echo-a-admin"} {
		if !names[want] {
			t.Errorf("missing %s", want)
		}
	}
}

// A Kubernetes-backed token store: adc-gwkeys-<c> reads the token value
// Secrets adc-sys-adc-gateway-tokens-<a> (G1 SP-15); Helm values override the defaults.
func TestConnectionKubernetesStore(t *testing.T) {
	cfg := testConfig()
	cfg.TokenStoreInKubernetes = true
	cfg.TokenStore = kobj.StoreRef{Kind: "ClusterSecretStore", Name: "adc-k8s"}
	cfg.GatewayName, cfg.TokenHeader = "egress-gw", "X-Token"
	c := connection("echo", v1alpha1.EgressOrigin{Name: "api", Origin: "https://echo.example.com"})
	generate(t, cfg, runtime.ConnectionDesired{Connection: c, RuntimeAgents: agents}, "connection-kubernetes-store")
}

func TestConnectionInvalid(t *testing.T) {
	g := New(testConfig(), nil)
	if _, err := g.Connection(runtime.ConnectionDesired{}); err == nil {
		t.Error("empty ConnectionDesired: no error")
	}
	bad := connection("x", v1alpha1.EgressOrigin{Name: "o", Origin: "http://plain.example.com"})
	if _, err := g.Connection(runtime.ConnectionDesired{Connection: bad}); err == nil {
		t.Error("http origin: no error")
	}
	withCred := connection("x", v1alpha1.EgressOrigin{Name: "o", Origin: "https://a.example.com"})
	withCred.Spec.Credential = &v1alpha1.CredentialBinding{In: "header", Name: "Authorization", Format: "Bearer {{value}}"}
	if _, err := g.Connection(runtime.ConnectionDesired{Connection: withCred}); !errors.Is(err, errNotImplemented) {
		t.Errorf("credential: got %v, want not implemented", err)
	}
}
