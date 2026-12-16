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
)

const (
	testConsoleNS = "adc-system"
	testRuntimeNS = "adc-runtime"
)

func testConfig() Config {
	return Config{
		ConsoleNamespace: testConsoleNS, RuntimeNamespace: testRuntimeNS,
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
	out, err := New(cfg).Connection(d)
	if err != nil {
		t.Fatal(err)
	}
	kagenttest.Golden(t, golden, out)
}

// IT-RAG-09: one origin with rules: one route rule <r-id>-<method> per
// method (G1 SP-39) below /<o> on the hostname of Service <gw>-<c> (G1
// SP-A6), URLRewrite hostname + ReplacePrefixMatch.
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

// IT-RAG-10: one Service per Connection, one Backend / HTTPRoute per origin; an origin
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
	g := New(testConfig())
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
		"Service/adc-egress-echo-a-items", "Service/adc-egress-echo-a-admin"} {
		if !names[want] {
			t.Errorf("missing %s", want)
		}
	}
}

// Helm values override the defaults: Gateway name (route parent, Service
// name and selector) and listener port (Service port).
func TestConnectionHelmValues(t *testing.T) {
	cfg := testConfig()
	cfg.GatewayName, cfg.ListenerPort = "egress-gw", 9080
	c := connection("echo", v1alpha1.EgressOrigin{Name: "api", Origin: "https://echo.example.com"})
	generate(t, cfg, runtime.ConnectionDesired{Connection: c, RuntimeAgents: agents}, "connection-helm-values")
}

func TestConnectionInvalid(t *testing.T) {
	g := New(testConfig())
	if _, err := g.Connection(runtime.ConnectionDesired{}); err == nil {
		t.Error("empty ConnectionDesired: no error")
	}
	bad := connection("x", v1alpha1.EgressOrigin{Name: "o", Origin: "http://plain.example.com"})
	if _, err := g.Connection(runtime.ConnectionDesired{Connection: bad}); err == nil {
		t.Error("http origin: no error")
	}
}

// withCredential gives every origin of c the same header binding and d
// the same resolved Secret for each (the migrated form of a former
// Connection-level credential, decision log adc-2l2.1 item 5: the goldens
// below were generated from that shape and are unchanged).
func withCredential(c *v1alpha1.Connection, in, name, format string, ref *runtime.SecretKeyRef) runtime.ConnectionDesired {
	d := runtime.ConnectionDesired{Connection: c, RuntimeAgents: agents[:1], OriginCredentials: map[string]*runtime.SecretKeyRef{}}
	for i := range c.Spec.Egress.Origins {
		c.Spec.Egress.Origins[i].Credential = &v1alpha1.CredentialBinding{In: in, Name: name, Format: format}
		d.OriginCredentials[c.Spec.Egress.Origins[i].Name] = ref
	}
	return d
}

// IT-RA-07 (header), IT-RAG-10 (credential part): every origin gets the
// policy <c>-<o>-cred with the same Secret and key; a credentialRef
// resolves to adc-cred-<cred> / value; the prefix is the format text before
// {{value}}, none for "{{value}}".
func TestConnectionCredentialHeader(t *testing.T) {
	ref := &runtime.SecretKeyRef{Name: "adc-cred-obs-token", Key: "value", FromCredential: "obs-token"}
	generate(t, testConfig(), withCredential(connection("observability",
		v1alpha1.EgressOrigin{Name: "loki", Origin: "https://loki.example.com"},
		v1alpha1.EgressOrigin{Name: "alertmanager", Origin: "https://am.example.com"},
	), "header", "Authorization", "Bearer {{value}}", ref), "connection-credential-bearer")

	generate(t, testConfig(), withCredential(connection("gitlab-api", v1alpha1.EgressOrigin{Name: "api", Origin: "https://gitlab.example.com"}),
		"header", "PRIVATE-TOKEN", "{{value}}", ref), "connection-credential-plain")
}

// IT-RAG-55: a secretRef credential references the named Secret and key in
// the console namespace as given; no ExternalSecret for it.
func TestConnectionCredentialSecretRef(t *testing.T) {
	d := withCredential(connection("ext", v1alpha1.EgressOrigin{Name: "api", Origin: "https://ext.example.com"}),
		"header", "X-Api-Key", "ApiKey {{value}}", &runtime.SecretKeyRef{Name: "ext-token", Key: "token"})
	generate(t, testConfig(), d, "connection-credential-secretref")
	out, err := New(testConfig()).Connection(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range out {
		if m.Kind == "ExternalSecret" {
			t.Errorf("unexpected ExternalSecret %s", m.Name)
		}
	}
}

// Without credential no policy <c>-<o>-cred is generated (IT-RAG-10
// variant).
func TestConnectionNoCredential(t *testing.T) {
	out, err := New(testConfig()).Connection(runtime.ConnectionDesired{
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
	generate(t, testConfig(), withCredential(connection("q", v1alpha1.EgressOrigin{Name: "api", Origin: "https://q.example.com"}),
		"query", "api_key", "{{value}}", &runtime.SecretKeyRef{Name: "adc-cred-q-key", Key: "value", FromCredential: "q-key"}),
		"connection-credential-query")
}

// A query format with a prefix cannot be expressed: UnsupportedError.
func TestConnectionCredentialQueryPrefixUnsupported(t *testing.T) {
	_, err := New(testConfig()).Connection(withCredential(connection("q", v1alpha1.EgressOrigin{Name: "api", Origin: "https://q.example.com"}),
		"query", "key", "Bearer {{value}}", &runtime.SecretKeyRef{Name: "s", Key: "k"}))
	var ue *errs.UnsupportedError
	if !errors.As(err, &ue) {
		t.Errorf("got %v, want UnsupportedError", err)
	}
}

// docs/00 §31, docs/06 §3.4 row "credential": each origin gets the policy
// <c>-<o>-cred from its own binding and resolved Secret; an origin without
// credential gets none.
func TestConnectionCredentialPerOrigin(t *testing.T) {
	c := connection("mixed",
		v1alpha1.EgressOrigin{Name: "a", Origin: "https://a.example.com",
			Credential: &v1alpha1.CredentialBinding{CredentialRef: &v1alpha1.LocalObjectRef{ID: "00000000-0000-0000-0000-00000000000a"},
				In: "header", Name: "Authorization", Format: "Bearer {{value}}"}},
		v1alpha1.EgressOrigin{Name: "b", Origin: "https://b.example.com",
			Credential: &v1alpha1.CredentialBinding{SecretRef: &v1alpha1.SecretKeyRef{Name: "b-secret", Key: "key"},
				In: "query", Name: "api_key", Format: "{{value}}"}},
		v1alpha1.EgressOrigin{Name: "c", Origin: "https://c.example.com"},
	)
	generate(t, testConfig(), runtime.ConnectionDesired{Connection: c, RuntimeAgents: agents[:1],
		OriginCredentials: map[string]*runtime.SecretKeyRef{
			"a": {Name: "adc-cred-a-token", Key: "value", FromCredential: "a-token"},
			"b": {Name: "b-secret", Key: "key"},
		}}, "connection-credential-per-origin")
}

func TestConnectionCredentialPerOriginInvalid(t *testing.T) {
	g := New(testConfig())
	ref := &runtime.SecretKeyRef{Name: "s", Key: "k"}
	binding := func() *v1alpha1.CredentialBinding {
		return &v1alpha1.CredentialBinding{In: "header", Name: "Authorization", Format: "Bearer {{value}}"}
	}
	withOriginCred := func() *v1alpha1.Connection {
		return connection("x", v1alpha1.EgressOrigin{Name: "o", Origin: "https://a.example.com", Credential: binding()})
	}
	for name, d := range map[string]runtime.ConnectionDesired{
		// IT-RA-08 per origin: binding and resolved Secret come together.
		"binding without resolved Secret": {Connection: withOriginCred()},
		"resolved Secret without binding": {Connection: connection("x", v1alpha1.EgressOrigin{Name: "o", Origin: "https://a.example.com"}),
			OriginCredentials: map[string]*runtime.SecretKeyRef{"o": ref}},
		"resolved Secret for unknown origin": {Connection: withOriginCred(),
			OriginCredentials: map[string]*runtime.SecretKeyRef{"o": ref, "p": ref}},
		"Connection-level resolved Secret": {Connection: withOriginCred(), Credential: ref,
			OriginCredentials: map[string]*runtime.SecretKeyRef{"o": ref}},
		"format not ending in {{value}}": {Connection: func() *v1alpha1.Connection {
			c := withOriginCred()
			c.Spec.Egress.Origins[0].Credential.Format = "Bearer {{value}} x"
			return c
		}(), OriginCredentials: map[string]*runtime.SecretKeyRef{"o": ref}},
	} {
		if _, err := g.Connection(d); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
