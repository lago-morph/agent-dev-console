package contracttest

import (
	"reflect"
	"sort"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/ingress"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// IngressGenerator is the contract suite of ingress.Generator (docs/04
// §4.4). It checks what the generator core relies on, for every
// implementation and for fakes.IngressGenerator alike: deterministic
// generation, well-formed manifests, and one route adc-ep-<e>-<side> per
// enabled side that has an Ingress (docs/06 §6.2). The field-level output is
// the golden suite of each implementation.
//
// newGenerator returns a generator for one test, configured with a proxy
// instance serving both sides.
func IngressGenerator(t *testing.T, newGenerator func(t *testing.T) ingress.Generator) {
	side := func(name string, withIngress bool) runtime.EndpointSide {
		s := runtime.EndpointSide{Side: name, BaseURL: "https://" + name + ".example.test", BasePath: ""}
		if withIngress {
			s.Ingress = &runtime.IngressConfig{
				Gateway:  runtime.GatewayRef{Name: "adc-" + name, Namespace: "gateways", SectionName: "https"},
				Hostname: name + ".example.test",
			}
		}
		return s
	}
	endpoint := func(sides ...runtime.EndpointSide) runtime.EndpointDesired {
		return runtime.EndpointDesired{
			Endpoint: "api", Type: "open", Modes: []string{"sync", "async", "sync-streaming"}, Sides: sides,
			Subscribers: []runtime.Subscriber{{Worker: "review", RuntimeAgent: "review-alpha"}, {Worker: "review", RuntimeAgent: "review-beta"}},
		}
	}
	generate := func(t *testing.T, g ingress.Generator, e runtime.EndpointDesired) []core.Manifest {
		t.Helper()
		out, err := g.GenerateEndpointRoutes(e)
		if err != nil {
			t.Fatalf("GenerateEndpointRoutes: %v", err)
		}
		return out
	}
	both := endpoint(side("internal", true), side("external", true))

	t.Run("GenerationIsDeterministic", func(t *testing.T) {
		g := newGenerator(t)
		first := generate(t, g, both)
		if !reflect.DeepEqual(first, generate(t, g, both)) {
			t.Error("two calls on one generator differ")
		}
		if !reflect.DeepEqual(first, generate(t, newGenerator(t), both)) {
			t.Error("two generators differ")
		}
	})

	t.Run("ManifestsAreWellFormed", func(t *testing.T) {
		// Body is the object's YAML and agrees with the Manifest fields.
		for _, m := range generate(t, newGenerator(t), both) {
			var body struct {
				APIVersion string `json:"apiVersion"`
				Kind       string `json:"kind"`
				Metadata   struct {
					Name      string `json:"name"`
					Namespace string `json:"namespace"`
				} `json:"metadata"`
			}
			if err := yaml.Unmarshal(m.Body, &body); err != nil {
				t.Errorf("Body of %s/%s is not YAML: %v", m.Kind, m.Name, err)
				continue
			}
			if m.APIVersion == "" || m.Kind == "" || m.Name == "" || body.APIVersion != m.APIVersion || body.Kind != m.Kind ||
				body.Metadata.Name != m.Name || body.Metadata.Namespace != m.Namespace {
				t.Errorf("manifest %s/%s/%s/%s: Body says %s/%s/%s/%s", m.APIVersion, m.Kind, m.Namespace, m.Name,
					body.APIVersion, body.Kind, body.Metadata.Namespace, body.Metadata.Name)
			}
		}
	})

	t.Run("RoutePerSide", func(t *testing.T) {
		// One route adc-ep-<e>-<side> per enabled side that has an Ingress;
		// none for a side without one or for a disabled Endpoint.
		for _, c := range []struct {
			name string
			e    runtime.EndpointDesired
			want []string
		}{
			{"both sides", both, []string{"adc-ep-api-external", "adc-ep-api-internal"}},
			{"one side without ingress", endpoint(side("internal", true), side("external", false)), []string{"adc-ep-api-internal"}},
			{"disabled", endpoint(), nil},
		} {
			var names []string
			for _, m := range generate(t, newGenerator(t), c.e) {
				names = append(names, m.Name)
			}
			sort.Strings(names)
			if !equalStrings(names, c.want) {
				t.Errorf("%s: routes %v, want %v", c.name, names, c.want)
			}
		}
	})
}
