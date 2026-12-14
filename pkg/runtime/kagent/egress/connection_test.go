package egress

import (
	"errors"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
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
	// IT-RA-08: a binding without its resolved Secret (and the reverse) is
	// an error, never a route without its credential policy.
	withCred := connection("x", v1alpha1.EgressOrigin{Name: "o", Origin: "https://a.example.com"})
	withCred.Spec.Credential = &v1alpha1.CredentialBinding{In: "header", Name: "Authorization", Format: "Bearer {{value}}"}
	if _, err := g.Connection(runtime.ConnectionDesired{Connection: withCred}); err == nil {
		t.Error("binding without resolved Secret: no error")
	}
	noBinding := connection("x", v1alpha1.EgressOrigin{Name: "o", Origin: "https://a.example.com"})
	if _, err := g.Connection(runtime.ConnectionDesired{Connection: noBinding, Credential: &runtime.SecretKeyRef{Name: "s", Key: "k"}}); err == nil {
		t.Error("resolved Secret without binding: no error")
	}
	withCred.Spec.Credential.Format = "Bearer {{value}} x"
	if _, err := g.Connection(runtime.ConnectionDesired{Connection: withCred, Credential: &runtime.SecretKeyRef{Name: "s", Key: "k"}}); err == nil {
		t.Error("format not ending in {{value}}: no error")
	}
}

func withCredential(c *v1alpha1.Connection, name, format string) *v1alpha1.Connection {
	c.Spec.Credential = &v1alpha1.CredentialBinding{In: "header", Name: name, Format: format}
	return c
}

// IT-RA-07 (header), IT-RAG-10 (credential part): every origin gets the
// policy <c>-<o>-cred with the same Secret and key; a credentialRef
// resolves to adc-cred-<cred> / value; the prefix is the format text before
// {{value}}, none for "{{value}}".
func TestConnectionCredentialHeader(t *testing.T) {
	ref := &runtime.SecretKeyRef{Name: "adc-cred-obs-token", Key: "value", FromCredential: "obs-token"}
	c := withCredential(connection("observability",
		v1alpha1.EgressOrigin{Name: "loki", Origin: "https://loki.example.com"},
		v1alpha1.EgressOrigin{Name: "alertmanager", Origin: "https://am.example.com"},
	), "Authorization", "Bearer {{value}}")
	generate(t, testConfig(), runtime.ConnectionDesired{Connection: c, Credential: ref, RuntimeAgents: agents[:1]}, "connection-credential-bearer")

	c = withCredential(connection("gitlab-api", v1alpha1.EgressOrigin{Name: "api", Origin: "https://gitlab.example.com"}),
		"PRIVATE-TOKEN", "{{value}}")
	generate(t, testConfig(), runtime.ConnectionDesired{Connection: c, Credential: ref, RuntimeAgents: agents[:1]}, "connection-credential-plain")
}

// IT-RAG-55: a secretRef credential references the named Secret and key in
// the console namespace as given; no ExternalSecret for it.
func TestConnectionCredentialSecretRef(t *testing.T) {
	c := withCredential(connection("ext", v1alpha1.EgressOrigin{Name: "api", Origin: "https://ext.example.com"}),
		"X-Api-Key", "ApiKey {{value}}")
	out, err := New(testConfig(), nil).Connection(runtime.ConnectionDesired{
		Connection: c, Credential: &runtime.SecretKeyRef{Name: "ext-token", Key: "token"}, RuntimeAgents: agents[:1]})
	if err != nil {
		t.Fatal(err)
	}
	kagenttest.Golden(t, "connection-credential-secretref", out)
	for _, m := range out {
		if m.Kind == "ExternalSecret" && m.Name != GatewayKeysName("ext") {
			t.Errorf("unexpected ExternalSecret %s", m.Name)
		}
	}
}

// Without credential no policy <c>-<o>-cred is generated (IT-RAG-10
// variant).
func TestConnectionNoCredential(t *testing.T) {
	out, err := New(testConfig(), nil).Connection(runtime.ConnectionDesired{
		Connection: connection("open", v1alpha1.EgressOrigin{Name: "api", Origin: "https://open.example.com"}), RuntimeAgents: agents})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range out {
		if strings.HasSuffix(m.Name, "-cred") {
			t.Errorf("unexpected credential policy %s", m.Name)
		}
	}
}

// IT-RA-07 (query): backend.auth.secretRef {name, key} +
// location.queryParameter {name: <binding name>}, no prefix (G1 SP-19).
func TestConnectionCredentialQuery(t *testing.T) {
	c := withCredential(connection("q", v1alpha1.EgressOrigin{Name: "api", Origin: "https://q.example.com"}), "api_key", "{{value}}")
	c.Spec.Credential.In = "query"
	generate(t, testConfig(), runtime.ConnectionDesired{Connection: c,
		Credential: &runtime.SecretKeyRef{Name: "adc-cred-q-key", Key: "value", FromCredential: "q-key"}, RuntimeAgents: agents[:1]},
		"connection-credential-query")
}

// A query format with a prefix cannot be expressed: UnsupportedError.
func TestConnectionCredentialQueryPrefixUnsupported(t *testing.T) {
	c := withCredential(connection("q", v1alpha1.EgressOrigin{Name: "api", Origin: "https://q.example.com"}), "key", "Bearer {{value}}")
	c.Spec.Credential.In = "query"
	_, err := New(testConfig(), nil).Connection(runtime.ConnectionDesired{Connection: c, Credential: &runtime.SecretKeyRef{Name: "s", Key: "k"}})
	var ue *errs.UnsupportedError
	if !errors.As(err, &ue) {
		t.Errorf("got %v, want UnsupportedError", err)
	}
}
