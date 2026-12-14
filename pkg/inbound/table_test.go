package inbound

import (
	"os"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"
)

var bothSides = []string{SideInternal, SideExternal}

// testTable is the routing table of the proxy tests (docs/07 §1.2 fixture
// names): ep-open, ep-bearer (both sides), ep-bearer-2 (internal only),
// ep-hook (webhook); ep-off is disabled and so absent.
func testTable() RouteTable {
	return RouteTable{
		Version: RouteTableVersion,
		Sides: map[string]SideConf{
			SideInternal: {BasePath: "", Port: 8080, Instance: "adc-inbound"},
			SideExternal: {BasePath: "/agents", Port: 8081, Instance: "adc-inbound"},
		},
		Upstream: "http://adc-ingress.adc-system.svc.cluster.local:8080",
		Identity: IdentityConf{SubjectPrefix: "endpoint:"},
		Endpoints: []EndpointEntry{
			{Name: "ep-bearer", Type: TypeBearerToken, Sides: bothSides, Credential: &SecretKey{Secret: "adc-cred-ep-bearer-token", Key: "value"}},
			{Name: "ep-bearer-2", Type: TypeBearerToken, Sides: []string{SideInternal}, Credential: &SecretKey{Secret: "adc-cred-ep-bearer-2-token", Key: "value"}},
			{Name: "ep-hook", Type: TypeWebhook, Sides: bothSides, Credential: &SecretKey{Secret: "adc-cred-ep-hook-secret", Key: "value"},
				Webhook: &WebhookEntry{ForwardHeaders: []string{"X-GitHub-Event", "X-GitHub-Delivery"}}},
			{Name: "ep-open", Type: TypeOpen, Sides: bothSides},
		},
		Routes: []Route{
			{Endpoint: "ep-bearer", RuntimeAgent: "at-alpha-stub-a", Worker: "at-alpha", UpstreamPath: "/ep-bearer/at-alpha-stub-a"},
			{Endpoint: "ep-bearer", RuntimeAgent: "at-alpha-stub-b", Worker: "at-alpha", UpstreamPath: "/ep-bearer/at-alpha-stub-b"},
			{Endpoint: "ep-bearer", RuntimeAgent: "at-beta-stub-a", Worker: "at-beta", UpstreamPath: "/ep-bearer/at-beta-stub-a"},
			{Endpoint: "ep-bearer-2", RuntimeAgent: "at-beta-stub-a", Worker: "at-beta", UpstreamPath: "/ep-bearer-2/at-beta-stub-a"},
			{Endpoint: "ep-hook", RuntimeAgent: "at-hook-stub-b", Worker: "at-hook", UpstreamPath: "/ep-hook/at-hook-stub-b"},
			{Endpoint: "ep-open", RuntimeAgent: "at-beta-stub-a", Worker: "at-beta", UpstreamPath: "/ep-open/at-beta-stub-a"},
			{Endpoint: "ep-open", RuntimeAgent: "at-beta-stub-a-2", Worker: "at-beta", UpstreamPath: "/ep-open/at-beta-stub-a-2"},
		},
	}
}

// encodeTable hashes and serialises rt as routes.yaml.
func encodeTable(t testing.TB, rt RouteTable) []byte {
	t.Helper()
	if err := SetHashes(&rt); err != nil {
		t.Fatal(err)
	}
	b, err := yaml.Marshal(rt)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustParse(t testing.TB, rt RouteTable, serve []string) *Table {
	t.Helper()
	tab, err := ParseTable(encodeTable(t, rt), serve)
	if err != nil {
		t.Fatal(err)
	}
	return tab
}

// IT-RT-01: the example table decodes; the loader's hash check accepts it.
func TestLoadTable(t *testing.T) {
	data, err := os.ReadFile("testdata/routes.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tab, err := ParseTable(data, bothSides)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(tab.Hash, "sha256:") || tab.Upstream.Host != "adc-ingress.adc-console.svc.cluster.local:8080" || tab.SubjectPrefix != "endpoint:" {
		t.Errorf("table = %+v", tab)
	}
	if e, ok := tab.Endpoint(SideExternal, "github"); !ok || e.Type != TypeWebhook || len(e.Webhook.ForwardHeaders) != 2 {
		t.Errorf("github on external = %+v, %v", e, ok)
	}
	if _, ok := tab.Endpoint(SideInternal, "github"); ok {
		t.Error("github is loaded on the internal side")
	}
	if r, ok := tab.Route("api", "review-alpha"); !ok || r.UpstreamPath != "/api/review-alpha" {
		t.Errorf("route api/review-alpha = %+v, %v", r, ok)
	}
	if got := len(tab.Secrets()); got != 2 {
		t.Errorf("secrets = %d, want 2", got)
	}

	// An instance serving only the internal side loads only its entries.
	internal, err := ParseTable(data, []string{SideInternal})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := internal.Endpoint(SideExternal, "api"); ok {
		t.Error("internal-only instance loaded the external side")
	}
	if _, ok := internal.BasePath(SideExternal); ok {
		t.Error("internal-only instance has the external base path")
	}
	if got := internal.Secrets(); len(got) != 1 || got[0].Secret != "adc-cred-api-bearer-token" {
		t.Errorf("internal-only secrets = %+v", got)
	}
}

// IT-RT-02: every broken table is rejected.
func TestLoadTableErrors(t *testing.T) {
	mutate := func(f func(*RouteTable)) []byte {
		rt := testTable()
		rt.Endpoints = append([]EndpointEntry(nil), rt.Endpoints...)
		rt.Routes = append([]Route(nil), rt.Routes...)
		f(&rt)
		return encodeTable(t, rt)
	}
	good := encodeTable(t, testTable())
	cases := map[string][]byte{
		"version 2":     mutate(func(rt *RouteTable) { rt.Version = 2 }),
		"invalid YAML":  []byte("version: 1\nendpoints: [\n"),
		"unknown key":   append(append([]byte(nil), good...), []byte("extra: 1\n")...),
		"dup endpoint":  mutate(func(rt *RouteTable) { rt.Endpoints = append(rt.Endpoints, rt.Endpoints[0]) }),
		"dup route":     mutate(func(rt *RouteTable) { rt.Routes = append(rt.Routes, rt.Routes[0]) }),
		"route unknown": mutate(func(rt *RouteTable) { rt.Routes = append(rt.Routes, Route{Endpoint: "ep-off", RuntimeAgent: "x"}) }),
		"hash mismatch": []byte(strings.Replace(string(good), "adc-cred-ep-bearer-token", "adc-cred-other", 1)),
		"bad type":      mutate(func(rt *RouteTable) { rt.Endpoints[3].Type = "basic" }),
		"no credential": mutate(func(rt *RouteTable) { rt.Endpoints[0].Credential = nil }),
		"no upstream":   mutate(func(rt *RouteTable) { rt.Upstream = "" }),
		"empty":         nil,
	}
	// A wrong per-Endpoint hash with a table hash that matches it.
	{
		rt := testTable()
		_ = SetHashes(&rt)
		rt.Endpoints[1].Hash = "sha256:00"
		c := rt
		c.Hash = ""
		rt.Hash, _ = hashOf(c)
		b, _ := yaml.Marshal(rt)
		cases["endpoint hash"] = b
	}
	for name, data := range cases {
		if _, err := ParseTable(data, bothSides); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := ParseTable(good, bothSides); err != nil {
		t.Fatalf("good table rejected: %v", err)
	}
}

// IT-RT-07: path splitting.
func TestSplitTarget(t *testing.T) {
	cases := []struct {
		target, base string
		ok           bool
		want         Target
	}{
		{"/ep/a", "", true, Target{Endpoint: "ep", RuntimeAgent: "a"}},
		{"/ep/a/", "", true, Target{Endpoint: "ep", RuntimeAgent: "a", Rest: "/"}},
		{"/ep/a/x/%2F?b=2&a=1", "", true, Target{Endpoint: "ep", RuntimeAgent: "a", Rest: "/x/%2F", RawQuery: "b=2&a=1", HasQuery: true}},
		{"/ep/a?", "", true, Target{Endpoint: "ep", RuntimeAgent: "a", HasQuery: true}},
		{"/ep/a/a%2Fb/%7Euser/x;y?q=a%20b&q=c&empty=&Z=1", "", true,
			Target{Endpoint: "ep", RuntimeAgent: "a", Rest: "/a%2Fb/%7Euser/x;y", RawQuery: "q=a%20b&q=c&empty=&Z=1", HasQuery: true}},
		{"/ep%2Fa/b", "", true, Target{Endpoint: "ep%2Fa", RuntimeAgent: "b"}},
		{"/ep/a%2Fb", "", true, Target{Endpoint: "ep", RuntimeAgent: "a%2Fb"}},
		{"/agents/ep/a/r?q", "/agents", true, Target{Endpoint: "ep", RuntimeAgent: "a", Rest: "/r", RawQuery: "q", HasQuery: true}},
		{"/agents/ep/a", "/agents/", true, Target{Endpoint: "ep", RuntimeAgent: "a"}},
		{"/ep", "", false, Target{}},
		{"/ep/", "", false, Target{}},
		{"/", "", false, Target{}},
		{"//a", "", false, Target{}},
		{"", "", false, Target{}},
		{"*", "", false, Target{}},
		{"http://h/ep/a", "", false, Target{}},
		{"/ep/a", "/agents", false, Target{}},
		{"/agentsx/ep/a", "/agents", false, Target{}},
		{"/agents/ep", "/agents", false, Target{}},
	}
	for _, c := range cases {
		got, ok := SplitTarget(c.target, c.base)
		if ok != c.ok || got != c.want {
			t.Errorf("SplitTarget(%q, %q) = %+v, %v; want %+v, %v", c.target, c.base, got, ok, c.want, c.ok)
		}
	}
}

// IT-RT-07 lookups and IT-RT-10: exact, case-sensitive matches; disabled and
// side-restricted Endpoints look like unknown ones.
func TestLookup(t *testing.T) {
	tab := mustParse(t, testTable(), bothSides)
	if b, _ := tab.BasePath(SideExternal); b != "/agents" {
		t.Errorf("external base path = %q", b)
	}
	for _, c := range []struct {
		side, e string
		ok      bool
	}{
		{SideInternal, "ep-bearer", true},
		{SideExternal, "ep-bearer", true},
		{SideInternal, "ep-bearer-2", true},
		{SideExternal, "ep-bearer-2", false}, // side not enabled
		{SideInternal, "ep-off", false},      // disabled = absent
		{SideExternal, "ep-off", false},
		{SideInternal, "EP-BEARER", false},
		{SideInternal, "ep-bearer-", false},
		{SideInternal, "ep-bearer-3", false},
		{SideInternal, "ep%2Dbearer", false},
		{"other", "ep-bearer", false},
	} {
		if _, ok := tab.Endpoint(c.side, c.e); ok != c.ok {
			t.Errorf("Endpoint(%s, %s) = %v, want %v", c.side, c.e, ok, c.ok)
		}
	}
	for _, c := range []struct {
		e, a string
		ok   bool
	}{
		{"ep-open", "at-beta-stub-a", true},
		{"ep-open", "at-beta-stub-a-2", true},
		{"ep-open", "at-beta-stub", false},
		{"ep-open", "at-beta", false},
		{"ep-open", "AT-BETA-STUB-A", false},
		{"ep-open", "at-hook-stub-b", false}, // not subscribed
		{"ep-bearer-2", "at-alpha-stub-a", false},
	} {
		if _, ok := tab.Route(c.e, c.a); ok != c.ok {
			t.Errorf("Route(%s, %s) = %v, want %v", c.e, c.a, ok, c.ok)
		}
	}
}
