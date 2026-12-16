package generator

import (
	"sort"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakes"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/objectstore"
	"github.com/lago-morph/agent-dev-console/pkg/prompt"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// obj is a test SpecObject.
type obj struct {
	kind core.Kind
	name string
	id   string
	spec any
}

func (o *obj) Ref() core.ObjectRef              { return core.ObjectRef{Kind: o.kind, Name: o.name} }
func (o *obj) Flags() core.Flags                { return core.Flags{} }
func (o *obj) Associations() []core.Association { return nil }
func (o *obj) DeepCopyObject() core.Object      { c := *o; return &c }
func (o *obj) GetID() string                    { return o.id }
func (o *obj) SpecAny() any                     { return o.spec }

// snap is a test objectstore.Snapshot over a list of objects; List returns
// them in the order given (Load sorts).
type snap struct {
	objs    []core.Object
	invalid map[string]bool // names whose Entry carries an Error
}

func (s *snap) Commit() core.CommitSHA { return "c0" }
func (s *snap) Get(ref core.ObjectRef) (core.Object, bool) {
	for _, o := range s.objs {
		if o.Ref() == ref {
			return o, true
		}
	}
	return nil, false
}
func (s *snap) List(kind core.Kind) []objectstore.Entry {
	var out []objectstore.Entry
	for _, o := range s.objs {
		if o.Ref().Kind == kind {
			e := objectstore.Entry{Object: o}
			if s.invalid[o.Ref().Name] {
				e.Error = errInvalid
			}
			out = append(out, e)
		}
	}
	return out
}
func (s *snap) Referrers(core.ObjectRef) []core.ObjectRef       { return nil }
func (s *snap) RuntimeAgentOwner(string) (string, string, bool) { return "", "", false }
func (s *snap) IDOf(core.Kind, string) (string, bool)           { return "", false }
func (s *snap) NameOf(core.Kind, string) (string, bool)         { return "", false }
func (s *snap) Subscribers(string) []string                     { return nil }
func (s *snap) Flags(core.ObjectRef) (core.Flags, bool)         { return core.Flags{}, false }

type invalidErr struct{}

func (invalidErr) Error() string { return "InvalidSpec" }

var errInvalid error = invalidErr{}

func id(name string) string { return "id-" + name }

func ref(name string) v1alpha1.WorkerRef {
	return v1alpha1.WorkerRef{LocalObjectRef: v1alpha1.LocalObjectRef{ID: id(name)}}
}

func refs(names ...string) []v1alpha1.WorkerRef {
	var out []v1alpha1.WorkerRef
	for _, n := range names {
		out = append(out, ref(n))
	}
	return out
}

func lref(name string) *v1alpha1.LocalObjectRef { return &v1alpha1.LocalObjectRef{ID: id(name)} }

func str(s string) *string { return &s }

// builder assembles a fixture tree.
type builder struct{ objs []core.Object }

func (b *builder) add(kind core.Kind, name string, spec any) *builder {
	b.objs = append(b.objs, &obj{kind: kind, name: name, id: id(name), spec: spec})
	return b
}

func (b *builder) worker(name string, spec v1alpha1.WorkerSpec) *builder {
	return b.add(core.KindWorker, name, spec)
}

func (b *builder) model(name, cred string) *builder {
	return b.add(core.KindModel, name, &v1alpha1.ModelSpec{Provider: "anthropic", ModelID: "claude-x", BaseURL: "https://api.anthropic.com", CredentialRef: lref(cred)})
}

func (b *builder) cred(name string) *builder {
	return b.add(core.KindCredential, name, v1alpha1.CredentialSpec{Type: v1alpha1.CredentialTypeGeneric})
}

func (b *builder) endpoint(name string, spec v1alpha1.EndpointSpec) *builder {
	return b.add(core.KindEndpoint, name, spec)
}

func (b *builder) snapshot() *snap {
	out := append([]core.Object(nil), b.objs...)
	// Reverse to show that input order does not matter.
	sort.SliceStable(out, func(i, j int) bool { return i > j })
	return &snap{objs: out}
}

// gEndpoint is the G-ENDPOINT fixture of docs/07 IT-RA-17: Endpoints ep-open,
// ep-hook, ep-bearer and disabled ep-off; Workers at-alpha (2 Models;
// ep-bearer, ep-off), at-beta (ep-open, ep-bearer), at-hook (ep-hook) and the
// zero-Model Worker at-zero (ep-bearer).
func gEndpoint() *builder {
	b := &builder{}
	b.cred("anthropic-key").cred("hook-secret").cred("bearer-token")
	b.model("stub-a", "anthropic-key").model("stub-b", "anthropic-key")
	b.endpoint("ep-open", v1alpha1.EndpointSpec{Type: v1alpha1.EndpointTypeOpen, Internal: true, External: true})
	b.endpoint("ep-hook", v1alpha1.EndpointSpec{Type: v1alpha1.EndpointTypeWebhook, CredentialRef: lref("hook-secret"), Internal: true, External: true,
		Webhook: &v1alpha1.WebhookEndpointSpec{Payload: v1alpha1.WebhookPayload{IncludeHeaders: []string{"X-GitHub-Event"}}}})
	b.endpoint("ep-bearer", v1alpha1.EndpointSpec{Type: v1alpha1.EndpointTypeBearerToken, CredentialRef: lref("bearer-token"), Internal: true, External: true})
	b.endpoint("ep-off", v1alpha1.EndpointSpec{Type: v1alpha1.EndpointTypeBearerToken, SecretRef: &v1alpha1.SecretKeyRef{Name: "ext-secret", Key: "token"}})
	b.worker("at-alpha", v1alpha1.WorkerSpec{ModelRefs: refs("stub-a", "stub-b"), EndpointRefs: refs("ep-bearer", "ep-off")})
	b.worker("at-beta", v1alpha1.WorkerSpec{ModelRefs: refs("stub-a"), EndpointRefs: refs("ep-open", "ep-bearer")})
	b.worker("at-hook", v1alpha1.WorkerSpec{ModelRefs: refs("stub-a"), EndpointRefs: refs("ep-hook")})
	b.worker("at-zero", v1alpha1.WorkerSpec{EndpointRefs: refs("ep-bearer")})
	return b
}

const (
	consoleNS = "adc-system"
	runtimeNS = "adc-runtime"
)

// egress is the agent-facing origin of Connection c in the tests (the kagent
// shape, docs/06 §2.3).
func egress(c string) string { return "http://adc-egress-" + c + ".adc-system.svc.cluster.local:8080" }

func testConfig() Config {
	return Config{
		ConsoleNamespace: consoleNS,
		RuntimeNamespace: runtimeNS,
		EgressURL:        egress,
		CloneRoot:        "/data/adc/repos/",
		Sides: map[endpoints.Side]SideConfig{
			endpoints.SideExternal: {
				Ingress: &runtime.IngressConfig{Gateway: runtime.GatewayRef{Name: "adc-edge", Namespace: consoleNS, SectionName: "https"}, Hostname: "api.adc.test"},
				DNS:     &runtime.DNSConfig{Provider: "external-dns", Zone: "adc.test"},
			},
		},
		InboundUpstream: "http://adc-ingress.adc-system.svc.cluster.local:8080",
	}
}

func newGenerator(t *testing.T, a runtime.RuntimeAdapter) *Generator {
	t.Helper()
	return newGeneratorWith(t, Backends{Runtime: a, Secrets: fakes.NewSecretStore(), Ingress: fakes.NewIngressGenerator()})
}

func newGeneratorWith(t *testing.T, b Backends) *Generator {
	t.Helper()
	r, err := prompt.New(prompt.Config{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := endpoints.New(endpoints.Config{
		InternalBaseURL: "https://agents.int.adc.test",
		ExternalBaseURL: "https://api.adc.test/v1",
		Instances: []endpoints.ProxyInstance{{Name: "adc-inbound", Sides: []endpoints.Side{endpoints.SideInternal, endpoints.SideExternal},
			Ports: map[endpoints.Side]int{endpoints.SideInternal: 8080, endpoints.SideExternal: 8081}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return New(testConfig(), r, res, b)
}

func load(t *testing.T, s objectstore.Snapshot) *Tree {
	t.Helper()
	tr, err := Load(s)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}
