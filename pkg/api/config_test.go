package api

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakes"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/models"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/generator"
	"github.com/lago-morph/agent-dev-console/pkg/storage"
)

// More fixture ids for the URL reads.
const (
	idModelBeta = "11111111-1111-4111-8111-000000000010"
	idEndpoint3 = "11111111-1111-4111-8111-000000000011"
	idWorker2   = "11111111-1111-4111-8111-000000000012"
	idWorker3   = "11111111-1111-4111-8111-000000000013"
	idWorker4   = "11111111-1111-4111-8111-000000000014"
)

// urlFixtures is the baseline plus: Model beta; Endpoint ep-bearer-2
// (internal only); Worker at (Models alpha, beta; subscribed to ep-bearer,
// ep-bearer-2 and the disabled webhook ep-off); Worker empty (no Models,
// no subscriptions); Worker lonely (Model alpha, no subscriptions).
func urlFixtures() []*storage.Record {
	recs := baseline()
	return append(recs,
		rec(core.KindModel, idModelBeta, "beta", &v1alpha1.ModelSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
			Provider:   "anthropic", ModelID: "claude-opus-4-1", BaseURL: "https://api.anthropic.com/v1",
			CredentialRef: ref(idCredKey),
		}),
		rec(core.KindEndpoint, idEndpoint3, "ep-bearer-2", &v1alpha1.EndpointSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(true, false)},
			Type:       v1alpha1.EndpointTypeBearerToken, CredentialRef: ref(idCredToken), Internal: true,
		}),
		rec(core.KindWorker, idWorker2, "at", &v1alpha1.WorkerSpec{
			CommonSpec:   v1alpha1.CommonSpec{Permissions: perms(false, false)},
			ModelRefs:    []v1alpha1.WorkerRef{wref(idModel, false), wref(idModelBeta, false)},
			EndpointRefs: []v1alpha1.WorkerRef{wref(idEndpoint, false), wref(idEndpoint3, false), wref(idEndpoint2, false)},
		}),
		rec(core.KindWorker, idWorker3, "empty", &v1alpha1.WorkerSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(false, false)},
		}),
		rec(core.KindWorker, idWorker4, "lonely", &v1alpha1.WorkerSpec{
			CommonSpec: v1alpha1.CommonSpec{Permissions: perms(false, false)},
			ModelRefs:  []v1alpha1.WorkerRef{wref(idModel, false)},
		}),
	)
}

func TestConfig(t *testing.T) {
	h := newHarness(t)
	r := h.do("GET", "/api/v1/config", nil, asAlice)
	if r.StatusCode != 200 {
		t.Fatalf("status %d: %s", r.StatusCode, r.body)
	}
	var c Config
	r.decode(t, &c)
	if c.Limits.PromptBytes != 65536 {
		t.Errorf("promptBytes %d", c.Limits.PromptBytes)
	}
	if c.ConsoleUrl != "https://console.example.com" || c.GitCloneRoot != "/data/adc/repos" || c.Harness != "fake-harness" {
		t.Errorf("consoleUrl %q gitCloneRoot %q harness %q", c.ConsoleUrl, c.GitCloneRoot, c.Harness)
	}
	if c.Inbound.Internal == nil || *c.Inbound.Internal != (InboundSide{BaseUrl: "https://int.example.com"}) {
		t.Errorf("inbound.internal %+v", c.Inbound.Internal)
	}
	if c.Inbound.External == nil || *c.Inbound.External != (InboundSide{BaseUrl: "https://api.example.com", Ingress: true, Dns: true}) {
		t.Errorf("inbound.external %+v", c.Inbound.External)
	}
	if !reflect.DeepEqual(c.Capabilities.Providers, []ProviderName{"anthropic"}) {
		t.Errorf("providers %v", c.Capabilities.Providers)
	}
	if c.Capabilities.RequestForms.Sync != "SendMessage" || c.Capabilities.RequestForms.SyncStreaming != "SendStreamingMessage" || c.Capabilities.RequestForms.Async == "" {
		t.Errorf("requestForms %+v", c.Capabilities.RequestForms)
	}
	if !reflect.DeepEqual(c.ReservedEndpointNames, []string{"healthz", "livez", "readyz", "metrics"}) {
		t.Errorf("reservedEndpointNames %v", c.ReservedEndpointNames)
	}
	kd := c.KindDefaults
	if kd.Worker.AdminOnlyCreate || kd.Prompt.AdminOnlyCreate || kd.Worker.Permissions.AdminEdit {
		t.Errorf("worker/prompt defaults %+v %+v", kd.Worker, kd.Prompt)
	}
	for name, d := range map[string]KindDefault{"model": kd.Model, "connection": kd.Connection, "gitrepository": kd.Gitrepository, "credential": kd.Credential,
		"endpoint": {Permissions: kd.Endpoint.Permissions, AdminOnlyCreate: kd.Endpoint.AdminOnlyCreate}} {
		if !d.AdminOnlyCreate || !d.Permissions.AdminEdit || d.Permissions.AdminConnect {
			t.Errorf("%s defaults %+v", name, d)
		}
	}
	if o := kd.Endpoint.Other; o == nil || o.Internal == nil || !*o.Internal || o.External == nil || *o.External {
		t.Errorf("endpoint other %s", mustJSON(t, kd.Endpoint.Other))
	}

	// A side without a base URL is absent.
	e, err := endpoints.New(endpoints.Config{InternalBaseURL: "http://adc-inbound.adc-system.svc:8080/agents",
		Instances: []endpoints.ProxyInstance{{Name: "adc-inbound", Sides: []endpoints.Side{endpoints.SideInternal}, Ports: map[endpoints.Side]int{endpoints.SideInternal: 8080}}}})
	if err != nil {
		t.Fatal(err)
	}
	h = newHarness(t, func(d *Deps) { d.Endpoints = e })
	r = h.do("GET", "/api/v1/config", nil, asBob)
	var c2 Config
	r.decode(t, &c2)
	if c2.Inbound.External != nil || c2.Inbound.Internal == nil || c2.Inbound.Internal.BaseUrl != "http://adc-inbound.adc-system.svc:8080/agents" {
		t.Errorf("inbound %s", r.body)
	}
	if r := h.do("GET", "/api/v1/config", nil, anon); r.StatusCode != 401 {
		t.Errorf("anonymous: status %d", r.StatusCode)
	}
}

func TestPlatform(t *testing.T) {
	h := newHarness(t)
	for _, who := range []map[string]string{asAlice, asBob} {
		r := h.do("GET", "/api/v1/runtime/platform", nil, who)
		var p Platform
		r.decode(t, &p)
		if r.StatusCode != 200 || p != (Platform{Harness: "fake-harness", HarnessImage: "fake.invalid/harness:0", Template: "fake-template"}) {
			t.Errorf("status %d, %+v", r.StatusCode, p)
		}
	}
	if r := h.do("PUT", "/api/v1/runtime/platform", "{}", asBob); r.StatusCode != 405 {
		t.Errorf("PUT: status %d", r.StatusCode)
	}
}

// TestProviders is IT-API-41: both roles get the catalogue, write verbs are
// 405 and commit nothing.
func TestProviders(t *testing.T) {
	h := newHarness(t)
	head := h.headCommit()
	for _, who := range []map[string]string{asAlice, asBob} {
		r := h.do("GET", "/api/v1/models/providers", nil, who)
		if r.StatusCode != 200 {
			t.Fatalf("status %d: %s", r.StatusCode, r.body)
		}
		var got []map[string]any
		r.decode(t, &got)
		want := []map[string]any{{"name": "anthropic", "models": []any{"claude-sonnet-4-5", "claude-opus-4-1"},
			"fields": []any{map[string]any{"name": "maxTokens", "type": "integer"}}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %s", r.body)
		}
	}
	for _, m := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		if r := h.do(m, "/api/v1/models/providers", "{}", asBob); r.StatusCode != 405 {
			t.Errorf("%s: status %d", m, r.StatusCode)
		}
	}
	if h.headCommit() != head {
		t.Error("a write verb committed")
	}
}

// TestProvidersFields checks the field definitions: values, default and
// required, as ModelCatalog.Providers gives them (IT-MCAT-01).
func TestProvidersFields(t *testing.T) {
	h := newHarness(t, func(d *Deps) { d.Models = fakeCatalog{testCatalog(t)} })
	r := h.do("GET", "/api/v1/models/providers", nil, asAlice)
	var got []Provider
	r.decode(t, &got)
	f := got[0].Fields
	if len(f) != 2 || f[0].Values == nil || !reflect.DeepEqual(*f[0].Values, []string{"5m", "1h"}) || f[0].Default != "5m" ||
		f[0].Required == nil || !*f[0].Required || f[1].Required != nil || f[1].Values != nil || f[1].Type != ModelFieldDefTypeJson {
		t.Errorf("fields %s", r.body)
	}
}

// fakeCatalog is a catalogue whose Providers has an enum field with a
// required default and a json field.
type fakeCatalog struct{ models.ModelCatalog }

func (fakeCatalog) Providers() []models.Provider {
	return []models.Provider{{Name: "anthropic", Models: []string{"m"}, Fields: []models.FieldDef{
		{Name: "cacheTTL", Type: "enum", Values: []string{"5m", "1h"}, Default: "5m", Required: true},
		{Name: "defaultHeaders", Type: "json"},
	}}}
}

// TestWorkerEndpoints is E37, incl. IT-API-16's E37 part (zero Models and
// zero subscriptions give no URLs).
func TestWorkerEndpoints(t *testing.T) {
	h := newHarness(t)
	h.seed(urlFixtures()...)

	r := h.do("GET", "/api/v1/workers/at/endpoints", nil, asAlice)
	if r.StatusCode != 200 || r.Header.Get("X-ADC-Commit") == "" {
		t.Fatalf("status %d: %s", r.StatusCode, r.body)
	}
	var we WorkerEndpoints
	r.decode(t, &we)
	if we.Worker != "at" || we.Protocol != A2a || we.ModelNote == "" || we.RequestForms.Sync != "SendMessage" {
		t.Errorf("header fields %s", r.body)
	}
	if !reflect.DeepEqual(we.Hints, []string{"WebhookInputOnly"}) {
		t.Errorf("hints %v", we.Hints)
	}
	if len(we.RuntimeAgents) != 2 {
		t.Fatalf("runtimeAgents %s", r.body)
	}
	a, b := we.RuntimeAgents[0], we.RuntimeAgents[1]
	if a.Name != "at-alpha" || a.Model != "alpha" || a.ModelBaseUrl != "https://api.anthropic.com" ||
		b.Name != "at-beta" || b.ModelBaseUrl != "https://api.anthropic.com/v1" {
		t.Errorf("runtimeAgents %s", r.body)
	}
	want := []EndpointUrl{
		{Endpoint: "ep-bearer", Type: "bearer-token", Modes: []Mode{"async", "sync", "sync-streaming"},
			Internal: ptr("https://int.example.com/ep-bearer/at-alpha"), External: ptr("https://api.example.com/ep-bearer/at-alpha")},
		{Endpoint: "ep-bearer-2", Type: "bearer-token", Modes: []Mode{"async", "sync", "sync-streaming"},
			Internal: ptr("https://int.example.com/ep-bearer-2/at-alpha")},
		{Endpoint: "ep-off", Type: "webhook", Modes: []Mode{"async"}, Disabled: ptr(true)},
	}
	if !reflect.DeepEqual(a.EndpointUrls, want) {
		got, _ := json.Marshal(a.EndpointUrls)
		t.Errorf("endpointUrls of at-alpha %s", got)
	}

	for _, c := range []struct {
		worker string
		agents int
		hints  []string
	}{
		{"empty", 0, []string{"NoModels", "NoEnabledEndpoint"}},
		{"lonely", 1, []string{"NoEnabledEndpoint"}},
		{"review", 1, []string{}},
	} {
		r := h.do("GET", "/api/v1/workers/"+c.worker+"/endpoints", nil, asBob)
		var we WorkerEndpoints
		r.decode(t, &we)
		if r.StatusCode != 200 || len(we.RuntimeAgents) != c.agents || !reflect.DeepEqual(we.Hints, c.hints) {
			t.Errorf("%s: status %d, %s", c.worker, r.StatusCode, r.body)
		}
		if c.worker == "lonely" && len(we.RuntimeAgents[0].EndpointUrls) != 0 {
			t.Errorf("lonely has URLs: %s", r.body)
		}
	}
	if r := h.do("GET", "/api/v1/workers/nope/endpoints", nil, asAlice); r.StatusCode != 404 {
		t.Errorf("unknown Worker: status %d", r.StatusCode)
	}
	if r := h.do("GET", "/api/v1/workers/at/endpoints", nil, anon); r.StatusCode != 401 {
		t.Errorf("anonymous: status %d", r.StatusCode)
	}
}

// TestEndpointUrls is IT-API-36: one entry per subscribed Runtime Agent
// with the URL of every enabled side; an internal-only Endpoint has
// internal URLs only; a disabled one has no sides and no URLs.
func TestEndpointUrls(t *testing.T) {
	h := newHarness(t)
	h.seed(urlFixtures()...)

	get := func(name string) EndpointUrls {
		t.Helper()
		r := h.do("GET", "/api/v1/endpoints/"+name+"/urls", nil, asAlice)
		if r.StatusCode != 200 || r.Header.Get("X-ADC-Commit") == "" {
			t.Fatalf("%s: status %d: %s", name, r.StatusCode, r.body)
		}
		var u EndpointUrls
		r.decode(t, &u)
		if u.Endpoint != name {
			t.Errorf("endpoint %q", u.Endpoint)
		}
		return u
	}

	u := get("ep-bearer")
	if !u.Enabled || u.Type != "bearer-token" || !reflect.DeepEqual(u.Sides, []EndpointSideUrl{
		{Side: "internal", BaseUrl: "https://int.example.com/ep-bearer"}, {Side: "external", BaseUrl: "https://api.example.com/ep-bearer"}}) {
		t.Errorf("ep-bearer %+v", u)
	}
	wantSubs := []EndpointSubscriber{
		{Worker: "at", RuntimeAgent: "at-alpha", Internal: ptr("https://int.example.com/ep-bearer/at-alpha"), External: ptr("https://api.example.com/ep-bearer/at-alpha")},
		{Worker: "at", RuntimeAgent: "at-beta", Internal: ptr("https://int.example.com/ep-bearer/at-beta"), External: ptr("https://api.example.com/ep-bearer/at-beta")},
		{Worker: "review", RuntimeAgent: "review-alpha", Internal: ptr("https://int.example.com/ep-bearer/review-alpha"), External: ptr("https://api.example.com/ep-bearer/review-alpha")},
	}
	if !reflect.DeepEqual(u.Subscribers, wantSubs) {
		got, _ := json.Marshal(u.Subscribers)
		t.Errorf("ep-bearer subscribers %s", got)
	}

	u = get("ep-bearer-2")
	if len(u.Sides) != 1 || u.Sides[0].Side != "internal" || len(u.Subscribers) != 2 {
		t.Errorf("ep-bearer-2 %+v", u)
	}
	for _, s := range u.Subscribers {
		if s.Internal == nil || s.External != nil {
			t.Errorf("ep-bearer-2 subscriber %+v", s)
		}
	}

	u = get("ep-off")
	if u.Enabled || len(u.Sides) != 0 || !reflect.DeepEqual(u.Modes, []Mode{"async"}) {
		t.Errorf("ep-off %+v", u)
	}
	for _, s := range u.Subscribers {
		if s.Internal != nil || s.External != nil {
			t.Errorf("ep-off subscriber with URL %+v", s)
		}
	}

	if r := h.do("GET", "/api/v1/endpoints/nope/urls", nil, asAlice); r.StatusCode != 404 {
		t.Errorf("unknown Endpoint: status %d", r.StatusCode)
	}
}

// TestURLParity is IT-EP-08: E37 and E44 show the same URLs, and they are
// the URLs the generator deploys (the shared resolver library).
func TestURLParity(t *testing.T) {
	h := newHarness(t)
	h.seed(urlFixtures()...)

	fromE37 := map[string]bool{}
	for _, w := range []string{"at", "review", "lonely", "empty"} {
		var we WorkerEndpoints
		h.do("GET", "/api/v1/workers/"+w+"/endpoints", nil, asBob).decode(t, &we)
		for _, ra := range we.RuntimeAgents {
			for _, u := range ra.EndpointUrls {
				for _, s := range []*string{u.Internal, u.External} {
					if s != nil {
						fromE37[*s] = true
					}
				}
			}
		}
	}
	fromE44 := map[string]bool{}
	for _, e := range []string{"ep-bearer", "ep-bearer-2", "ep-off"} {
		var u EndpointUrls
		h.do("GET", "/api/v1/endpoints/"+e+"/urls", nil, asBob).decode(t, &u)
		for _, s := range u.Subscribers {
			for _, x := range []*string{s.Internal, s.External} {
				if x != nil {
					fromE44[*x] = true
				}
			}
		}
	}
	snap, err := h.store.Head(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	gt, err := generator.Load(snap)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := testGenerator(t, testResolver(t), fakes.NewRuntimeAdapter()).Plan(context.Background(), gt)
	if err != nil {
		t.Fatal(err)
	}
	deployed := map[string]bool{}
	for _, w := range plan.Workers {
		for _, ra := range w.RuntimeAgents {
			for _, u := range ra.EndpointURLs {
				deployed[u.URL] = true
			}
		}
	}
	if len(deployed) != 8 || !reflect.DeepEqual(fromE37, deployed) || !reflect.DeepEqual(fromE44, deployed) {
		t.Errorf("E37 %v\nE44 %v\ngenerator %v", keys(fromE37), keys(fromE44), keys(deployed))
	}
}

func keys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
