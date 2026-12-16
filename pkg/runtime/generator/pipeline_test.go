package generator

import (
	"context"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakes"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

// pipelineFixture is G-ENDPOINT plus Prompts, a Connection, a GitRepository,
// an unused Model, Prompt, Connection and Credential, and Workers W1, W2
// (sharing all dependencies) and the unrelated W3.
func pipelineFixture() *builder {
	b := gEndpoint()
	b.cred("api-token").cred("spare-token").cred("unused-cred")
	b.model("unused-model", "anthropic-key")
	b.add(core.KindPrompt, "shared", v1alpha1.PromptSpec{Text: "Shared rules."})
	b.add(core.KindPrompt, "own", v1alpha1.PromptSpec{Text: "W3 only."})
	b.add(core.KindPrompt, "unused-prompt", v1alpha1.PromptSpec{Text: "Nobody."})
	b.add(core.KindConnection, "api", v1alpha1.ConnectionSpec{
		CommonSpec: v1alpha1.CommonSpec{Description: "The API"},
		Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{{Name: "main", Origin: "https://api.test",
			Credential: &v1alpha1.CredentialBinding{CredentialRef: lref("api-token"), In: "header", Name: "Authorization", Format: "Bearer {{value}}"}}}}})
	b.add(core.KindConnection, "unused-conn", v1alpha1.ConnectionSpec{})
	b.add(core.KindGitRepository, "repo", v1alpha1.GitRepositorySpec{URL: "https://git.test/acme/repo.git"})
	shared := v1alpha1.WorkerSpec{
		SystemPrompt:      []v1alpha1.PromptChainItem{{PromptRef: lref("shared")}},
		ModelRefs:         refs("stub-a"),
		ConnectionRefs:    refs("api"),
		GitRepositoryRefs: refs("repo"),
		EndpointRefs:      refs("ep-hook"),
	}
	b.worker("w1", shared)
	b.worker("w2", shared)
	b.worker("w3", v1alpha1.WorkerSpec{SystemPrompt: []v1alpha1.PromptChainItem{{PromptRef: lref("own")}}, ModelRefs: refs("stub-b")})
	return b
}

// edit replaces the spec of the named object.
func edit(b *builder, name string, f func(spec any) any) *builder {
	out := &builder{}
	for _, o := range b.objs {
		x := *o.(*obj)
		if x.name == name {
			x.spec = f(x.spec)
		}
		out.objs = append(out.objs, &x)
	}
	return out
}

func remove(b *builder, name string) *builder {
	out := &builder{}
	for _, o := range b.objs {
		if o.Ref().Name != name {
			out.objs = append(out.objs, o)
		}
	}
	return out
}

func generate(t *testing.T, b *builder) ([]core.Manifest, []fakes.Call) {
	t.Helper()
	a, sec := fakes.NewRuntimeAdapter(), fakes.NewSecretStore()
	ms, err := newGeneratorWith(t, Backends{Runtime: a, Secrets: sec, Ingress: fakes.NewIngressGenerator()}).Generate(context.Background(), b.snapshot())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	// The Credentials come first (pipeline order), so the secret store's
	// calls precede the adapter's.
	return ms, append(sec.Calls(), a.Calls()...)
}

// callKey names a recorded call: method and object name.
func callKey(c fakes.Call) string {
	switch in := c.Input.(type) {
	case fakes.CredentialInput:
		return c.Method + "/" + in.Credential.Name
	case fakes.ModelInput:
		return c.Method + "/" + in.Model.Name
	case *v1alpha1.Prompt:
		return c.Method + "/" + in.Name
	case runtime.ConnectionDesired:
		if in.Connection != nil {
			return c.Method + "/" + in.Connection.Name
		}
		return c.Method + "/" + in.GitRepository.Name
	case runtime.WorkerDesired:
		return c.Method + "/" + in.Worker
	case runtime.EndpointDesired:
		return c.Method + "/" + in.Endpoint
	}
	return c.Method
}

func callMap(calls []fakes.Call) map[string]any {
	m := map[string]any{}
	for _, c := range calls {
		m[callKey(c)] = c.Input
	}
	return m
}

// The plan the pipeline hands to the secret store and the adapter for the
// fixture tree.
func TestGenerate_NeutralPlan(t *testing.T) {
	ms, calls := generate(t, pipelineFixture())
	var keys []string
	for _, c := range calls {
		keys = append(keys, callKey(c))
	}
	want := []string{
		"GenerateCredential/anthropic-key", "GenerateCredential/api-token", "GenerateCredential/bearer-token",
		"GenerateCredential/hook-secret", "GenerateCredential/spare-token", "GenerateCredential/unused-cred",
		"GenerateModel/stub-a", "GenerateModel/stub-b",
		"GeneratePrompt/own", "GeneratePrompt/shared",
		"GenerateConnection/api", "GenerateConnection/repo",
		"GenerateWorker/at-alpha", "GenerateWorker/at-beta", "GenerateWorker/at-hook", "GenerateWorker/w1", "GenerateWorker/w2", "GenerateWorker/w3",
		"GenerateEndpoint/ep-bearer", "GenerateEndpoint/ep-hook", "GenerateEndpoint/ep-off", "GenerateEndpoint/ep-open",
	}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("calls:\n got %v\nwant %v", keys, want)
	}
	m := callMap(calls)
	for cred, nss := range map[string][]string{
		"anthropic-key": {runtimeNS}, "api-token": {consoleNS}, "bearer-token": {consoleNS},
		"hook-secret": {consoleNS}, "spare-token": nil, "unused-cred": nil,
	} {
		got := m["GenerateCredential/"+cred].(fakes.CredentialInput)
		if !reflect.DeepEqual(got.ConsumerNamespaces, nss) {
			t.Errorf("%s: consumer namespaces %v, want %v", cred, got.ConsumerNamespaces, nss)
		}
		if got.Credential.Labels[v1alpha1.LabelID] != id(cred) {
			t.Errorf("%s: id label %v", cred, got.Credential.Labels)
		}
	}
	if got := m["GenerateModel/stub-a"].(fakes.ModelInput).Credential; got != (runtime.SecretKeyRef{Name: "adc-cred-anthropic-key", Key: "value", FromCredential: "anthropic-key"}) {
		t.Errorf("model credential %+v", got)
	}
	api := m["GenerateConnection/api"].(runtime.ConnectionDesired)
	if !reflect.DeepEqual(api.RuntimeAgents, []string{"w1-stub-a", "w2-stub-a"}) || api.Credential != nil || api.OriginCredentials["main"] == nil || api.OriginCredentials["main"].Name != "adc-cred-api-token" {
		t.Errorf("api: %+v", api)
	}
	w1 := m["GenerateWorker/w1"].(runtime.WorkerDesired)
	if len(w1.RuntimeAgents) != 1 || len(w1.RuntimeAgents[0].EndpointURLs) != 2 || w1.RuntimeAgents[0].Prompt.Segments[0].Name != "shared" {
		t.Errorf("w1: %+v", w1)
	}
	// The generator core adds the routing table ConfigMap of the plan's table.
	wantRT, err := RouteTableConfigMap(consoleNS, mustPlan(t, pipelineFixture()).Routes)
	if err != nil {
		t.Fatal(err)
	}
	if got := routeTableOf(t, ms); !reflect.DeepEqual(got, wantRT) {
		t.Errorf("routing table ConfigMap %+v, want the plan's %+v", got, wantRT)
	}

	// The output is the adapter's manifests, sorted by path.
	if !sort.SliceIsSorted(ms, func(i, j int) bool {
		return ms[i].Namespace+"/"+ms[i].Kind+"/"+ms[i].Name < ms[j].Namespace+"/"+ms[j].Kind+"/"+ms[j].Name
	}) {
		t.Error("manifests not sorted")
	}
	if len(ms) == 0 {
		t.Error("no manifests")
	}
}

// routeTableOf returns the routing table ConfigMap among the manifests.
func routeTableOf(t *testing.T, ms []core.Manifest) core.Manifest {
	t.Helper()
	for _, m := range ms {
		if m.Kind == "ConfigMap" && m.Name == inbound.RouteTableConfigMap {
			return m
		}
	}
	t.Fatalf("no ConfigMap %s", inbound.RouteTableConfigMap)
	return core.Manifest{}
}

func mustPlan(t *testing.T, b *builder) *Plan {
	t.Helper()
	return plan(t, b)
}

func TestGenerate_Deterministic(t *testing.T) {
	b := pipelineFixture()
	ms1, calls1 := generate(t, b)
	a, sec := fakes.NewRuntimeAdapter(), fakes.NewSecretStore()
	ms2, err := newGeneratorWith(t, Backends{Runtime: a, Secrets: sec, Ingress: fakes.NewIngressGenerator()}).Generate(context.Background(), &snap{objs: b.objs}) // other input order
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ms1, ms2) || !reflect.DeepEqual(calls1, append(sec.Calls(), a.Calls()...)) {
		t.Fatal("different output for the same tree")
	}
}

// The ingress backend gets every Endpoint the adapter gets, and its side
// routes are part of the output.
func TestGenerate_IngressBackend(t *testing.T) {
	a, in := fakes.NewRuntimeAdapter(), fakes.NewIngressGenerator()
	ms, err := newGeneratorWith(t, Backends{Runtime: a, Secrets: fakes.NewSecretStore(), Ingress: in}).Generate(context.Background(), pipelineFixture().snapshot())
	if err != nil {
		t.Fatal(err)
	}
	var adapterGot []runtime.EndpointDesired
	for _, c := range a.Calls() {
		if c.Method == "GenerateEndpoint" {
			adapterGot = append(adapterGot, c.Input.(runtime.EndpointDesired))
		}
	}
	if len(in.Calls()) == 0 || !reflect.DeepEqual(in.Calls(), adapterGot) {
		t.Errorf("ingress got %d Endpoints, the adapter %d; want the same", len(in.Calls()), len(adapterGot))
	}
	routes := 0
	for _, m := range ms {
		if m.Kind == "HTTPRoute" && strings.HasPrefix(m.Name, "adc-ep-") {
			routes++
		}
	}
	if routes == 0 {
		t.Error("no side route adc-ep-<e>-<side> in the output")
	}
}

// IT-CTRL-01 (generator part): a change of a dependency changes the
// generation input of every Worker that uses it, and nothing of the
// unrelated Worker w3.
func TestGenerate_IT_CTRL_01(t *testing.T) {
	base := pipelineFixture()
	msBefore, before := generate(t, base)
	cases := []struct {
		name    string
		change  *builder
		changed []string // calls whose input must change, besides GenerateWorker/w1 and /w2
	}{
		{"Prompt", edit(base, "shared", func(any) any { return v1alpha1.PromptSpec{Text: "New rules."} }), []string{"GeneratePrompt/shared"}},
		{"Model", edit(base, "stub-a", func(s any) any {
			m := *s.(*v1alpha1.ModelSpec)
			m.ModelID = "claude-y"
			return &m
		}), []string{"GenerateModel/stub-a"}},
		{"Connection", edit(base, "api", func(s any) any {
			c := s.(v1alpha1.ConnectionSpec)
			c.Description = "Changed"
			return c
		}), []string{"GenerateConnection/api"}},
		{"GitRepository", edit(base, "repo", func(any) any {
			return v1alpha1.GitRepositorySpec{URL: "https://git.test/acme/other.git"}
		}), []string{"GenerateConnection/repo"}},
		{"Credential slot target", edit(base, "api", func(s any) any {
			c := s.(v1alpha1.ConnectionSpec)
			o := c.Egress.Origins[0]
			cb := *o.Credential
			cb.CredentialRef = lref("spare-token")
			o.Credential = &cb
			c.Egress.Origins = []v1alpha1.EgressOrigin{o}
			return c
		}), []string{"GenerateConnection/api", "GenerateCredential/api-token", "GenerateCredential/spare-token"}},
		{"Endpoint", edit(base, "ep-hook", func(s any) any {
			e := s.(v1alpha1.EndpointSpec)
			e.External = false
			return e
		}), []string{"GenerateEndpoint/ep-hook"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			msAfter, after := generate(t, c.change)
			if same := reflect.DeepEqual(routeTableOf(t, msBefore), routeTableOf(t, msAfter)); same == (c.name == "Endpoint") {
				t.Errorf("routing table changed: %v, want %v (only the Endpoint change)", !same, c.name == "Endpoint")
			}
			b, a := callMap(before), callMap(after)
			mustChange := map[string]bool{"GenerateWorker/w1": c.name != "Model" && c.name != "Credential slot target", "GenerateWorker/w2": c.name != "Model" && c.name != "Credential slot target"}
			for _, k := range c.changed {
				mustChange[k] = true
			}
			for k, v := range b {
				same := reflect.DeepEqual(v, a[k])
				switch {
				case mustChange[k] && same:
					t.Errorf("%s did not change", k)
				case k == "GenerateWorker/w3" && !same:
					t.Errorf("unrelated %s changed", k)
				}
			}
		})
	}
}

// IT-CTRL-11 (generator part): each change below regenerates the routing
// table; a value-only change of a Credential does not change it.
func TestGenerate_IT_CTRL_11(t *testing.T) {
	base := pipelineFixture()
	table := func(b *builder) core.Manifest { ms, _ := generate(t, b); return routeTableOf(t, ms) }
	before := table(base)
	changes := map[string]*builder{
		"subscribe w3 to ep-hook": edit(base, "w3", func(s any) any {
			w := s.(v1alpha1.WorkerSpec)
			w.EndpointRefs = refs("ep-hook")
			return w
		}),
		"add a Model": edit(base, "w1", func(s any) any {
			w := s.(v1alpha1.WorkerSpec)
			w.ModelRefs = refs("stub-a", "stub-b")
			return w
		}),
		"change an Endpoint's credential slot": edit(base, "ep-hook", func(s any) any {
			e := s.(v1alpha1.EndpointSpec)
			e.CredentialRef, e.SecretRef = nil, &v1alpha1.SecretKeyRef{Name: "hook", Key: "secret"}
			return e
		}),
		"disable ep-hook": edit(base, "ep-hook", func(s any) any {
			e := s.(v1alpha1.EndpointSpec)
			e.Internal, e.External = false, false
			return e
		}),
		"delete an Endpoint": remove(edit(base, "at-beta", func(s any) any {
			w := s.(v1alpha1.WorkerSpec)
			w.EndpointRefs = refs("ep-bearer")
			return w
		}), "ep-open"),
	}
	for name, b := range changes {
		if reflect.DeepEqual(table(b), before) {
			t.Errorf("%s: routing table unchanged", name)
		}
	}
	valueOnly := edit(base, "hook-secret", func(s any) any {
		c := s.(v1alpha1.CredentialSpec)
		c.ValueVersion++
		return c
	})
	if !reflect.DeepEqual(table(valueOnly), before) {
		t.Error("a value-only Credential change changed the routing table")
	}
}

func TestSortManifests_Duplicate(t *testing.T) {
	m := core.Manifest{APIVersion: "v1", Kind: "ConfigMap", Namespace: "ns", Name: "x"}
	if _, err := sortManifests([]core.Manifest{m, m}); err == nil {
		t.Fatal("duplicate path accepted")
	}
}

// Every origin credential of a used Connection is a consumer in the console
// namespace (docs/00 §31, docs/06 §3.1): both Credentials get their
// ExternalSecret there, a Credential picked on several origins once.
func TestGenerate_OriginCredentialConsumers(t *testing.T) {
	bind := func(cred string) *v1alpha1.CredentialBinding {
		return &v1alpha1.CredentialBinding{CredentialRef: lref(cred), In: "header", Name: "Authorization", Format: "Bearer {{value}}"}
	}
	b := pipelineFixture()
	b.cred("tok-a").cred("tok-b")
	b.add(core.KindConnection, "multi", v1alpha1.ConnectionSpec{Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
		{Name: "a", Origin: "https://a.test", Credential: bind("tok-a")},
		{Name: "a2", Origin: "https://a2.test", Credential: bind("tok-a")},
		{Name: "open", Origin: "https://open.test"},
		{Name: "b", Origin: "https://b.test", Credential: bind("tok-b")},
	}}})
	b.worker("w4", v1alpha1.WorkerSpec{ModelRefs: refs("stub-b"), ConnectionRefs: refs("multi")})
	_, calls := generate(t, b)
	m := callMap(calls)
	if got := m["GenerateConnection/multi"].(runtime.ConnectionDesired).OriginCredentials; len(got) != 3 || got["open"] != nil {
		t.Errorf("origin credentials: %v", got)
	}
	for _, cred := range []string{"tok-a", "tok-b"} {
		if got := m["GenerateCredential/"+cred].(fakes.CredentialInput).ConsumerNamespaces; !reflect.DeepEqual(got, []string{consoleNS}) {
			t.Errorf("%s: consumer namespaces %v", cred, got)
		}
	}
}
