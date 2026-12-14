package ingress

import (
	"reflect"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/lago-morph/agent-dev-console/pkg/core"
	"github.com/lago-morph/agent-dev-console/pkg/inbound"
	"github.com/lago-morph/agent-dev-console/pkg/runtime/kagent/kagenttest"
)

func testConfig() Config {
	return Config{ConsoleNamespace: "adc-system", RuntimeNamespace: "adc-runtime"}
}

// workedTable is the routing table of the worked example (docs/06 §9.3):
// Endpoints github (webhook, external) and api (bearer-token, both sides),
// subscribed by the Runtime Agents review-alpha and review-beta. The hashes
// are left empty; Inbound sets them.
func workedTable() inbound.RouteTable {
	return inbound.RouteTable{
		Version: inbound.RouteTableVersion,
		Sides: map[string]inbound.SideConf{
			inbound.SideInternal: {BasePath: "", Port: 8080, Instance: "adc-inbound"},
			inbound.SideExternal: {BasePath: "", Port: 8081, Instance: "adc-inbound"},
		},
		Upstream: "http://adc-ingress.adc-system.svc.cluster.local:8080",
		Identity: inbound.IdentityConf{SubjectPrefix: "endpoint:"},
		Endpoints: []inbound.EndpointEntry{
			{Name: "api", Type: inbound.TypeBearerToken, Sides: []string{"internal", "external"},
				Credential: &inbound.SecretKey{Secret: "adc-cred-api-bearer-token", Key: "value"}},
			{Name: "github", Type: inbound.TypeWebhook, Sides: []string{"external"},
				Credential: &inbound.SecretKey{Secret: "adc-cred-github-webhook-secret", Key: "value"},
				Webhook:    &inbound.WebhookEntry{ForwardHeaders: []string{"X-GitHub-Event", "X-GitHub-Delivery"}}},
		},
		Routes: []inbound.Route{
			{Endpoint: "api", RuntimeAgent: "review-alpha", Worker: "review", UpstreamPath: "/api/review-alpha"},
			{Endpoint: "api", RuntimeAgent: "review-beta", Worker: "review", UpstreamPath: "/api/review-beta"},
			{Endpoint: "github", RuntimeAgent: "review-alpha", Worker: "review", UpstreamPath: "/github/review-alpha"},
			{Endpoint: "github", RuntimeAgent: "review-beta", Worker: "review", UpstreamPath: "/github/review-beta"},
		},
	}
}

// emptyTable has no enabled Endpoint: every Endpoint disabled or none at all.
func emptyTable() inbound.RouteTable {
	return inbound.RouteTable{
		Version:   inbound.RouteTableVersion,
		Sides:     map[string]inbound.SideConf{inbound.SideInternal: {BasePath: "/agents", Port: 8080, Instance: "adc-inbound"}},
		Upstream:  "http://adc-ingress.adc-system.svc.cluster.local:8080",
		Identity:  inbound.IdentityConf{SubjectPrefix: "endpoint:"},
		Endpoints: []inbound.EndpointEntry{},
		Routes:    []inbound.Route{},
	}
}

func inboundOne(t *testing.T, tab inbound.RouteTable) core.Manifest {
	t.Helper()
	out, err := New(testConfig()).Inbound(tab)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("got %d manifests, want 1", len(out))
	}
	return out[0]
}

// routesYAML returns data.routes.yaml of a generated ConfigMap.
func routesYAML(t *testing.T, m core.Manifest) []byte {
	t.Helper()
	var cm struct {
		Data map[string]string `json:"data"`
	}
	if err := yaml.Unmarshal(m.Body, &cm); err != nil {
		t.Fatal(err)
	}
	if len(cm.Data) != 1 {
		t.Fatalf("data keys %v, want only %s", cm.Data, inbound.RouteTableKey)
	}
	return []byte(cm.Data[inbound.RouteTableKey])
}

func TestInboundGolden(t *testing.T) {
	for _, c := range []struct {
		name string
		tab  inbound.RouteTable
	}{
		{"inbound-worked-example", workedTable()},
		{"inbound-no-endpoints", emptyTable()},
	} {
		t.Run(c.name, func(t *testing.T) {
			kagenttest.Golden(t, c.name, []core.Manifest{inboundOne(t, c.tab)})
		})
	}
}

// TestInboundRoundTrip: routes.yaml is accepted by the proxy's loader (C7)
// for each set of served sides, with the hashes inbound.SetHashes computes,
// and decodes to the input table.
func TestInboundRoundTrip(t *testing.T) {
	in := workedTable()
	m := inboundOne(t, in)
	data := routesYAML(t, m)

	want := workedTable()
	if err := inbound.SetHashes(&want); err != nil {
		t.Fatal(err)
	}
	var got inbound.RouteTable
	if err := yaml.UnmarshalStrict(data, &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("routes.yaml decodes to\n%+v\nwant\n%+v", got, want)
	}
	if !reflect.DeepEqual(in, workedTable()) {
		t.Error("Inbound modified its input")
	}

	for _, serve := range [][]string{{"internal"}, {"external"}, {"internal", "external"}} {
		tab, err := inbound.ParseTable(data, serve)
		if err != nil {
			t.Fatalf("ParseTable(%v): %v", serve, err)
		}
		if tab.Hash != want.Hash {
			t.Errorf("ParseTable(%v).Hash = %s, want %s", serve, tab.Hash, want.Hash)
		}
	}
	if _, err := inbound.ParseTable(routesYAML(t, inboundOne(t, emptyTable())), []string{"internal"}); err != nil {
		t.Errorf("ParseTable(empty table): %v", err)
	}
}

// TestInboundHashesFollowContent: a stale hash in the input is replaced, and
// a content change changes the table hash and only the hash of the changed
// Endpoint.
func TestInboundHashesFollowContent(t *testing.T) {
	stale := workedTable()
	stale.Hash, stale.Endpoints[0].Hash = "sha256:stale", "sha256:stale"
	if a, b := inboundOne(t, stale), inboundOne(t, workedTable()); !reflect.DeepEqual(a, b) {
		t.Error("stale input hashes changed the output")
	}

	decode := func(tab inbound.RouteTable) inbound.RouteTable {
		var rt inbound.RouteTable
		if err := yaml.Unmarshal(routesYAML(t, inboundOne(t, tab)), &rt); err != nil {
			t.Fatal(err)
		}
		return rt
	}
	before := decode(workedTable())
	changed := workedTable()
	changed.Endpoints[1].Webhook.ForwardHeaders = []string{"X-GitHub-Event"}
	after := decode(changed)
	if before.Hash == after.Hash {
		t.Error("table hash did not change with the content")
	}
	if before.Endpoints[0].Hash != after.Endpoints[0].Hash {
		t.Error("hash of the unchanged Endpoint api changed")
	}
	if before.Endpoints[1].Hash == after.Endpoints[1].Hash {
		t.Error("hash of the changed Endpoint github did not change")
	}
}
