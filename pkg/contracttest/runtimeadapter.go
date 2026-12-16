package contracttest

import (
	"context"
	"reflect"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/prompt"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// RuntimeAdapter is the contract suite of runtime.RuntimeAdapter (docs/04
// §4.2.8). It checks what the console core relies on, for the kagent adapter
// and for fakes.RuntimeAdapter alike (so the fake the generator and API tests
// use stays honest): constant capabilities,
// deterministic generation, well-formed manifests, and the names of the
// objects the interface itself names. The field-level output of the kagent
// adapter (docs/06) is the golden suite of the adapter epics, not this one.
//
// newAdapter returns an adapter for one test. The inputs use the Worker
// "review" with the Models "alpha" and "beta" and no Connections, so
// GenerateWorker needs no gateway token.
//
// GenerateEndpoint returns the runtime's own objects of an Endpoint (for
// kagent the webhook policies); the suite checks only that a disabled
// Endpoint gets nothing and that no side route adc-ep-<e>-<side> comes from
// the adapter (those are the ingress backend point's, IngressGenerator).
//
// Not covered: *errs.UnsupportedError and *errs.UnavailableError; the
// field-level content of routes.yaml (the kagent golden suite).
func RuntimeAdapter(t *testing.T, newAdapter func(t *testing.T) runtime.RuntimeAdapter) {
	ctx := context.Background()

	const credID = "11111111-1111-4111-8111-111111111111"
	model := &v1alpha1.Model{
		ObjectMeta: metav1.ObjectMeta{Name: "alpha"},
		Spec: v1alpha1.ModelSpec{
			Provider:  v1alpha1.ModelProviderAnthropic,
			ModelID:   "claude-test-model",
			BaseURL:   "https://api.anthropic.com",
			SecretRef: &v1alpha1.SecretKeyRef{Name: "anthropic", Key: "api-key"},
		},
	}
	modelCred := runtime.SecretKeyRef{Name: "anthropic", Key: "api-key"}
	connection := runtime.ConnectionDesired{
		Connection: &v1alpha1.Connection{
			ObjectMeta: metav1.ObjectMeta{Name: "github-api"},
			Spec: v1alpha1.ConnectionSpec{
				Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{{
					Name: "api", Origin: "https://api.github.com",
					Rules: []v1alpha1.EgressRule{{ID: "r1", Path: "/repos", Methods: []v1alpha1.HTTPMethod{"GET"}}},
					Credential: &v1alpha1.CredentialBinding{
						CredentialRef: &v1alpha1.LocalObjectRef{ID: credID},
						In:            "header", Name: "Authorization", Format: "Bearer {{value}}",
					},
				}, {
					Name: "raw", Origin: "https://raw.githubusercontent.com",
				}}},
			},
		},
		OriginCredentials: map[string]*runtime.SecretKeyRef{
			"api": {Name: "adc-cred-api-bearer-token", Key: "value", FromCredential: "api-bearer-token"},
		},
		RuntimeAgents: []string{"review-alpha", "review-beta"},
	}
	gitRepo := runtime.ConnectionDesired{
		GitRepository: &v1alpha1.GitRepository{
			ObjectMeta: metav1.ObjectMeta{Name: "docs"},
			Spec:       v1alpha1.GitRepositorySpec{URL: "https://github.com/acme/docs.git"},
		},
		RuntimeAgents: []string{"review-alpha"},
	}
	promptObj := &v1alpha1.Prompt{
		ObjectMeta: metav1.ObjectMeta{Name: "base-rules"},
		Spec:       v1alpha1.PromptSpec{Text: "Be brief.\n"},
	}
	rendered := prompt.Rendered{
		Segments: []prompt.Segment{{Source: prompt.SegmentSourcePrompt, Name: "base-rules", Text: "Be brief.\n"}},
		Text:     "Be brief.\n\n",
	}
	agent := func(modelName string) runtime.RuntimeAgentDesired {
		return runtime.RuntimeAgentDesired{
			Name: "review-" + modelName, Model: modelName, Prompt: rendered,
			EndpointURLs: []endpoints.EndpointURL{{
				Endpoint: "api", Side: endpoints.SideInternal, URL: "https://int.example.test/api/review-" + modelName,
			}},
		}
	}
	worker := runtime.WorkerDesired{
		Worker:        "review",
		RuntimeAgents: []runtime.RuntimeAgentDesired{agent("alpha"), agent("beta")},
		Subscriptions: []runtime.EndpointSubscription{{Endpoint: "api", Type: "open", Enabled: true, Sides: []string{"internal"}}},
	}
	side := func(name string, ingress bool) runtime.EndpointSide {
		s := runtime.EndpointSide{Side: name, BaseURL: "https://" + name + ".example.test", BasePath: ""}
		if ingress {
			s.Ingress = &runtime.IngressConfig{
				Gateway:  runtime.GatewayRef{Name: "adc-" + name, Namespace: "gateways", SectionName: "https"},
				Hostname: name + ".example.test",
			}
		}
		return s
	}
	endpoint := func(typ string, sides ...runtime.EndpointSide) runtime.EndpointDesired {
		e := runtime.EndpointDesired{
			Endpoint: "api", Type: typ, Modes: []string{"sync", "async", "sync-streaming"}, Sides: sides,
			Subscribers: []runtime.Subscriber{{Worker: "review", RuntimeAgent: "review-alpha"}, {Worker: "review", RuntimeAgent: "review-beta"}},
		}
		if typ == inbound.TypeWebhook {
			e.Modes = []string{"async"}
			e.Credential = &runtime.SecretKeyRef{Name: "adc-cred-api-webhook-secret", Key: "value", FromCredential: "api-webhook-secret"}
			e.Webhook = &v1alpha1.WebhookEndpointSpec{Payload: v1alpha1.WebhookPayload{Preamble: "An event was received."}}
		}
		return e
	}
	table := inbound.RouteTable{
		Version:  inbound.RouteTableVersion,
		Sides:    map[string]inbound.SideConf{"internal": {BasePath: "", Port: 8080, Instance: "adc-inbound"}},
		Upstream: "http://adc-ingress.adc.svc.cluster.local:8080",
		Identity: inbound.IdentityConf{SubjectPrefix: "endpoint:"},
		Endpoints: []inbound.EndpointEntry{{
			Name: "api", Type: "open", Sides: []string{"internal"},
		}},
		Routes: []inbound.Route{
			{Endpoint: "api", RuntimeAgent: "review-alpha", Worker: "review", UpstreamPath: "/api/review-alpha"},
			{Endpoint: "api", RuntimeAgent: "review-beta", Worker: "review", UpstreamPath: "/api/review-beta"},
		},
	}

	// generators lists every Generate method with the fixed input above.
	generators := []struct {
		name string
		call func(a runtime.RuntimeAdapter) ([]runtime.Manifest, error)
	}{
		{"GenerateModel", func(a runtime.RuntimeAdapter) ([]runtime.Manifest, error) {
			return a.GenerateModel(model, modelCred)
		}},
		{"GeneratePrompt", func(a runtime.RuntimeAdapter) ([]runtime.Manifest, error) {
			return a.GeneratePrompt(promptObj)
		}},
		{"GenerateConnection", func(a runtime.RuntimeAdapter) ([]runtime.Manifest, error) {
			return a.GenerateConnection(connection)
		}},
		{"GenerateConnection(GitRepository)", func(a runtime.RuntimeAdapter) ([]runtime.Manifest, error) {
			return a.GenerateConnection(gitRepo)
		}},
		{"GenerateWorker", func(a runtime.RuntimeAdapter) ([]runtime.Manifest, error) {
			return a.GenerateWorker(ctx, worker)
		}},
		{"GenerateEndpoint", func(a runtime.RuntimeAdapter) ([]runtime.Manifest, error) {
			return a.GenerateEndpoint(endpoint(inbound.TypeWebhook, side("internal", true), side("external", true)))
		}},
		{"GenerateInbound", func(a runtime.RuntimeAdapter) ([]runtime.Manifest, error) {
			return a.GenerateInbound(table)
		}},
	}
	generate := func(t *testing.T, call func() ([]runtime.Manifest, error)) []runtime.Manifest {
		t.Helper()
		out, err := call()
		if err != nil {
			t.Fatalf("generate: %v", err)
		}
		return out
	}

	t.Run("CapabilitiesAreConstant", func(t *testing.T) {
		a := newAdapter(t)
		c := a.Capabilities()
		if !reflect.DeepEqual(c, a.Capabilities()) {
			t.Error("Capabilities() differs between two calls")
		}
		if c.MaxRuntimeAgentName <= 0 {
			t.Error("Capabilities().MaxRuntimeAgentName is not positive")
		}
		if len(c.Providers) == 0 {
			t.Error("Capabilities().Providers is empty")
		}
		// RequestForms maps each invocation mode to the request form callers
		// use (docs/06 §7).
		for _, mode := range []string{"async", "sync", "sync-streaming"} {
			if c.RequestForms[mode] == "" {
				t.Errorf("Capabilities().RequestForms has no entry for mode %q", mode)
			}
		}
		if !reflect.DeepEqual(a.PlatformTemplate(), a.PlatformTemplate()) {
			t.Error("PlatformTemplate() differs between two calls")
		}
	})

	t.Run("GenerationIsDeterministic", func(t *testing.T) {
		// The same input produces byte-identical manifests, from the same
		// adapter and from a second one.
		for _, g := range generators {
			a := newAdapter(t)
			first := generate(t, func() ([]runtime.Manifest, error) { return g.call(a) })
			second := generate(t, func() ([]runtime.Manifest, error) { return g.call(a) })
			other := generate(t, func() ([]runtime.Manifest, error) { return g.call(newAdapter(t)) })
			if !reflect.DeepEqual(first, second) {
				t.Errorf("%s: two calls on one adapter differ", g.name)
			}
			if !reflect.DeepEqual(first, other) {
				t.Errorf("%s: two adapters differ", g.name)
			}
		}
	})

	t.Run("ManifestsAreWellFormed", func(t *testing.T) {
		// A Manifest is one object: Body is its YAML and agrees with the
		// APIVersion, Kind, Namespace and Name fields; no two manifests of
		// one call are the same object.
		for _, g := range generators {
			out := generate(t, func() ([]runtime.Manifest, error) { return g.call(newAdapter(t)) })
			if len(out) == 0 {
				t.Errorf("%s returned no manifest", g.name)
			}
			seen := map[string]bool{}
			for _, m := range out {
				id := m.APIVersion + "/" + m.Kind + "/" + m.Namespace + "/" + m.Name
				if m.APIVersion == "" || m.Kind == "" || m.Name == "" {
					t.Errorf("%s: manifest %q lacks apiVersion, kind or name", g.name, id)
				}
				if seen[id] {
					t.Errorf("%s: object %q is generated twice", g.name, id)
				}
				seen[id] = true
				var body struct {
					APIVersion string `json:"apiVersion"`
					Kind       string `json:"kind"`
					Metadata   struct {
						Name      string `json:"name"`
						Namespace string `json:"namespace"`
					} `json:"metadata"`
				}
				if err := yaml.Unmarshal(m.Body, &body); err != nil {
					t.Errorf("%s: Body of %q is not YAML: %v", g.name, id, err)
					continue
				}
				if body.APIVersion != m.APIVersion || body.Kind != m.Kind ||
					body.Metadata.Name != m.Name || body.Metadata.Namespace != m.Namespace {
					t.Errorf("%s: Body of %q says %s/%s/%s/%s", g.name, id,
						body.APIVersion, body.Kind, body.Metadata.Namespace, body.Metadata.Name)
				}
			}
		}
	})

	t.Run("GenerateEndpoint", func(t *testing.T) {
		// A disabled Endpoint gets nothing; no Endpoint gets a side route
		// adc-ep-<e>-<side> from the adapter (IngressGenerator's).
		for _, c := range []struct {
			name string
			e    runtime.EndpointDesired
		}{
			{"open", endpoint("open", side("internal", true), side("external", true))},
			{"webhook", endpoint(inbound.TypeWebhook, side("internal", true), side("external", false))},
			{"disabled", endpoint(inbound.TypeWebhook)},
		} {
			out := generate(t, func() ([]runtime.Manifest, error) { return newAdapter(t).GenerateEndpoint(c.e) })
			if c.name == "disabled" && len(out) != 0 {
				t.Errorf("disabled: got %v, want nothing", manifestIDs(out))
			}
			for _, m := range out {
				if strings.HasPrefix(m.Name, "adc-ep-") {
					t.Errorf("%s: got the side route %s/%s from the adapter", c.name, m.Kind, m.Name)
				}
			}
		}
	})

	t.Run("GenerateInbound", func(t *testing.T) {
		// The routing table is the ConfigMap adc-inbound-routes with the one
		// key routes.yaml (docs/06 §6.5).
		out := generate(t, func() ([]runtime.Manifest, error) { return newAdapter(t).GenerateInbound(table) })
		if len(out) != 1 || out[0].Kind != "ConfigMap" || out[0].APIVersion != "v1" || out[0].Name != inbound.RouteTableConfigMap {
			t.Fatalf("got %d manifest(s) %+v, want the ConfigMap %s", len(out), manifestIDs(out), inbound.RouteTableConfigMap)
		}
		var cm struct {
			Data map[string]string `json:"data"`
		}
		if err := yaml.Unmarshal(out[0].Body, &cm); err != nil {
			t.Fatalf("Body is not YAML: %v", err)
		}
		if len(cm.Data) != 1 || cm.Data[inbound.RouteTableKey] == "" {
			t.Errorf("data keys = %v, want only %s", keys(cm.Data), inbound.RouteTableKey)
		}
	})
}

func manifestIDs(ms []runtime.Manifest) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Kind + "/" + m.Namespace + "/" + m.Name
	}
	return out
}
