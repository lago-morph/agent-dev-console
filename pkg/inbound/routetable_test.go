package inbound

import (
	"os"
	"testing"

	"sigs.k8s.io/yaml"
)

// testdata/routes.yaml is the routing table of docs/06 §6.5 with example
// values. It must decode into RouteTable with no unknown key and encode back
// to the same bytes, so the Go type and the serialised form cannot drift.
func TestRouteTableSerialisedForm(t *testing.T) {
	want, err := os.ReadFile("testdata/routes.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var table RouteTable
	if err := yaml.UnmarshalStrict(want, &table); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if table.Version != RouteTableVersion {
		t.Errorf("version = %d, want %d", table.Version, RouteTableVersion)
	}
	if n := len(table.Endpoints); n != 3 {
		t.Fatalf("endpoints = %d, want 3", n)
	}
	if c := table.Endpoints[0].Credential; c == nil || c.Secret != "adc-cred-api-bearer-token" || c.Key != "value" {
		t.Errorf("credential of %q = %+v", table.Endpoints[0].Name, c)
	}
	if table.Endpoints[2].Credential != nil || table.Endpoints[2].Webhook != nil {
		t.Errorf("open Endpoint carries a credential or webhook entry: %+v", table.Endpoints[2])
	}
	got, err := yaml.Marshal(table)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("round trip differs:\n--- got\n%s\n--- want\n%s", got, want)
	}
}
