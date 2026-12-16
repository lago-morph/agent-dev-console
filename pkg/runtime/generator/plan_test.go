package generator

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/lago-morph/agent-dev-console/pkg/apis/console/v1alpha1"
	"github.com/lago-morph/agent-dev-console/pkg/contracttest/fakes"
	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/core/errs"
	"github.com/lago-morph/agent-dev-console/pkg/endpoints"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/runtime"
)

func plan(t *testing.T, b *builder) *Plan {
	t.Helper()
	p, err := newGenerator(t, fakes.NewRuntimeAdapter()).Plan(context.Background(), load(t, b.snapshot()))
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	return p
}

func codes(t *testing.T, err error) []string {
	t.Helper()
	var ve *errs.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want *errs.ValidationError, got %T %v", err, err)
	}
	var out []string
	for _, f := range ve.Fields {
		out = append(out, f.Path+" "+f.Code)
	}
	return out
}

func TestLoad(t *testing.T) {
	b := &builder{}
	b.add(core.KindPrompt, "zeta", v1alpha1.PromptSpec{Text: "z"})
	b.add(core.KindPrompt, "alpha", &v1alpha1.PromptSpec{Text: "a"})
	b.add(core.KindPrompt, "broken", v1alpha1.PromptSpec{})
	s := b.snapshot()
	s.invalid = map[string]bool{"broken": true}
	tr := load(t, s)
	if len(tr.Prompts) != 2 || tr.Prompts[0].Name != "alpha" || tr.Prompts[1].Name != "zeta" || tr.Prompts[0].Spec.Text != "a" {
		t.Fatalf("prompts: %+v", tr.Prompts)
	}
	if tr.Prompts[0].Labels[v1alpha1.LabelID] != "id-alpha" {
		t.Errorf("id label: %v", tr.Prompts[0].Labels)
	}
	if n, ok := tr.NameOf(core.KindPrompt, "id-zeta"); !ok || n != "zeta" {
		t.Errorf("NameOf = %q %v", n, ok)
	}
	if _, ok := tr.NameOf(core.KindPrompt, "id-broken"); ok {
		t.Error("an invalid object was loaded")
	}

	bad := &builder{}
	bad.add(core.KindPrompt, "p", v1alpha1.WorkerSpec{})
	if _, err := Load(bad.snapshot()); err == nil {
		t.Error("a spec of the wrong kind was accepted")
	}
}

func TestRuntimeAgents(t *testing.T) {
	b := &builder{}
	b.cred("k").model("alpha", "k").model("beta", "k")
	b.worker("review", v1alpha1.WorkerSpec{ModelRefs: refs("alpha", "beta")})
	b.worker("idle", v1alpha1.WorkerSpec{})
	got, err := RuntimeAgents(load(t, b.snapshot()), 63)
	if err != nil {
		t.Fatal(err)
	}
	want := []RuntimeAgent{{"review-alpha", "review", "alpha"}, {"review-beta", "review", "beta"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}

	t.Run("collision a-b+c vs a+b-c", func(t *testing.T) {
		b := &builder{}
		b.cred("k").model("c", "k").model("b-c", "k")
		b.worker("a-b", v1alpha1.WorkerSpec{ModelRefs: refs("c")})
		b.worker("a", v1alpha1.WorkerSpec{ModelRefs: refs("b-c")})
		_, err := RuntimeAgents(load(t, b.snapshot()), 63)
		if got := codes(t, err); !reflect.DeepEqual(got, []string{"Worker/a-b.spec.modelRefs[0] RuntimeAgentNameCollision"}) {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("invalid and missing", func(t *testing.T) {
		long := strings.Repeat("w", 60)
		b := &builder{}
		b.cred("k").model("abcd", "k")
		b.worker(long, v1alpha1.WorkerSpec{ModelRefs: refs("abcd")})
		b.worker("ok", v1alpha1.WorkerSpec{ModelRefs: refs("ghost")})
		_, err := RuntimeAgents(load(t, b.snapshot()), 63)
		want := []string{"Worker/ok.spec.modelRefs[0] ReferenceNotFound", "Worker/" + long + ".spec.modelRefs[0] RuntimeAgentNameInvalid"}
		if got := codes(t, err); !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v", got)
		}
	})
}

func TestWorkerDesired(t *testing.T) {
	b := gEndpoint()
	b.add(core.KindPrompt, "base", v1alpha1.PromptSpec{Text: "Be concise.\n"})
	b.add(core.KindConnection, "api", v1alpha1.ConnectionSpec{
		CommonSpec: v1alpha1.CommonSpec{Description: "The API"},
		Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{{Name: "main", Origin: "https://api.test",
			Rules: []v1alpha1.EgressRule{{ID: "r1", Path: "/items", Methods: []v1alpha1.HTTPMethod{"GET"}}}}}}})
	b.add(core.KindGitRepository, "widgets", v1alpha1.GitRepositorySpec{URL: "https://git.test/acme/widgets.git"})
	b.worker("review", v1alpha1.WorkerSpec{
		CommonSpec:        v1alpha1.CommonSpec{Description: "Reviews pull requests"},
		SystemPrompt:      []v1alpha1.PromptChainItem{{PromptRef: lref("base")}, {Text: str("Inline.")}},
		ModelRefs:         refs("stub-b", "stub-a"),
		ConnectionRefs:    refs("api"),
		GitRepositoryRefs: refs("widgets"),
		EndpointRefs:      refs("ep-off", "ep-hook"),
	})
	p := plan(t, b)
	var w runtime.WorkerDesired
	for _, x := range p.Workers {
		if x.Worker == "review" {
			w = x
		}
	}
	if w.Description != "Reviews pull requests" {
		t.Errorf("description: %q", w.Description)
	}
	if len(w.RuntimeAgents) != 2 || w.RuntimeAgents[0].Name != "review-stub-b" || w.RuntimeAgents[1].Name != "review-stub-a" {
		t.Fatalf("runtime agents: %+v", w.RuntimeAgents)
	}
	wantSubs := []runtime.EndpointSubscription{
		{Endpoint: "ep-off", Type: "bearer-token", Enabled: false},
		{Endpoint: "ep-hook", Type: "webhook", Enabled: true, Sides: []string{"internal", "external"}},
	}
	if !reflect.DeepEqual(w.Subscriptions, wantSubs) {
		t.Errorf("subscriptions: %+v", w.Subscriptions)
	}
	ra := w.RuntimeAgents[0]
	if !reflect.DeepEqual(ra.Connections, []string{"api", "widgets"}) {
		t.Errorf("connections: %v", ra.Connections)
	}
	wantURLs := []endpoints.EndpointURL{
		{Endpoint: "ep-hook", Side: endpoints.SideInternal, URL: "https://agents.int.adc.test/ep-hook/review-stub-b"},
		{Endpoint: "ep-hook", Side: endpoints.SideExternal, URL: "https://api.adc.test/v1/ep-hook/review-stub-b"},
	}
	if !reflect.DeepEqual(ra.EndpointURLs, wantURLs) {
		t.Errorf("urls: %+v", ra.EndpointURLs)
	}
	txt := ra.Prompt.Text
	for _, want := range []string{
		"Be concise.\nInline.\n## Available connections (system-generated)\n",
		"- api: The API\n  Base URL: " + egress("api") + "/main  (= https://api.test)\n  Allowed: GET /items/…\n",
		"- widgets\n  Base URL: " + egress("widgets") + "/git  (= https://git.test)\n  Allowed: GET, POST /acme/widgets.git/…\n",
		"## Git repository widgets (system-generated)\nBefore working on this repository, make sure you have an up-to-date clone in /data/adc/repos/widgets:",
		"clone " + egress("widgets") + "/git/acme/widgets.git /data/adc/repos/widgets\n",
	} {
		if !strings.Contains(txt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, txt)
		}
	}
	if w.RuntimeAgents[1].Prompt.Text != txt {
		t.Error("the Runtime Agents of one Worker have different prompts")
	}

	// A Worker without Models has subscriptions but no Runtime Agents.
	for _, x := range p.Workers {
		if x.Worker == "at-zero" && (len(x.RuntimeAgents) != 0 || len(x.Subscriptions) != 1) {
			t.Errorf("at-zero: %+v", x)
		}
	}
}

func TestConnectionDesired(t *testing.T) {
	b := &builder{}
	b.cred("k").cred("api-token").model("m", "k")
	b.add(core.KindConnection, "used", v1alpha1.ConnectionSpec{Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{{Name: "main", Origin: "https://api.test",
		Credential: &v1alpha1.CredentialBinding{CredentialRef: lref("api-token"), In: "header", Name: "Authorization", Format: "Bearer {{value}}"}}}}})
	b.add(core.KindConnection, "unused", v1alpha1.ConnectionSpec{})
	b.add(core.KindConnection, "zero-only", v1alpha1.ConnectionSpec{})
	b.add(core.KindGitRepository, "repo", v1alpha1.GitRepositorySpec{URL: "https://git.test/r.git",
		Auth: &v1alpha1.GitAuth{SecretRef: &v1alpha1.SecretKeyRef{Name: "git-pat", Key: "token"}, Scheme: "bearer"}})
	b.worker("w2", v1alpha1.WorkerSpec{ModelRefs: refs("m"), ConnectionRefs: refs("used"), GitRepositoryRefs: refs("repo")})
	b.worker("w1", v1alpha1.WorkerSpec{ModelRefs: refs("m"), ConnectionRefs: refs("used")})
	b.worker("w0", v1alpha1.WorkerSpec{ConnectionRefs: refs("zero-only")})
	p := plan(t, b)
	if len(p.Connections) != 2 {
		t.Fatalf("connections: %+v", p.Connections)
	}
	c, g := p.Connections[0], p.Connections[1]
	if c.Connection == nil || c.Connection.Name != "used" || c.GitRepository != nil ||
		!reflect.DeepEqual(c.RuntimeAgents, []string{"w1-m", "w2-m"}) || c.Credential != nil ||
		!reflect.DeepEqual(c.OriginCredentials, map[string]*runtime.SecretKeyRef{"main": {Name: "adc-cred-api-token", Key: "value", FromCredential: "api-token"}}) {
		t.Errorf("connection: %+v", c)
	}
	if g.GitRepository == nil || g.GitRepository.Name != "repo" || !reflect.DeepEqual(g.RuntimeAgents, []string{"w2-m"}) ||
		!reflect.DeepEqual(g.Credential, &runtime.SecretKeyRef{Name: "git-pat", Key: "token"}) {
		t.Errorf("git repository: %+v", g)
	}
	if g.OriginCredentials != nil {
		t.Errorf("git repository origin credentials: %v", g.OriginCredentials)
	}
}

// Each origin's credential is resolved like any credential slot
// (docs/00 §31, docs/06 §3.1); origins without one are left out of the map.
func TestConnectionDesired_OriginCredentials(t *testing.T) {
	bind := func(cref *v1alpha1.LocalObjectRef, sref *v1alpha1.SecretKeyRef) *v1alpha1.CredentialBinding {
		return &v1alpha1.CredentialBinding{CredentialRef: cref, SecretRef: sref, In: "header", Name: "Authorization", Format: "Bearer {{value}}"}
	}
	b := &builder{}
	b.cred("k").cred("tok-a").cred("tok-b").model("m", "k")
	b.add(core.KindConnection, "multi", v1alpha1.ConnectionSpec{Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
		{Name: "a", Origin: "https://a.test", Credential: bind(lref("tok-a"), nil)},
		{Name: "open", Origin: "https://open.test"},
		{Name: "b", Origin: "https://b.test", Credential: bind(lref("tok-b"), nil)},
	}}})
	b.add(core.KindConnection, "two", v1alpha1.ConnectionSpec{Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
		{Name: "with", Origin: "https://with.test", Credential: bind(lref("tok-a"), nil)},
		{Name: "without", Origin: "https://without.test"},
	}}})
	b.add(core.KindConnection, "sec", v1alpha1.ConnectionSpec{Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
		{Name: "s", Origin: "https://s.test", Credential: bind(nil, &v1alpha1.SecretKeyRef{Name: "ext", Key: "token"})},
	}}})
	b.worker("w", v1alpha1.WorkerSpec{ModelRefs: refs("m"), ConnectionRefs: refs("multi", "two", "sec")})
	got := map[string]map[string]*runtime.SecretKeyRef{}
	for _, c := range plan(t, b).Connections {
		if c.Credential != nil {
			t.Errorf("%s: Connection-level credential %+v", c.Connection.Name, c.Credential)
		}
		got[c.Connection.Name] = c.OriginCredentials
	}
	ref := func(cred string) *runtime.SecretKeyRef {
		return &runtime.SecretKeyRef{Name: "adc-cred-" + cred, Key: "value", FromCredential: cred}
	}
	want := map[string]map[string]*runtime.SecretKeyRef{
		"multi": {"a": ref("tok-a"), "b": ref("tok-b")},
		"two":   {"with": ref("tok-a")},
		"sec":   {"s": {Name: "ext", Key: "token"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("origin credentials:\n got %v\nwant %v", got, want)
	}

	// An unresolved origin credentialRef is reported at its path.
	b.add(core.KindConnection, "dangling", v1alpha1.ConnectionSpec{Egress: v1alpha1.EgressSpec{Origins: []v1alpha1.EgressOrigin{
		{Name: "x", Origin: "https://x.test"},
		{Name: "y", Origin: "https://y.test", Credential: bind(lref("missing"), nil)},
	}}})
	b.worker("w2", v1alpha1.WorkerSpec{ModelRefs: refs("m"), ConnectionRefs: refs("dangling")})
	_, err := newGenerator(t, fakes.NewRuntimeAdapter()).Plan(context.Background(), load(t, b.snapshot()))
	if got := codes(t, err); len(got) != 1 || !strings.HasPrefix(got[0], "Connection/dangling.spec.egress.origins[1].credential.credentialRef ") {
		t.Errorf("errors: %v", got)
	}
}

func TestEndpointDesired(t *testing.T) {
	p := plan(t, gEndpoint())
	got := map[string]runtime.EndpointDesired{}
	var names []string
	for _, e := range p.Endpoints {
		got[e.Endpoint] = e
		names = append(names, e.Endpoint)
	}
	if !reflect.DeepEqual(names, []string{"ep-bearer", "ep-hook", "ep-off", "ep-open"}) {
		t.Fatalf("endpoints: %v", names)
	}
	cfg := testConfig()
	wantSides := []runtime.EndpointSide{
		{Side: "internal", BaseURL: "https://agents.int.adc.test"},
		{Side: "external", BaseURL: "https://api.adc.test/v1", BasePath: "/v1",
			Ingress: cfg.Sides[endpoints.SideExternal].Ingress, DNS: cfg.Sides[endpoints.SideExternal].DNS},
	}
	want := runtime.EndpointDesired{
		Endpoint: "ep-bearer", Type: "bearer-token", Modes: []string{"async", "sync", "sync-streaming"}, Sides: wantSides,
		Credential:  &runtime.SecretKeyRef{Name: "adc-cred-bearer-token", Key: "value", FromCredential: "bearer-token"},
		Subscribers: []runtime.Subscriber{{Worker: "at-alpha", RuntimeAgent: "at-alpha-stub-a"}, {Worker: "at-alpha", RuntimeAgent: "at-alpha-stub-b"}, {Worker: "at-beta", RuntimeAgent: "at-beta-stub-a"}},
	}
	if !reflect.DeepEqual(got["ep-bearer"], want) {
		t.Errorf("ep-bearer:\n got %+v\nwant %+v", got["ep-bearer"], want)
	}
	if e := got["ep-open"]; e.Credential != nil || e.Webhook != nil || len(e.Sides) != 2 {
		t.Errorf("ep-open: %+v", e)
	}
	if e := got["ep-hook"]; !reflect.DeepEqual(e.Modes, []string{"async"}) || e.Webhook == nil || e.Credential.Name != "adc-cred-hook-secret" {
		t.Errorf("ep-hook: %+v", e)
	}
	if e := got["ep-off"]; len(e.Sides) != 0 || !reflect.DeepEqual(e.Credential, &runtime.SecretKeyRef{Name: "ext-secret", Key: "token"}) ||
		len(e.Subscribers) != 2 {
		t.Errorf("ep-off: %+v", e)
	}
}

// IT-RA-17 (generator part): the routing table of G-ENDPOINT, independent of
// input order.
func TestRouteTable_IT_RA_17(t *testing.T) {
	p := plan(t, gEndpoint())
	want := inbound.RouteTable{
		Version: 1,
		Sides: map[string]inbound.SideConf{
			"internal": {BasePath: "", Port: 8080, Instance: "adc-inbound"},
			"external": {BasePath: "/v1", Port: 8081, Instance: "adc-inbound"},
		},
		Upstream: "http://adc-ingress.adc-system.svc.cluster.local:8080",
		Identity: inbound.IdentityConf{SubjectPrefix: "endpoint:"},
		Endpoints: []inbound.EndpointEntry{
			{Name: "ep-bearer", Type: "bearer-token", Sides: []string{"internal", "external"}, Credential: &inbound.SecretKey{Secret: "adc-cred-bearer-token", Key: "value"}},
			{Name: "ep-hook", Type: "webhook", Sides: []string{"internal", "external"}, Credential: &inbound.SecretKey{Secret: "adc-cred-hook-secret", Key: "value"},
				Webhook: &inbound.WebhookEntry{ForwardHeaders: []string{"X-GitHub-Event"}}},
			{Name: "ep-open", Type: "open", Sides: []string{"internal", "external"}},
		},
		Routes: []inbound.Route{
			{Endpoint: "ep-bearer", RuntimeAgent: "at-alpha-stub-a", Worker: "at-alpha", UpstreamPath: "/ep-bearer/at-alpha-stub-a"},
			{Endpoint: "ep-bearer", RuntimeAgent: "at-alpha-stub-b", Worker: "at-alpha", UpstreamPath: "/ep-bearer/at-alpha-stub-b"},
			{Endpoint: "ep-bearer", RuntimeAgent: "at-beta-stub-a", Worker: "at-beta", UpstreamPath: "/ep-bearer/at-beta-stub-a"},
			{Endpoint: "ep-hook", RuntimeAgent: "at-hook-stub-a", Worker: "at-hook", UpstreamPath: "/ep-hook/at-hook-stub-a"},
			{Endpoint: "ep-open", RuntimeAgent: "at-beta-stub-a", Worker: "at-beta", UpstreamPath: "/ep-open/at-beta-stub-a"},
		},
	}
	if err := inbound.SetHashes(&want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Routes, want) {
		t.Fatalf("routing table:\n got %+v\nwant %+v", p.Routes, want)
	}
	if !strings.HasPrefix(p.Routes.Hash, "sha256:") {
		t.Errorf("hash %q", p.Routes.Hash)
	}

	// Permuted input order: same table.
	b := gEndpoint()
	s := &snap{objs: b.objs} // original order (snapshot() reverses)
	p2, err := newGenerator(t, fakes.NewRuntimeAdapter()).Plan(context.Background(), load(t, s))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p2.Routes, p.Routes) {
		t.Error("permuted input changed the routing table")
	}
}

// IT-RA-29 (generator part): Endpoint desired state and routing table come
// from the same tree.
func TestRouteTable_IT_RA_29(t *testing.T) {
	b := gEndpoint()
	for i, o := range b.objs {
		x := o.(*obj)
		switch x.name {
		case "ep-open":
			s := x.spec.(v1alpha1.EndpointSpec)
			s.Internal, s.External = false, false
			b.objs[i] = &obj{kind: x.kind, name: x.name, id: x.id, spec: s}
		case "at-beta":
			s := x.spec.(v1alpha1.WorkerSpec)
			s.EndpointRefs = append(append([]v1alpha1.WorkerRef(nil), s.EndpointRefs...), ref("ep-bearer-2"))
			b.objs[i] = &obj{kind: x.kind, name: x.name, id: x.id, spec: s}
		}
	}
	b.endpoint("ep-bearer-2", v1alpha1.EndpointSpec{Type: v1alpha1.EndpointTypeBearerToken, CredentialRef: lref("bearer-token"), Internal: true})
	p := plan(t, b)
	entries := map[string]inbound.EndpointEntry{}
	for _, e := range p.Routes.Endpoints {
		entries[e.Name] = e
	}
	if _, ok := entries["ep-open"]; ok {
		t.Error("disabled ep-open has a table entry")
	}
	if e := entries["ep-bearer-2"]; !reflect.DeepEqual(e.Sides, []string{"internal"}) {
		t.Errorf("ep-bearer-2 entry: %+v", e)
	}
	var found bool
	for _, r := range p.Routes.Routes {
		if _, ok := entries[r.Endpoint]; !ok {
			t.Errorf("route %+v without its Endpoint entry", r)
		}
		found = found || (r.Endpoint == "ep-bearer-2" && r.RuntimeAgent == "at-beta-stub-a")
	}
	if !found {
		t.Error("no route ep-bearer-2 / at-beta-stub-a")
	}
	for _, e := range p.Endpoints {
		_, inTable := entries[e.Endpoint]
		if inTable != (len(e.Sides) > 0) {
			t.Errorf("%s: sides %v but in table %v", e.Endpoint, e.Sides, inTable)
		}
	}
}

// adc-eye.1: a Worker with a filterTo on one of its GitRepositories gets
// Filters (all its GitRepositories, in Worker order, with URL and
// credential) on its webhook routes only; other Workers and non-webhook
// routes are unchanged.
func TestRouteTable_RepoFilters(t *testing.T) {
	b := gEndpoint()
	b.cred("git-token")
	b.add(core.KindGitRepository, "app", v1alpha1.GitRepositorySpec{URL: "https://bitbucket.org/acme/app.git",
		Auth: &v1alpha1.GitAuth{CredentialRef: lref("git-token"), Scheme: "basic", Username: "x-token-auth"}})
	b.add(core.KindGitRepository, "docs", v1alpha1.GitRepositorySpec{URL: "https://github.com/acme/docs"})
	app := ref("app")
	app.FilterTo = "services/billing"
	b.worker("at-filter", v1alpha1.WorkerSpec{ModelRefs: refs("stub-a"), EndpointRefs: refs("ep-hook", "ep-bearer"),
		GitRepositoryRefs: []v1alpha1.WorkerRef{app, ref("docs")}})
	// Same repositories without filterTo: no Filters.
	b.worker("at-plain", v1alpha1.WorkerSpec{ModelRefs: refs("stub-a"), EndpointRefs: refs("ep-hook"), GitRepositoryRefs: refs("app")})
	p := plan(t, b)

	want := []inbound.RepoFilter{
		{GitRepository: "app", URL: "https://bitbucket.org/acme/app.git", Path: "services/billing",
			Auth: &inbound.RepoAuth{Credential: inbound.SecretKey{Secret: "adc-cred-git-token", Key: "value"}, Scheme: "basic", Username: "x-token-auth"}},
		{GitRepository: "docs", URL: "https://github.com/acme/docs"},
	}
	seen := 0
	for _, r := range p.Routes.Routes {
		switch {
		case r.Endpoint == "ep-hook" && r.Worker == "at-filter":
			seen++
			if !reflect.DeepEqual(r.Filters, want) {
				t.Errorf("filters:\n got %+v\nwant %+v", r.Filters, want)
			}
		case len(r.Filters) != 0:
			t.Errorf("route %s/%s has filters %+v", r.Endpoint, r.RuntimeAgent, r.Filters)
		}
	}
	if seen != 1 {
		t.Errorf("%d filtered routes, want 1", seen)
	}
	// The proxy accepts the table and waits for the filter credential.
	data, err := json.Marshal(p.Routes)
	if err != nil {
		t.Fatal(err)
	}
	tab, err := inbound.ParseTable(data, []string{"internal"})
	if err != nil {
		t.Fatal(err)
	}
	if s := tab.Secrets(); s[len(s)-1] != (inbound.SecretKey{Secret: "adc-cred-git-token", Key: "value"}) {
		t.Errorf("secrets %v", s)
	}
}
