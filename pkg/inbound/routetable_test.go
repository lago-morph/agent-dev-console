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
	// The hashes in the file are the ones SetHashes computes.
	rehashed := table
	rehashed.Endpoints = append([]EndpointEntry(nil), table.Endpoints...)
	if err := SetHashes(&rehashed); err != nil {
		t.Fatal(err)
	}
	if rehashed.Hash != table.Hash {
		t.Errorf("table hash = %s, SetHashes gives %s", table.Hash, rehashed.Hash)
	}
	for i := range table.Endpoints {
		if rehashed.Endpoints[i].Hash != table.Endpoints[i].Hash {
			t.Errorf("hash of %s = %s, SetHashes gives %s", table.Endpoints[i].Name, table.Endpoints[i].Hash, rehashed.Endpoints[i].Hash)
		}
	}
	got, err := yaml.Marshal(table)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("round trip differs:\n--- got\n%s\n--- want\n%s", got, want)
	}
}

// SetHashes: equal content gives equal hashes; a change of one Endpoint
// changes its hash and the table hash, not the other Endpoints' hashes.
func TestSetHashes(t *testing.T) {
	table := func() RouteTable {
		return RouteTable{
			Version: RouteTableVersion,
			Sides:   map[string]SideConf{"internal": {Port: 8080, Instance: "adc-inbound"}},
			Endpoints: []EndpointEntry{
				{Name: "a", Type: "open", Sides: []string{"internal"}},
				{Name: "b", Type: "open", Sides: []string{"internal"}},
			},
		}
	}
	one, two := table(), table()
	if err := SetHashes(&one); err != nil {
		t.Fatal(err)
	}
	if err := SetHashes(&two); err != nil {
		t.Fatal(err)
	}
	if one.Hash == "" || one.Hash != two.Hash || one.Endpoints[0].Hash != two.Endpoints[0].Hash {
		t.Fatalf("equal tables hash differently: %s / %s", one.Hash, two.Hash)
	}
	if err := SetHashes(&one); err != nil { // idempotent
		t.Fatal(err)
	}
	if one.Hash != two.Hash {
		t.Errorf("SetHashes is not idempotent")
	}
	two.Endpoints[1].Sides = []string{"external"}
	if err := SetHashes(&two); err != nil {
		t.Fatal(err)
	}
	if two.Hash == one.Hash || two.Endpoints[1].Hash == one.Endpoints[1].Hash {
		t.Error("a changed Endpoint did not change its hash and the table hash")
	}
	if two.Endpoints[0].Hash != one.Endpoints[0].Hash {
		t.Error("an unchanged Endpoint's hash changed")
	}
}
